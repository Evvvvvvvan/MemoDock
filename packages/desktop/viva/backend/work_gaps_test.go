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

func TestWorkScopedReceipts(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "")
	project := t.TempDir()
	call := func(tool, bound string, args M) func(bool) {
		t.Helper()
		_, done := s.rpc(t.Context(), M{"id": 1, "jsonrpc": "2.0", "method": "tools/call", "params": M{"name": tool, "arguments": args}}, "test", bound)
		return done
	}
	if call("unknown tool data", project, M{}) != nil {
		t.Fatal("未知工具不应进入项目追踪")
	}
	done := call("read_project_memory", "", M{"project": project, "query": "Atlas signal"})
	if done == nil {
		t.Fatal("全库指定项目缺少回执")
	}
	done(true)
	rows, e := s.gaps(project, "open", 0)
	if e != nil || len(rows) != 1 || rows[0]["tool"] != "archive.read_project_memory" {
		t.Fatal(rows, e)
	}
	id := str(rows[0]["id"])
	if _, e = s.changeGap(project, id, 1, "teach", "Blue route"); e != nil {
		t.Fatal(e)
	}
	if result, e := s.checkGap(t.Context(), project, id); e != nil || integer(result["count"]) != 1 {
		t.Fatal(result, e)
	}
	call("get_project_context", project, M{})(true)
	tr, e := s.trace(project, M{})
	calls := maps(tr["calls"])
	if e != nil || len(calls) != 2 || len(maps(calls[0]["refs"])) == 0 {
		t.Fatal(e, tr)
	}
}
