package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestDSHTransfer(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	const stamp = "2026-12-17T14:38:21+08:00"
	row, err := s.Upsert(M{
		"platform": "codex", "externalId": "fixture", "title": "接手项目 password=hidden-title",
		"workspaceCwd": "/private/project", "url": "https://example.invalid/source", "messages": []M{
			{"role": "system", "content": "不导入系统约定"},
			{"role": "user", "content": "  提问一 🙂", "createdAt": stamp, "attachments": []M{{"filename": "不导入附件.txt"}}},
			{"role": "user", "content": "继续补充", "createdAt": stamp},
			{"role": "assistant", "content": "第一段\n  缩进", "thinking": "不导入思考", "createdAt": "时间缺失"},
			{"role": "tool", "content": "不导入工具结果"},
			{"role": "assistant", "content": "第二段 <b>原文</b>", "createdAt": "1969-01-01T00:00:00Z"},
			{"role": "user", "content": "末条无回复 token=hidden-value", "createdAt": "2026-12-17T07:00:00Z"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(row["id"]))
	if err != nil {
		t.Fatal(err)
	}
	opts := M{"id": row["id"], "syncedAt": conv["syncedAt"]}
	preview, err := s.transferInfo(opts)
	if err != nil {
		t.Fatal(err)
	}
	if preview["users"] != 3 || preview["lastUser"] != "末条无回复 〔已遮盖〕" || preview["lastReply"] != nil {
		t.Fatal("预览应遮盖敏感信息，且不能把前一轮回复接在末问后")
	}
	if preview["review"] != nil {
		t.Fatal("普通摘要不应返回全文")
	}
	page, err := s.transferInfo(M{"id": row["id"], "syncedAt": conv["syncedAt"], "reviewStart": 0})
	if lines := maps(page["review"]); err != nil || len(lines) != 5 || lines[4]["text"] != preview["lastUser"] || lines[0]["role"] != "user" {
		t.Fatal("核对正文应排除工具消息并按实际导入内容遮盖", err)
	}
	result, err := s.dshTransfer(opts)
	if err != nil {
		t.Fatal(err)
	}
	if result["count"] != 5 || result["turns"] != 2 || result["masked"] != 1 {
		t.Fatal("原始正文数、合并轮次或凭据遮盖数有误")
	}
	if preview["count"] != result["count"] || preview["turns"] != result["turns"] || preview["masked"] != result["masked"] ||
		preview["merged"] != 2 || preview["unanswered"] != true {
		t.Fatal("预审与实际导入包中的合并轮次或末尾提问不一致")
	}
	data, ok := result["data"].([]byte)
	if !ok {
		t.Fatal("桌面传输需要原始 ZIP 字节")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 3 {
		t.Fatal("导入包不是三项 ZIP", err)
	}
	read := func(index int, name string, out any) {
		t.Helper()
		if z.File[index].Name != name {
			t.Fatalf("条目路径不符：%s", z.File[index].Name)
		}
		file, err := z.File[index].Open()
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		raw, err := io.ReadAll(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, excluded := range []string{"hidden-", "不导入", "/private/project", "example.invalid", str(conv["id"])} {
			if bytes.Contains(raw, []byte(excluded)) {
				t.Fatalf("%s 包含正文范围外的信息", name)
			}
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	var manifest, session M
	var index []M
	read(0, "manifest.json", &manifest)
	read(1, "chat_session_index.json", &index)
	if integer(manifest["export_format_version"]) != 3 || len(index) != 1 ||
		index[0]["inserted_at"] != "2026-12-17T06:38:21.000Z" || index[0]["updated_at"] != "2026-12-17T07:00:00.000Z" {
		t.Fatal("官网格式版本、会话数量或时间不符")
	}
	id := str(index[0]["id"])
	if !threadUUID.MatchString(id) || result["filename"] != "deepseek_data-"+id[:8]+".zip" {
		t.Fatal("文件名应独立于原始会话标题和路径")
	}
	read(2, "chat_sessions/"+id+".json", &session)
	msgs := maps(session["messages"])
	if session["id"] != id || session["inserted_at"] != index[0]["inserted_at"] || len(msgs) != 3 ||
		integer(session["current_message_id"]) != 3 || !strings.Contains(str(session["title"]), "接手项目") {
		t.Fatal("会话索引与正文不对应")
	}
	for i, want := range []struct{ role, fragment, text string }{
		{"USER", "REQUEST", "  提问一 🙂\n\n继续补充"},
		{"ASSISTANT", "RESPONSE", "第一段\n  缩进\n\n第二段 <b>原文</b>"},
		{"USER", "REQUEST", "末条无回复 〔已遮盖〕"},
	} {
		msg := msgs[i]
		fragments := maps(msg["fragments"])
		parent, exists := msg["parent_id"]
		if !exists || i == 0 && parent != nil || i > 0 && integer(parent) != i || integer(msg["id"]) != i+1 ||
			msg["role"] != want.role || msg["status"] != "FINISHED" || collectTime(msg["inserted_at"]) < str(index[0]["inserted_at"]) ||
			len(fragments) != 1 || fragments[0]["type"] != want.fragment || fragments[0]["content"] != want.text {
			t.Fatalf("第 %d 条转换后丢失消息链、时间或原文", i+1)
		}
	}
	if _, err := s.dshTransfer(M{"id": row["id"], "syncedAt": "stale"}); err == nil {
		t.Fatal("原文版本变化后仍生成了导入包")
	}
}

func TestDSHTransferRejectsMissingQuestion(t *testing.T) {
	s := &service{Store: newStoreFixture(t)}
	row, err := s.Upsert(M{"platform": "codex", "externalId": "missing", "messages": []M{
		{"role": "assistant", "content": "没有对应的用户提问"},
		{"role": "user", "content": "后续问题"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := s.Conversation(str(row["id"]))
	if err != nil {
		t.Fatal(err)
	}
	if result, err := s.dshTransfer(M{"id": row["id"], "syncedAt": conv["syncedAt"]}); err == nil || result != nil {
		t.Fatal("不能静默丢弃开头的助手正文或虚构提问")
	}
	opts := M{"id": row["id"], "syncedAt": conv["syncedAt"]}
	info, err := s.transferInfo(opts)
	if err != nil || info["intro"] != 1 || info["count"] != 1 || info["users"] != 1 || info["lastUser"] != "后续问题" {
		t.Fatal("未提示开场引用", err)
	}
	opts["quoteIntro"] = true
	source, err := s.transferSource(opts)
	if err != nil || len(source.lines) != 1 || source.lines[0].role != "user" ||
		source.lines[0].text != "【助手开场回复 · 引用】\n> 没有对应的用户提问\n\n【用户首问】\n后续问题" {
		t.Fatal("没有保留原始提问和助手开场引用", err)
	}
}
