package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeTransfer(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	cwd := t.TempDir()
	const question = "第一问\n  保留缩进 <abc> & \"引号\""
	src, err := s.Upsert(M{"platform": "antigravity", "externalId": "original", "workspaceCwd": "/excluded", "messages": []M{
		{"role": "system", "content": "排除系统消息"},
		{"role": "user", "content": question, "createdAt": "2026-12-17T03:04:05Z", "attachments": []M{{"filename": "排除.txt", "mimeType": "text/plain"}}},
		{"role": "user", "content": "password=mock-secret"},
		{"role": "assistant", "content": "答复一", "thinking": "排除思考"},
		{"role": "tool", "content": "排除工具"},
		{"role": "assistant", "content": "答复二"},
		{"role": "user", "content": "继续"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(src["id"]))
	if err != nil {
		t.Fatal(err)
	}
	opts := M{"id": src["id"], "syncedAt": conv["syncedAt"], "cwd": cwd}
	out, err := s.claudeTransfer(opts)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := out["data"].([]byte)
	session := strings.TrimSuffix(str(out["filename"]), ".jsonl")
	if !ok || !threadUUID.MatchString(session) || out["filename"] != session+".jsonl" || out["count"] != 5 || out["masked"] != 1 {
		t.Fatal("会话文件名、格式、条数或遮盖数量错误")
	}
	for _, excluded := range []string{"排除", "/excluded", "mock-secret", "\"model\"", "\"usage\"", "\"tool_use\""} {
		if bytes.Contains(data, []byte(excluded)) {
			t.Fatal("写入了正文之外的信息")
		}
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(rows) != 5 {
		t.Fatal("同角色连续消息被合并或末尾问题丢失")
	}
	var parent any
	seen := map[string]bool{}
	for i, body := range []string{question, "〔已遮盖〕", "答复一", "答复二", "继续"} {
		var row M
		if err := json.Unmarshal(rows[i], &row); err != nil {
			t.Fatal(err)
		}
		id := str(row["uuid"])
		if !threadUUID.MatchString(id) || seen[id] || row["parentUuid"] != parent || row["sessionId"] != session || row["isSidechain"] != false || row["cwd"] != cwd {
			t.Fatal("会话节点链或目录不符", i)
		}
		if i == 0 && row["timestamp"] != "2026-12-17T03:04:05.000Z" {
			t.Fatal("原始时间未保留")
		}
		msg := obj(row["message"])
		if i == 2 || i == 3 {
			parts := maps(msg["content"])
			if row["type"] != "assistant" || msg["role"] != "assistant" || msg["id"] != id || len(parts) != 1 || parts[0]["type"] != "text" || parts[0]["text"] != body {
				t.Fatal("助手文本块不符", i)
			}
		} else if row["type"] != "user" || msg["role"] != "user" || msg["content"] != body {
			t.Fatal("用户正文不符", i)
		}
		parent, seen[id] = id, true
	}
	if files, err := os.ReadDir(cwd); err != nil || len(files) != 0 {
		t.Fatal("不应在项目目录写入文件", err)
	}
	for _, path := range []string{"", ".", filepath.Join(cwd, "missing"), filepath.Join(s.Dir, "memodock.db")} {
		if _, err := s.claudeTransfer(M{"id": src["id"], "syncedAt": conv["syncedAt"], "cwd": path}); err == nil {
			t.Fatal("无效目录未拦截")
		}
	}
	opts["syncedAt"] = "stale"
	if _, err := s.claudeTransfer(opts); err == nil {
		t.Fatal("原文已变化时不应生成文件")
	}
}

func TestClaudeTransferRejectsPartialReadback(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	src, err := s.Upsert(M{"platform": "codex", "externalId": "hidden", "messages": []M{
		{"role": "user", "content": "提问<system-reminder>隐藏</system-reminder>"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(src["id"]))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.claudeTransfer(M{"id": src["id"], "syncedAt": conv["syncedAt"], "cwd": t.TempDir()})
	if out != nil || err == nil || !strings.Contains(err.Error(), "回读") {
		t.Fatal("回读过滤部分正文时必须提示改用续聊稿", err)
	}
}
