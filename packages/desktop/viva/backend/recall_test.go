package backend

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRecallLiteral(t *testing.T) {
	s := newStoreFixture(t)
	r := NewMemory(s)
	longID := strings.Repeat("z", 72)
	ids := map[string]any{}
	for _, content := range []string{"C", "C++", "C#", "🎯", longID, "RÉSUMÉ", "ray summary", "ДоК"} {
		row, err := s.Upsert(M{"platform": "codex", "externalId": content, "title": "笔记", "messages": []M{{"role": "user", "content": content}}})
		if err != nil {
			t.Fatal(err)
		}
		ids[content] = row["id"]
	}
	ids["résumé"], ids["док"] = ids["RÉSUMÉ"], ids["ДоК"]
	for _, q := range []string{"C++", "C#", "🎯", longID, "résumé", "док"} {
		page, err := s.Search(M{"q": q})
		if rows := maps(page["items"]); err != nil || len(rows) != 1 || rows[0]["id"] != ids[q] {
			t.Errorf("%q 搜索不符 %v %v", q, page["total"], err)
		}
		got, done, err := r.Recall(t.Context(), M{"query": q})
		if err != nil {
			t.Fatal(err)
		}
		done(false)
		if rows := maps(got["regions"]); len(rows) != 1 || rows[0]["conversationId"] != ids[q] {
			t.Errorf("%q 召回不符 %d", q, len(rows))
		}
	}
}

func TestRecallDeliveryWindow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s := newStoreFixture(t)
	r := NewMemory(s)
	for i := range 62 {
		_, err := s.Upsert(M{"platform": "codex", "externalId": strconv.Itoa(i), "title": "项目", "messages": []M{{"role": "user", "content": "handofftracker 必须逐条核对", "thinking": "内部说明"}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	opts := M{"processId": "shared", "callerId": "cli", "query": "handofftracker", "includeThinking": false, "globalBudget": 64000}
	first, abort, err := r.Recall(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !truth(first["hasMore"]) || len(maps(first["regions"])) != 60 || strings.Contains(str(first["formattedText"]), "内部说明") {
		t.Fatal("首批预算、出处或思考开关不一致")
	}
	abort(false)
	abort(true)
	if rows, err := r.Activity(10); err != nil || len(rows) != 0 {
		t.Fatal("中途断开不应写审计")
	}
	retry, commit, err := r.Recall(ctx, opts)
	if err != nil || jsonText(retry) != jsonText(first) {
		t.Fatal("同轮未重放", err)
	}
	c, stop := context.WithCancel(ctx)
	stop()
	if _, _, err := r.Recall(c, opts); !errors.Is(err, context.Canceled) {
		t.Fatal("等待取消未生效")
	}
	type result struct {
		page M
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		page, done, err := r.Recall(ctx, opts)
		if err == nil {
			done(true)
		}
		ch <- result{page, err}
	}()
	other, finish, err := r.Recall(ctx, M{"processId": "shared", "callerId": "desktop", "query": "handofftracker", "includeThinking": false, "globalBudget": 64000})
	if err != nil || jsonText(other) != jsonText(first) {
		t.Fatal("调用方隔离失败", err)
	}
	finish(true)
	commit(true)
	next := <-ch
	if next.err != nil || truth(next.page["hasMore"]) || len(maps(next.page["regions"])) != 2 {
		t.Fatal("翻页重复或缺失", next.err)
	}
	seen := map[string]bool{}
	for _, page := range []M{first, next.page} {
		for _, item := range maps(page["regions"]) {
			seen[str(item["sourceRef"])] = true
		}
	}
	if len(seen) != 62 {
		t.Fatal("跨页出处重复")
	}
	if rows, err := r.Activity(10); err != nil || len(rows) != 3 || integer(rows[0]["hitCount"]) != 2 || len(array(rows[0]["evidence"])) != 2 {
		t.Fatal("审计记录与实际交付不一致", err)
	}
}
