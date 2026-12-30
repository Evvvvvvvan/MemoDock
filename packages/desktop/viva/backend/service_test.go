package backend

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyncLock(t *testing.T) {
	store := newStoreFixture(t)
	s := newService(t.Context(), store, "")
	_, err := s.withSyncLock(func() (M, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		other := newService(ctx, store, "")
		_, err := other.withSyncLock(func() (M, error) {
			t.Fatal("同步和恢复不能同时持有文件锁")
			return nil, nil
		})
		if err != context.DeadlineExceeded {
			t.Fatal("等待文件锁时未响应取消", err)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.withSyncLock(func() (M, error) { return nil, nil }); err != nil {
		t.Fatal("锁未释放", err)
	}
}

func TestNativeSecurityAndPairing(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "/app/MemoDock")
	s.token = "test-only"
	call := func(method, path string, headers map[string]string, body M, want int) M {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1:43127"+path, strings.NewReader(jsonText(body)))
		if body == nil {
			r.Body = http.NoBody
		}
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s → %d", method, path, w.Code)
		}
		var result M
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	browser := map[string]string{"Origin": "chrome-extension://test"}
	cli := map[string]string{"Sec-Fetch-Mode": "cors"}
	auth := map[string]string{"Authorization": "Bearer " + s.token}
	call("GET", "/api/stats", cli, nil, 200)
	for _, h := range []map[string]string{browser, {"User-Agent": "Mozilla/5.0"}, {"Sec-Fetch-Site": "none"}} {
		call("GET", "/api/stats?token=test-only", h, nil, 401)
		call("POST", "/mcp", h, M{}, 401)
		call("GET", "/api/events", h, nil, 401)
	}
	call("GET", "/api/health", map[string]string{"Origin": "http://localhost.invalid"}, nil, 403)
	call("POST", "/api/auth/pairing-code", cli, nil, 401)
	code := call("POST", "/api/auth/pairing-code", auth, nil, 200)["code"]
	if call("POST", "/api/auth/pair", browser, M{"code": code}, 200)["token"] != s.token {
		t.Fatal("未能配对")
	}
	call("POST", "/api/auth/pair", browser, M{"code": code}, 401)
	call("PATCH", "/api/config", auth, M{"extraSourceDirs": M{"claude_code": []string{t.TempDir()}}}, 400)
	call("PATCH", "/api/config", auth, M{"requirePairingToken": true}, 200)
	call("GET", "/api/stats", cli, nil, 401)
	call("GET", "/api/stats", auth, nil, 200)
	call("POST", "/mcp", cli, M{}, 401)
}
func TestContinuePromptSelection(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "/app/MemoDock")
	id := projectDialog(t, s.Store, t.TempDir(), "draft", M{"role": "user", "content": "第一段"}, M{"role": "assistant", "content": "第二段"})
	for _, tc := range []struct {
		query         string
		first, second bool
	}{
		{"", true, true}, {"?seqs=", false, false}, {"?seqs=bad,-1", false, false}, {"?seqs=1,", false, true},
	} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:43127/api/conversations/"+id+"/continue-prompt"+tc.query, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var out M
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("读取续聊稿失败", w.Code)
		}
		prompt := str(out["prompt"])
		if strings.Contains(prompt, "第一段") != tc.first || strings.Contains(prompt, "第二段") != tc.second {
			t.Errorf("续聊范围超出选择 %q", tc.query)
		}
	}
}

