package backend

import (
	"strings"
	"testing"
)

func TestDraftLanguagePreservesConversation(t *testing.T) {
	c := M{"platform": "codex", "title": "同步", "workspaceCwd": "/private/project", "url": "https://example.org/",
		"messages": []M{{"role": "user", "content": "全选"}, {"role": "assistant", "content": "导入会话"}}}
	for _, english := range []bool{true, false} {
		out := continuation(c, M{"english": english, "hideSource": true, "userGoal": "确认原文"})
		text := str(out["prompt"])
		if strings.Contains(text, "Earlier messages") != english || strings.Contains(text, "历史对话摘录") == english ||
			strings.Contains(text, "/private/project") || strings.Contains(text, "example.org") || !strings.Contains(text, "同步") ||
			!strings.Contains(text, "全选") || !strings.Contains(text, "导入会话") || !strings.Contains(text, "确认原文") {
			t.Fatal("切换界面语言时只能翻译提示模板，不能改动对话、用户目标或隐私设置")
		}
	}
}

func TestProjectHandoffLanguage(t *testing.T) {
	const text = "用户 · 已决定 · [Decision]"
	entries := []M{
		{"stamp": "a", "kind": "decision", "role": "user", "seq": 2, "content": text, "source": M{"platform": "codex"}},
		{"stamp": "b", "kind": "pending", "role": "assistant", "seq": 3, "content": "Check the map.", "source": M{"platform": "hermes"}},
	}
	for _, english := range []bool{false, true} {
		req := M{"type": "compose", "english": english, "goal": "Atlas", "privacy": M{"sources": true}}
		out := composeMemory("/Projects/Atlas", entries, req)
		v := str(out["value"])
		want := []string{"项目接力 · Atlas", "待验证的内容还需核实", "【已决定】", "【待验证】", "Codex · 用户", "第3条", "Hermes · 助手"}
		if english {
			want = []string{"Project handoff · Atlas", "check any unverified details", "[Decision]", "[To verify]", "Codex · User", "#3", "Hermes · Assistant"}
		}
		for _, label := range append(want, text, "Check the map.") {
			if !strings.Contains(v, label) {
				t.Fatalf("交接说明或原文缺失 %q", label)
			}
		}
		if v != strings.Join(texts(out["lines"]), "\n") || len(out["origins"].(map[int]string)) != 2 {
			t.Fatal("复制稿与预览或原文定位不符")
		}
		req["draft"] = text
		if got := composeMemory("/Projects/Atlas", entries, req); got["value"] != text {
			t.Fatal("界面语言不能改写手写稿")
		}
	}
}

func TestDraftMasksBeforeClipping(t *testing.T) {
	body := "问题 password=" + strings.Repeat("dummy", 950) + " 结尾"
	c := M{"title": "token=demo-title", "platform": "custom", "url": "https://invalid.example/?token=demo-url", "messages": []M{{"role": "user", "content": body}}}
	for _, english := range []bool{true, false} {
		d := continuation(c, M{"english": english, "userGoal": "密码：demo-goal"})
		message := str(d["prompt"])
		if d["masked"] != 4 || d["truncated"] != 0 || strings.Contains(message, "demo-") || strings.Contains(message, "dummy") || !strings.Contains(message, "问题 〔已遮盖〕 结尾") {
			t.Fatal("续聊稿应在截断前按字段遮盖，且不能遗漏标题、目标或链接")
		}
		if maps(c["messages"])[0]["content"] != body {
			t.Fatal("不能改动归档原文")
		}
	}
}

func TestDraftSourceBoundaries(t *testing.T) {
	c := M{"title": "Atlas\n\n标题", "updatedAt": "2026-12-01", "workspaceCwd": "/project/private", "url": "https://example.test/?token=demo-url",
		"messages": []M{{"role": "user", "content": "- **Project** body text\n- **原始链接**：示例"}}}
	for _, english := range []bool{true, false} {
		show := continuation(c, M{"english": english})
		hide := continuation(c, M{"english": english, "hideSource": true})
		header, private := str(show["sourceHeader"]), str(show["privateHeader"])
		if !strings.HasPrefix(str(show["prompt"]), header) || !strings.Contains(header, "/project/private") || strings.Contains(header, "demo-url") ||
			private+strings.TrimPrefix(str(show["prompt"]), header) != str(hide["prompt"]) || hide["sourceHeader"] != nil {
			t.Fatal("两种语言都应只替换来源页眉，不应通过额外字段泄漏隐藏的来源")
		}
	}
}
