package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// DSH 的官网导入器读取 v3 ZIP，每个 USER 只接收紧随其后的一条 ASSISTANT。
// 按原顺序合并同角色的连续正文，末尾没有回答时保留提问，不补造回复。
func (s *service) dshTransfer(opts M) (M, error) {
	source, err := s.transferSource(opts)
	if err != nil {
		return nil, err
	}
	conv, lines := source.conv, source.lines
	const epoch = "1970-01-01T00:00:00.000Z"
	created := max(epoch, pickText(lines[0].stamp, collectTime(conv["createdAt"]), collectTime(conv["syncedAt"]), now()))
	updated := max(created, collectTime(conv["updatedAt"]))
	stamp := created
	var messages []M
	var parent any
	turns := 0
	for i := 0; i < len(lines); {
		role, kind := "ASSISTANT", "RESPONSE"
		if lines[i].role == "user" {
			role, kind = "USER", "REQUEST"
			turns++
		}
		stamp = max(stamp, lines[i].stamp)
		var parts []string
		j := i
		for j < len(lines) && lines[j].role == lines[i].role {
			parts = append(parts, lines[j].text)
			updated = max(updated, lines[j].stamp)
			j++
		}
		id := len(messages) + 1
		messages = append(messages, M{
			"id": id, "parent_id": parent, "role": role, "status": "FINISHED", "inserted_at": stamp,
			"fragments": []M{{"type": kind, "content": strings.Join(parts, "\n\n")}},
		})
		parent = id
		i = j
	}
	title, _ := maskSecrets(str(conv["title"]))
	title = "接力 · " + platformName(str(conv["platform"])) + " · " + collectTitle(title, "对话")
	id := importUUID()
	entries := []struct {
		name string
		data any
	}{
		{"manifest.json", M{"export_format_version": 3}},
		{"chat_session_index.json", []M{{"id": id, "inserted_at": created, "updated_at": updated}}},
		{"chat_sessions/" + id + ".json", M{
			"id": id, "title": title, "inserted_at": created, "current_message_id": len(messages), "messages": messages,
		}},
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, entry := range entries {
		raw, err := json.Marshal(entry.data)
		if err != nil {
			return nil, err
		}
		if len(raw) > 256<<20 {
			return nil, errors.New("会话超过 DeepSeek Harness 的 256 MiB 单文件导入上限，请使用续聊稿")
		}
		w, err := archive.Create(entry.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(raw); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return M{"filename": "deepseek_data-" + id[:8] + ".zip", "data": buf.Bytes(), "count": len(lines), "turns": turns, "masked": source.masked}, nil
}