func TestDocumentReaderAndStartup(t *testing.T) {
	dir := t.TempDir()
	if firstPage(dir, 32) != nil {
		t.Fatal("空库应跳过首屏")
	}
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := newService(t.Context(), store, "/app/MemoDock")
	text := "~~~\r\n中文" + strings.Repeat("🙂", 2500)
	enc := base64.StdEncoding.EncodeToString([]byte(text))
	doc, err := s.documentPreview("test.md", enc)
	if err != nil {
		t.Fatal(err)
	}
	archive := obj(doc["archive"])
	summary, err := store.Import("document.json", "memodock", []byte(jsonText(archive)))
	if err != nil || integer(summary["imported"]) != 1 {
		t.Fatal(summary, err)
	}
	dup, err := s.documentPreview("copy.txt", enc)
	if err != nil || dup["existing"] == nil {
		t.Fatal("正文未判重", err)
	}
	conv, err := store.Conversation(str(dup["existing"]))
	if err != nil {
		t.Fatal(err)
	}
	if len(maps(conv["messages"])) != 2 || strings.Contains(jsonText(conv), "�") {
		t.Fatal("文档分段错误")
	}
	args := pick(conv, "id", "syncedAt")
	args["selected"] = []int{0}
	out, err := s.continueReader(args)
	if err != nil || integer(out["included"]) != 1 || !strings.Contains(str(out["prompt"]), "中文") {
		t.Fatal("续聊内容不符", err)
	}
	args["syncedAt"] = "stale"
	if _, err := s.continueReader(args); err == nil {
		t.Fatal("旧版本仍可生成续聊")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if first := firstPage(dir, 32); obj(first["conversation"])["id"] != dup["existing"] {
		t.Fatal("冷关闭后的首屏未呈现原文")
	}
}
func TestNativeMCPClients(t *testing.T) {
	s := newService(t.Context(), newStoreFixture(t), "/Applications/MemoDock.app/Contents/MacOS/MemoDock")
	s.port = 43127
	for _, transport := range []string{"stdio", "http", "project"} {
		home := t.TempDir()
		setFixtureHome(t, home)
		cfg := s.mcpConfig(transport)
		if cfg["runtimeKind"] != "go" || cfg["command"] != s.exe || jsonText(cfg["args"]) != `["--stdio"]` {
			t.Fatal("命令未直连应用")
		}
		if len(obj(cfg["clients"])) != 8 {
			t.Fatal("客户端不全")
		}
		for id, v := range obj(cfg["clients"]) {
			path := str(obj(v)["configPath"])
			if !strings.HasPrefix(path, home+string(filepath.Separator)) {
				t.Fatal("不在隔离目录")
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			prior := map[string]string{"json": `{"mcpServers":{"keep":{"command":"demo"}}}`, "toml": "[mcp_servers.memodock]\ncommand=\"node\"\n[[projects]]\nname=\"keep\"\n", "yaml": "- id: keep\n  content: !!js test\n"}[str(obj(v)["format"])]
			if err := os.WriteFile(path, []byte(prior), 0600); err != nil {
				t.Fatal(err)
			}
			body := M{"target": id, "transport": transport, "dryRun": true}
			preview, err := s.install(body, false)
			if err != nil || !strings.Contains(str(preview["content"]), "keep") {
				t.Fatal("预览异常", id, err)
			}
			if transport == "project" && (!strings.Contains(str(preview["content"]), "--project") || strings.Contains(str(preview["content"]), "--stdio")) {
				t.Fatal("项目入口未被正确写入", id)
			}
			if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
				t.Fatal("预览写入配置")
			}
			body["dryRun"] = false
			installed, err := s.install(body, false)
			if err != nil || installed["content"] != preview["content"] {
				t.Fatal("预览和写入不符", id, err)
			}
			backup, err := os.ReadFile(path + ".bak")
			if err != nil || string(backup) != prior {
				t.Fatal("未保存原配置")
			}
			result, err := s.install(body, true)
			if err != nil || !truth(result["removed"]) || !strings.Contains(str(result["content"]), "keep") {
				t.Fatal("未保留其他配置", id, err)
			}
		}
	}
}
func TestNativeStdio(t *testing.T) {
	t.Setenv("PATH", "")
	dir := t.TempDir()
	requests := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_conversation","arguments":{"conversationId":"missing"}}}
`)
	var b bytes.Buffer
	if err := Stdio(dir, "/app/MemoDock", requests, &b); err != nil {
		t.Fatal(err)
	}
	results := map[int]M{}
	for _, line := range bytes.Split(bytes.TrimSpace(b.Bytes()), []byte("\n")) {
		var m M
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		results[integer(m["id"])] = obj(m["result"])
	}
	if len(maps(results[1]["tools"])) != 10 || !truth(results[2]["isError"]) {
		t.Fatal("工具数量或错误状态不符")
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime.json")); !os.IsNotExist(err) {
		t.Fatal("Stdio不应启动HTTP")
	}
}

func TestInvalidConfigStopsCollection(t *testing.T) {
	store := newStoreFixture(t)
	path := filepath.Join(store.Dir, "config.json")
	raw := []byte("{")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := store.Config()
	if truth(cfg["autoSyncAgents"]) || !truth(cfg["requirePairingToken"]) {
		t.Fatal("配置异常时不能放开访问或采集权限")
	}
	if _, err := store.SaveConfig(M{"theme": "dark"}); err == nil {
		t.Fatal("不应覆盖异常配置")
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, raw) {
		t.Fatal("配置原件未保留")
	}
}

func TestDoubaoDesktopImport(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	preview := func(name, text string) (M, error) {
		raw, err := s.invoke(t.Context(), "doubaoPreview", []any{name, base64.StdEncoding.EncodeToString([]byte(text))}, nil)
		return obj(raw), err
	}
	for _, bad := range []string{"", "  ", "\x00", "\xff", strings.Repeat("x", (2<<20)+1)} {
		if _, err := preview("sample.txt", bad); err == nil {
			t.Fatal("无效输入不能生成导入预览")
		}
	}
	plain, err := preview("Doubao", "没有角色标签的文字")
	if err != nil || !strings.Contains(str(plain["text"]), "没有角色标签的文字") {
		t.Fatal("应保留未标注的原文", err)
	}
	text := "# 整理书架\n我：书架怎么分类？\n豆包：先按主题\n~~~\n我：示例\n~~~\n**You:** More?\nDoubao: Add labels."
	first, err := preview("books.md", "\ufeff"+strings.ReplaceAll(text, "\n", "\r\n"))
	if err != nil || first["format"] != "Doubao · 4" {
		t.Fatal("角色或代码块识别错误", first, err)
	}
	id := str(first["conversationId"])
	if row, err := s.Conversation(id); err != nil || row != nil {
		t.Fatal("预览不能提前入库", err)
	}
	for _, name := range []string{"books.txt", "Doubao"} {
		doc, err := preview(name, text)
		if err != nil || id == "" || doc["conversationId"] != id {
			t.Fatal("文件和剪贴板的相同原文应使用相同编号", err)
		}
		summary, err := s.Import("document.json", "memodock", []byte(jsonText(doc["archive"])))
		if err != nil || len(texts(summary["errors"])) != 0 {
			t.Fatal(summary, err)
		}
	}
	hits, err := s.queryConversations(M{"platform": "doubao", "q": "先按主题"}, true)
	if err != nil || len(maps(hits["items"])) != 1 || maps(hits["items"])[0]["id"] != id {
		t.Fatal("应只找到同一段豆包对话", hits, err)
	}
	conv, err := s.Conversation(id)
	rows := maps(conv["messages"])
	if err != nil || len(rows) != 4 || conv["title"] != "整理书架" || rows[0]["role"] != "user" ||
		rows[1]["role"] != "assistant" || !strings.Contains(str(rows[1]["content"]), "我：示例") {
		t.Fatal("导入后原文顺序或内容不符", rows, err)
	}
	draft, err := s.continueReader(pick(conv, "id", "syncedAt"))
	if err != nil || !strings.Contains(str(draft["prompt"]), "Add labels.") {
		t.Fatal("不能复用原话生成续聊稿", err)
	}
	board, err := NewMemory(s.Store).Relay(t.Context(), M{"type": "attach", "project": t.TempDir(), "conversationId": id}, nil)
	if err != nil || len(maps(board["entries"])) != 4 {
		t.Fatal("项目接力不能关联问答", err)
	}
}
