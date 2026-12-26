package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// Go 的 map 遍历顺序不固定。时间戳相同的分支按导出文件中的原顺序选最后一条。
func importNodeKeys(raw []byte) []string {
	var data struct{ Mapping json.RawMessage }
	if json.Unmarshal(raw, &data) != nil {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data.Mapping))
	if _, e := d.Token(); e != nil {
		return nil
	}
	var keys []string
	var skipped json.RawMessage
	for d.More() {
		key, e := d.Token()
		if e != nil || d.Decode(&skipped) != nil {
			break
		}
		keys = append(keys, str(key))
	}
	return keys
}
func importNodeTime(node M) string {
	m := obj(node["message"])
	return collectTime(pickValue(m["inserted_at"], m["created_at"], node["inserted_at"], node["created_at"]))
}
func importNodes(c M, raw []byte, deep bool) []M {
	mapping := obj(c["mapping"])
	if len(mapping) == 0 {
		return nil
	}
	walk := func(id string, back bool) []M {
		seen := map[string]bool{}
		var chain []M
		for id != "" && !seen[id] {
			n := obj(mapping[id])
			if n == nil {
				break
			}
			if n["id"] == nil {
				n["id"] = id
			}
			seen[id] = true
			chain = append(chain, n)
			if back {
				id = str(n["parent"])
				continue
			}
			id = ""
			for _, child := range texts(n["children"]) {
				if mapping[child] != nil {
					id = child
				}
			}
		}
		if back {
			slices.Reverse(chain)
		}
		return chain
	}
	if id := str(c["current_node"]); id != "" && mapping[id] != nil {
		return walk(id, true)
	}
	keys := importNodeKeys(raw)
	parents := map[string]bool{}
	children := map[string]bool{}
	var nodes []M
	for _, id := range keys {
		n := obj(mapping[id])
		if n == nil {
			continue
		}
		if n["id"] == nil {
			n["id"] = id
		}
		nodes = append(nodes, n)
		if parent := str(n["parent"]); parent != "" && mapping[parent] != nil {
			parents[parent] = true
		}
		for _, child := range texts(n["children"]) {
			if mapping[child] != nil {
				children[child] = true
			}
		}
	}
	if !deep {
		return nodes
	}
	if len(parents) > 0 {
		for _, strict := range []bool{true, false} {
			best, stamp := "", ""
			for _, key := range keys {
				n := obj(mapping[key])
				if parents[key] || n == nil {
					continue
				}
				if strict {
					if n["message"] == nil {
						continue
					}
					hasChildren := false
					for _, child := range texts(n["children"]) {
						if mapping[child] != nil {
							hasChildren = true
							break
						}
					}
					if hasChildren {
						continue
					}
				}
				if ts := importNodeTime(n); ts >= stamp {
					stamp, best = ts, key
				}
			}
			if best != "" {
				return walk(best, true)
			}
		}
	}
	if len(children) > 0 {
		if mapping["root"] != nil {
			return walk("root", false)
		}
		for _, id := range keys {
			if !children[id] {
				return walk(id, false)
			}
		}
	}
	slices.SortStableFunc(nodes, func(a, b M) int { return strings.Compare(importNodeTime(a), importNodeTime(b)) })
	return nodes
}
func importChatTitle(messages []M, defaultTitle string) string {
	for _, m := range messages {
		if t := str(m["content"]); t != "" {
			return importPrefix(t, 60)
		}
	}
	return defaultTitle
}
func (assets *importAssets) chatGPTEntry(c M, raw []byte) (M, error) {
	var messages []M
	model := ""
	missingFiles := false
	for _, n := range importNodes(c, raw, false) {
		msg := obj(n["message"])
		role := str(obj(msg["author"])["role"])
		if role != "user" && role != "assistant" {
			continue
		}
		model = pickText(obj(msg["metadata"])["model_slug"], model)
		content := obj(msg["content"])
		var chunks []string
		var files []M
		attached := map[*zip.File]bool{}
		for _, v := range array(content["parts"]) {
			part := obj(v)
			if text := pickText(v, part["text"]); strings.TrimSpace(text) != "" {
				chunks = append(chunks, text)
				continue
			}
			if part["content_type"] != "image_asset_pointer" && str(part["asset_pointer"]) == "" {
				continue
			}
			f := assets.chatGPT(str(part["asset_pointer"]))
			if f == nil {
				missingFiles = true
				chunks = append(chunks, "[图片附件]")
				continue
			}
			if attached[f] {
				continue
			}
			item, err := assets.importAsset(f, path.Base(strings.ReplaceAll(f.Name, "\\", "/")), "", "image/png", "")
			if err != nil {
				return nil, err
			}
			files = append(files, item)
			attached[f] = true
		}
		// 文档可能只在附件元数据中引用，和正文指向同一原件时只收录一次。
		for _, a := range maps(obj(msg["metadata"])["attachments"]) {
			f := assets.chatGPT(pickText(a["id"], a["file_id"], a["asset_pointer"]))
			if f == nil {
				missingFiles = true
				continue
			}
			if attached[f] {
				continue
			}
			name := path.Base(strings.ReplaceAll(pickText(a["name"], a["filename"], f.Name), "\\", "/"))
			item, err := assets.importAsset(f, name, str(a["mime_type"]), "", "")
			if err != nil {
				return nil, err
			}
			files = append(files, item)
			attached[f] = true
		}
		if len(chunks) == 0 {
			chunks = append(chunks, str(content["text"]))
		}
		text := strings.TrimSpace(strings.Join(chunks, "\n"))
		if text == "" && len(files) == 0 {
			continue
		}
		m := collectMessage(collectID(msg["id"], n["id"], len(messages)), role, text, "", collectTime(msg["create_time"]))
		if len(files) > 0 {
			m["attachments"] = files
		}
		messages = append(messages, m)
	}
	id, link := importIdentity("chatgpt", "https://chatgpt.com/c/", c, c["id"], c["conversation_id"])
	return M{"externalId": id, "platform": "chatgpt", "missingImportFiles": missingFiles, "title": pickText(c["title"], importChatTitle(messages, "ChatGPT对话")), "url": link,
		"model": model, "createdAt": collectTime(c["create_time"]), "updatedAt": collectTime(c["update_time"]), "messages": messages}, nil
}
func importDeepSeek(c M, raw []byte, generic bool) M {
	var messages []M
	if obj(c["mapping"]) != nil {
		for _, n := range importNodes(c, raw, true) {
			m := obj(n["message"])
			ts := collectTime(m["inserted_at"])
			var request, response, thought strings.Builder
			for _, f := range maps(m["fragments"]) {
				text := str(f["content"])
				switch strings.ToUpper(str(f["type"])) {
				case "REQUEST":
					request.WriteString(text)
				case "RESPONSE":
					response.WriteString(text)
				case "THINK":
					thought.WriteString(text)
				}
			}
			id := collectID(n["id"])
			if text := strings.TrimSpace(request.String()); text != "" {
				messages = append(messages, collectMessage(id+"-req", "user", text, "", ts))
			}
			body, thinking := strings.TrimSpace(response.String()), strings.TrimSpace(thought.String())
			if body != "" || thinking != "" {
				messages = append(messages, collectMessage(id+"-res", "assistant", pickText(body, "(仅思考内容)"), thinking, ts))
			}
		}
	} else {
		for _, m := range maps(c["messages"]) {
			role := strings.ToLower(str(m["role"]))
			text := strings.TrimSpace(str(m["content"]))
			if text == "" || role != "user" && role != "assistant" {
				continue
			}
			messages = append(messages, collectMessage(collectID(m["id"], len(messages)), role, text, strings.TrimSpace(pickText(m["reasoning_content"], m["thinking"])), collectTime(pickValue(m["created_at"], m["inserted_at"]))))
		}
	}
	platform, model, fallback, base := "deepseek", "deepseek", "DeepSeek对话", "https://chat.deepseek.com/a/chat/s/"
	if generic {
		platform, model, fallback, base = "custom", "", "导入对话", ""
	}
	id, link := importIdentity(platform, base, c, c["id"], c["chat_session_id"])
	return M{"externalId": id, "platform": platform, "title": pickText(c["title"], importChatTitle(messages, fallback)),
		"url": link, "model": pickText(c["model"], model), "messages": messages,
		"createdAt": collectTime(pickValue(c["inserted_at"], c["created_at"])), "updatedAt": collectTime(pickValue(c["updated_at"], c["inserted_at"]))}
}

