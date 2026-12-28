package backend

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type delayedWorkBody struct {
	io.Reader
	before func()
}

func (d *delayedWorkBody) Read(p []byte) (int, error) {
	if d.before != nil {
		d.before()
		d.before = nil
	}
	return d.Reader.Read(p)
}

func TestWorkHTTPPermissions(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "")
	s.port = 43127
	p := t.TempDir()
	projectDialog(t, s.Store, p, "private", M{"role": "user", "content": "personal confidential text"})
	call := func(token, action string, v any, code int) M {
		t.Helper()
		body := jsonText(v)
		if action == "upload" {
			body = "Shared design"
		}
		r := httptest.NewRequest("POST", "http://127.0.0.1:43127/"+action, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-File-Name", "design.md")
		r.Header.Set("Origin", "http://127.0.0.1:43127")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %d %s", action, w.Code, w.Body.String())
		}
		var data M
		if w.Code == 200 && json.Unmarshal(w.Body.Bytes(), &data) != nil {
			t.Fatal("不是预期的响应")
		}
		return data
	}
	link, e := s.workURL(p)
	if e != nil {
		t.Fatal(e)
	}
	_, oneTime, _ := strings.Cut(link, "#")
	call(oneTime, "work/info", M{}, 401)
	owner := str(call(oneTime, "work/login", M{}, 200)["token"])
	call(oneTime, "work/login", M{}, 401)
	call(owner, "work/info", M{}, 200)
	grant := call(owner, "work/invite", M{"role": "reader", "name": "Atlas"}, 200)
	reader := str(grant["token"])
	for _, token := range []string{owner, reader, oneTime} {
		if safeQuestion("Atlas "+token) != "" {
			t.Fatal("问题记录未过滤独立凭据")
		}
	}
	agent := str(call(owner, "work/invite", M{"role": "agent", "name": "Client"}, 200)["token"])
	call(reader, "work/trace", M{}, 403)
	call(reader, "work/learn", M{}, 403)
	call(reader, "work/invite", M{}, 403)
	call(reader, "work/upload", M{}, 403)
	call(reader, "api/stats", M{}, 401)
	call("  "+reader, "api/stats", M{}, 401)
	r0 := httptest.NewRequest("GET", "http://127.0.0.1:43127/work/mcp", nil)
	w0 := httptest.NewRecorder()
	s.ServeHTTP(w0, r0)
	if w0.Code != 405 || w0.Header().Get("Allow") != http.MethodPost {
		t.Fatal("独立MCP没有正确声明传输方式")
	}
	call(agent, "work/info", M{}, 403)
	call(agent, "work/mcp", M{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, 200)
	uploaded := call(owner, "work/upload", nil, 200)
	call(owner, "work/share", M{"id": uploaded["id"], "enabled": "false"}, 403)
	call(owner, "work/review", M{"approve": "false"}, 403)
	call(owner, "work/model", M{"confirm": "false", "name": "embed", "start": true}, 403)
	q := M{"query": "design"}
	if hits := maps(call(reader, "work/ask", q, 200)["items"]); len(hits) > 0 {
		t.Fatal("私有文档泄漏")
	}
	call(owner, "work/share", M{"id": uploaded["id"], "enabled": true}, 200)
	if hits := maps(call(reader, "work/ask", q, 200)["items"]); len(hits) != 1 {
		t.Fatal("共享文档无法读取")
	}
	if hits := maps(call(reader, "work/ask", M{"query": "confidential"}, 200)["items"]); len(hits) > 0 {
		t.Fatal("成员可读取原对话")
	}
	call(owner, "work/share", M{"id": uploaded["id"], "enabled": false}, 200)
	call(reader, "work/chunk", M{"id": uploaded["id"], "part": 1}, 400)
	call(owner, "work/revoke", M{"id": grant["id"]}, 200)
	call(reader, "work/info", M{}, 401)
	editor := call(owner, "work/invite", M{"role": "editor", "name": "Writer"}, 200)
	body := &delayedWorkBody{Reader: strings.NewReader("After revocation"), before: func() {
		call(owner, "work/revoke", M{"id": editor["id"]}, 200)
	}}
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43127/work/upload", body)
	request.Header.Set("Authorization", "Bearer "+str(editor["token"]))
	request.Header.Set("X-File-Name", "late.txt")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if rows, e := s.documents(p, true, 0); response.Code != 401 || e != nil || len(rows) != 0 {
		t.Fatal("撤销授权后仍接收未完成的上传", response.Code, e)
	}
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43127/work/info", nil)
	r.Header.Set("Origin", "https://example.invalid")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("未拦截跨域请求")
	}
	if e := s.Exec("INSERT INTO project_folders(folder,project) VALUES(?,?)", t.TempDir(), p); e != nil {
		t.Fatal(e)
	}
	call(owner, "work/info", M{}, 401)
	call(agent, "work/mcp", M{}, 401)
}
