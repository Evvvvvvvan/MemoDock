package backend

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func claudeRows(session string, messages ...string) []byte {
	var data []byte
	for i, text := range messages {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		data = append(data, []byte(jsonText(M{"sessionId": session, "uuid": fmt.Sprintf("%s-%d", session, i), "type": role, "timestamp": fmt.Sprintf("2026-12-27T10:0%d:00Z", i), "message": M{"id": fmt.Sprintf("msg-%d", i), "content": text}}))...)
		data = append(data, '\n')
	}
	return data
}

func TestCollectRootsForExtraSources(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	configDir := filepath.Join(home, "accounts")
	for _, path := range []string{
		filepath.Join(configDir, "a", "config", "projects"),
		filepath.Join(configDir, "b", "config", "projects"),
		filepath.Join(configDir, "backups", "old", "config", "projects"),
	} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude-config"))
	if err := os.MkdirAll(filepath.Join(home, "claude-config", "projects"), 0755); err != nil {
		t.Fatal(err)
	}
	profileRoot := filepath.Join(home, "ag-profiles")
	profile := filepath.Join(profileRoot, "work", ".gemini", "antigravity-cli", "brain")
	if err := os.MkdirAll(profile, 0755); err != nil {
		t.Fatal(err)
	}
	roots, err := collectRootsFor(M{"extraSourceDirs": M{"claude_code": []string{configDir}, "antigravity": []string{profileRoot}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(roots["claude_code"], filepath.Join(configDir, "a", "config", "projects")) || slices.Contains(roots["claude_code"], filepath.Join(configDir, "backups", "old", "config", "projects")) {
		t.Fatal(roots["claude_code"])
	}
	if !slices.Contains(roots["claude_code"], filepath.Join(home, "claude-config", "projects")) || !slices.Contains(roots["antigravity"], profile) {
		t.Fatal(roots)
	}
}

func TestValidateExtraSourceDirs(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	data := filepath.Join(home, "data")
	for _, body := range []M{
		{"extraSourceDirs": M{"claude_code": []any{"relative"}}},
		{"extraSourceDirs": M{"other": []any{filepath.Join(home, "sources")}}},
		{"extraSourceDirs": M{"claude_code": []any{"/"}}},
		{"extraSourceDirs": M{"claude_code": []any{data}}},
	} {
		if validateConfigForStore(body, true, data) == nil {
			t.Fatalf("accepted invalid config: %#v", body)
		}
	}
	if err := validateConfigForStore(M{"extraSourceDirs": M{"claude_code": []string{filepath.Join(home, "sources")}}}, true, data); err != nil {
		t.Fatal(err)
	}
	if validateConfigForStore(M{"extraSourceDirs": M{"claude_code": []any{home}}}, true, data) == nil {
		t.Fatal("accepted home directory")
	}
	parent := filepath.Join(home, "parent")
	nestedData := filepath.Join(parent, "data")
	if validateConfigForStore(M{"extraSourceDirs": M{"claude_code": []any{parent}}}, true, nestedData) == nil {
		t.Fatal("accepted parent containing data dir")
	}
}

func TestExtraSourceDirsSaveMergeAndClear(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	s := newStoreFixture(t)
	claudeDir := filepath.Join(home, "claude-extra")
	agDir := filepath.Join(home, "ag-extra")
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{claudeDir, claudeDir}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"antigravity": []string{agDir}}}); err != nil {
		t.Fatal(err)
	}
	extra := obj(s.Config()["extraSourceDirs"])
	if got := texts(extra["claude_code"]); len(got) != 1 || got[0] != claudeDir {
		t.Fatalf("claude extra dirs not preserved/deduped: %#v", got)
	}
	if got := texts(extra["antigravity"]); len(got) != 1 || got[0] != agDir {
		t.Fatalf("antigravity extra dirs missing: %#v", got)
	}
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{}}}); err != nil {
		t.Fatal(err)
	}
	extra = obj(s.Config()["extraSourceDirs"])
	if len(texts(extra["claude_code"])) != 0 || len(texts(extra["antigravity"])) != 1 {
		t.Fatalf("clearing claude extra dirs broke config: %#v", extra)
	}
}

