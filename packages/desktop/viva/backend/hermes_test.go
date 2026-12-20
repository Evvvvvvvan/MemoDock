package backend

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func hermesFixture(t *testing.T, path string) *Store {
	t.Helper()
	return sessionFixtureDB(t, path,
		"PRAGMA journal_mode=WAL",
		"CREATE TABLE sessions(id TEXT PRIMARY KEY, source TEXT NOT NULL, title TEXT UNIQUE, started_at REAL NOT NULL, cwd TEXT, model TEXT, message_count INTEGER, hidden INTEGER DEFAULT 0, archived INTEGER DEFAULT 0, session_key TEXT, profile_name TEXT)",
		"CREATE TABLE messages(id INTEGER PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id), role TEXT NOT NULL, content TEXT, timestamp REAL NOT NULL, active INTEGER DEFAULT 1, compacted INTEGER DEFAULT 0, display_order INTEGER, display_kind TEXT, display_metadata TEXT, _compressed_summary INTEGER DEFAULT 0)",
		"CREATE VIRTUAL TABLE messages_fts USING fts5(content)",
		"CREATE TRIGGER messages_fts_insert AFTER INSERT ON messages BEGIN INSERT INTO messages_fts(rowid,content) VALUES(new.id,new.content); END")
}

func TestHermesHistory(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	t.Setenv("HERMES_DATA_DIR_SUFFIX", "-qa")
	if !strings.HasSuffix(filepath.Dir(hermesDatabase(home)), "hermes-qa") {
		t.Fatal("独立数据目录未生效")
	}
	root := filepath.Join(home, "Hermes QA")
	t.Setenv("HERMES_HOME", root)
	writeCollectFixture(t, filepath.Join(root, "active_profile"), []byte("\uFEFFTeam\n"), 1)
	path := filepath.Join(root, "profiles", "team", "state.db")
	if hermesDatabase(home) != path {
		t.Fatal("配置目录不符")
	}
	db := hermesFixture(t, path)
	if err := db.Exec("INSERT INTO sessions(id,source,title,started_at,cwd,model,hidden) VALUES('a','local','Atlas',1780900000,'/atlas','local',0),('b','local','private',1780900001,'/atlas','local',1)"); err != nil {
		t.Fatal(err)
	}
	add := func(id, role, text string, active, compacted, order int, kind, meta string) {
		t.Helper()
		if err := db.Exec("INSERT INTO messages(session_id,role,content,timestamp,active,compacted,display_order,display_kind,display_metadata) VALUES(?,?,?,?,?,?,?,?,?)", id, role, text, 1780900000+order, active, compacted, order, kind, meta); err != nil {
			t.Fatal(err)
		}
	}
	add("a", "user", "Atlas question", 0, 1, 1, "", "")
	add("a", "assistant", "archived version", 0, 1, 2, "", "")
	add("a", "assistant", "offline map", 1, 0, 2, "", "")
	add("a", "user", "withdrawn", 0, 0, 3, "", "")
	add("a", "tool", "not a user message", 1, 0, 4, "", "")
	add("a", "user", "earlier private version", 0, 1, 5, "", "")
	add("a", "user", "hidden", 1, 0, 5, "hidden", "")
	add("a", "assistant", "failure", 1, 0, 6, "failed_turn", "")
	add("a", "assistant", "model only", 1, 0, 7, "", `{"model_only":true}`)
	add("a", "assistant", " ", 1, 0, 8, "", "")
	add("a", "user", "\x00json:"+jsonText([]M{
		{"type": "text", "text": "Image check"},
		{"type": "image_url", "image_url": M{"url": "data:image/png;base64," + mediaTestPNG}},
		{"type": "image_url", "image_url": M{"url": "https://example.invalid/do-not-request.png"}},
	}), 1, 0, 9, "", "")
	add("b", "user", "secret project", 1, 0, 1, "", "")
	s := newStoreFixture(t)
	sync := func(want int) {
		t.Helper()
		report, err := s.Sync("hermes", s.Config())
		if err != nil || integer(report["totalSynced"]) != want {
			t.Fatal(report, err)
		}
		for _, r := range maps(report["results"]) {
			if len(r["errors"].([]string)) > 0 {
				t.Fatal(r)
			}
		}
	}
	sync(1)
	list, err := s.Search(M{"platform": "hermes", "q": "offline map"})
	if err != nil || integer(list["total"]) != 1 {
		t.Fatal(list, err)
	}
	conv, err := s.Conversation(str(maps(list["items"])[0]["id"]))
	if err != nil || conv["workspaceCwd"] != "/atlas" || conv["model"] != "local" {
		t.Fatal(conv, err)
	}
	msgs := maps(conv["messages"])
	if len(msgs) != 3 || msgs[0]["content"] != "Atlas question" || msgs[1]["content"] != "offline map" || msgs[2]["content"] != "Image check" || len(maps(msgs[2]["attachments"])) != 1 {
		t.Fatal(msgs)
	}
	sync(0)
	time.Sleep(15 * time.Millisecond)
	add("a", "assistant", `{"text":"literal json"}`, 1, 0, 10, "", "")
	sync(1)
	next, err := s.Conversation(str(conv["id"]))
	if err != nil || len(maps(next["messages"])) != 4 || maps(next["messages"])[3]["content"] != `{"text":"literal json"}` {
		t.Fatal(next, err)
	}
	found, err := s.Search(M{"platform": "hermes"})
	if err != nil || integer(found["total"]) != 1 {
		t.Fatal("隐藏记录或重复会话", err)
	}
	t.Setenv("HERMES_HOME", filepath.Dir(path))
	if hermesDatabase(home) != path {
		t.Fatal("显式配置目录不能再跳转")
	}
	t.Setenv("HERMES_HOME", root)
	writeCollectFixture(t, filepath.Join(root, "active_profile"), []byte("../../private"), 1)
	if hermesDatabase(home) != "" {
		t.Fatal("拒绝配置目录越界")
	}
}

