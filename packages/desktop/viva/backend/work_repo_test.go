package backend

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func workRepository(t *testing.T) string {
	t.Helper()
	if _, e := exec.LookPath("git"); e != nil {
		t.Skip("未安装Git")
	}
	p := t.TempDir()
	for name, body := range map[string]string{
		"routes.go":      "package atlas\n// 选择蓝色路线\nfunc ChooseBlueRoute() {}\n",
		".env":           "password=hidden-value",
		"credentials.md": "# credentials never read",
		"README.md":      "# Atlas\nBuild for commuters.\n",
	} {
		if e := os.WriteFile(filepath.Join(p, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"add", "."}, {"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "Record route choices"}} {
		if _, e := gitText(t.Context(), p, args...); e != nil {
			t.Fatal(args, e)
		}
	}
	return p
}

func TestWorkRepositoryLearning(t *testing.T) {
	p := workRepository(t)
	s := newService(t.Context(), newStoreFixture(t), "")
	preview, e := s.learnRepository(t.Context(), p, M{})
	if e != nil || integer(preview["total"]) != 2 || strings.Contains(jsonText(preview), "credential") {
		t.Fatal(preview, e)
	}
	if docs, e := s.documents(p, false, 0); e != nil || len(docs) != 0 {
		t.Fatal(docs, e)
	}
	req := M{"confirm": true, "head": "wrong", "history": "local"}
	if _, e = s.learnRepository(t.Context(), p, req); !errors.Is(e, errContextStale) {
		t.Fatal(e)
	}
	req["head"] = preview["head"]
	result, e := s.learnRepository(t.Context(), p, req)
	if e != nil || integer(result["historyCount"]) != 1 {
		t.Fatal(result, e)
	}
	for _, q := range []string{"ChooseBlueRoute", "commuters", "choices"} {
		hits, e := s.knowledgeMatches(p, q, false)
		if e != nil || len(hits) == 0 {
			t.Fatal(q, e)
		}
	}
	if dirty, e := gitText(t.Context(), p, "status", "--porcelain"); e != nil || dirty != "" {
		t.Fatal(dirty, e)
	}
	if _, e := s.learnRepository(t.Context(), p, M{"folder": "../outside"}); e == nil {
		t.Fatal("目录越界")
	}
}
