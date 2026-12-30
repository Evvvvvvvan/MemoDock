package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func collectDatabase(agent, path string, mtime float64) (result []M, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	db, err := OpenSourceDB(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tables := map[string]bool{}
	rows, err := db.Query("SELECT name FROM sqlite_schema WHERE type='table'")
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		tables[strings.ToLower(str(row["name"]))] = true
	}
	var chats []*collectChat
	switch agent {
	case "antigravity", "codex":
		chats, err = collectOrca(db, agent, tables)
	case "cursor":
		chats, err = collectCursor(db, path, tables)
	case "hermes":
		chats, err = collectHermes(db, path)
	default:
		chats, err = collectZCode(db, tables)
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range chats {
		if (agent == "zcode" || isOrcaJournal(agent, path)) && c.bad {
			// 单个损坏会话保留旧归档，其他完整会话仍可以进入同步队列。
			err = errLogGap
			continue
		}
		if len(c.messages) == 0 || seen[c.id] {
			continue
		}
		seen[c.id] = true
		c.agent, c.path = agent, path
		result = append(result, c.record(info, mtime))
	}
	return result, err
}

func cursorBubbleText(b M) string {
	for _, k := range []string{"text", "rawText", "content"} {
		if t := strings.TrimSpace(str(b[k])); t != "" {
			return t
		}
	}
	raw := strings.TrimSpace(str(b["richText"]))
	if raw == "" {
		return ""
	}
	var n M
	if json.Unmarshal([]byte(raw), &n) != nil {
		return raw
	}
	var output strings.Builder
	var visit func(M)
	visit = func(node M) {
		if text, ok := node["text"].(string); ok {
			output.WriteString(text)
			return
		}
		if root := obj(node["root"]); root != nil {
			visit(root)
			return
		}
		for _, v := range maps(node["children"]) {
			visit(v)
		}
	}
	visit(n)
	return strings.TrimSpace(output.String())
}

func cursorChat(row M, tabID string, lookup *Store) (*collectChat, error) {
	tab := tabID != ""
	c := &collectChat{title: pickText(row["name"], row["title"]), model: str(obj(row["modelConfig"])["modelName"]), first: collectTime(row["createdAt"]), last: collectTime(pickValue(row["lastUpdatedAt"], row["updatedAt"]))}
	c.archive = archiveMetadata(row)
	bubbles := maps(row["bubbles"])
	if tab {
		c.id = collectID(row["tabId"], row["id"], tabID)
		c.title = pickText(row["chatTitle"], row["title"])
		c.last = collectTime(pickValue(row["lastSendTime"], row["updatedAt"]))
	} else {
		id := collectID(row["composerId"], row["id"])
		if id == "" {
			return nil, nil
		}
		c.id = "composer-" + id
		if list := maps(row["conversation"]); len(list) > 0 {
			bubbles = list
		}
		if len(bubbles) == 0 && lookup != nil {
			headers := maps(row["fullConversationHeadersOnly"])
			log := obj(row["headerLog"])
			// Cursor 打开并保存会话后会把内联索引迁到分块记录，根记录中的数组随即清空。
			if count := integer(log["count"]); count > len(headers) {
				headers = nil
				chunks := integer(log["chunkCount"])
				if chunks < 1 || chunks > count {
					c.bad = true
					return c, nil
				}
				for i := 0; i < chunks; i++ {
					key := fmt.Sprintf("composerConvHeaders:%s:%06d", id, i)
					part, err := lookup.One("SELECT CAST(value AS TEXT) AS v FROM cursorDiskKV WHERE key=?", key)
					if err != nil {
						return nil, err
					}
					var items []M
					if json.Unmarshal([]byte(str(part["v"])), &items) != nil || len(items) == 0 || len(items) > count-len(headers) {
						c.bad = true
						return c, nil
					}
					headers = append(headers, items...)
				}
				if len(headers) != count {
					c.bad = true
					return c, nil
				}
			}
			for _, header := range headers {
				bubbleID := collectID(header["bubbleId"], header["id"])
				if bubbleID == "" {
					c.bad = true
					continue
				}
				b, err := lookup.One("SELECT CAST(value AS TEXT) AS v FROM cursorDiskKV WHERE key=? LIMIT 1", "bubbleId:"+id+":"+bubbleID)
				if err != nil {
					return nil, err
				}
				var item M
				if b == nil || json.Unmarshal([]byte(str(b["v"])), &item) != nil || item == nil {
					c.bad = true
					continue
				}
				item["type"] = pickValue(item["type"], header["type"])
				item["bubbleId"] = bubbleID
				bubbles = append(bubbles, item)
			}
		}
	}
	for _, b := range bubbles {
		body := cursorBubbleText(b)
		if body == "" {
			continue
		}
		role := "assistant"
		if b["type"] == float64(1) || b["type"] == "user" || b["role"] == "user" {
			role = "user"
		}
		c.model = pickText(b["modelType"], c.model)
		thinking := strings.TrimSpace(pickText(b["thinking"], obj(b["thinking"])["text"]))
		id := collectID(b["bubbleId"], b["id"], len(c.messages))
		ts := collectTime(pickValue(b["createdAt"], b["timestamp"]))
		if tab {
			id = collectID(b["id"], b["bubbleId"], len(c.messages))
			ts = collectTime(pickValue(b["timestamp"], b["createdAt"]))
			if len(c.messages) == 0 && c.first == "" {
				c.first = ts
			}
		}
		c.messages = append(c.messages, collectMessage(id, role, body, thinking, ts))
	}
	if !tab && len(c.messages) == 0 {
		if body := strings.TrimSpace(str(row["text"])); body != "" {
			c.messages = append(c.messages, collectMessage(strings.TrimPrefix(c.id, "composer-")+"-0", "user", body, "", c.first))
		}
	}
	return c, nil
}
func cursorProject(dir string) string {
	cwd := ""
	if raw, e := os.ReadFile(filepath.Join(dir, "workspace.json")); e == nil {
		var conf M
		if json.Unmarshal(raw, &conf) == nil {
			cwd = pickText(conf["folder"], conf["workspace"])
			if strings.HasPrefix(cwd, "file://") {
				if name, err := url.PathUnescape(strings.TrimPrefix(cwd, "file://")); err == nil {
					cwd = collectFilePath(name)
				} else {
					cwd = ""
				}
			}
		}
	}
	return cwd
}

func collectCursor(db *Store, path string, tables map[string]bool) ([]*collectChat, error) {
	dir := filepath.Dir(path)
	ws := filepath.Base(dir)
	cwd := cursorProject(dir)
	var chats []*collectChat
	add := func(c *collectChat) {
		if c != nil && len(c.messages) > 0 {
			c.cwd = pickText(c.cwd, cwd)
			chats = append(chats, c)
		}
	}
	if tables["itemtable"] {
		for _, k := range []string{"workbench.panel.aichat.view.aichat.chatdata", "composer.composerData", "composerData", "aiService.prompts"} {
			row, err := db.One("SELECT CAST(value AS TEXT) AS v FROM ItemTable WHERE key=?", k)
			if err != nil {
				return nil, err
			}
			if row == nil {
				continue
			}
			var value any
			if json.Unmarshal([]byte(str(row["v"])), &value) != nil {
				continue
			}
			root := obj(value)
			if k == "composer.composerData" || k == "composerData" {
				items := maps(value)
				if root != nil {
					items = maps(root["allComposers"])
					if truth(root["composerId"]) {
						items = []M{root}
					}
				}
				for _, item := range items {
					c, e := cursorChat(item, "", nil)
					if e != nil {
						return nil, e
					}
					add(c)
				}
				continue
			}
			for i, tab := range maps(root["tabs"]) {
				c, e := cursorChat(tab, fmt.Sprintf("%s-tab-%d", ws, i), nil)
				if e != nil {
					return nil, e
				}
				add(c)
			}
			if k == "aiService.prompts" && len(chats) == 0 {
				c := &collectChat{id: "cursor-prompts-" + ws}
				for i, item := range maps(value) {
					text := strings.TrimSpace(str(item["text"]))
					if text == "" {
						continue
					}
					ts := collectTime(pickValue(item["unixMs"], item["timestamp"]))
					if len(c.messages) == 0 {
						c.first = ts
					}
					c.messages = append(c.messages, collectMessage(fmt.Sprintf("prompt-%d", i), "user", text, "", ts))
				}
				add(c)
			}
		}
	}
	if tables["cursordiskkv"] {
		query := "SELECT key, CAST(value AS TEXT) AS v FROM cursorDiskKV WHERE key LIKE 'composerData:%'"
		if tables["composerheaders"] && ws == "globalStorage" {
			query = "SELECT kv.key, CAST(kv.value AS TEXT) AS v, h.workspaceId AS workspace FROM cursorDiskKV kv LEFT JOIN composerHeaders h ON h.composerId=substr(kv.key,length('composerData:')+1) WHERE kv.key LIKE 'composerData:%'"
		}
		projects := map[string]string{}
		rows, e := db.Query(query)
		if e != nil {
			return nil, e
		}
		for _, row := range rows {
			var item M
			if json.Unmarshal([]byte(str(row["v"])), &item) != nil || item == nil {
				continue
			}
			if !truth(item["composerId"]) {
				item["composerId"] = strings.TrimPrefix(str(row["key"]), "composerData:")
			}
			c, e := cursorChat(item, "", db)
			if e != nil {
				return nil, e
			}
			if workspace := str(row["workspace"]); c != nil && filepath.IsLocal(workspace) && filepath.Base(workspace) == workspace && workspace != "." {
				if _, ok := projects[workspace]; !ok {
					projects[workspace] = cursorProject(filepath.Join(filepath.Dir(dir), "workspaceStorage", workspace))
				}
				c.cwd = projects[workspace]
			}
			add(c)
		}
	}
	return chats, nil
}

func zcodeBody(raw string) (string, string) {
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") {
		var v any
		if json.Unmarshal([]byte(text), &v) == nil {
			if m := obj(v); m != nil {
				content := strings.TrimSpace(collectText(pickValue(m["content"], m["text"], m["parts"])))
				thought := strings.TrimSpace(pickText(m["thinking"], m["reasoning"], m["reasoning_content"]))
				if content != "" || thought != "" {
					return content, thought
				}
			} else {
				body, thought := collectBlocks(v)
				if len(body)+len(thought) > 0 {
					return strings.Join(body, "\n"), strings.Join(thought, "\n\n")
				}
			}
		}
	}
	return text, ""
}