func (assets *importAssets) claude(c M) (M, error) {
	var messages []M
	missingFiles := false
	for j, m := range maps(c["chat_messages"]) {
		role := strings.ToLower(pickText(m["sender"], m["role"]))
		if role == "human" {
			role = "user"
		}
		if role != "user" && role != "assistant" {
			continue
		}
		var text, thinking []string
		for _, part := range maps(m["content"]) {
			switch strings.ToLower(str(part["type"])) {
			case "thinking":
				if t := strings.TrimSpace(pickText(part["thinking"], part["text"])); t != "" {
					thinking = append(thinking, t)
				}
			case "text":
				if t := strings.TrimSpace(str(part["text"])); t != "" {
					text = append(text, t)
				}
			}
		}
		body := pickText(strings.Join(text, "\n\n"), strings.TrimSpace(str(m["text"])))
		if body == "" && len(thinking) > 0 {
			body = "(仅思考内容)"
		}
		var files []M
		for _, a := range append(maps(m["attachments"]), maps(m["files"])...) {
			name := strings.TrimSpace(pickText(a["file_name"], a["filename"], a["name"]))
			if name == "" {
				continue
			}
			if assets != nil && assets.names[strings.ToLower(name)] != nil {
				f, e := assets.importAsset(assets.names[strings.ToLower(name)], name, "", str(a["file_type"]), "")
				if e != nil {
					return nil, e
				}
				files = append(files, f)
			} else {
				// 导出的文本摘录可以阅读，但不能取代已保存的原件。
				missingFiles = true
				if extracted := str(a["extracted_content"]); extracted != "" {
					file := importDataURL(name, pickText(a["file_type"], "text/plain"), []byte(extracted))
					file["extractedDigest"] = hash(extracted)
					files = append(files, file)
				}
			}
		}
		if body == "" && len(files) == 0 {
			continue
		}
		item := collectMessage(collectID(m["uuid"], m["id"], j), role, body, strings.Join(thinking, "\n\n"), collectTime(pickValue(m["created_at"], m["updated_at"])))
		if len(files) > 0 {
			item["attachments"] = files
		}
		messages = append(messages, item)
	}
	id, link := importIdentity("claude", "https://claude.ai/chat/", c, c["uuid"], c["id"])
	return M{"externalId": id, "platform": "claude", "missingImportFiles": missingFiles, "title": pickText(c["name"], c["title"], c["summary"], importChatTitle(messages, "Claude对话")),
		"url": link, "model": str(c["model"]), "messages": messages, "createdAt": collectTime(c["created_at"]), "updatedAt": collectTime(pickValue(c["updated_at"], c["created_at"]))}, nil
}