func TestAntigravityExtraSourceAndMedia(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	extraRoot := filepath.Join(home, "ag-profiles")
	brain := filepath.Join(extraRoot, "profile-1", ".gemini", "antigravity-cli", "brain")
	session := filepath.Join(brain, "ag-session-1")
	logPath := filepath.Join(session, ".system_generated", "logs", "transcript.jsonl")
	uploadPath := filepath.Join(session, ".user_uploaded", "shot.png")
	writeCollectFixture(t, uploadPath, agentPhoto(t), 19)
	line := jsonText(M{
		"type":    "USER_INPUT",
		"source":  "USER_EXPLICIT",
		"content": "Check " + uploadPath,
		"media":   []M{{"uri": uploadPath, "mime_type": "image/png"}},
	}) + "\n" + jsonText(M{
		"type":    "PLANNER_RESPONSE",
		"source":  "MODEL",
		"content": "Looks good.",
	}) + "\n"
	writeCollectFixture(t, logPath, []byte(line), 20)
	s := newStoreFixture(t)
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"antigravity": []string{extraRoot}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync("antigravity", s.Config()); err != nil {
		t.Fatal(err)
	}
	conv, err := s.One("SELECT id,attachment_count FROM conversations WHERE platform='antigravity'")
	if err != nil || conv == nil || integer(conv["attachment_count"]) != 1 {
		t.Fatalf("extra source session or attachment missing: %#v %v", conv, err)
	}
	rows, err := s.Detect()
	if err != nil {
		t.Fatal(err)
	}
	foundRoot := false
	for _, row := range rows {
		if str(row["agent"]) == "antigravity" && slices.Contains(texts(row["rootPaths"]), brain) {
			foundRoot = true
		}
	}
	if !foundRoot {
		t.Fatalf("Detect rootPaths missing extra brain: %#v", rows)
	}
}

func TestClaudeDuplicateGroupingUsesParsedSessionID(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	rootA, rootB := filepath.Join(home, "a", "projects"), filepath.Join(home, "b", "projects")
	writeCollectFixture(t, filepath.Join(rootA, "same.jsonl"), claudeRows("session-a", "a"), 10)
	writeCollectFixture(t, filepath.Join(rootB, "same.jsonl"), claudeRows("session-b", "b"), 11)
	s := newStoreFixture(t)
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{rootA, rootB}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync("claude_code", s.Config()); err != nil {
		t.Fatal(err)
	}
	row, err := s.One("SELECT COUNT(*) AS n FROM conversations WHERE platform='claude_code'")
	if err != nil || integer(row["n"]) != 2 {
		t.Fatalf("独立 sessionId 被误合并: %#v %v", row, err)
	}
}

