package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

func sameProject(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func (e localSession) installGemini() (M, error) {
	project := hash(e.cwd)
	slug := project
	registry := filepath.Join(filepath.Dir(e.root), "projects.json")
	if _, err := os.Lstat(registry); !errors.Is(err, os.ErrNotExist) {
		meta, _, err := sessionIndex(registry)
		if err != nil {
			return nil, err
		}
		projects := obj(meta["projects"])
		if projects == nil {
			return nil, errSessionLayout
		}
		slug = "memodock-" + project[:16]
		for cwd, key := range projects {
			if sameProject(cwd, e.cwd) {
				slug = str(key)
				break
			}
		}
		if !filepath.IsLocal(slug) || filepath.Base(slug) != slug || slug == "." {
			return nil, errSessionLayout
		}
		dir := filepath.Join(e.root, slug)
		if err = sessionDir(e.root, dir); err != nil {
			return nil, err
		}
		// Gemini CLI 通过项目标记认领目录。已有归属不符时不能把会话混入另一个同名项目。
		marker := filepath.Join(dir, ".project_root")
		owner, err := os.ReadFile(marker)
		if errors.Is(err, os.ErrNotExist) {
			if err = publishSession(marker, []byte(e.cwd)); err != nil {
				return nil, err
			}
		} else if err != nil || !sameProject(strings.TrimSpace(string(owner)), e.cwd) {
			return nil, errSessionLayout
		}
	}
	stamp := pickText(e.lines[0].stamp, collectTime(e.conv["createdAt"]), "1970-01-01T00:00:00.000Z")
	start := stamp
	var messages []M
	for _, line := range e.lines {
		role := line.role
		if role == "assistant" {
			role = "gemini"
		}
		stamp = max(stamp, line.stamp)
		messages = append(messages, M{"id": importUUID(), "type": role, "timestamp": stamp, "content": []M{{"text": line.text}}})
	}
	record := M{"sessionId": e.id, "projectHash": project, "startTime": start, "lastUpdated": stamp, "cwd": e.cwd, "summary": e.title, "kind": "main", "messages": messages}
	name := "session-" + strings.ReplaceAll(start[:16], ":", "-") + "-" + e.id[:8] + ".json"
	path := filepath.Join(e.root, slug, "chats", name)
	// 续聊时新版 CLI 会将旧记录转存为同名 JSONL，优先核对已经迁移的版本。
	if collectRegular(path + "l") {
		data, err := os.ReadFile(path + "l")
		if err != nil {
			return nil, err
		}
		var history []M
		var meta M
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var v M
			if json.Unmarshal(line, &v) != nil {
				return nil, errSessionMismatch
			}
			if v["sessionId"] != nil {
				meta = v
			}
			if v["type"] == "user" || v["type"] == "gemini" {
				history = append(history, v)
			}
		}
		if meta["sessionId"] != e.id || meta["projectHash"] != project {
			return nil, errSessionMismatch
		}
		meta["messages"] = history
		c := collectChat{agent: "gemini_cli", path: path + "l"}
		if c.localJSON([]byte(jsonText(meta))) != nil || !sameTranscript(c.messages, e.lines) {
			return nil, errSessionMismatch
		}
		e.title = pickText(c.title, e.title)
		return e.receipt(path+"l", true), nil
	}
	return e.installFile(path, []byte(jsonText(record)), e.lines, nil)
}

func workBuddyAccounts(db *Store, latest map[string]string) (map[string]bool, []string, error) {
	columns, err := sessionColumns(db, "sessions", "id", "cwd", "created_at")
	if err != nil {
		return nil, nil, err
	}
	if !columns["title"] && !columns["name"] {
		return nil, nil, errSessionLayout
	}
	if !columns["user_id"] {
		return columns, nil, nil
	}
	rows, err := db.Query("SELECT CAST(user_id AS TEXT) AS account, MAX(created_at) AS last_created FROM sessions " +
		"WHERE user_id IS NOT NULL AND user_id<>'' GROUP BY CAST(user_id AS TEXT) ORDER BY account")
	if err != nil {
		return nil, nil, err
	}
	users := make([]string, 0, len(rows))
	for _, row := range rows {
		id := str(row["account"])
		if id == "" || id != sanitizeAccountLabel(id) {
			return nil, nil, errAccount
		}
		users = append(users, id)
		// 最近建档时间只供本人核对，不作为当前登录身份或默认选择。
		if latest != nil {
			if stamp := collectTime(row["last_created"]); stamp != "" {
				latest[id] = stamp
			}
		}
	}
	return columns, users, nil
}

func workBuddyOwner(users []string, selected string) (string, error) {
	// 旧版索引没有账号列。带账号列但尚无有效会话时必须等待目标工具建档。
	if users == nil && selected == "" {
		return "", nil
	}
	if selected == "" && len(users) == 1 {
		return users[0], nil
	}
	if !slices.Contains(users, selected) {
		return "", errAccount
	}
	return selected, nil
}

