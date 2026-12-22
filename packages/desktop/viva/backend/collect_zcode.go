package backend

import (
	"encoding/json"
	"errors"
	"strings"
)

var errZCodeFormat = errors.New("无法识别ZCode会话表结构，请检查客户端版本")

// ZCode 4将角色和正文分别保存在message和part，顺序由各自的sequence决定。
// 同一会话的所有文本片段还原成一条消息，工具参数和系统生成的上下文不作为用户发言。
func collectZCodeParts(db *Store) ([]*collectChat, error) {
	sessions, err := sessionColumns(db, "session", "id", "title", "directory", "time_created", "time_updated")
	if err != nil {
		return nil, errZCodeFormat
	}
	messages, err := sessionColumns(db, "message", "id", "session_id", "time_created", "data")
	if err != nil {
		return nil, errZCodeFormat
	}
	parts, err := sessionColumns(db, "part", "id", "session_id", "message_id", "data")
	if err != nil {
		return nil, errZCodeFormat
	}
	where := ` WHERE CASE WHEN json_valid(p.data) THEN json_extract(p.data,'$.type') IN ('text','reasoning','thinking') ELSE 1 END`
	if sessions["time_deleted"] {
		where += " AND (s.time_deleted IS NULL OR s.time_deleted=0)"
	}
	order := " ORDER BY s.id,"
	if messages["sequence"] {
		order += "m.sequence,"
	}
	order += "m.time_created,m.id,"
	if parts["sequence"] {
		order += "p.sequence,"
	}
	if parts["time_created"] {
		order += "p.time_created,"
	}
	rows, err := db.Query(`SELECT s.id AS sid,s.title,s.directory,s.time_created AS created,s.time_updated AS updated,
		m.id AS mid,m.time_created AS stamp,m.data AS message,p.data AS part
		FROM session s JOIN message m ON m.session_id=s.id
		JOIN part p ON p.session_id=s.id AND p.message_id=m.id` + where + order + "p.id")
	if err != nil {
		return nil, err
	}
	var chats []*collectChat
	var c *collectChat
	for i := 0; i < len(rows); {
		row := rows[i]
		sid, mid := str(row["sid"]), str(row["mid"])
		if sid == "" || mid == "" {
			return nil, errZCodeFormat
		}
		if c == nil || c.id != "zcode-"+sid {
			c = &collectChat{id: "zcode-" + sid, title: str(row["title"]), cwd: str(row["directory"]),
				first: collectTime(row["created"]), last: collectTime(row["updated"])}
			chats = append(chats, c)
		}
		var msg M
		if json.Unmarshal([]byte(str(row["message"])), &msg) != nil || msg == nil {
			c.bad = true
		}
		var body, thinking []string
		for i < len(rows) && rows[i]["sid"] == sid && rows[i]["mid"] == mid {
			var part M
			err := json.Unmarshal([]byte(str(rows[i]["part"])), &part)
			i++
			if err != nil || part == nil {
				c.bad = true
				continue
			}
			if part["synthetic"] == true || part["ignored"] == true || strings.TrimSpace(str(part["text"])) == "" {
				continue
			}
			switch part["type"] {
			case "text":
				body = append(body, str(part["text"]))
			case "reasoning", "thinking":
				thinking = append(thinking, str(part["text"]))
			}
		}
		role := str(msg["role"])
		if role != "user" && role != "assistant" || len(body)+len(thinking) == 0 {
			continue
		}
		c.model = pickText(msg["modelID"], obj(msg["model"])["modelID"], c.model)
		c.messages = append(c.messages, collectMessage(mid, role, pickText(strings.Join(body, "\n"), "(仅思考内容)"),
			strings.Join(thinking, "\n\n"), collectTime(row["stamp"])))
	}
	return chats, nil
}

// 一个数据库共用一个修改时间。只比较实际会展示的会话和消息字段，避免另一个会话的写入使续聊稿失效。
func (s *Store) sameZCodeHistory(in M) (bool, error) {
	id := StableID("zcode", str(in["externalId"]))
	rows := maps(in["messages"])
	found, err := s.One(`SELECT id FROM conversations WHERE id=? AND source_path=? AND title=?
		AND workspace_cwd=? AND model=? AND message_count=?`, id, in["sourcePath"], in["title"], in["workspaceCwd"], in["model"], len(rows))
	if err != nil || found == nil {
		return false, err
	}
	old, err := s.Query(`SELECT external_id,role,content,thinking,created_at FROM messages WHERE conversation_id=? ORDER BY seq`, id)
	if err != nil || len(old) != len(rows) {
		return false, err
	}
	for i, row := range rows {
		prev := old[i]
		if prev["external_id"] != row["externalId"] || prev["role"] != row["role"] || prev["content"] != row["content"] ||
			str(prev["thinking"]) != str(row["thinking"]) || row["createdAt"] != nil && prev["created_at"] != row["createdAt"] {
			return false, nil
		}
	}
	return true, nil
}