func TestClaudeDuplicatePromotionAndParseFailure(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	rootA, rootB := filepath.Join(home, "a", "projects"), filepath.Join(home, "b", "projects")
	a, b := filepath.Join(rootA, "same.jsonl"), filepath.Join(rootB, "same.jsonl")
	writeCollectFixture(t, a, claudeRows("session", "old", "old-answer"), 10)
	writeCollectFixture(t, b, claudeRows("session", "old"), 9)
	s := newStoreFixture(t)
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{rootA, rootB}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync("claude_code", s.Config()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	writeCollectFixture(t, b, claudeRows("session", "old", "old-answer", "new", "new-answer"), 11)
	if _, err := s.Sync("claude_code", s.Config()); err != nil {
		t.Fatal(err)
	}
	record, err := s.One("SELECT source_path,message_count FROM conversations WHERE platform='claude_code' AND external_id='session'")
	if err != nil || str(record["source_path"]) != b || integer(record["message_count"]) != 4 {
		t.Fatalf("未切换到包含后续消息的副本: %#v %v", record, err)
	}
	bad := filepath.Join(rootA, "bad.jsonl")
	writeCollectFixture(t, bad, []byte("{broken\n"), 12)
	result, err := s.Sync("claude_code", s.Config())
	if err != nil || len(maps(result["results"])) == 0 {
		t.Fatal(err)
	}
	found := false
	for _, item := range maps(result["results"]) {
		if str(item["agent"]) == "claude_code" && len(texts(item["errors"])) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("损坏候选未计入错误")
	}
}

func TestAntigravityCLIImportAndTargetRoot(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "antigravity"
	extraRoot := filepath.Join(home, "profiles")
	cliDir := filepath.Join(extraRoot, "p1", ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(cliDir, "brain"), 0755); err != nil {
		t.Fatal(err)
	}
	project, prior := "proj_1234567890abcd", importUUID()
	_ = sessionFixtureDB(t, filepath.Join(cliDir, "conversations", prior+".db"),
		"CREATE TABLE steps(idx INTEGER PRIMARY KEY,step_type INTEGER,step_format INTEGER)",
		"INSERT INTO steps VALUES(0,14,0)", "PRAGMA user_version=1")
	indexPath := filepath.Join(cliDir, "conversation_summaries.db")
	index := sessionFixtureDB(t, indexPath,
		"CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,title TEXT,preview TEXT,step_count INTEGER,last_modified_time TEXT,workspace_uris TEXT,status TEXT,project_id TEXT,last_user_input_time TEXT,last_user_input_step_index INTEGER,app_data_dir TEXT,raw_summary BLOB)")
	if err := index.Exec("INSERT INTO conversation_summaries(conversation_id,workspace_uris,project_id,app_data_dir) VALUES(?,?,?,'antigravity-cli')", prior, jsonText([]string{sessionURI(str(opts["cwd"]))}), project); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"antigravity": []string{extraRoot}}}); err != nil {
		t.Fatal(err)
	}
	targets, issues, targetRoots := sessionTargetsFor(s.Config(), s.Dir, str(opts["cwd"]), nil, nil)
	if !targets["antigravity"] || issues["antigravity"] != "" || !slices.Contains(targetRoots["antigravity"], indexPath) {
		t.Fatalf("antigravity-cli target not ready: targets=%v issues=%v roots=%v", targets, issues, targetRoots)
	}
	opts["targetRoot"] = filepath.Join(home, "outside", "conversation_summaries.db")
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("accepted targetRoot outside candidate list")
	}
	opts["targetRoot"] = indexPath
	result, err := s.importSession(t.Context(), opts)
	if err != nil || result["existing"] != false {
		t.Fatalf("failed importing into antigravity-cli: %#v %v", result, err)
	}
	record, err := index.One("SELECT project_id,app_data_dir,step_count FROM conversation_summaries WHERE conversation_id=?", result["id"])
	if err != nil || record["project_id"] != project || record["app_data_dir"] != "antigravity-cli" || integer(record["step_count"]) != 5 {
		t.Fatalf("unexpected antigravity-cli index row: %#v %v", record, err)
	}
	again, err := s.importSession(t.Context(), opts)
	if err != nil || again["existing"] != true || again["id"] != result["id"] {
		t.Fatalf("antigravity-cli session not reused: %#v %v", again, err)
	}
}

