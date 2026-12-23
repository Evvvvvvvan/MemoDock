package backend

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceArchive(t *testing.T) {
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
