package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const orcaJournal = "agent-session-domain.db"

var orcaSlot = regexp.MustCompile("^[0-9a-f]{32}$")

func isOrcaJournal(agent, path string) bool {
	return (agent == "codex" || agent == "antigravity") && filepath.Base(path) == orcaJournal
}

// 同一个Orca库可包含不同平台。单独同步一个平台不能让另一个平台误用缓存。
func collectCacheKey(agent, path string) string {
	if isOrcaJournal(agent, path) {
		return "orca:" + agent + ":" + path
	}
	return path
}

// Orca的隔离会话由宿主管理，不作为导入目标。
func orcaBrain(path string) bool {
	dir := filepath.Dir(path)
	parent := filepath.Dir(dir)
	return filepath.Base(dir) == "antigravity-acp" || orcaSlot.MatchString(filepath.Base(dir)) &&
		(filepath.Base(parent) == "agy-sessions" || filepath.Base(parent) == "sessions" && filepath.Base(filepath.Dir(parent)) == ".gemini")
}

func expandCodexRoots(roots []string, dir string) []string {
	if !sourceFolder(dir) {
		return roots
	}
	switch filepath.Base(dir) {
	case "sessions", "archived_sessions":
		return appendRoot(roots, dir)
	}
	visit := func(home string) {
		for _, name := range []string{"sessions", "archived_sessions"} {
			if path := filepath.Join(home, name); sourceFolder(path) {
				roots = appendRoot(roots, path)
			}
		}
	}
	visit(dir)
	accounts := dir
	if filepath.Base(dir) != "codex-accounts" {
		accounts = filepath.Join(dir, "codex-accounts")
	}
	if sourceFolder(accounts) {
		entries, _ := os.ReadDir(accounts)
		for _, entry := range entries {
			home := filepath.Join(accounts, entry.Name(), "home")
			if accountFolder(entry) && sourceFolder(home) {
				visit(home)
			}
		}
	}
	return roots
}

func codexSessionRoot(path string) string {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		switch filepath.Base(dir) {
		case "sessions", "archived_sessions":
			return dir
		}
	}
	return ""
}

// 只读当前平台、当前轮次仍可见的问答。会话记录还含账号与启动信息，按字段取出所需的标题、路径和模型。
func collectOrca(db *Store, agent string, tables map[string]bool) ([]*collectChat, error) {
	if !tables["agent_session_records"] || !tables["journal_chat_state"] || !tables["journal_items"] {
		return nil, errSessionLayout
	}
	query := `SELECT r.session_id, r.adopted_native_id, h.epoch, h.last_activity_at,
		json_extract(r.record_json,'$.launchDirectory') AS cwd,
		json_extract(r.record_json,'$.conversationName') AS title,
		json_extract(r.record_json,'$.options.model') AS model,
		json_extract(r.record_json,'$.createdAt') AS created,
		(SELECT MAX(sequence) FROM journal_items WHERE session_id=r.session_id AND epoch=h.epoch AND hidden=0 AND context_clear=1) AS cleared
		FROM agent_session_records r JOIN journal_chat_state h ON h.session_id=r.session_id
		WHERE h.epoch IS NOT NULL AND json_valid(r.record_json) AND json_extract(r.record_json,'$.provider')=?`
	if tables["agent_session_store_meta"] {
		query += ` AND NOT EXISTS (SELECT 1 FROM agent_session_store_meta WHERE key='journal.forgotten-chat:' || r.session_id)`
	}
	headers, err := db.Query(query+" ORDER BY h.last_activity_at DESC,r.session_id", agent)
	if err != nil {
		return nil, err
	}
	var chats []*collectChat
	for _, row := range headers {
		id := str(row["session_id"])
		if id == "" {
			continue
		}
		c := &collectChat{id: pickText(row["adopted_native_id"], "orca:"+id), title: str(row["title"]), model: str(row["model"])}
		if dir := str(row["cwd"]); contextProject(dir) {
			c.setWorkspaces([]string{dir})
		}
		c.stamp(collectTime(row["created"]))
		// 清屏前的消息、其他轮次、隐藏条目和子任务都不能混入当前对话。
		sql := `SELECT item_id,message_role,payload_json FROM journal_items
			WHERE session_id=? AND epoch=? AND hidden=0 AND root=1 AND kind='message' AND message_role IN ('user','assistant')`
		args := []any{id, row["epoch"]}
		if row["cleared"] != nil {
			sql += " AND sequence>?"
			args = append(args, row["cleared"])
		}
		messages, err := db.Query(sql+" ORDER BY sequence,sequence_index,ordinal", args...)
		if err != nil {
			return nil, err
		}
		// 同一次快照按会话读取尚未合并回正文的尾段，避免为每条助手回复单独查询。
		tails := map[string][]M{}
		if tables["journal_text_tail"] {
			rows, err := db.Query("SELECT item_id,seq,text FROM journal_text_tail WHERE session_id=? AND epoch=? ORDER BY item_id,seq", id, row["epoch"])
			if err != nil {
				return nil, err
			}
			for _, piece := range rows {
				key := str(piece["item_id"])
				tails[key] = append(tails[key], piece)
			}
		}
		for _, message := range messages {
			var item struct {
				ItemID     string
				Revision   int64
				ObservedAt float64
				Body       struct {
					Kind, Role string
					Blocks     []struct{ Type, Text string }
				}
			}
			if json.Unmarshal([]byte(str(message["payload_json"])), &item) != nil || item.ItemID != message["item_id"] ||
				item.Body.Kind != "message" || item.Body.Role != message["message_role"] {
				c.bad = true
				break
			}
			var parts []string
			for _, block := range item.Body.Blocks {
				if block.Type == "text" {
					parts = append(parts, block.Text)
				}
			}
			if item.Body.Role == "assistant" && len(parts) == 1 {
				for _, piece := range tails[item.ItemID] {
					if int64(integer(piece["seq"])) > item.Revision {
						parts = append(parts, str(piece["text"]))
					}
				}
			}
			text := strings.TrimSpace(strings.Join(parts, ""))
			if text != "" {
				stamp := collectTime(item.ObservedAt)
				c.stamp(stamp)
				c.messages = append(c.messages, collectMessage(item.ItemID, item.Body.Role, text, "", stamp))
			}
		}
		c.stamp(collectTime(row["last_activity_at"]))
		chats = append(chats, c)
	}
	return chats, nil
}