func TestClaudeExtraTargetRootImport(t *testing.T) {
	s, opts, home := nativeFixture(t)
	opts["target"] = "claude_code"
	accounts := filepath.Join(home, "accounts")
	projA := filepath.Join(accounts, "acc-a", "config", "projects")
	projB := filepath.Join(accounts, "acc-b", "config", "projects")
	for _, dir := range []string{projA, projB} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{accounts}}}); err != nil {
		t.Fatal(err)
	}
	targets, _, targetRoots := sessionTargetsFor(s.Config(), s.Dir, str(opts["cwd"]), nil, nil)
	if !targets["claude_code"] || !slices.Contains(targetRoots["claude_code"], projB) {
		t.Fatalf("claude extra target roots missing: %v %v", targets, targetRoots)
	}
	opts["targetRoot"] = filepath.Join(home, "outside", "projects")
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("accepted invalid claude targetRoot")
	}
	opts["targetRoot"] = projB
	result, err := s.importSession(t.Context(), opts)
	if err != nil || !strings.HasPrefix(str(result["path"]), projB+string(filepath.Separator)) {
		t.Fatalf("did not import into chosen claude targetRoot: %#v %v", result, err)
	}
	// 两个账号可以从同一份对话独立续聊，在同一账号重复导入才复用原会话。
	opts["targetRoot"] = projA
	a, err := s.importSession(t.Context(), opts)
	if err != nil || a["id"] == result["id"] {
		t.Fatalf("两个账号共用会话号: %#v %#v %v", result, a, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Dir(projA))
	again, err := s.importSession(t.Context(), opts)
	if err != nil || again["id"] != a["id"] || again["existing"] != true {
		t.Fatalf("切换终端账号后未复用原会话: %#v %v", again, err)
	}
	opts["targetRoot"] = projB
	if _, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{projA}}}); err != nil {
		t.Fatal(err)
	}
	targets, issues, targetRoots := sessionTargetsFor(s.Config(), s.Dir, str(opts["cwd"]), map[string]string{"claude_code": projB}, nil)
	if targets["claude_code"] || issues["claude_code"] == "" || !slices.Contains(targetRoots["claude_code"], projA) {
		t.Fatal("原账号移除后应提示重新选择，不能切换到其他账号")
	}
	if _, err := s.importSession(t.Context(), opts); err == nil {
		t.Fatal("拒绝使用已移除的会话库")
	}
}

