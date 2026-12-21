package backend

import "strings"

// Pi 和 omp 共用 session/message 结构。omp 还会在会话头前写入标题，
// 并在同目录存放变更日志；不能把工具回执或旁路日志当作对话。
func (c *collectChat) piSession(data []byte) {
	started := false
	c.lines(data, func(row M, n int) {
		switch row["type"] {
		case "title", "title_change", "session_info":
			c.title = pickText(row["title"], row["name"], c.title)
		case "session":
			started = true
			c.id = collectID(row["id"], c.id)
			c.cwd = str(row["cwd"])
			c.stamp(collectTime(row["timestamp"]))
		case "model_change":
			c.model = pickText(row["modelId"], c.model)
		case "message":
			m := obj(row["message"])
			role := str(m["role"])
			if !started || (role != "user" && role != "assistant") {
				return
			}
			body, thought := collectBlocks(m["content"])
			if len(body) == 0 && len(thought) == 0 {
				return
			}
			ts := pickText(collectTime(row["timestamp"]), collectTime(m["timestamp"]))
			c.stamp(ts)
			c.model = pickText(m["model"], c.model)
			c.messages = append(c.messages, collectMessage(collectID(row["id"], n), role,
				strings.Join(body, "\n"), strings.Join(thought, "\n"), ts))
		}
	})
}