func TestHermesImport(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "hermes"
	path := hermesDatabase(home)
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionLayout) {
		t.Fatal("未初始化的会话库", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("不能替客户端建库")
	}
	db := hermesFixture(t, path)
	if ok, _ := sessionTargets(str(opts["cwd"])); !ok["hermes"] {
		t.Fatal("未识别可写入的会话库")
	}
	entry, err := s.importSession(t.Context(), opts)
	if err != nil || entry["existing"] != false || entry["count"] != 5 || !regexp.MustCompile(`^\d{8}_\d{6}_[a-f0-9]+$`).MatchString(str(entry["id"])) {
		t.Fatal(entry, err)
	}
	id := str(entry["id"])
	one, err := db.One("SELECT * FROM sessions WHERE id=?", id)
	if err != nil || one["cwd"] != opts["cwd"] || one["source"] != "cli" || one["profile_name"] != "default" || integer(one["message_count"]) != 5 || one["session_key"] != nil || strings.Contains(str(one["title"]), "hidden-title") {
		t.Fatal(one, err)
	}
	data, err := db.Query("SELECT content FROM messages ORDER BY id")
	if err != nil || strings.Contains(jsonText(data), "hidden-value") || strings.Contains(jsonText(data), "skip ") || len(data) != 5 {
		t.Fatal(data, err)
	}
	if hit, err := db.One("SELECT count(*) AS n FROM messages_fts WHERE messages_fts MATCH 'indentation'"); err != nil || integer(hit["n"]) != 1 {
		t.Fatal("客户端搜索", hit, err)
	}
	if err := db.Exec("UPDATE sessions SET title='Custom title',session_key='local-test',message_count=6 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO messages(session_id,role,content,timestamp) VALUES(?,'assistant','Saved follow-up',?)", id, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	again, err := s.importSession(t.Context(), opts)
	if err != nil || again["existing"] != true || again["id"] != id || again["title"] != "Custom title" {
		t.Fatal(again, err)
	}
	if err := db.Exec("UPDATE messages SET content='revised' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
		t.Fatal("拒绝覆盖目标里的编辑", err)
	}
	if row, err := db.One("SELECT count(*) AS n,max(content='Saved follow-up') AS kept FROM messages"); err != nil || integer(row["n"]) != 6 || !truth(row["kept"]) {
		t.Fatal(row, err)
	}
}

func TestHermesProfileOwner(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "hermes"
	root := filepath.Join(home, "test-root")
	t.Setenv("HERMES_HOME", root)
	writeCollectFixture(t, filepath.Join(root, "active_profile"), []byte("atlas-team"), 1)
	path := filepath.Join(root, "profiles", "atlas-team", "state.db")
	db := hermesFixture(t, path)
	row, err := s.importSession(t.Context(), opts)
	if err != nil || row["path"] != path {
		t.Fatal(row, err)
	}
	owner, err := db.One("SELECT profile_name,session_key FROM sessions WHERE id=?", row["id"])
	if err != nil || owner["profile_name"] != "atlas-team" || owner["session_key"] != nil {
		t.Fatal("桌面端需要准确的配置归属，不能继承路由", owner, err)
	}
	if err := db.Exec("UPDATE sessions SET profile_name='other' WHERE id=?", row["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
		t.Fatal("不能复用其他配置的会话", err)
	}
}

func TestHermesIndexCompatibility(t *testing.T) {
	db := hermesFixture(t, filepath.Join(t.TempDir(), "state.db"))
	for _, sql := range []string{
		"PRAGMA trusted_schema=OFF",
		"ALTER TABLE messages ADD COLUMN message_uid TEXT",
		"CREATE TRIGGER messages_message_uid_insert AFTER INSERT ON messages BEGIN UPDATE messages SET message_uid=lower(hex(randomblob(16))) WHERE id=new.id; END",
		"CREATE TRIGGER messages_display_order_insert AFTER INSERT ON messages BEGIN UPDATE messages SET display_order=new.id WHERE id=new.id; END",
		"CREATE VIRTUAL TABLE messages_fts_trigram USING fts5(content,tokenize='trigram')",
		"CREATE TRIGGER messages_fts_trigram_insert AFTER INSERT ON messages BEGIN INSERT INTO messages_fts_trigram(rowid,content) VALUES(new.id,new.content); END",
		"INSERT INTO sessions(id,source,started_at) VALUES('atlas','cli',1)",
		"CREATE TABLE state_meta(key TEXT PRIMARY KEY,value TEXT)",
		"CREATE TABLE receipts(value INTEGER)",
		"CREATE TRIGGER receipt_insert AFTER INSERT ON receipts BEGIN UPDATE receipts SET value=2; END",
	} {
		if err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	entry := localSession{id: "atlas"}
	entry.lines = []codexText{{role: "user", text: "offline atlas"}, {role: "assistant", text: "ready"}}
	if err := db.Transaction(func(tx *Store) error {
		plan, err := hermesIndexPlan(tx)
		if err != nil {
			return err
		}
		if err := entry.writeHermesMessages(tx, 1000, plan); err != nil {
			return err
		}
		return tx.Exec("INSERT INTO receipts VALUES(1)")
	}); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"SELECT 1 FROM messages_fts WHERE messages_fts MATCH 'offline'",
		"SELECT 1 FROM messages_fts_trigram WHERE messages_fts_trigram MATCH 'fli'",
		"SELECT count(*) FROM messages WHERE id=display_order AND length(message_uid)=32 HAVING count(*)=2",
		"SELECT 1 FROM receipts WHERE value=2",
		"SELECT 1 FROM pragma_trusted_schema WHERE trusted_schema=0",
	} {
		if row, err := db.One(query); err != nil || row == nil {
			t.Fatal(query, err)
		}
	}
	if err := db.Exec("INSERT INTO state_meta VALUES('fts_rebuild_high_water','50')"); err != nil {
		t.Fatal(err)
	}
	if _, err := hermesIndexPlan(db); !errors.Is(err, errSessionBusy) {
		t.Fatal("重建全文索引时应停止写入", err)
	}
	if err := db.Exec("CREATE TRIGGER guard BEFORE INSERT ON messages BEGIN SELECT RAISE(ABORT,'guard'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := hermesIndexPlan(db); !errors.Is(err, errSessionLayout) {
		t.Fatal("不得跳过未知的会话写入约束", err)
	}
}

func TestHermesImportRollback(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "hermes"
	db := hermesFixture(t, hermesDatabase(home))
	if err := db.Exec("CREATE TRIGGER abort_reply BEFORE INSERT ON messages WHEN new.role='assistant' BEGIN SELECT RAISE(ABORT,'reject reply'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("写入中断时应报告失败")
	}
	for _, table := range []string{"sessions", "messages", "messages_fts"} {
		if row, err := db.One("SELECT count(*) AS n FROM " + table); err != nil || integer(row["n"]) != 0 {
			t.Fatal(table, row, err)
		}
	}
}
