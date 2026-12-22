package backend

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexImportTranscript(t *testing.T) {
	const secret = "unit-test-example"
	conv := M{"id": "ag", "messages": []M{
		{"role": "system", "content": "不带入系统约定"},
		{"role": "user", "content": "第一问", "attachments": []M{{"localPath": "/private/foo"}}},
		{"role": "assistant", "content": "答复一", "thinking": "不带入思考"},
		{"role": "assistant", "content": "答复二"},
		{"role": "user", "content": "password=" + secret},
		{"role": "user", "content": "末条", "createdAt": "2026-12-17T07:35:06Z"},
	}}
	source, err := codexTranscript(conv, false)
	lines, origin, n := source.lines, source.origin, source.masked
	if err != nil || n != 1 || len(lines) != 5 || !strings.HasSuffix(origin, "-5") {
		t.Fatal("导入范围、来源或遮盖不正确", err)
	}
	var buf bytes.Buffer
	parent := importUUID()
	if err = writeRollout(&buf, parent, origin, "/project", lines); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	for _, hidden := range []string{secret, "/private/foo", "不带入", "turn/start", "function_call"} {
		if strings.Contains(raw, hidden) {
			t.Fatal("导入了范围以外的数据")
		}
	}
	var visible []M
	for _, row := range strings.Split(strings.TrimSpace(raw), "\n") {
		var e M
		if err := json.Unmarshal([]byte(row), &e); err != nil {
			t.Fatal(err)
		}
		p := obj(e["payload"])
		switch p["type"] {
		case "user_message":
			visible = append(visible, M{"type": "userMessage", "content": []M{{"type": "text", "text": p["message"]}}})
		case "agent_message":
			visible = append(visible, M{"type": "agentMessage", "text": p["message"]})
		}
	}
	thread := M{"turns": []M{{"items": visible}}}
	if !matchesHistory(thread, lines, false) || matchesHistory(thread, lines[:4], false) || !matchesHistory(thread, lines[:4], true) {
		t.Fatal("新会话要求全部相符，已有会话允许后续对话")
	}
	visible[1]["text"] = "已改变"
	if matchesHistory(thread, lines, true) {
		t.Fatal("不能打开已改变来源的记录")
	}
	// Codex 本机转换后，首行是新会话，第二行是继承的会话元数据。
	child := importUUID()
	meta := M{"id": child, "session_id": child, "originator": origin, "forked_from_id": parent, "cwd": "/project"}
	history := jsonText(M{"type": "session_meta", "payload": meta}) + "\n" + raw
	c := collectChat{agent: "codex"}
	c.codex([]byte(history))
	if c.id != child || len(c.messages) != 0 {
		t.Fatal("接力副本重复采集或归属错误")
	}
	history += jsonText(M{"type": "response_item", "payload": M{"type": "message", "role": "user", "content": []M{{"type": "input_text", "text": "新问题"}}}})
	c = collectChat{agent: "codex"}
	c.codex([]byte(history))
	if c.id != child || len(c.messages) != 1 || c.messages[0]["content"] != "新问题" {
		t.Fatal("续聊中的新内容必须正常归档")
	}
	var compact []string
	for _, line := range strings.Split(history, "\n") {
		var row M
		if json.Unmarshal([]byte(line), &row) == nil && row["type"] != "event_msg" {
			compact = append(compact, line)
		}
	}
	c = collectChat{agent: "codex"}
	c.codex([]byte(strings.Join(compact, "\n")))
	if c.id != child || len(c.messages) != 1 || c.messages[0]["content"] != "新问题" {
		t.Fatal("仅保留正文的接力历史应跳过已导入部分，保留新消息")
	}
	if _, e := codexTranscript(M{"messages": []M{{"role": "assistant", "content": "缺少提问"}}}, true); e == nil {
		t.Fatal("无法还原首轮时不能虚构用户输入")
	}
}
