package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func nativeFixture(t *testing.T) (*service, M, string) {
	t.Helper()
	home := t.TempDir()
	setFixtureHome(t, home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	cwd := filepath.Join(home, "Atlas 地图-v1.0")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	s := &service{Store: newStoreFixture(t)}
	row, err := s.Upsert(M{"platform": "codex", "externalId": "portable", "title": "Atlas password=hidden-title", "workspaceCwd": cwd, "messages": []M{
		{"role": "system", "content": "skip system"},
		{"role": "user", "content": "地图离线时怎么显示？"},
		{"role": "user", "content": "token=hidden-value"},
		{"role": "assistant", "content": "Cache the tiles.\n\n  Keep indentation.", "thinking": "skip thinking"},
		{"role": "assistant", "content": "Then restore the zoom."},
		{"role": "user", "content": "Test offline mode."},
	}})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(row["id"]))
	if err != nil {
		t.Fatal(err)
	}
	return s, M{"id": row["id"], "syncedAt": conv["syncedAt"], "cwd": cwd}, home
}

func TestClaudeDesktopImport(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "claude_code"
	projects := filepath.Join(home, ".claude", "projects")
	if err := os.MkdirAll(projects, 0700); err != nil {
		t.Fatal(err)
	}
	first, err := s.importSession(t.Context(), opts)
	if err != nil || first["desktopId"] != "" {
		t.Fatal("仅安装命令行时不写桌面端", err)
	}
	transcript := str(first["path"])
	original, err := os.ReadFile(transcript)
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(config, "Claude-3p")
	account := importUUID()
	settings := filepath.Join(base, "config.json")
	writeCollectFixture(t, settings, []byte(jsonText(M{"lastKnownAccountUuid": account})), 0)
	root := filepath.Join(base, "claude-code-sessions", account)
	selected, other := filepath.Join(root, importUUID()), filepath.Join(root, importUUID())
	for _, dir := range []string{selected, other} {
		id := "local_" + importUUID()
		record := M{"sessionId": id, "cliSessionId": importUUID(), "model": "atlas", "lastActivityAt": 1234,
			"permissionMode": "auto", "enabledMcpTools": M{"private": true}, "cwd": "/unrelated"}
		writeCollectFixture(t, filepath.Join(dir, id+".json"), []byte(jsonText(record)), 0)
	}
	if claudeDesktopDir(projects) != "" || claudeDesktopDir(filepath.Join(home, "custom")) != "" {
		t.Fatal("无法确定工作区时不应选择目录")
	}
	log := filepath.Join(base, "logs", "main.log")
	if runtime.GOOS == "darwin" {
		log = filepath.Join(home, "Library", "Logs", "Claude-3p", "main.log")
	}
	logText := "2026-12-19 05:02:31 [info] Loaded 1 persisted sessions from " + other + "\n" +
		"2026-12-20 05:02:31 [info] Loaded 1 persisted sessions from " + selected + " (1 archived deferred)\r\n" +
		"2026-12-20 05:02:32 [info] Loaded 2 persisted sessions from " + filepath.Join(base, "local-agent-mode-sessions") + "\n"
	writeCollectFixture(t, log, []byte(logText), 0)
	got, err := s.importSession(t.Context(), opts)
	if err != nil || got["existing"] != true || got["id"] != first["id"] || !strings.HasPrefix(str(got["desktopId"]), "local_") {
		t.Fatal("没有为旧版会话补上桌面索引", err)
	}
	index := filepath.Join(selected, str(got["desktopId"])+".json")
	record, _, err := sessionIndex(index)
	if err != nil || record["cliSessionId"] != got["id"] || record["cwd"] != opts["cwd"] || record["sessionId"] != got["desktopId"] ||
		record["title"] != got["title"] || strings.Contains(str(record["title"]), "hidden-title") || record["model"] != "atlas" ||
		record["permissionMode"] != "ask" || record["enabledMcpTools"] != nil {
		t.Fatal("桌面索引未关联正文、标题未遮盖或继承了其他会话权限", err)
	}
	// 用户在桌面端改名并续聊后，再次导入仍应复用原有记录。
	record["title"] = "My own title"
	record["lastFocusedAt"] = 4567
	writeCollectFixture(t, index, []byte(jsonText(record)), 0)
	if ready, err := claudeDesktopReady(str(got["desktopId"]), str(first["id"])); err != nil || !ready {
		t.Fatal("已由桌面端打开的会话不应再次提示退出", err)
	}
	if _, err := claudeDesktopReady(str(got["desktopId"]), importUUID()); !errors.Is(err, errClaudeIndex) {
		t.Fatal("不能打开与正文不一致的会话")
	}
	extra := M{"type": "user", "message": M{"role": "user", "content": "Another question"}, "sessionId": first["id"], "cwd": opts["cwd"], "uuid": importUUID()}
	extended := append(original, []byte(jsonText(extra)+"\n")...)
	writeCollectFixture(t, transcript, extended, 0)
	again, err := s.importSession(t.Context(), opts)
	if err != nil || again["desktopId"] != got["desktopId"] || again["title"] != "My own title" || again["desktopNeedsRefresh"] != false {
		t.Fatal("重复导入未复用桌面会话", err)
	}
	if raw, err := os.ReadFile(transcript); err != nil || !bytes.Equal(raw, extended) {
		t.Fatal("续聊内容被替换")
	}
	if row, _, err := sessionIndex(index); err != nil || row["title"] != "My own title" {
		t.Fatal("自定义标题被替换")
	}
	for dir, n := range map[string]int{selected: 2, other: 1} {
		if files, err := os.ReadDir(dir); err != nil || len(files) != n {
			t.Fatal("写入了其他工作区或产生重复记录")
		}
	}
	record["cliSessionId"] = importUUID()
	writeCollectFixture(t, index, []byte(jsonText(record)), 0)
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errClaudeIndex) {
		t.Fatal("索引冲突时不能复用或覆盖", err)
	}
	if row, _, err := sessionIndex(index); err != nil || row["cliSessionId"] != record["cliSessionId"] {
		t.Fatal("覆盖了冲突索引", err)
	}
	writeCollectFixture(t, settings, []byte(jsonText(M{"lastKnownAccountUuid": importUUID()})), 0)
	if _, err := claudeDesktopReady(str(got["desktopId"]), str(first["id"])); !errors.Is(err, errClaudeIndex) {
		t.Fatal("切换账号后仍复用原桌面记录")
	}
}

