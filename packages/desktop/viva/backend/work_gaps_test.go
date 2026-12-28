package backend

import (
	"errors"
	"strings"
	"testing"
)

func TestProjectGapLifecycle(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "")
	project, other := t.TempDir(), t.TempDir()
	const tool = "read_project_memory"
	ask := func(q, caller string, delivered bool) {
		t.Helper()
		res, done := s.rpc(t.Context(), M{"id": 1, "jsonrpc": "2.0", "method": "tools/call", "params": M{"name": tool, "arguments": M{"query": q}}}, caller, project)
		if done == nil || truth(obj(res["result"])["isError"]) {
			t.Fatal(res)
		}
		done(delivered)
	}
	ask("Atlas theme", "codex", true)
	ask("atlas   THEME", "gemini", true)
	ask("delivery failed", "codex", false)
	ask("password=private", "codex", true)
	rows, e := db.gaps(project, "", 0)
	if e != nil || len(rows) != 1 || integer(rows[0]["misses"]) != 2 || !strings.Contains(str(rows[0]["agents"]), "gemini") {
		t.Fatal(rows, e)
	}
	id := str(rows[0]["id"])
	change := func(rev int, action, answer string) {
		t.Helper()
		if _, err := db.changeGap(project, id, rev, action, answer); err != nil {
			t.Fatal(err)
		}
	}
	if _, e = db.changeGap(other, id, 2, "teach", "wrong project"); !errors.Is(e, errContextStale) {
		t.Fatal(e)
	}
	change(2, "dismiss", "")
	change(3, "restore", "")
	change(4, "teach", "The default theme is blue.")
	if _, e = db.changeGap(project, id, 4, "teach", "duplicate"); !errors.Is(e, errContextStale) {
		t.Fatal(e)
	}
	checked, e := s.checkGap(t.Context(), project, id)
	if e != nil || integer(checked["count"]) != 1 || !strings.Contains(jsonText(checked), "blue") {
		t.Fatal(checked, e)
	}
	if rows, e = db.gaps(project, "resolved", 0); e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	if err := db.rememberSearch(project, "test", tool, "Atlas theme", "weak"); err != nil {
		t.Fatal(err)
	}
	if rows, e = db.gaps(project, "open", 0); e != nil || len(rows) != 1 || !truth(rows[0]["taught"]) {
		t.Fatal(rows, e)
	}
}
