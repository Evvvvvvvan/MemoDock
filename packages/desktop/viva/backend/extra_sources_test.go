package backend

import (
	"fmt"
	"os"
	"path/filepath"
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
	roots, err := collectRootsFor(M{"extraSourceDirs": M{"claude_code": []string{configDir}, "antigravity": []string{profileRoot}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slicesContains(roots["claude_code"], filepath.Join(configDir, "a", "config", "projects")) || slicesContains(roots["claude_code"], filepath.Join(configDir, "backups", "old", "config", "projects")) {
		t.Fatal(roots["claude_code"])
	}
	if !slicesContains(roots["claude_code"], filepath.Join(home, "claude-config", "projects")) || !slicesContains(roots["antigravity"], profile) {
		t.Fatal(roots)
	}
}

func slicesContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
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
		if str(row["agent"]) == "antigravity" && slicesContains(texts(row["rootPaths"]), brain) {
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
	writeCollectFixture(t, b, claudeRows("session", "new"), 9)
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
	if _, err := s.Sync("claude_code", s.Config()); err != nil {
		t.Fatal(err)
	}
	record, err := s.One("SELECT source_path,preview FROM conversations WHERE platform='claude_code' AND external_id='session'")
	if err != nil || str(record["source_path"]) != b || !strings.Contains(str(record["preview"]), "new") {
		t.Fatalf("Loser 未晋升: %#v %v", record, err)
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
	targets, issues, targetRoots := sessionTargetsFor(s.Config(), str(opts["cwd"]), nil)
	if !targets["antigravity"] || issues["antigravity"] != "" || !slicesContains(targetRoots["antigravity"], indexPath) {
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
	targets, _, targetRoots := sessionTargetsFor(s.Config(), str(opts["cwd"]), nil)
	if !targets["claude_code"] || !slicesContains(targetRoots["claude_code"], projB) {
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
}

func TestSessionTargetAccounts(t *testing.T) {
	home := t.TempDir()

	// Claude Code: custom config dir with emailAddress, fallback displayName, and default ~/.claude/projects -> ~/.claude.json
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

	// Antigravity: google_accounts.json active email, cli.log symlink inside profile, and escaping symlink rejected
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
	if err := os.Symlink(filepath.Join("log", "cli-1.log"), filepath.Join(filepath.Dir(agLog), "cli.log")); err != nil {
		t.Fatal(err)
	}
	outsideLog := filepath.Join(home, "outside.log")
	if err := os.WriteFile(outsideLog, []byte("I1227 server_oauth.go:221] applyAuthResult: email=leak@example.com, authMethod=consumer\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideLog, filepath.Join(filepath.Dir(agEscape), "cli.log")); err != nil {
		t.Fatal(err)
	}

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
