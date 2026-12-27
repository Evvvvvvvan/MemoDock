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