// WorkBuddy 按真实工作区路径查找对话，保留空格、句点和非拉丁字符。
func workBuddyProject(cwd string) string {
	name := strings.Join(strings.FieldsFunc(cwd, func(r rune) bool {
		return r == '/' || r == '\\' || r == ':' || r == '-'
	}), "-")
	if len(name) <= 255 {
		return name
	}
	// 文件名超过单段字节上限时，客户端取不截断字符的前缀和整段路径的校验值。
	var value uint32 = 5381
	for i := 0; i < len(name); i++ {
		value = value*33 ^ uint32(name[i])
	}
	return strings.ToValidUTF8(name[:180], "") + "-" + strconv.FormatUint(uint64(value), 36)
}

func (e localSession) installWorkBuddy(selected string) (M, error) {
	db, err := sessionDatabase(filepath.Join(filepath.Dir(e.root), "workbuddy.db"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	columns, users, err := workBuddyAccounts(db, nil)
	if err != nil {
		return nil, err
	}
	owner, err := workBuddyOwner(users, selected)
	if err != nil {
		return nil, err
	}
	if owner != "" {
		// 仅原账号可复用早期未区分账号的编号，其他账号独立续写。
		old, err := db.One("SELECT CAST(user_id AS TEXT) AS account FROM sessions WHERE id=?", e.id)
		if err != nil {
			return nil, err
		}
		if old["account"] != owner {
			e.id = sessionUUID(e.id + "\x00" + owner)
		}
	}
	// 文件与桌面端的历史索引必须指向相同的项目和账号，不能在多账号之间猜测归属。
	stamp := time.Now().UnixMilli()
	fields := M{"id": e.id, "cwd": e.cwd, "created_at": stamp, "updated_at": stamp, "last_active_at": stamp, "title": e.title, "custom_title": e.title, "name": e.title, "status": "Completed", "mode": "ask", "is_background_automation": 0}
	if owner != "" {
		fields["user_id"] = owner
	}
	slug := workBuddyProject(e.cwd)
	if !filepath.IsLocal(slug) || slug == "." || filepath.Base(slug) != slug {
		return nil, errSessionLayout
	}
	// 只按当前项目定位。其他导入会话也可能留在旧目录，不能据此推断客户端现在查找的路径。
	path := filepath.Join(e.root, slug, e.id+".jsonl")
	lines := e.lines
	legacy := filepath.Join(e.root, projectSlug(e.cwd), e.id+".jsonl")
	if path != legacy && !collectRegular(path) && collectRegular(legacy) {
		if info, err := os.Lstat(filepath.Dir(legacy)); err != nil || !info.IsDir() {
			return nil, errSessionLayout
		}
		if info, err := os.Lstat(legacy); err != nil || !info.Mode().IsRegular() {
			return nil, errSessionLayout
		}
		row, err := db.One("SELECT cwd FROM sessions WHERE id=?", e.id)
		if err != nil {
			return nil, err
		}
		if !sameProject(str(row["cwd"]), e.cwd) {
			return nil, errSessionMismatch
		}
		raw, err := os.ReadFile(legacy)
		if err != nil {
			return nil, err
		}
		history := collectChat{agent: e.target, path: legacy}
		history.claude(raw)
		if history.bad || history.id != e.id || !sameProject(history.cwd, e.cwd) || !sameTranscript(history.messages, e.lines) {
			return nil, errSessionMismatch
		}
		// 原文件留在原处，保留后续发言与自定义标题，不跨会话移植执行信息。
		for _, msg := range history.messages[len(e.lines):] {
			lines = append(lines, codexText{str(msg["role"]), str(msg["content"]), str(msg["createdAt"])})
		}
		e.title = pickText(history.title, e.title)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for i, line := range lines {
		kind := "input_text"
		if line.role == "assistant" {
			kind = "output_text"
		}
		msg := M{"type": "message", "id": importUUID(), "role": line.role, "content": []M{{"type": kind, "text": line.text}}, "sessionId": e.id, "cwd": e.cwd, "timestamp": pickText(line.stamp, iso(time.UnixMilli(stamp+int64(i))))}
		if err = enc.Encode(msg); err != nil {
			return nil, err
		}
	}
	// 桌面端从索引取标题，随附的会话服务从历史事件取标题。
	if err = enc.Encode(M{"type": "custom-title", "id": importUUID(), "sessionId": e.id, "customTitle": e.title}); err != nil {
		return nil, err
	}
	return e.installFile(path, buf.Bytes(), lines, func() error {
		return db.Transaction(func(tx *Store) error {
			// 取得写锁后再确认账号仍可用。预览后若切换了库，不把正文交给剩下的账号。
			if owner != "" {
				row, err := tx.One("SELECT 1 AS present FROM sessions WHERE CAST(user_id AS TEXT)=? LIMIT 1", owner)
				if err != nil {
					return err
				}
				if row == nil {
					return errAccount
				}
			}
			old, err := tx.One("SELECT cwd FROM sessions WHERE id=?", e.id)
			if err != nil {
				return err
			}
			if old == nil {
				if err = insertSessionRow(tx, "sessions", columns, fields); err != nil {
					return err
				}
			}
			query := "SELECT id FROM sessions WHERE id=? AND cwd=?"
			args := []any{e.id, e.cwd}
			if owner != "" {
				query += " AND CAST(user_id AS TEXT)=?"
				args = append(args, owner)
			}
			found, err := tx.One(query, args...)
			if err != nil {
				return err
			}
			if found == nil {
				return errSessionMismatch
			}
			return nil
		})
	})
}
