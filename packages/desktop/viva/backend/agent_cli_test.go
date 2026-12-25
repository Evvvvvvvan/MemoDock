package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAgentCLIAccess(t *testing.T) {
	store := newStoreFixture(t)
	t.Chdir(t.TempDir())
	t.Setenv("MEMODOCK_TOKEN", "")
	check := func(want int, args ...string) {
		t.Helper()
		var output, problems bytes.Buffer
		code := AgentCLI(store.Dir, args, strings.NewReader("{}"), &output, &problems)
		if code != want || (code != 0 && (output.Len() != 0 || !json.Valid(problems.Bytes()))) {
			t.Fatalf("%v: %d %s", args, code, problems.String())
		}
	}
	check(0, "help")
	check(0, "version")
	check(1, "status")
	check(1, "context")
	check(1, "memory", "propose", "--stdin")
	if err := SetAgentCLIEnabled(store.Dir, true); err != nil {
		t.Fatal(err)
	}
	check(0, "status")
	if _, err := store.SaveConfig(M{"requirePairingToken": true}); err != nil {
		t.Fatal(err)
	}
	check(1, "status")
	if _, err := os.Stat(filepath.Join(store.Dir, "auth-token")); !os.IsNotExist(err) {
		t.Fatal("CLI created a token")
	}
	credential, err := tokenFor(store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MEMODOCK_TOKEN", "invalid")
	check(1, "status")
	t.Setenv("MEMODOCK_TOKEN", credential)
	check(0, "status")
	if err := SetAgentCLIEnabled(store.Dir, false); err != nil {
		t.Fatal(err)
	}
	check(1, "status")
}

func TestAgentCLI(t *testing.T) {
	store := newStoreFixture(t)
	if err := SetAgentCLIEnabled(store.Dir, true); err != nil {
		t.Fatal(err)
	}
	project, other := t.TempDir(), t.TempDir()
	t.Chdir(project)
	id := projectDialog(t, store, project, "local", M{"role": "user", "content": "本项目使用 SQLite。", "thinking": "private-thought"}, M{"role": "assistant", "content": "password: hidden-example"}, M{"role": "user", "content": "Check indexing"})
	foreign := projectDialog(t, store, other, "foreign", M{"role": "user", "content": "SQLite VioletLake"})
	run := func(want int, input string, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		code := AgentCLI(store.Dir, args, strings.NewReader(input), &out, &stderr)
		if code != want || (code == 0 && stderr.Len() != 0) || (code != 0 && (out.Len() != 0 || !json.Valid(stderr.Bytes()))) {
			t.Fatalf("%v: exit %d, out=%s err=%s", args, code, out.String(), stderr.String())
		}
		for _, secret := range []string{"VioletLake", "hidden-example", "private-thought", foreign} {
			if strings.Contains(out.String(), secret) {
				t.Fatalf("%v returned private data", args)
			}
		}
		return out.String()
	}
	read := func(args ...string) M {
		t.Helper()
		var result M
		raw := run(0, "", args...)
		if json.Unmarshal([]byte(raw), &result) != nil || result["ok"] != true {
			t.Fatal(raw)
		}
		return obj(result["data"])
	}
	if read("doctor")["readable"] != true || integer(read("status")["conversations"]) != 1 {
		t.Fatal("project diagnostics")
	}
	if len(maps(read("session", "list")["items"])) != 1 || len(maps(read("session", "list", "--offset", "1")["items"])) != 0 {
		t.Fatal("session pagination")
	}
	if len(maps(read("session", "get", id)["messages"])) != 2 {
		t.Fatal("session redaction")
	}
	if page := maps(read("session", "messages", id, "--last", "1")["messages"]); len(page) != 1 || integer(page[0]["seq"]) != 2 {
		t.Fatal(page)
	}
	if hits := maps(read("search", "SQLite", "--source", "codex", "--limit", "1", "--json")["items"]); len(hits) != 1 || hits[0]["conversationId"] != id {
		t.Fatal(hits)
	}
	if len(maps(read("search", "SQLite", "--source", "claude_code")["items"])) != 0 {
		t.Fatal("wrong platform")
	}
	run(1, "", "session", "get", foreign)
	run(1, "", "session", "messages", foreign)
	for _, args := range [][]string{{"unknown"}, {"context", "--project", "relative"}, {"search", "SQLite", "--limit", "13"}, {"session", "list", "--limit", "0"}, {"memory", "propose"}, {"changes"}, {"context", "--all"}} {
		run(2, "", args...)
	}
	full := run(0, "", "context")
	var snapshot struct{ Data ProjectContext }
	if json.Unmarshal([]byte(full), &snapshot) != nil || len(snapshot.Data.Items) == 0 || snapshot.Data.Cursor == "" {
		t.Fatal(full)
	}
	if read("changes", snapshot.Data.Cursor)["changed"] != false {
		t.Fatal("unexpected delta")
	}
	run(1, "", "changes", snapshot.Data.Cursor, "--project", other)
	if read("source", snapshot.Data.Items[0].ID)["conversationId"] != id {
		t.Fatal("wrong source")
	}
	limited := run(0, "", "context", "--max-tokens", strconv.Itoa(len(full)-1))
	if len(limited) >= len(full) || !json.Valid([]byte(limited)) || !strings.Contains(limited, `"cursor":""`) {
		t.Fatal(limited)
	}
	run(1, "", "context", "--max-tokens", "1")
	if !strings.Contains(run(0, "", "prompt"), "SQLite") {
		t.Fatal("empty handoff")
	}
	hook := M{"hook_event_name": "SessionStart", "cwd": project}
	if !strings.Contains(run(0, jsonText(hook), "hook"), "additionalContext") {
		t.Fatal("invalid hook")
	}
	hook["cwd"] = other
	run(2, jsonText(hook), "hook")
	proposal := M{"conversationId": foreign, "seq": 0, "kind": "rule", "summary": "Use SQLite"}
	run(1, jsonText(proposal), "memory", "propose", "--stdin")
	proposal["conversationId"] = id
	if !strings.Contains(run(0, jsonText(proposal), "memory", "propose", "--stdin"), "pending") {
		t.Fatal("not pending")
	}
	delta := read("changes", snapshot.Data.Cursor)
	if delta["changed"] != true || integer(delta["proposals"]) != 1 || len(maps(read("memory", "list")["memories"])) != 0 || len(maps(read("memory", "search", "SQLite")["memories"])) != 0 {
		t.Fatal(delta)
	}
}
