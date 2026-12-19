package backend

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRelayCrossToolAudit(t *testing.T) {
	ctx := context.Background()
	s := newStoreFixture(t)
	r := NewMemory(s)
	root := t.TempDir()
	project := filepath.Join(root, "a", "test")
	write := func(platform, root, body string) string {
		res, err := s.Upsert(M{"platform": platform, "workspaceCwd": root, "externalId": platform, "title": "项目接力", "messages": []M{{"role": "user", "content": body, "thinking": "不应展示"}}})
		if err != nil {
			t.Fatal(err)
		}
		return str(res["id"])
	}
	write("antigravity", project+"/", "开启配对时也保护 HTTP MCP，保留 Stdio")
	id := write("codex", project, "先检查 /tmp/data，再验证 https://example.invalid 。")
	write("chatgpt", filepath.Join(root, "b", "test"), "同名项目不能混入")
	load := func(req M) M {
		req["project"] = project
		b, err := r.Relay(ctx, req, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := load(M{"type": "read"})
	if len(maps(b["entries"])) != 2 || len(texts(b["recent"])) != 2 {
		t.Fatal("项目隔离或跨工具接力失败")
	}
	var rule, step M
	for _, e := range maps(b["entries"]) {
		if e["thinking"] != nil || e["files"] != nil {
			t.Fatal("展示字段泄漏")
		}
		if e["conversationId"] == id {
			step = e
		} else {
			rule = e
		}
	}
	if obj(rule["suggestion"])["kind"] != "rule" || obj(step["suggestion"])["kind"] != "skill" {
		t.Fatal("自动提炼分类失败")
	}
	v, err := r.Native(M{"type": "compose", "project": project, "stamps": b["recent"], "goal": "继续"})
	if err != nil {
		t.Fatal(err)
	}
	prompt := str(obj(v)["value"])
	for _, s := range []string{"不应展示", "/tmp", "example.invalid", "同名项目"} {
		if strings.Contains(prompt, s) {
			t.Fatal("交接稿脱敏失败")
		}
	}
	if !strings.Contains(prompt, "Stdio") || !strings.Contains(prompt, "先检查") {
		t.Fatal("丢失接力依据")
	}
	proposal, err := r.ProposeProjectMemory(M{"project": project, "conversationId": id, "seq": 0, "summary": "先检查，再验证", "kind": "skill"})
	if err != nil {
		t.Fatal(err)
	}
	mem := func() []M {
		res, err := r.ReadProjectMemory(ctx, M{"project": project})
		if err != nil {
			t.Fatal(err)
		}
		return maps(res["memories"])
	}
	if len(mem()) != 0 {
		t.Fatal("未经审核已可读")
	}
	if _, err = r.Relay(ctx, M{"type": "review", "project": project, "ids": []string{str(proposal["id"]), "invalid"}, "approve": true}, nil); err == nil || len(mem()) != 0 {
		t.Fatal("审核未原子回滚")
	}
	load(M{"type": "review", "ids": []string{str(proposal["id"])}, "approve": true})
	load(M{"type": "confirmRules", "rules": []M{{"id": rule["id"], "stamp": rule["stamp"], "summary": obj(rule["suggestion"])["summary"]}}})
	saved := load(M{"type": "save", "refs": []M{rule, step}, "goal": "继续"})
	if len(mem()) != 2 || len(maps(saved["saved"])) != 2 {
		t.Fatal("无法恢复接力")
	}
	for _, e := range maps(saved["entries"]) {
		if truth(e["fresh"]) {
			t.Fatal("增量进度未保存")
		}
	}
	if err = s.Exec("UPDATE messages SET content=? WHERE id=?", "原文已变化", step["id"]); err != nil {
		t.Fatal(err)
	}
	if integer(load(M{"type": "read"})["invalid"]) != 1 || len(mem()) != 1 {
		t.Fatal("已变化的原文仍然生效")
	}
	if _, err := r.Native(M{"type": "compose", "project": project, "stamps": b["recent"]}); err == nil {
		t.Fatal("过时的引用仍可导出")
	}
	r.Reset()
	if _, err := r.Native(M{"type": "recent", "project": project, "stamps": []string{str(rule["stamp"])}}); err == nil {
		t.Fatal("重置后仍有缓存")
	}
}

func TestRelayRecoveredDraftFiles(t *testing.T) {
	store := newStoreFixture(t)
	memory := NewMemory(store)
	project := t.TempDir()
	var files []string
	for i, name := range []string{"old.pdf", "new.pdf"} {
		_, err := store.Upsert(M{"platform": "codex", "workspaceCwd": project, "externalId": "project", "title": "项目接力", "messages": []M{
			{"role": "user", "content": "请核对 " + name, "attachments": []M{{"filename": name, "mimeType": "application/pdf"}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		board, err := memory.Relay(t.Context(), M{"type": "read", "project": project}, nil)
		if err != nil {
			t.Fatal(err)
		}
		req := M{"type": "compose", "project": project, "stamps": board["recent"]}
		if i > 0 {
			req["draft"], req["draftFiles"] = "请比对 old.pdf 和 new.pdf", files
		}
		out, err := memory.Native(req)
		if err != nil {
			t.Fatal(err)
		}
		files = texts(obj(out)["draftFiles"])
		value := str(obj(out)["value"])
		if len(files) != i+1 || strings.Contains(value, ".pdf") || strings.Count(value, "〔附件〕") != i+1 {
			t.Fatal("原文更新后手写稿应同时遮盖新旧附件名", value)
		}
	}
}

func TestRelayMemoryEvidence(t *testing.T) {
	for _, v := range [][3]string{
		{"自动导入共多少个文件？", "上一个文件自动导入成功", "自动导入文件总数为14个"},
		{"缓存预览能存多少兆？", "预览缓存支持80张图片", "预览缓存最多使用16MiB"},
		{"导入支持哪些非UTF-8编码？", "导入仅支持UTF-8编码", "导入支持UTF-8和GBK编码"},
		{"默认选哪个按钮？", "打开弹窗显示按钮", "默认选取消按钮"},
	} {
		out := rankMemory([]memoryDoc{{text: v[1]}, {text: v[2]}}, v[0], []float64{.85, .7})
		if len(out) != 1 || out[0].text != v[2] {
			t.Errorf("缺少原文证据 %s", v[0])
		}
	}
	if n := len(rankMemory([]memoryDoc{{text: "图片缓存命中耗时2ms"}}, "图片缓存占用多少MB？", []float64{.85})); n != 0 {
		t.Error("同主题不同单位被误认为证据")
	}
	if memorySafe("请继续处理。"+strings.Repeat("a", 1024), "", nil) != "" || memorySafe("请继续处理。口令：占位符", "", nil) != "" {
		t.Fatal("编码数据或凭据不应自动提炼")
	}
}

func TestMemoryCompatibilityCharacters(t *testing.T) {
	if v := memoryNorm("ＨＴＴＰ　ＭＣＰ，中文。"); v != "http mcp,中文。" {
		t.Fatal(v)
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("当前平台未接入系统 NFKC 归一化")
	}
	if v := memoryNorm("接口 ① 速度 ４㎳  ﬃ e\u0301"); v != "接口 1 速度 4ms ffi é" {
		t.Fatal(v)
	}
	docs := []memoryDoc{{text: "队列阻塞两秒"}, {text: "图片缓存命中耗时２㎳"}}
	if got := rankMemory(docs, "图片缓存命中耗时多少毫秒？", nil); len(got) != 1 || got[0].text != docs[1].text {
		t.Fatal("兼容单位未参与量值核对")
	}
}
