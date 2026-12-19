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