// 表名、字段名均从已知候选项中选，兼容不同版本且不读取无关列。
func zcodeRows(db *Store, tables map[string]bool, names string, aliases map[string]string) ([]M, error) {
	var table string
	for _, name := range strings.Fields(names) {
		if tables[name] {
			table = name
			break
		}
	}
	if table == "" {
		return nil, nil
	}
	columns, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	available := map[string]bool{}
	for _, col := range columns {
		available[str(col["name"])] = true
	}
	var selectList []string
	order := ""
	for alias, names := range aliases {
		for _, name := range strings.Fields(names) {
			if !available[name] {
				continue
			}
			quoted := `"` + name + `"`
			if alias == "sequence" {
				order = " ORDER BY " + quoted
			} else {
				selectList = append(selectList, quoted+` AS "`+alias+`"`)
			}
			break
		}
	}
	if len(selectList) == 0 {
		return nil, nil
	}
	return db.Query("SELECT " + strings.Join(selectList, ",") + ` FROM "` + table + `"` + order)
}

func collectZCode(db *Store, tables map[string]bool) ([]*collectChat, error) {
	if tables["session"] && tables["message"] && tables["part"] {
		return collectZCodeParts(db)
	}
	if !tables["messages"] && !tables["chat_messages"] && !tables["turns"] && !tables["session_messages"] {
		return nil, errZCodeFormat
	}
	meta, err := zcodeRows(db, tables, "sessions conversations chats", map[string]string{
		"id": "id session_id conversation_id uuid", "title": "title name summary", "cwd": "cwd workspace workspace_cwd project_path directory", "model": "model model_name",
		"created": "created_at createdAt timestamp", "updated": "updated_at updatedAt last_active_at",
		"archived": "archived is_archived isArchived", "time_archived": "time_archived",
	})
	if err != nil {
		return nil, err
	}
	byID := map[string]M{}
	for _, m := range meta {
		byID[strings.TrimSpace(collectID(m["id"]))] = m
	}
	messages, err := zcodeRows(db, tables, "messages chat_messages turns session_messages", map[string]string{
		"session": "session_id conversation_id chat_id thread_id", "role": "role sender author type", "text": "content text body message parts", "thought": "thinking reasoning reasoning_content",
		"id": "id message_id uuid", "time": "created_at createdAt timestamp updated_at", "sequence": "seq sequence ordinal idx id created_at createdAt timestamp updated_at",
	})
	if err != nil {
		return nil, err
	}
	var chats []*collectChat
	index := map[string]*collectChat{}
	for _, m := range messages {
		sid := strings.TrimSpace(collectID(m["session"]))
		if sid == "" {
			continue
		}
		var role string
		switch strings.ToLower(str(m["role"])) {
		case "human", "user":
			role = "user"
		case "assistant", "model", "ai":
			role = "assistant"
		default:
			continue
		}
		text, thought := zcodeBody(str(m["text"]))
		thought = strings.TrimSpace(str(m["thought"]) + "\n\n" + thought)
		if text == "" && thought == "" {
			continue
		}
		c := index[sid]
		t := collectTime(m["time"])
		info := byID[sid]
		if c == nil {
			c = &collectChat{id: "zcode-" + sid, cwd: str(info["cwd"]), title: str(info["title"]), model: str(info["model"]), first: pickText(collectTime(info["created"]), t)}
			c.archive = archiveMetadata(info)
			index[sid] = c
			chats = append(chats, c)
		}
		c.last = pickText(collectTime(info["updated"]), t)
		c.messages = append(c.messages, collectMessage(collectID(m["id"], len(c.messages)), role, pickText(text, "(仅思考内容)"), thought, t))
	}
	return chats, nil
}