func TestSessionTargetAccounts(t *testing.T) {
	home := t.TempDir()

	// Claude Code在自定义账号中优先展示邮箱，默认账号还可从用户目录读取显示名。
	claudeA := filepath.Join(home, "accounts", "a", "config", "projects")
	claudeB := filepath.Join(home, "accounts", "b", "config", "projects")
	claudeDefault := filepath.Join(home, ".claude", "projects")
	for _, dir := range []string{claudeA, claudeB, claudeDefault} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(claudeA), ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"alice@example.com","displayName":"Alice"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(claudeB), ".claude.json"), []byte(`{"oauthAccount":{"displayName":"Bob Team"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"default@example.com"}}`), 0600); err != nil {
		t.Fatal(err)
	}

	// 反重力的登录日志只能引用当前账号目录内的文件。
	agGA := filepath.Join(home, "p1", ".gemini", "antigravity-cli", "conversation_summaries.db")
	agLog := filepath.Join(home, "p2", ".gemini", "antigravity-cli", "conversation_summaries.db")
	agEscape := filepath.Join(home, "p3", ".gemini", "antigravity-cli", "conversation_summaries.db")
	for _, db := range []string{agGA, agLog, agEscape} {
		if err := os.MkdirAll(filepath.Dir(db), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "p1", ".gemini", "google_accounts.json"), []byte(`{"active":"ga@example.com","old":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(filepath.Dir(agLog), "log")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		t.Fatal(err)
	}
	realLog := filepath.Join(logDir, "cli-1.log")
	if err := os.WriteFile(realLog, []byte("I1227 server_oauth.go:221] applyAuthResult: email=old@example.com, authMethod=consumer\nI1227 server_oauth.go:226] OAuth: authenticated successfully as latest@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(filepath.Dir(agLog), "cli.log")
	if err := os.Link(realLog, logPath); err != nil {
		t.Fatal(err)
	}
	outsideLog := filepath.Join(home, "outside.log")
	if err := os.WriteFile(outsideLog, []byte("I1227 server_oauth.go:221] applyAuthResult: email=leak@example.com, authMethod=consumer\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("symlink", func(t *testing.T) {
		fixtureSymlink(t, outsideLog, filepath.Join(filepath.Dir(agEscape), "cli.log"))
		if err := os.Remove(logPath); err != nil {
			t.Fatal(err)
		}
		fixtureSymlink(t, filepath.Join("log", "cli-1.log"), logPath)
		if antigravityLogAccount(filepath.Dir(agLog)) != "latest@example.com" || antigravityLogAccount(filepath.Dir(agEscape)) != "" {
			t.Fatal("日志只能链接到当前账号目录")
		}
	})

	got := sessionTargetAccounts(map[string][]string{
		"claude_code": {claudeA, claudeB, claudeDefault},
		"antigravity": {agGA, agLog, agEscape},
	})
	if got["claude_code"][claudeA] != "alice@example.com" ||
		got["claude_code"][claudeB] != "Bob Team" ||
		got["claude_code"][claudeDefault] != "default@example.com" {
		t.Fatalf("unexpected claude accounts: %#v", got["claude_code"])
	}
	if got["antigravity"][agGA] != "ga@example.com" ||
		got["antigravity"][agLog] != "latest@example.com" ||
		got["antigravity"][agEscape] != "" {
		t.Fatalf("unexpected antigravity accounts: %#v", got["antigravity"])
	}
}

func TestExtraSourceCopyHistory(t *testing.T) {
	for _, name := range []string{"same.jsonl", "renamed.jsonl"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			setFixtureHome(t, home)
			a, b := filepath.Join(home, "a", "projects"), filepath.Join(home, "b", "projects")
			short := filepath.Join(b, name)
			writeCollectFixture(t, filepath.Join(a, "same.jsonl"), claudeRows("copy", "1", "2", "3", "4"), 10)
			writeCollectFixture(t, short, claudeRows("copy", "1", "2"), 11)
			s := newStoreFixture(t)
			sync := func(dirs []string, rescan bool, want int) {
				t.Helper()
				cfg, err := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": dirs}})
				if err != nil {
					t.Fatal(err)
				}
				result, err := s.syncSources("claude_code", cfg, rescan)
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range maps(result["results"]) {
					if item["agent"] == "claude_code" && (len(texts(item["errors"])) > 0 || len(dirs) == 2 && integer(obj(item["uncollectedReasons"])["duplicates"]) != 1) {
						t.Fatal(item)
					}
				}
				row, err := s.One("SELECT message_count FROM conversations WHERE id=?", StableID("claude_code", "copy"))
				if err != nil || integer(row["message_count"]) != want {
					t.Fatalf("来源 %v 重扫 %v 应保留 %d 条，得到 %v %v", dirs, rescan, want, row, err)
				}
			}
			sync([]string{a, b}, false, 4)
			sync([]string{b}, false, 4)
			sync([]string{b}, true, 4)
			writeCollectFixture(t, short, claudeRows("copy", "1", "2", "3", "4", "5"), 12)
			sync([]string{b}, false, 5)
			sync([]string{a, b}, false, 5)
			if ok, err := s.Delete(StableID("claude_code", "copy")); err != nil || !ok {
				t.Fatal("删除失败", err)
			}
			sync([]string{a}, false, 0)
			sync([]string{a, b}, false, 0)
			sync([]string{}, false, 0)
			fresh := filepath.Join(home, "other", "projects")
			writeCollectFixture(t, filepath.Join(fresh, name), claudeRows("copy", "1", "2"), 13)
			sync([]string{fresh}, false, 0)
			sync([]string{a, b}, true, 5)
			if row, err := s.SourceRecord("deleted:" + StableID("claude_code", "copy")); err != nil || row != nil {
				t.Fatal("主动重扫未清除删除标记", row, err)
			}
		})
	}
}

func TestExtraSourceMoveBoundary(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	v, err := openLocation(home, "")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	s, err := OpenStore(v.Directory)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	source := t.TempDir()
	set := func(dir string) error {
		_, e := s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{dir}}})
		return e
	}
	if err = set(source); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Destination(source); err == nil {
		t.Fatal("不应将资料库迁入已选来源")
	}
	if err = set(filepath.Join(source, "MemoDock", "projects")); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Destination(source); err == nil {
		t.Fatal("目标目录不能包含已选来源")
	}
	t.Run("symlink", func(t *testing.T) {
		alias := filepath.Join(home, "alias")
		fixtureSymlink(t, v.Directory, alias)
		if set(alias) == nil || set(filepath.Join(alias, "missing")) == nil {
			t.Fatal("链接别名绕过了目录校验")
		}
	})
	if _, err = s.SaveConfig(M{"extraSourceDirs": M{"claude_code": []string{}}}); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Destination(source); err != nil {
		t.Fatal(err)
	}
}

func TestExtraSourceRetainsDetails(t *testing.T) {
	home := t.TempDir()
	setFixtureHome(t, home)
	store := newStoreFixture(t)
	service := newService(t.Context(), store, "")
	a, b := filepath.Join(home, "a", "projects"), filepath.Join(home, "b", "projects")
	upload := func(name string) M {
		return M{"type": "image", "filename": name, "source": M{"type": "base64", "media_type": "image/png", "data": mediaTestPNG}}
	}
	write := func(dir string, extra int) {
		t.Helper()
		user := []M{{"type": "text", "text": "地图"}, upload("a.png")}
		reply := []M{{"type": "text", "text": "核对地图"}}
		if extra == 0 {
			user = append(user, upload("b.png"))
			reply = append(reply, M{"type": "thinking", "thinking": "两个图层"})
		}
		var body strings.Builder
		for i, parts := range [][]M{user, reply} {
			body.WriteString(jsonText(M{"type": []string{"user", "assistant"}[i], "uuid": fmt.Sprint(i), "sessionId": "atlas", "message": M{"content": parts}}) + "\n")
		}
		for i := 0; i < extra; i++ {
			body.WriteString(jsonText(M{"type": "user", "uuid": fmt.Sprint(i + 2), "sessionId": "atlas", "message": M{"content": "继续"}}) + "\n")
		}
		writeCollectFixture(t, filepath.Join(dir, "atlas.jsonl"), []byte(body.String()), 10+int64(extra))
	}
	use := func(dir string) {
		t.Helper()
		if _, err := service.invoke(t.Context(), "setSourceFolders", []any{M{"claude_code": []string{dir}}}, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := service.syncAgents("claude_code"); err != nil {
			t.Fatal(err)
		}
	}
	id := StableID("claude_code", "atlas")
	write(a, 0)
	use(a)
	if _, err := store.Update(id, M{"title": "手动标题", "starred": true, "tags": []string{"地理"}}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		write(b, i)
		use(b)
		row, err := store.Conversation(id)
		msgs := maps(row["messages"])
		if err != nil || len(msgs) != 2+i || msgs[1]["thinking"] != "两个图层" || row["title"] != "手动标题" || !truth(row["starred"]) || !slices.Equal(texts(row["tags"]), []string{"地理"}) {
			t.Fatal("切换来源或追加消息丢失了历史", row, err)
		}
		files := maps(msgs[0]["attachments"])
		if len(files) != 2 || !storeFileExists(str(files[0]["localPath"])) || !storeFileExists(str(files[1]["localPath"])) {
			t.Fatal("原件未保留", files)
		}
	}
	if n, err := store.Batch("delete", []string{id}, ""); err != nil || n != 1 {
		t.Fatal(err)
	}
	if _, err := store.Upsert(M{"sourceKind": "import", "externalId": "atlas", "platform": "claude_code", "messages": []M{{"role": "user", "content": "导入"}}}); err != nil {
		t.Fatal(err)
	}
	if removed, err := store.SourceRecord("deleted:" + id); err != nil || removed != nil {
		t.Fatal("明确导入后删除标记未解除", err)
	}
}