func TestNativeImport(t *testing.T) {
	s, opts, home := nativeFixture(t)
	registry := filepath.Join(home, ".dsh", "storages", "workspace.json")
	original := []byte(`{"unit":{"name":"workspace","version":2},"global":{"initialized":true,"workspaceIds":["x"],"archivedSessionIds":["a"]},"tables":{"workspaces":{"x":{"path":"unrelated","sessionIds":["previous"]}}}}`)
	writeCollectFixture(t, registry, original, 0)
	for _, name := range []string{".claude/projects", ".dsh/sessions"} {
		if err := os.MkdirAll(filepath.Join(home, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range []string{"claude_code", "deepseek_harness"} {
		t.Run(target, func(t *testing.T) {
			opts["target"] = target
			out, err := s.importSession(t.Context(), opts)
			if err != nil || out["existing"] != false || out["count"] != 5 {
				t.Fatal(out, err)
			}
			path := str(out["path"])
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			content := raw
			if target == "deepseek_harness" {
				var bad bool
				content, bad = dshDecode(raw)
				if bad || !bytes.Contains(content, []byte("session/end-seed")) || !bytes.Contains(content, []byte("DEEPSEEK_EXPORT_NO_REPLY")) {
					t.Fatal("种子或未回复末轮缺失")
				}
				cache := filepath.Join(filepath.Dir(registry), "session_projcache/sessions", str(out["id"])+".json")
				projection, _, err := sessionIndex(cache)
				if err != nil {
					t.Fatal(err)
				}
				record := obj(projection["record"])
				values := obj(record["rows"])
				title, meta := obj(values["title"]), obj(values["sessionListMetadata"])
				if integer(projection["version"]) != 7 || title["val"] != out["title"] || integer(title["seq"]) != bytes.Count(content, []byte("\n"))-2 || title["seq"] != meta["seq"] || obj(meta["val"])["blank"] != false {
					t.Fatal("冷启动列表未登记标题和最后一个事件")
				}
				if err := os.WriteFile(cache, []byte(`{"version":7,"renamed":true}`), 0600); err != nil {
					t.Fatal(err)
				}
				index, _, err := sessionIndex(registry)
				old, readErr := os.ReadFile(registry + ".memodock-backup")
				if err != nil || readErr != nil || !bytes.Equal(old, original) {
					t.Fatal(err, readErr)
				}
				keys := texts(obj(index["global"])["workspaceIds"])
				rows := obj(obj(index["tables"])["workspaces"])
				canonical, err := filepath.EvalSymlinks(str(opts["cwd"]))
				if err != nil {
					t.Fatal(err)
				}
				if len(keys) != 2 || obj(rows[keys[0]])["path"] != canonical || !strings.Contains(jsonText(rows), str(out["id"])) || !strings.Contains(jsonText(rows["x"]), "previous") {
					t.Fatal("未登记在目标项目，或原会话有变化")
				}
			}
			if bytes.Contains(content, []byte("hidden-")) || bytes.Contains(content, []byte("skip ")) || !bytes.Contains(content, []byte("Test offline mode.")) {
				t.Fatal("泄露或正文丢失")
			}
			reused, err := s.importSession(t.Context(), opts)
			if err != nil || reused["existing"] != true || out["id"] != reused["id"] {
				t.Fatal(reused, err)
			}
			if target == "deepseek_harness" {
				cache := filepath.Join(filepath.Dir(registry), "session_projcache/sessions", str(out["id"])+".json")
				if projection, _, err := sessionIndex(cache); err != nil || projection["renamed"] != true {
					t.Fatal("重复导入覆盖了 DSH 已更新的投影")
				}
			}
			if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = s.importSession(t.Context(), opts); err == nil {
				t.Fatal("不允许覆盖已变化的目标会话")
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != "changed" {
				t.Fatal("原记录被覆盖")
			}
		})
	}
	opts["target"] = "invalid"
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionLayout) {
		t.Fatal(err)
	}
	opts["target"] = "claude_code"
	opts["syncedAt"] = "stale"
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("导入了已失效的原文")
	}
}

func TestDSHTransferRollback(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "deepseek_harness"
	path := filepath.Join(home, ".dsh", "storages", "workspace.json")
	writeCollectFixture(t, path, []byte(`{"unit":{"version":999}}`), 0)
	root := filepath.Join(home, ".dsh", "sessions")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionLayout) {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(root, "*", "*", "session*"))
	if len(matches) != 0 || err != nil {
		t.Fatal("未能撤回未登记的会话")
	}
	if body, err := os.ReadFile(path); err != nil || !json.Valid(body) || !bytes.Contains(body, []byte("999")) {
		t.Fatal("意外改写未知工作区")
	}
	if files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "session_projcache/sessions/*.json")); err != nil || len(files) != 0 {
		t.Fatal("登记失败后残留列表投影", err)
	}
	raw := bytes.Repeat([]byte("中文\n"), 80000)
	e := localSession{id: "session-" + importUUID(), title: "Atlas", cwd: home}
	lines := []codexText{{"user", string(raw), ""}}
	encoded, _, err := e.dshData(lines)
	recovered, bad := dshDecode(encoded)
	if err != nil || bad || len(recovered) < len(raw) {
		t.Fatal("长消息跨块失败", err)
	}
	encoded[len(encoded)-1] ^= 1
	if _, bad = dshDecode(encoded); !bad {
		t.Fatal("未拒绝校验失败的正文")
	}
}

