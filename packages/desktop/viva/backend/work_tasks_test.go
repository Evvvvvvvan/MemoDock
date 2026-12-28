package backend

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkTaskGates(t *testing.T) {
	ctx := t.Context()
	s := newService(ctx, newStoreFixture(t), "")
	p := workRepository(t)
	create := func(title string) M {
		t.Helper()
		row, e := s.createTask(ctx, p, M{"title": title, "agent": "manual", "confirm": true})
		if e != nil {
			t.Fatal(e)
		}
		return row
	}
	first, second := create("Set route colors"), create("Allow downloads")
	id := str(first["id"])
	dir := str(first["directory"])
	if dir == second["directory"] || first["base"] != second["base"] {
		t.Fatal("工作树未独立")
	}
	if _, e := s.task(t.TempDir(), id); !errors.Is(e, errTask) {
		t.Fatal(e)
	}
	if _, e := s.advanceTask(ctx, p, M{"id": id, "revision": 1, "action": "merge", "confirm": true}); e == nil {
		t.Fatal("允许跳过评审")
	}
	advance := func(revision int, action, body, head string) M {
		t.Helper()
		res, e := s.advanceTask(ctx, p, M{"id": id, "revision": revision, "action": action, "body": body, "confirm": true, "head": head})
		if e != nil {
			t.Fatal(action, e)
		}
		return res
	}
	advance(1, "approve-design", "Use blue.", "")
	if _, e := s.advanceTask(ctx, p, M{"id": id, "revision": 1, "action": "finish", "confirm": true}); !errors.Is(e, errTask) {
		t.Fatal("过期审批请求", e)
	}
	if _, e := s.advanceTask(ctx, p, M{"id": id, "revision": 2, "action": "submit", "confirm": true}); !errors.Is(e, errDirty) {
		t.Fatal("没有变更也可送审", e)
	}
	write := func(message string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, "routes.go"), []byte("package atlas\n// "+message+"\n"), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := gitText(ctx, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-am", message); e != nil {
			t.Fatal(e)
		}
	}
	write("Blue route")
	diff, e := s.taskDiff(ctx, p, id)
	if e != nil || str(diff["diff"]) == "" {
		t.Fatal(diff, e)
	}
	review := advance(2, "submit", "", "")
	if review["reviewed"] != diff["head"] {
		t.Fatal("评审版本不符")
	}
	advance(3, "comment", "routes.go:2 improve contrast", "")
	advance(4, "revise", "use dark blue", "")
	write("Dark blue")
	review = advance(5, "submit", "", "")
	old := str(review["reviewed"])
	approved := advance(6, "approve-review", "", old)
	if approved["stage"] != "approved" {
		t.Fatal(approved)
	}
	write("Unexpected change")
	if _, e := s.advanceTask(ctx, p, M{"id": id, "revision": 7, "action": "create-pr", "body": "do not publish", "head": old, "confirm": true, "publish": true}); !errors.Is(e, errTask) {
		t.Fatal("评审后变化未被阻止", e)
	}
	closed := advance(7, "finish", "Blue lines show the original route.", "")
	if closed["stage"] != "closed" {
		t.Fatal(closed)
	}
	if matches, e := s.knowledgeMatches(p, "original", false); e != nil || len(matches) == 0 {
		t.Fatal("经验未入库", e)
	}
	if head, e := repoHead(ctx, str(second["directory"])); e != nil || head != first["base"] {
		t.Fatal("其他任务被改变", e)
	}
	if dirty, e := gitText(ctx, p, "status", "--porcelain"); e != nil || dirty != "" {
		t.Fatal("主目录被改变", e)
	}
	pr := taskPR{Number: 7, HeadRefName: taskBranch(review), HeadRefOid: old, BaseRefName: "main"}
	if !pr.matches(review) {
		t.Fatal("正确PR被拒")
	}
	pr.IsCrossRepository = true
	if pr.matches(review) {
		t.Fatal("不同仓库的PR被接受")
	}
}