// 同一条原生日志有时缺少工作目录。仅用同一Orca目录下同一会话的启动目录补齐，保留手动关联和多目录归属。
func (s *Store) fillOrcaWorkspace(input M) error {
	cwd, journal := str(input["workspaceCwd"]), str(input["sourcePath"])
	if cwd == "" {
		return nil
	}
	id := StableID("antigravity", str(input["externalId"]))
	row, err := s.One("SELECT source_path FROM conversations WHERE id=? AND workspace_cwd='' AND source_path<>?", id, journal)
	if err != nil || row == nil {
		return err
	}
	log := str(row["source_path"])
	brain := filepath.Dir(agConversationDir(log))
	rel, err := filepath.Rel(filepath.Dir(journal), brain)
	if err != nil || !filepath.IsLocal(rel) || !orcaBrain(brain) {
		return nil
	}
	return s.Exec("UPDATE conversations SET workspace_cwd=? WHERE id=? AND workspace_cwd='' AND source_path=? "+
		"AND NOT EXISTS (SELECT 1 FROM relay_links WHERE conversation_id=?) AND NOT EXISTS (SELECT 1 FROM conversation_folders WHERE conversation_id=?)", cwd, id, log, id, id)
}

func agChunk(path string) bool {
	dir := filepath.Dir(path)
	kind := filepath.Base(dir)
	return (kind == "transcript" || kind == "transcript_full") && filepath.Base(filepath.Dir(dir)) == "chunks"
}

func agLogsDir(path string) string {
	dir := filepath.Dir(path)
	if agChunk(path) {
		return filepath.Dir(filepath.Dir(dir))
	}
	return dir
}

var agChunkNumber = regexp.MustCompile("[0-9]+")

// 单文件不存在时才按自然序拼接同一种转录分片，避免把完整稿和精简稿各算一次。
func agChunks(dir string) ([]string, error) {
	if !sourceFolder(dir) {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	keys := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, name)
		files = append(files, path)
		keys[path] = agChunkNumber.ReplaceAllStringFunc(name, func(n string) string {
			return strings.Repeat("0", max(0, 20-len(n))) + n
		})
	}
	slices.SortStableFunc(files, func(a, b string) int { return strings.Compare(keys[a], keys[b]) })
	return files, nil
}

func readAGChunks(path string) ([]byte, error) {
	parts, err := agChunks(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 || parts[0] != path {
		return nil, errLogGap
	}
	var data bytes.Buffer
	for _, part := range parts {
		f := openAgentFile(agConversationDir(path), part)
		if f == nil {
			return nil, errLogGap
		}
		_, err := io.Copy(&data, f)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
		data.WriteByte('\n')
	}
	return data.Bytes(), nil
}