func sessionFixtureDB(t *testing.T, path string, sql ...string) *Store {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := openSQLite(filepath.Dir(path), path, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, q := range sql {
		if err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func sessionFixtures(t *testing.T, home, cwd string) map[string]*Store {
	t.Helper()
	roots, err := collectRoots()
	if err != nil {
		t.Fatal(err)
	}
	clients := map[string]*Store{}
	for _, target := range []string{"gemini_cli", "workbuddy", "opencode", "zcode", "qwen_work", "cursor"} {
		if rel, err := filepath.Rel(home, roots[target][0]); err != nil || !filepath.IsLocal(rel) {
			t.Fatal("测试目标未隔离", target)
		}
	}
	writeCollectFixture(t, filepath.Join(home, ".gemini", "projects.json"), []byte(jsonText(M{"projects": M{cwd: "atlas"}})), 0)
	for _, dir := range []string{".gemini/tmp", ".workbuddy/projects"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	clients["workbuddy"] = sessionFixtureDB(t, filepath.Join(home, ".workbuddy/workbuddy.db"),
		"CREATE TABLE sessions(id TEXT PRIMARY KEY,cwd TEXT,user_id TEXT NOT NULL,title TEXT,status TEXT,created_at INTEGER,updated_at INTEGER)",
		"INSERT INTO sessions VALUES('initial','other','account','old','completed',1,1)")
	for _, target := range []string{"opencode", "zcode", "qwen_work"} {
		path := sessionRoot(target, roots[target])
		if target == "qwen_work" {
			path = filepath.Join(home, ".qwenworkcn/.harness/flash-cli/qwenwork/qwenwork.db")
		}
		sequence := ""
		if target == "zcode" {
			sequence = ",sequence INTEGER NOT NULL"
		}
		db := sessionFixtureDB(t, path,
			"CREATE TABLE session(id TEXT PRIMARY KEY,project_id TEXT NOT NULL,title TEXT,version TEXT,directory TEXT,time_created INTEGER,time_updated INTEGER)",
			"CREATE TABLE message(id TEXT PRIMARY KEY,session_id TEXT REFERENCES session(id),time_created INTEGER,time_updated INTEGER,data TEXT"+sequence+")",
			"CREATE TABLE part(id TEXT PRIMARY KEY,session_id TEXT REFERENCES session(id),message_id TEXT REFERENCES message(id),time_created INTEGER,time_updated INTEGER,data TEXT"+sequence+")")
		if err := db.Exec("INSERT INTO session VALUES('initial','p','old','1',?,1,1)", cwd); err != nil {
			t.Fatal(err)
		}
		if target == "qwen_work" {
			if err := db.Exec("ALTER TABLE session ADD COLUMN model TEXT"); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec(`UPDATE session SET model='{"providerID":"local","id":"atlas"}' WHERE id='initial'`); err != nil {
				t.Fatal(err)
			}
		}
		if target == "opencode" {
			if err := db.Exec(`INSERT INTO message VALUES('prompt','initial',1,1,'{"role":"user","model":{"providerID":"local","modelID":"atlas"}}')`); err != nil {
				t.Fatal(err)
			}
		}
		clients[target] = db
	}
	cursor := roots["cursor"][0]
	uri := &url.URL{Scheme: "file", Path: filepath.ToSlash(cwd)}
	if runtime.GOOS == "windows" {
		uri.Path = "/" + uri.Path
	}
	writeCollectFixture(t, filepath.Join(cursor, "atlas", "workspace.json"), []byte(jsonText(M{"folder": uri.String()})), 0)
	clients["cursor"] = sessionFixtureDB(t, filepath.Join(cursor, "atlas", "state.vscdb"),
		"CREATE TABLE ItemTable(key TEXT PRIMARY KEY,value TEXT)",
		"CREATE TABLE cursorDiskKV(key TEXT PRIMARY KEY,value TEXT)",
		`INSERT INTO ItemTable VALUES('composer.composerData','{"allComposers":[{"composerId":"old"}],"selectedComposerIds":["old"]}')`)
	clients["shared"] = sessionFixtureDB(t, filepath.Join(filepath.Dir(cursor), "globalStorage", "state.vscdb"), "CREATE TABLE cursorDiskKV(key TEXT PRIMARY KEY,value TEXT)")
	return clients
}

func TestNativeImportStores(t *testing.T) {
	s, opts, home := nativeFixture(t)
	if runtime.GOOS == "darwin" {
		alias := filepath.Join(home, "atlas-link")
		if err := os.Symlink(str(opts["cwd"]), alias); err != nil {
			t.Fatal(err)
		}
		opts["cwd"] = alias
	}
	db := sessionFixtures(t, home, str(opts["cwd"]))
	for _, target := range []string{"gemini_cli", "workbuddy", "opencode", "zcode", "qwen_work", "cursor"} {
		t.Run(target, func(t *testing.T) {
			opts["target"] = target
			out, err := s.importSession(t.Context(), opts)
			if err != nil || out["existing"] != false || out["count"] != 5 {
				t.Fatal(out, err)
			}
			again, err := s.importSession(t.Context(), opts)
			if err != nil || again["existing"] != true || out["id"] != again["id"] {
				t.Fatal("重复导入", again, err)
			}
			if target == "workbuddy" {
				canonical, err := filepath.EvalSymlinks(str(opts["cwd"]))
				raw, readErr := os.ReadFile(str(out["path"]))
				if err != nil || readErr != nil || filepath.Base(filepath.Dir(str(out["path"]))) != workBuddyProject(canonical) || !bytes.Contains(raw, []byte(`"type":"custom-title"`)) {
					t.Fatal("WorkBuddy 项目目录或列表标题不匹配", err, readErr)
				}
			}
			if target == "gemini_cli" {
				if filepath.Base(filepath.Dir(filepath.Dir(str(out["path"])))) != "atlas" {
					t.Fatal("没有使用项目注册表")
				}
			}
		})
	}
	if err := db["workbuddy"].Exec("INSERT INTO sessions VALUES('other','other','second','old','completed',1,1)"); err != nil {
		t.Fatal(err)
	}
	opts["target"] = "workbuddy"
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("不能猜测目标账号")
	}
	for target, table := range map[string]string{"opencode": "session", "zcode": "session", "qwen_work": "session", "shared": "cursorDiskKV"} {
		row, err := db[target].One("SELECT count(*) AS n FROM " + table)
		n := 2
		if target == "shared" {
			n = 6
		}
		if err != nil || integer(row["n"]) != n {
			t.Fatal(target, row, err)
		}
	}
}

func TestNativeImportClientHistory(t *testing.T) {
	if name := workBuddyProject(`C:\Users\Atlas--地图\v1.0 A`); name != "C-Users-Atlas-地图-v1.0 A" {
		t.Fatal(name)
	}
	s, opts, home := nativeFixture(t)
	db := sessionFixtures(t, home, str(opts["cwd"]))
	t.Run("WorkBuddy", func(t *testing.T) {
		opts["target"] = "workbuddy"
		first, err := s.importSession(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		cwd, err := filepath.EvalSymlinks(str(opts["cwd"]))
		if err != nil {
			t.Fatal(err)
		}
		id, path := str(first["id"]), str(first["path"])
		legacy := filepath.Join(home, ".workbuddy", "projects", projectSlug(cwd))
		if err := os.MkdirAll(legacy, 0700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(legacy, id+".jsonl")
		if err := os.Rename(path, file); err != nil {
			t.Fatal(err)
		}
		old, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		old = append(old, jsonText(M{"type": "message", "sessionId": id, "id": importUUID(), "cwd": cwd, "role": "user", "content": []M{{"type": "input_text", "text": "Continue offline."}}})+"\n"...)
		old = append(old, jsonText(M{"type": "custom-title", "customTitle": "Atlas renamed", "sessionId": id})+"\n"...)
		if err := os.WriteFile(file, old, 0600); err != nil {
			t.Fatal(err)
		}
		other := importUUID()
		writeCollectFixture(t, filepath.Join(legacy, other+".jsonl"), []byte("{}\n"), 0)
		if err := db["workbuddy"].Exec("INSERT INTO sessions VALUES(?,?,'account','another','Completed',2,2)", other, cwd); err != nil {
			t.Fatal(err)
		}
		again, err := s.importSession(t.Context(), opts)
		if err != nil || again["path"] != path || again["id"] != id || again["title"] != "Atlas renamed" {
			t.Fatal("同项目的另一条旧记录不能决定会话位置", err)
		}
		if saved, err := os.ReadFile(file); err != nil || !bytes.Equal(saved, old) {
			t.Fatal("不能修改原文件", err)
		}
		if saved, err := os.ReadFile(path); err != nil || !bytes.Contains(saved, []byte("Continue offline.")) {
			t.Fatal("不能漏掉用户追加的消息", err)
		}
		if out, err := s.importSession(t.Context(), opts); err != nil || out["existing"] != true || out["id"] != id {
			t.Fatal("不能重复创建已恢复的会话", err)
		}
	})
	t.Run("OpenCode", func(t *testing.T) {
		opts["target"] = "opencode"
		client := db["opencode"]
		first, err := s.importSession(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		id := first["id"]
		validate := func() {
			t.Helper()
			row, err := client.One(`SELECT count(*) AS n FROM message WHERE session_id=? AND
				coalesce(json_extract(data,'$.model.providerID'),json_extract(data,'$.providerID'))='local' AND
				coalesce(json_extract(data,'$.model.modelID'),json_extract(data,'$.modelID'))='atlas'`, id)
			if err != nil || integer(row["n"]) != 5 {
				t.Fatal("客户端无法读取全部用户和助手消息", err)
			}
		}
		validate()
		if err := client.Exec(`UPDATE message SET data=CASE json_extract(data,'$.role') WHEN 'user'
			THEN json_remove(data,'$.model') ELSE json_set(data,'$.providerID','memodock','$.modelID','import') END WHERE session_id=?`, id); err != nil {
			t.Fatal(err)
		}
		if err := client.Exec(`INSERT INTO message VALUES('later',?,9999999999999,9999999999999,'{"role":"user","sentLater":true}')`, id); err != nil {
			t.Fatal(err)
		}
		again, err := s.importSession(t.Context(), opts)
		if err != nil || again["existing"] != true || again["id"] != id {
			t.Fatal("旧会话没有原地恢复", err)
		}
		validate()
		if row, err := client.One(`SELECT data FROM message WHERE id='later'`); err != nil || row["data"] != `{"role":"user","sentLater":true}` {
			t.Fatal("导入影响后续对话", err)
		}
	})
	t.Run("Cursor", func(t *testing.T) {
		opts["target"] = "cursor"
		global, local := db["shared"], db["cursor"]
		tabs := `{"selectedComposerIds":["current"],"lastFocusedComposerIds":["current"]}`
		if err := local.Exec("UPDATE ItemTable SET value=?", tabs); err != nil {
			t.Fatal(err)
		}
		if err := global.Exec("CREATE TABLE composerHeaders(composerId TEXT PRIMARY KEY,workspaceId TEXT,createdAt INTEGER,lastUpdatedAt INTEGER,isArchived INTEGER,isSubagent INTEGER,recency INTEGER,subagentTypeName TEXT,value TEXT)"); err != nil {
			t.Fatal(err)
		}
		if err := global.Exec("INSERT INTO cursorDiskKV VALUES('composer.composerHeaders.migratedToTable','1')"); err != nil {
			t.Fatal(err)
		}
		first, err := s.importSession(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		again, err := s.importSession(t.Context(), opts)
		if err != nil || again["id"] != first["id"] || again["existing"] != true {
			t.Fatal("重复打开", err)
		}
		row, err := global.One(`SELECT workspaceId,json_extract(value,'$.name') AS title FROM composerHeaders WHERE composerId=?`, first["id"])
		if err != nil || row["workspaceId"] != "atlas" || row["title"] != first["title"] {
			t.Fatal("会话未写入当前项目的全局索引", err)
		}
		if row, err := local.One("SELECT value FROM ItemTable"); err != nil || row["value"] != tabs {
			t.Fatal("不能替换用户当前打开的标签")
		}
		id := str(first["id"])
		record, err := global.One("SELECT value FROM cursorDiskKV WHERE key=?", "composerData:"+id)
		var root M
		if err != nil || json.Unmarshal([]byte(str(record["value"])), &root) != nil || integer(root["_v"]) != 18 || obj(root["context"]) == nil || obj(root["codeBlockData"]) == nil {
			t.Fatal("Cursor 打开会话时需要空上下文和代码块索引", err)
		}
		headers := maps(root["fullConversationHeadersOnly"])
		if len(headers) != 5 {
			t.Fatal("首轮消息不完整")
		}
		root["fullConversationHeadersOnly"] = []M{}
		root["headerLog"] = M{"chunkSize": 3, "chunkCount": 2, "count": 5}
		if err := global.Exec("UPDATE cursorDiskKV SET value=? WHERE key=?", jsonText(root), "composerData:"+id); err != nil {
			t.Fatal(err)
		}
		if err := global.Exec("INSERT INTO cursorDiskKV VALUES(?,?)", "composerConvHeaders:"+id+":000000", jsonText(headers[:3])); err != nil {
			t.Fatal(err)
		}
		if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
			t.Fatal("缺少最后一块时不能报告完整", err)
		}
		if err := global.Exec("INSERT INTO cursorDiskKV VALUES(?,?)", "composerConvHeaders:"+id+":000001", jsonText(headers[3:])); err != nil {
			t.Fatal(err)
		}
		if out, err := s.importSession(t.Context(), opts); err != nil || out["existing"] != true || out["id"] != id {
			t.Fatal("客户端转存后应复用原记录", err)
		}
		collected, err := collectCursor(global, filepath.Join(global.Dir, "state.vscdb"), map[string]bool{"composerheaders": true, "cursordiskkv": true})
		if err != nil || len(collected) != 1 || collected[0].cwd != opts["cwd"] || len(collected[0].messages) != 5 {
			t.Fatal("采集全局历史时项目路径或正文丢失", err)
		}
		if err := global.Exec("UPDATE composerHeaders SET workspaceId='another'"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
			t.Fatal("会话不能被复用到另一项目", err)
		}
	})
}

func TestNativeImportTransaction(t *testing.T) {
	s, opts, home := nativeFixture(t)
	db := sessionFixtures(t, home, str(opts["cwd"]))
	for _, row := range []struct {
		target, sql, table string
		n                  int
	}{
		{"cursor", "CREATE TRIGGER fail_index BEFORE UPDATE ON ItemTable BEGIN SELECT RAISE(ABORT,'read only'); END", "cursorDiskKV", 0},
		{"zcode", "CREATE TRIGGER fail_part BEFORE INSERT ON part BEGIN SELECT RAISE(ABORT,'read only'); END", "session", 1},
	} {
		if err := db[row.target].Exec(row.sql); err != nil {
			t.Fatal(err)
		}
		opts["target"] = row.target
		if _, err := s.importSession(t.Context(), opts); err == nil {
			t.Fatal("写入异常未返回")
		}
		client := db[row.target]
		if row.target == "cursor" {
			client = db["shared"]
		}
		count, err := client.One("SELECT count(*) AS n FROM " + row.table)
		if err != nil || integer(count["n"]) != row.n {
			t.Fatal("事务未回滚", count, err)
		}
	}
}

func TestNativeAntigravity(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "antigravity"
	root := filepath.Join(home, ".gemini", "antigravity")
	project, prior := importUUID(), importUUID()
	sample := sessionFixtureDB(t, filepath.Join(root, "conversations", prior+".db"),
		"CREATE TABLE steps(idx INTEGER PRIMARY KEY,step_type INTEGER,step_format INTEGER)",
		"INSERT INTO steps VALUES(0,14,0)", "PRAGMA user_version=1")
	index := sessionFixtureDB(t, filepath.Join(root, "conversation_summaries.db"),
		"CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,title TEXT,preview TEXT,step_count INTEGER,last_modified_time TEXT,workspace_uris TEXT,status TEXT,project_id TEXT,last_user_input_time TEXT,last_user_input_step_index INTEGER,app_data_dir TEXT,raw_summary BLOB)")
	if err := index.Exec("INSERT INTO conversation_summaries(conversation_id,workspace_uris,project_id,app_data_dir) VALUES(?,?,?,'antigravity')", prior, jsonText([]string{sessionURI(str(opts["cwd"]))}), project); err != nil {
		t.Fatal(err)
	}
	result, err := s.importSession(t.Context(), opts)
	if err != nil || result["existing"] != false {
		t.Fatal(result, err)
	}
	again, err := s.importSession(t.Context(), opts)
	if err != nil || again["id"] != result["id"] || again["existing"] != true {
		t.Fatal("目标会话未复用", err)
	}
	record, err := index.One("SELECT project_id,step_count,last_user_input_step_index,raw_summary FROM conversation_summaries WHERE conversation_id=?", result["id"])
	if err != nil || record["project_id"] != project || integer(record["step_count"]) != 5 || integer(record["last_user_input_step_index"]) != 4 || bytes.Contains(record["raw_summary"].([]byte), []byte("hidden-title")) {
		t.Fatal("项目索引异常", err)
	}
	db, err := OpenSourceDB(str(result["path"]))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT step_type,step_payload FROM steps ORDER BY idx")
	if err != nil || len(rows) != 5 || integer(rows[2]["step_type"]) != 15 || !bytes.Contains(rows[2]["step_payload"].([]byte), []byte("Cache the tiles.")) {
		t.Fatal("轨迹正文异常", err)
	}
	if err = sample.Exec("PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	if err = index.Exec("UPDATE conversation_summaries SET last_modified_time='2999' WHERE conversation_id=?", prior); err != nil {
		t.Fatal(err)
	}
	info, err := s.transferInfo(opts)
	if err != nil || info["targets"].(map[string]bool)["antigravity"] {
		t.Fatal("未识别不兼容格式", err)
	}
	if _, err = s.importSession(t.Context(), opts); !errors.Is(err, errSessionLayout) {
		t.Fatal("不应写入未识别版本", err)
	}
}

func TestWorkBuddyAccountSelection(t *testing.T) {
	s, opts, home := nativeFixture(t)
	client := sessionFixtures(t, home, str(opts["cwd"]))["workbuddy"]
	opts["target"] = "workbuddy"
	source, err := s.transferSource(opts)
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := filepath.EvalSymlinks(str(opts["cwd"]))
	if err != nil {
		t.Fatal(err)
	}
	legacy := sessionUUID("workbuddy\x00" + cwd + "\x00" + source.origin)
	if err := client.Exec("INSERT INTO sessions VALUES(?,?,'account','previous','Completed',1780000000000,1780000000000)", legacy, cwd); err != nil {
		t.Fatal(err)
	}
	if err := client.Exec("INSERT INTO sessions VALUES('other','other','second','old','Completed',1780034567000,1780034567000)"); err != nil {
		t.Fatal(err)
	}
	latest := map[string]string{}
	available, issues, choices := sessionTargetsFor(s.Config(), s.Dir, cwd, nil, latest)
	if latest["account"] != collectTime(int64(1780000000000)) || latest["second"] != collectTime(int64(1780034567000)) {
		t.Fatal("应显示可核对的建档时间", latest)
	}
	if available["workbuddy"] || issues["workbuddy"] == "" || strings.Join(choices["workbuddy"], ",") != "account,second" {
		t.Fatal("多账号应显示选项且不默认选中", choices, issues)
	}
	for _, id := range []string{"", "deleted", "../other"} {
		opts["targetRoot"] = id
		if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errAccount) {
			t.Fatal("不可猜测未选择或失效的账号", id, err)
		}
	}
	var ids, paths []string
	for _, account := range choices["workbuddy"] {
		opts["targetRoot"] = account
		info, err := s.transferInfo(opts)
		if err != nil || !info["targets"].(map[string]bool)["workbuddy"] {
			t.Fatal("已选择本机账号，应允许写入", err)
		}
		out, err := s.importSession(t.Context(), opts)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, str(out["id"]))
		paths = append(paths, str(out["path"]))
		row, err := client.One("SELECT user_id FROM sessions WHERE id=?", out["id"])
		if err != nil || row["user_id"] != account {
			t.Fatal("会话归属错误", row, err)
		}
		again, err := s.importSession(t.Context(), opts)
		if err != nil || again["existing"] != true || again["id"] != out["id"] {
			t.Fatal("同一账号重复导入应复用", again, err)
		}
	}
	if ids[0] != legacy || ids[0] == ids[1] || paths[0] == paths[1] {
		t.Fatal("旧会话应按账号复用，其他账号必须独立", ids, paths)
	}
	if err := client.Exec("UPDATE sessions SET user_id='account' WHERE user_id='second'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errAccount) {
		t.Fatal("不能悄悄改用剩下的唯一账号", err)
	}
	if err := client.Exec("UPDATE sessions SET user_id='second' WHERE id='other'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.importSession(t.Context(), opts); !errors.Is(err, errSessionMismatch) {
		t.Fatal("不能复用已转到别的账号的索引", err)
	}
}
