package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testCodexIndexUnavailable(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	root := filepath.Join(home, ".codex")
	file := filepath.Join(root, "sessions", "case.jsonl")
	write := func(name, id string) {
		t.Helper()
		writeCollectFixture(t, name, []byte(fmt.Sprintf(`{"type":"session_meta","payload":{"id":"%s"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"样本"}]}}`, id)), 110)
	}
	write(file, "first")
	index := filepath.Join(root, "state_5.sqlite")
	good := sessionFixtureDB(t, index, "CREATE TABLE threads(id TEXT, archived INTEGER, rollout_path TEXT)")
	if err := good.Exec("INSERT INTO threads VALUES('first',1,?)", file); err != nil {
		t.Fatal(err)
	}
	if err := good.Close(); err != nil {
		t.Fatal(err)
	}
	check := func(rescan bool, warnings int, want map[string]string) {
		t.Helper()
		result, err := s.syncSources("codex", M{}, rescan)
		if err != nil {
			t.Fatal(err)
		}
		var row M
		for _, item := range maps(result["results"]) {
			if item["agent"] == "codex" {
				row = item
				break
			}
		}
		if row == nil {
			t.Fatal("未执行Codex来源扫描")
		}
		if problems := texts(row["errors"]); len(problems) != warnings || warnings > 0 && !strings.Contains(problems[0], "Codex index") {
			t.Fatal(problems)
		}
		for id, state := range want {
			item, err := s.Conversation(StableID("codex", id))
			if err != nil || item["sourceArchive"] != state {
				t.Fatal(id, item["sourceArchive"], state, err)
			}
		}
	}
	check(false, 0, map[string]string{"first": "archived"})
	if err := os.Rename(index, index+".prior"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(index, 0700); err != nil {
		t.Fatal(err)
	}
	check(false, 1, map[string]string{"first": "archived"})
	if err := os.Rename(index, index+".directory"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, []byte("index being rebuilt"), 0600); err != nil {
		t.Fatal(err)
	}
	check(false, 1, map[string]string{"first": "archived"})
	write(filepath.Join(root, "sessions", "other.jsonl"), "second")
	check(true, 1, map[string]string{"first": "archived", "second": "unknown"})
	write(file, "replacement")
	check(true, 1, map[string]string{"replacement": "unknown"})
	if err := os.Rename(index, index+".unreadable"); err != nil {
		t.Fatal(err)
	}
	sessionFixtureDB(t, index, "CREATE TABLE threads(id TEXT, archived INTEGER, rollout_path TEXT)")
	check(false, 0, map[string]string{"replacement": "active", "second": "active"})
}

func testSourceSidecars(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "original.db")
	db := sessionFixtureDB(t, full, "PRAGMA page_size=1024", "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0",
		"CREATE TABLE notes(body BLOB)", "INSERT INTO notes VALUES(zeroblob(1))", "PRAGMA wal_checkpoint(TRUNCATE)",
		"INSERT INTO notes VALUES(zeroblob(5242880))")
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	main, wal, index := read(full), read(full+"-wal"), read(full+"-shm")
	if len(index) < 65536 || len(wal) <= 32 {
		t.Fatal("样本未产生多页索引")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	closed := read(full)
	for _, tc := range []struct {
		name             string
		main, wal, index []byte
		requireRead      bool
	}{
		{"cold", closed, nil, nil, true},
		{"emptyWAL", closed, []byte{}, nil, true},
		{"missing", main, wal, nil, false},
		{"zero", main, wal, []byte{}, false},
		{"short", main, wal, index[:128], false},
		{"truncated", main, wal, index[:32768], false},
		{"complete", main, wal, index, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "来源 #25%.db")
			files := map[string][]byte{path: tc.main}
			if tc.wal != nil {
				files[path+"-wal"] = tc.wal
			}
			if tc.index != nil {
				files[path+"-shm"] = tc.index
			}
			for name, data := range files {
				if err := os.WriteFile(name, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			view, err := OpenSourceDB(path)
			if err == nil {
				row, e := view.One("SELECT count(*) AS n FROM notes")
				if closeErr := view.Close(); e != nil || closeErr != nil || integer(row["n"]) != 2 {
					t.Fatal("未读到最新提交", row, e, closeErr)
				}
			} else if tc.requireRead {
				t.Fatal(err)
			}
			if entries, e := os.ReadDir(root); e != nil || len(entries) != len(files) {
				t.Fatal("只读时改变了来源目录", entries, e)
			}
			for name, data := range files {
				if got := read(name); !bytes.Equal(data, got) {
					t.Errorf("来源文件被改变: %s %d -> %d", filepath.Base(name), len(data), len(got))
				}
			}
		})
	}
}

func TestSourceHardLinkWAL(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	link := hermesDatabase(home)
	path := filepath.Join(filepath.Dir(link), "records.db")
	writer := hermesFixture(t, path)
	fixtureSymlink(t, path, link)
	if err := writer.Exec(`PRAGMA wal_autocheckpoint=0;
		INSERT INTO sessions(id,source,title,started_at) VALUES('a','cli','title',1);
		INSERT INTO messages(session_id,role,content,timestamp) VALUES('a','user','初稿',1);
		PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	check := func(rescan, warn bool, want string) string {
		t.Helper()
		result, err := s.syncSources("hermes", s.Config(), rescan)
		if err != nil {
			t.Fatal(err)
		}
		var problems []string
		for _, item := range maps(result["results"]) {
			if item["agent"] == "hermes" {
				problems = texts(item["errors"])
			}
		}
		if warn != strings.Contains(strings.Join(problems, " "), "硬链接") || !warn && len(problems) > 0 {
			t.Fatal("硬链接诊断错误", result)
		}
		page, err := s.Search(M{"platform": "hermes"})
		if err != nil || integer(page["total"]) != 1 {
			t.Fatal(page, err)
		}
		id := str(maps(page["items"])[0]["id"])
		row, err := s.Conversation(id)
		if err != nil || maps(row["messages"])[0]["content"] != want {
			t.Fatal("错误替换了归档", err)
		}
		return id
	}
	id := check(false, false, "初稿")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if err := writer.Exec("BEGIN; UPDATE sessions SET archived=1; UPDATE messages SET content='定稿'; COMMIT"); err != nil {
		t.Fatal(err)
	}
	for _, rescan := range []bool{false, true} {
		if check(rescan, true, "初稿") != id {
			t.Fatal("错误创建了新记录")
		}
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	fixtureSymlink(t, path, link)
	if check(false, false, "定稿") != id {
		t.Fatal("修复路径后应恢复原记录")
	}
}

func testLinkedSourceWAL(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	link := hermesDatabase(home)
	path := filepath.Join(filepath.Dir(link), "聊天原库 #%.db")
	db := hermesFixture(t, path)
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"PRAGMA wal_autocheckpoint=0",
		"INSERT INTO sessions(id,source,title,started_at) VALUES('a','cli','Linked',1)",
		"INSERT INTO messages(session_id,role,content,timestamp) VALUES('a','user','初稿',2)",
		"PRAGMA wal_checkpoint(TRUNCATE)",
	} {
		if err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	check := func(state, content string) string {
		t.Helper()
		report, err := s.Sync("hermes", s.Config())
		if err != nil || integer(report["totalSynced"]) != 1 {
			t.Fatal(report, err)
		}
		list, err := s.Search(M{"platform": "hermes"})
		if err != nil || integer(list["total"]) != 1 {
			t.Fatal(list, err)
		}
		row := maps(list["items"])[0]
		id := str(row["id"])
		conv, err := s.Conversation(id)
		if err != nil || row["sourceArchive"] != state || len(maps(conv["messages"])) != 1 || maps(conv["messages"])[0]["content"] != content {
			t.Fatal("链接来源的正文或归档状态没有同步", row, err)
		}
		return id
	}
	id := check("active", "初稿")
	if err := db.Exec("UPDATE sessions SET archived=1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE messages SET content='定稿'"); err != nil {
		t.Fatal(err)
	}
	if check("archived", "定稿") != id {
		t.Fatal("同一链接被识别成新会话")
	}
}

func testSourceImportOverlap(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "hermes"
	path := hermesDatabase(home)
	hermesFixture(t, path)
	alias := filepath.Join(filepath.Dir(path), "alias.db")
	if err := os.Symlink(filepath.Base(path), alias); err != nil {
		t.Fatal(err)
	}
	afterClose := func(held *Store, run func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- run() }()
		select {
		case err := <-done:
			t.Fatal("同库读写在另一连接关闭前提前结束", err)
		case <-time.After(50 * time.Millisecond):
		}
		if err := held.Close(); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	reader, err := OpenSourceDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	parallel, err := OpenSourceDB(alias)
	if err != nil {
		t.Fatal(err)
	}
	if err = parallel.Close(); err != nil {
		t.Fatal(err)
	}
	afterClose(reader, func() error {
		entry, err := s.importSession(t.Context(), opts)
		if err == nil && integer(entry["count"]) != 5 {
			return fmt.Errorf("导入条数错误 %v", entry["count"])
		}
		return err
	})

	writer, err := sessionDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err = writer.Exec("UPDATE sessions SET archived=1"); err != nil {
		t.Fatal(err)
	}
	// 提交后写连接仍持有可写映射，经别名读取也必须等它释放。
	afterClose(writer, func() error {
		view, err := OpenSourceDB(alias)
		if err != nil {
			return err
		}
		defer view.Close()
		row, err := view.One("SELECT archived FROM sessions")
		if err == nil && integer(row["archived"]) != 1 {
			return fmt.Errorf("未读到已提交的归档状态")
		}
		return err
	})
}

func TestSourceArchive(t *testing.T) {
	t.Run("ImportOverlap", testSourceImportOverlap)
	t.Run("LinkedWAL", testLinkedSourceWAL)
	t.Run("ExternalWAL", testSourceSidecars)
	t.Run("UnavailableIndex", testCodexIndexUnavailable)
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	server := newService(t.Context(), s, "")
	server.token = "local-test"
	call := func(url string, body M, status int) M {
		t.Helper()
		method, payload := "GET", ""
		if body != nil {
			method, payload = "POST", jsonText(body)
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:43127/api/"+url, strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+server.token)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s got %d %s", url, w.Code, w.Body.String())
		}
		var response M
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	files := func(dir, id string) string {
		return filepath.Join(home, ".codex", dir, id+".jsonl")
	}
	const live, archive = "sessions", "archived_sessions"
	for _, id := range []string{"a", "b", "c"} {
		dir := live
		if id == "b" {
			dir = archive
		}
		writeCollectFixture(t, files(dir, id), []byte(`{"type":"session_meta","payload":{"id":"`+id+`","forked_from_id":"parent"}}
{"type":"session_meta","payload":{"id":"parent"}}
{"type":"response_item","timestamp":"2026-06-09T07:00:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Atlas `+id+`"}]}}`), 100)
	}
	index := sessionFixtureDB(t, filepath.Join(home, ".codex", "state_5.sqlite"),
		"CREATE TABLE threads(id TEXT PRIMARY KEY,archived INTEGER,rollout_path TEXT,source TEXT)",
		"INSERT INTO threads VALUES('gone',1,'gone.jsonl','cli'), ('child',1,'task.jsonl','subagent')")
	if err := index.Exec("INSERT INTO threads VALUES('c',0,?,'cli')", files(live, "c")); err != nil {
		t.Fatal(err)
	}
	check := func(rescan bool, archived string) {
		t.Helper()
		args := M{"agent": "codex"}
		if rescan {
			args["rescan"] = true
		}
		summary := obj(call("sync/agents", args, 200)["summary"])
		for _, r := range maps(summary["results"]) {
			if r["agent"] != "codex" {
				continue
			}
			if integer(r["recognizedSessions"]) != 3 || integer(r["matchedSessions"]) != 3 || integer(obj(r["uncollectedReasons"])["indexOnly"]) != 1 || len(texts(r["errors"])) != 0 {
				t.Fatal("会话计数、残留索引或可读性错误", r)
			}
		}
		for mode, want := range map[string]int{"all": 3, "archived": 1, "active": 2, "unknown": 0} {
			data := call("conversations?platform=codex&sourceArchive="+mode+"&q=Atlas", nil, 200)
			if integer(data["total"]) != want {
				t.Fatal(mode, data)
			}
			for _, row := range maps(data["items"]) {
				status := "active"
				if row["externalId"] == archived {
					status = "archived"
				}
				if row["sourceArchive"] != status || row["id"] != StableID("codex", str(row["externalId"])) || integer(row["messageCount"]) != 1 {
					t.Fatal("状态或身份发生漂移", row)
				}
			}
		}
	}
	check(false, "b")
	a := StableID("codex", "a")
	if _, err := s.Update(a, M{"title": "私人标题", "starred": true, "tags": []string{"focus"}}); err != nil {
		t.Fatal(err)
	}
	move := func(src, dst, id string) {
		t.Helper()
		if err := os.Rename(files(src, id), files(dst, id)); err != nil {
			t.Fatal(err)
		}
	}
	move(live, archive, "a")
	move(archive, live, "b")
	check(false, "a")
	for _, which := range []string{"search", "conversations"} {
		result := call(which+"?q=Atlas&tag=focus&platform=codex&from=2026-01&to=2026-12&starred=true&sourceArchive=archived", nil, 200)
		if items := maps(result["items"]); len(items) != 1 || items[0]["id"] != a || items[0]["title"] != "私人标题" {
			t.Fatal("组合筛选或改名丢失", result)
		}
	}
	check(true, "a")
	move(archive, live, "a")
	move(live, archive, "b")
	check(false, "b")
	move(archive, live, "b")
	if err := index.Exec("UPDATE threads SET archived=1 WHERE id='c'"); err != nil {
		t.Fatal(err)
	}
	check(false, "c")
	if err := index.Exec("UPDATE threads SET archived=0 WHERE id='c'"); err != nil {
		t.Fatal(err)
	}
	move(live, archive, "b")
	check(false, "b")
	if ok, err := s.Delete(a); err != nil || !ok {
		t.Fatal(err)
	}
	rows := maps(call("agents/status", nil, 200)["agents"])
	if len(rows) != len(LocalAgents) {
		t.Fatal("来源列表不完整")
	}
	for _, r := range rows {
		if r["agent"] == "codex" && (integer(r["recognizedSessions"]) != 3 || integer(r["matchedSessions"]) != 2 || integer(r["syncedConversations"]) != 2) {
			t.Fatal("未区分源会话和本机保留会话", r)
		}
	}
	check(true, "b")
	call("sync/agents", M{"rescan": true}, 400)
	call("sync/agents", M{"agent": "codex", "rescan": "true"}, 400)
	call("conversations?sourceArchive=other", nil, 400)
	if err := os.Remove(files(live, "a")); err != nil {
		t.Fatal(err)
	}
	call("sync/agents", M{"agent": "codex"}, 200)
	retained := obj(call("conversations/"+a, nil, 200)["conversation"])
	if retained["sourceArchive"] != "unknown" || integer(retained["messageCount"]) != 1 {
		t.Fatal("源文件失效时应保留对话", retained)
	}
	for _, r := range maps(call("agents/status", nil, 200)["agents"]) {
		if r["agent"] == "codex" && integer(obj(r["uncollectedReasons"])["missingFiles"]) != 1 {
			t.Fatal("未提示源文件缺失", r)
		}
	}
}

func TestSourceArchiveDatabase(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	store := newStoreFixture(t)
	db := sessionFixtureDB(t, filepath.Join(home, ".zcode/cli/db/db.sqlite"),
		"PRAGMA journal_mode=WAL",
		"CREATE TABLE session(id TEXT PRIMARY KEY,title TEXT,directory TEXT,time_created INTEGER,time_updated INTEGER,time_archived INTEGER,time_deleted INTEGER)",
		"CREATE TABLE message(id TEXT PRIMARY KEY,session_id TEXT,time_created INTEGER,data TEXT,sequence INTEGER)",
		"CREATE TABLE part(id TEXT PRIMARY KEY,session_id TEXT,message_id TEXT,data TEXT,sequence INTEGER)",
		"INSERT INTO session VALUES('a','A','/demo',1,2,NULL,NULL),('b','B','/demo',1,2,7,NULL),('c','C','/demo',1,2,0,NULL),('d','Deleted','/demo',1,2,1,2)",
		`INSERT INTO message SELECT id,id,1,'{"role":"user"}',1 FROM session`,
		`INSERT INTO part SELECT id,id,id,'{"type":"text","text":"Atlas question"}',1 FROM session`)
	check := func(agent string, rescan bool, id string) {
		t.Helper()
		if _, err := store.syncSources(agent, store.Config(), rescan); err != nil {
			t.Fatal(err)
		}
		result, err := store.queryConversations(M{"platform": agent, "sourceArchive": "archived", "q": "Atlas", "window": 1}, true)
		if err != nil || integer(result["total"]) != 1 || !strings.HasSuffix(str(maps(result["items"])[0]["externalId"]), "-"+id) {
			t.Fatal("归档字段改变后筛选错误", result, err)
		}
		all, err := store.Search(M{"platform": agent, "sourceArchive": "active"})
		if err != nil || integer(all["total"]) != 2 {
			t.Fatal("未归档计数错误", all, err)
		}
	}
	check("zcode", false, "b")
	if err := db.Exec("UPDATE session SET time_archived=CASE WHEN id='a' THEN 42 ELSE NULL END"); err != nil {
		t.Fatal(err)
	}
	check("zcode", false, "a")
	check("zcode", true, "a")
	h := hermesFixture(t, hermesDatabase(home))
	for _, sql := range []string{`INSERT INTO sessions(id,source,title,started_at,archived) VALUES('a','cli','A',1,0),('b','cli','B',1,1),('c','cli','C',1,0)`,
		`INSERT INTO messages(session_id,role,content,timestamp) SELECT id,'user','Atlas message',2 FROM sessions`} {
		if err := h.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	check("hermes", false, "b")
	if err := h.Exec("UPDATE sessions SET archived=(id='a')"); err != nil {
		t.Fatal(err)
	}
	check("hermes", false, "a")
	check("hermes", true, "a")
}

func TestSourceRescan(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	file := filepath.Join(home, ".codex/sessions/restored.jsonl")
	write := func(body string) {
		data := `{"type":"session_meta","payload":{"id":"restored"}}
{"type":"response_item","payload":{"type":"message","role":"user","id":"f","content":[{"type":"input_text","text":"` + body + `"},{"type":"input_image","image_url":"data:image/png;base64,` + mediaTestPNG + `"}]}}`
		writeCollectFixture(t, file, []byte(data), 100)
	}
	write("first")
	_, stamp, err := collectStat("codex", file)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSourceScanMtime(file, stamp, mediaSynced); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordSourceHealth(M{"agent": "codex", "scannedFiles": 1}, 0); err != nil {
		t.Fatal(err)
	}
	status, err := s.Detect()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range status {
		if r["agent"] == "codex" && r["scanCheckedAt"] != nil {
			t.Fatal("旧缓存未核对前不能推算未收录数据")
		}
	}
	read := func(force bool, written, matched int) {
		t.Helper()
		report, err := s.syncSources("codex", s.Config(), force)
		if err != nil || integer(report["totalSynced"]) != written {
			t.Fatal("错误的写入数", err, report)
		}
		for _, item := range maps(report["results"]) {
			if item["agent"] == "codex" && (item["recognizedSessions"] != 1 || item["matchedSessions"] != matched || integer(obj(item["uncollectedReasons"])["notStored"]) != 1-matched) {
				t.Fatal("识别和收录未分开", item)
			}
		}
	}
	read(false, 0, 0)
	read(true, 1, 1)
	id := StableID("codex", "restored")
	if _, err = s.Update(id, M{"title": "手动标题"}); err != nil {
		t.Fatal(err)
	}
	read(true, 0, 1)
	chat, err := s.Conversation(id)
	if err != nil {
		t.Fatal(err)
	}
	img := str(maps(maps(chat["messages"])[0]["attachments"])[0]["localPath"])
	if err := os.Remove(img); err != nil {
		t.Fatal(err)
	}
	read(true, 1, 1)
	if !storeFileExists(img) {
		t.Fatal("重扫未恢复原件")
	}
	write("second")
	read(false, 0, 1)
	read(true, 1, 1)
	chat, err = s.Conversation(id)
	if err != nil || chat["title"] != "手动标题" || maps(chat["messages"])[0]["content"] != "second" {
		t.Fatal("同时间戳的重扫未更新正文或覆盖了标题", err)
	}
	writeCollectFixture(t, filepath.Join(home, ".codex/sessions/copy.jsonl"), []byte(`{"type":"session_meta","payload":{"id":"restored"}}
{"type":"response_item","payload":{"type":"message","role":"user","id":"f","content":[{"type":"input_text","text":"second"}]}}`), 101)
	writeCollectFixture(t, filepath.Join(home, ".codex/sessions/invalid.jsonl"), []byte("{"), 100)
	report, err := s.Sync("codex", s.Config())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range maps(report["results"]) {
		if item["agent"] != "codex" {
			continue
		}
		reasons := obj(item["uncollectedReasons"])
		if item["recognizedSessions"] != 1 || item["matchedSessions"] != 1 || reasons["duplicates"] != 1 || integer(reasons["partial"])+integer(reasons["parseFailed"]) != 1 {
			t.Fatal("重复和损坏文件统计异常", item)
		}
	}
}
