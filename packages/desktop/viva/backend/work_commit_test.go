package backend

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkLocalCommit(t *testing.T) {
	ctx := t.Context()
	s := newService(ctx, newStoreFixture(t), "")
	p := workRepository(t)
	for k, v := range map[string]string{"user.name": "Atlas", "user.email": "atlas@example.invalid", "commit.gpgsign": "false"} {
		if _, e := gitText(ctx, p, "config", "--local", k, v); e != nil {
			t.Fatal(e)
		}
	}
	task, e := s.createTask(ctx, p, M{"title": "Improve Atlas", "confirm": true, "agent": "manual"})
	if e != nil {
		t.Fatal(e)
	}
	task, e = s.advanceTask(ctx, p, M{"id": task["id"], "action": "approve-design", "confirm": true, "revision": 1, "body": "Update route style"})
	if e != nil {
		t.Fatal(e)
	}
	dir := str(task["directory"])
	write := func(name, body string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("routes.go", "package atlas\nfunc Blue() {}\n")
	write("新增 代码.go", "package atlas\n// password=hidden\n")
	if _, e := s.commitPreview(ctx, p, task); !errors.Is(e, errLocalCommit) {
		t.Fatal("疑似凭据可提交", e)
	}
	write("新增 代码.go", "package atlas\nfunc Orange() {}\n")
	preview, e := s.commitPreview(ctx, p, task)
	if e != nil || !strings.Contains(str(preview["diff"]), "Orange") || !strings.Contains(str(preview["diff"]), "Blue") {
		t.Fatal(e, preview)
	}
	if staged, e := gitText(ctx, dir, "diff", "--cached", "--name-only"); e != nil || staged != "" {
		t.Fatal("预览污染暂存区", staged, e)
	}
	input := M{"id": task["id"], "action": "commit", "confirm": true, "body": "Update route colors", "head": preview["head"], "snapshot": preview["snapshot"], "revision": 2}
	if _, e = s.advanceTask(ctx, p, input); !errors.Is(e, errTask) {
		t.Fatal("缺少独立确认", e)
	}
	input["localCommit"] = true
	write("routes.go", "package atlas\nfunc DarkBlue() {}\n")
	if _, e = s.advanceTask(ctx, p, input); !errors.Is(e, errTask) {
		t.Fatal("允许过期预览提交", e)
	}
	preview, e = s.commitPreview(ctx, p, task)
	if e != nil {
		t.Fatal(e)
	}
	input["snapshot"] = preview["snapshot"]
	committed, e := s.advanceTask(ctx, p, input)
	if e != nil || committed["stage"] != "code" || integer(committed["revision"]) != 3 {
		t.Fatal(e, committed)
	}
	head, e := reviewHead(ctx, p, committed)
	if e != nil || head == input["head"] {
		t.Fatal(head, e)
	}
	if original, e := repoHead(ctx, p); e != nil || original != task["base"] {
		t.Fatal("来源分支受到影响", original, e)
	}
	write("routes.go", "package atlas\nfunc Red() {}\n")
	if _, e = gitText(ctx, dir, "add", "routes.go"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.commitPreview(ctx, p, committed); !errors.Is(e, errLocalCommit) {
		t.Fatal("已暂存的内容应由用户核对", e)
	}
}
