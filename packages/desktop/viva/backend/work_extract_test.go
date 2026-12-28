package backend

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWorkExtractionReview(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "")
	p := t.TempDir()
	projectDialog(t, db, p, "a", M{"role": "user", "content": "我喜欢回复使用中文。"}, M{"role": "user", "content": "我喜欢回复使用中文。"}, M{"role": "assistant", "content": "已验证是法语"})
	projectDialog(t, db, t.TempDir(), "other", M{"role": "user", "content": "我喜欢回复使用英语。"})
	if _, err := s.extractOnce(t.Context(), p, false); err == nil {
		t.Fatal("默认不可执行")
	}
	if _, err := s.setExtraction(p, M{"enabled": true, "provider": "claude", "profile": "general"}); err == nil {
		t.Fatal("缺授权")
	}
	cfg, err := s.setExtraction(p, M{"enabled": true, "provider": "rules", "profile": "general", "history": true})
	if err != nil || !s.extractionCurrent(cfg) {
		t.Fatal(err)
	}
	result, err := s.extractOnce(t.Context(), p, false)
	if err != nil || integer(result["processed"]) != 2 || integer(result["proposed"]) != 1 {
		t.Fatal(result, err)
	}
	rows, err := db.Query("SELECT project,summary FROM relay_proposals")
	if err != nil || len(rows) != 1 || rows[0]["project"] != p || !strings.Contains(str(rows[0]["summary"]), "中文") {
		t.Fatal(rows, err)
	}
	confirmed, e := s.memory.confirmed(t.Context(), p, "", 5, nil, true)
	if e != nil || len(confirmed) != 0 {
		t.Fatal("未经审核进入确认记忆", confirmed, e)
	}
	if result, e = s.extractOnce(t.Context(), p, false); e != nil || integer(result["processed"]) != 0 {
		t.Fatal(result, e)
	}
	if e = db.Exec("UPDATE work_runs SET updated=? WHERE project=?", "2000-01-01", p); e != nil {
		t.Fatal(e)
	}
	before, e := db.One("SELECT total_changes() AS n")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.extractOnce(t.Context(), p, true); e != nil {
		t.Fatal(e)
	}
	if after, e := db.One("SELECT total_changes() AS n"); e != nil || after["n"] != before["n"] {
		t.Fatal("没有待提炼消息时触发了设备增量检查", e)
	}
	if _, err = s.setExtraction(p, M{"enabled": false}); err != nil || s.extractionCurrent(cfg) {
		t.Fatal(err)
	}
}

func TestWorkModelProtocol(t *testing.T) {
	db := newStoreFixture(t)
	s := newService(t.Context(), db, "")
	p := t.TempDir()
	projectDialog(t, db, p, "test", M{"role": "user", "content": "Atlas project uses blue paint."}, M{"role": "user", "content": "Atlas password=secret"}, M{"role": "assistant", "content": "not-for-model"})
	old := workModelClient
	defer func() { workModelClient = old }()
	calls := 0
	var during func()
	workModelClient = &http.Client{Transport: vectorTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if during != nil {
			during()
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Host != "127.0.0.1:43652" || !json.Valid(data) || strings.Contains(string(data), "password=secret") {
			t.Fatal(err)
		}
		out := M{"claims": []M{{"text": "blue", "refs": []int{1}}, {"text": "invented", "refs": []int{100}}}}
		if calls == 1 {
			if strings.Contains(string(data), "not-for-model") {
				t.Fatal("提炼混入助手原文")
			}
			out = M{"facts": []M{{"number": 1, "kind": "fact", "text": "Atlas uses blue."}, {"number": 2, "kind": "fact", "text": "Filtered turn."}, {"number": 6, "kind": "fact", "text": "out of bounds"}}}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(jsonText(M{"choices": []M{{"message": M{"content": jsonText(out)}}}})))}, nil
	})}
	if _, e := s.setExtraction(p, M{"enabled": true, "provider": "local", "history": true, "profile": "coding", "consent": true}); e != nil {
		t.Fatal(e)
	}
	result, e := s.extractOnce(t.Context(), p, false)
	if e != nil || integer(result["proposed"]) != 1 {
		t.Fatal(e, result)
	}
	got, e := s.ask(t.Context(), p, M{"query": "Atlas", "provider": "local"})
	if e != nil || calls != 2 || len(got["claims"].([]claim)) != 1 {
		t.Fatal(got, e, calls)
	}
	doc, e := db.indexDocument(t.Context(), p, "plan.md", "", "", []byte("Atlas uses blue."), false)
	if e != nil {
		t.Fatal(e)
	}
	during = func() {
		if e := db.removeDocument(p, str(doc["id"])); e != nil {
			t.Fatal(e)
		}
	}
	if got, e = s.ask(t.Context(), p, M{"query": "Atlas", "provider": "local", "source": "knowledge"}); !errors.Is(e, errContextStale) || got != nil {
		t.Fatal("模型回答仍携带已删除文档", e)
	}
	during = func() {
		if e := db.Exec("UPDATE conversations SET workspace_cwd=? WHERE workspace_cwd=?", t.TempDir(), p); e != nil {
			t.Fatal(e)
		}
	}
	if got, e = s.ask(t.Context(), p, M{"query": "Atlas", "provider": "local", "source": "conversation"}); !errors.Is(e, errContextStale) || got != nil {
		t.Fatal("模型回答仍携带已移出项目的原文", e)
	}
}
