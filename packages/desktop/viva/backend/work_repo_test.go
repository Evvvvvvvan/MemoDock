package backend

import (
	"errors"
	"io"
	"net/http"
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
	original := workModelClient
	defer func() { workModelClient = original }()
	workModelClient = &http.Client{Transport: vectorTransport(func(r *http.Request) (*http.Response, error) {
		body, e := io.ReadAll(r.Body)
		if e != nil || strings.Contains(string(body), "Record route choices") || !strings.Contains(string(body), "Build for commuters.") {
			t.Fatal("提交标题进入推断材料或来源缺失", e)
		}
		facts := []M{
			{"number": 1, "text": "Atlas serves commuters.", "quote": "Build for commuters."},
			{"number": 1, "text": "There is a route recorder.", "quote": "Record route choices"},
			{"number": 9, "text": "Missing source.", "quote": "Build for commuters."},
		}
		response := M{"choices": []M{{"message": M{"content": jsonText(M{"facts": facts})}}}}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(jsonText(response)))}, nil
	})}
	req["provider"], req["consent"] = "local", true
	if _, e = s.learnRepository(t.Context(), p, req); e != nil {
		t.Fatal(e)
	}
	panel, e := s.extractionPanel(p)
	rows := maps(panel["review"])
	if e != nil || len(rows) != 1 || rows[0]["summary"] != "Atlas serves commuters." {
		t.Fatal(e, rows)
	}
	evidence, e := s.workSource(p, str(rows[0]["conversationId"]), integer(rows[0]["seq"]))
	content := str(evidence["content"])
	if e != nil || !strings.Contains(content, str(req["head"])) || !strings.Contains(content, "Build for commuters.") || strings.Contains(content, str(rows[0]["summary"])) {
		t.Fatal("没有保留可核对的原文", evidence, e)
	}
}
