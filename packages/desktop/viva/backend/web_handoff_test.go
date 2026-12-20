package backend

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWebHandoff(t *testing.T) {
	fixture, opts, _ := nativeFixture(t)
	s := newService(t.Context(), fixture.Store, "MemoDock")
	s.token = importUUID()
	opts["target"] = "chatgpt"
	ready := make(chan string, 1)
	status := make(chan string, 1)
	go func() {
		result, err := s.sendToWeb(t.Context(), opts, func(v M) { ready <- str(v["id"]) })
		if err != nil {
			t.Error(err)
		}
		status <- str(result["status"])
	}()
	var id string
	select {
	case id = <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("未创建交接")
	}
	call := func(action, target, addr, token string) (int, M) {
		req := httptest.NewRequest("POST", "http://127.0.0.1:43127/api/handoff", strings.NewReader(jsonText(M{"id": id, "action": action, "target": target, "status": "filled"})))
		req.RemoteAddr = addr
		req.Header.Set("X-MemoDock-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var out M
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Error("交接响应无效")
		}
		return w.Code, out
	}
	local := "127.0.0.1:10001"
	if code, _ := call("take", "chatgpt", local, ""); code != 401 {
		t.Fatal("未配对")
	}
	if code, _ := call("take", "chatgpt", "192.0.2.5:10001", s.token); code != 403 {
		t.Fatal("远端来源")
	}
	if code, v := call("prepare", "", local, s.token); code != 200 || v["target"] != "chatgpt" || v["text"] != nil {
		t.Fatal("泄露正文")
	}
	if code, _ := call("finish", "", local, s.token); code != 400 {
		t.Fatal("未领取即回报成功")
	}
	if code, _ := call("take", "claude", local, s.token); code != 400 {
		t.Fatal("目标不匹配")
	}
	results := make(chan int, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			code, v := call("take", "chatgpt", local, s.token)
			if code == 200 && (!strings.Contains(str(v["text"]), "Test offline mode.") || strings.Contains(str(v["text"]), "hidden-")) {
				t.Error("正文错误")
			}
			results <- code
		})
	}
	group.Wait()
	if a, b := <-results, <-results; min(a, b) != 200 || max(a, b) != 410 {
		t.Fatal("交接必须只能领取一次", a, b)
	}
	if code, _ := call("finish", "", local, s.token); code != 200 {
		t.Fatal(code)
	}
	if <-status != "filled" {
		t.Fatal("未收到回执")
	}
	if code, _ := call("take", "chatgpt", local, s.token); code != 410 {
		t.Fatal("交接未过期")
	}
}
