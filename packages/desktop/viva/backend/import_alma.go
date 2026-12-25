package backend

import "strings"

// 单线程导出保留消息外层，数据备份的 threads.json 则把数据库字段并入消息。
// 识别结构时先不判断归属，避免整批错线程的扁平行回退到普通 JSON 导入。
func almaRow(row M) M {
	if m := obj(row["message"]); m != nil && str(row["threadId"]) != "" && array(m["parts"]) != nil {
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
		if str(almaRow(obj(row))["role"]) != "" {
			return true
		}
	}
	return false
}

func almaBody(m M) string {
	// 只有缺少 parts 或空数组才允许回退，工具和推理块的 content 不是正文。
	parts := m["parts"]
	if list := array(parts); parts == nil || list != nil && len(list) == 0 {
		parts = m["content"]
		if s, ok := parts.(string); ok {
			return s
		}
	}
	var text []string
	for _, part := range maps(parts) {
		if part["type"] == "text" && str(part["text"]) != "" {
			text = append(text, str(part["text"]))
		}
	}
	return strings.Join(text, "\n")
}

func importAlma(c M) M {
	if !isAlmaThread(c) {
		return nil
	}
	var messages []M
	for i, raw := range array(c["messages"]) {
		row := obj(raw)
		if threadID, ok := row["threadId"]; ok && threadID != c["id"] {
			continue
		}
		m := almaRow(row)
		if threadID, ok := m["threadId"]; ok && threadID != c["id"] {
			continue
		}
		role := str(m["role"])
		if role != "user" && role != "assistant" || truth(row["parentToolCallId"]) || truth(m["parentToolCallId"]) {
			continue
		}
		body := almaBody(m)
		if strings.TrimSpace(body) == "" {
			continue
		}
		id := collectID(row["_dbId"], row["id"], m["id"], i)
		ts := pickText(collectTime(row["timestamp"]), collectTime(row["_createdAt"]), collectTime(row["createdAt"]))
		messages = append(messages, collectMessage(id, role, body, "", ts))
	}
	return M{"platform": "custom", "externalId": "alma:" + str(c["id"]), "importOrigin": trustedImportOrigin("alma"),
		"tags": []string{"Alma"}, "mergeTags": true,
		"title": pickText(c["title"], importChatTitle(messages, "Alma")), "model": str(c["model"]),
		"createdAt": collectTime(c["createdAt"]), "updatedAt": collectTime(c["updatedAt"]), "messages": messages}
}

// 不能仅比较条数：新增消息可能掩盖旧回复的丢失。允许插入新消息和续写旧正文。
func almaHistoryComplete(old, next []M) bool {
	matched := 0
	for _, msg := range next {
		if matched == len(old) {
			break
		}
		prev := old[matched]
		if msg["externalId"] == prev["externalId"] && msg["role"] == prev["role"] &&
			strings.HasPrefix(str(msg["content"]), str(prev["content"])) {
			matched++
		}
	}
	return matched == len(old)
}
