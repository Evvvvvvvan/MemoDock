package backend

import "strings"

// 单线程导出保留消息外层，数据备份的 threads.json 则把数据库字段并入消息。
// 不能只凭 messages、role 或 parts 识别 Alma。
func almaMessage(row M, threadID string) M {
	if m := obj(row["message"]); m != nil && str(row["threadId"]) == threadID && array(m["parts"]) != nil {
		return m
	}
	if str(row["_dbId"]) != "" && row["_createdAt"] != nil && (array(row["parts"]) != nil || row["content"] != nil) {
		return row
	}
	return nil
}

func isAlmaThread(c M) bool {
	id := str(c["id"])
	if strings.TrimSpace(id) == "" || c["mapping"] != nil || c["chat_messages"] != nil || c["chat_session_id"] != nil {
		return false
	}
	for _, row := range array(c["messages"]) {
		if str(almaMessage(obj(row), id)["role"]) != "" {
			return true
		}
	}
	return false
}

func importAlma(c M) M {
	if !isAlmaThread(c) {
		return nil
	}
	var messages []M
	for i, raw := range array(c["messages"]) {
		row := obj(raw)
		m := almaMessage(row, str(c["id"]))
		role := str(m["role"])
		if role != "user" && role != "assistant" || str(row["parentToolCallId"]) != "" {
			continue
		}
		var text []string
		parts := pickValue(m["parts"], m["content"])
		if s := str(parts); s != "" {
			text = append(text, s)
		}
		for _, part := range maps(parts) {
			if part["type"] == "text" && str(part["text"]) != "" {
				text = append(text, str(part["text"]))
			}
		}
		body := strings.Join(text, "\n")
		if strings.TrimSpace(body) == "" {
			continue
		}
		id := collectID(row["_dbId"], row["id"], m["id"], i)
		ts := pickText(collectTime(row["timestamp"]), collectTime(row["_createdAt"]), collectTime(row["createdAt"]))
		messages = append(messages, collectMessage(id, role, body, "", ts))
	}
	return M{"platform": "custom", "externalId": "alma:" + str(c["id"]), "tags": []string{"Alma"}, "mergeTags": true,
		"title": pickText(c["title"], importChatTitle(messages, "Alma")), "model": str(c["model"]),
		"createdAt": collectTime(c["createdAt"]), "updatedAt": collectTime(c["updatedAt"]), "messages": messages}
}
