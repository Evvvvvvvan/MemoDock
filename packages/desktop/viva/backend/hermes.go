package backend

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var hermesProfile = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// 和 Hermes 启动器一样只使用当前配置，避免同名会话跨配置混入。
func hermesDatabase(home string) string {
	root := strings.TrimSpace(os.Getenv("HERMES_HOME"))
	if root == "" {
		suffix := os.Getenv("HERMES_DATA_DIR_SUFFIX")
		if strings.ContainsAny(suffix, "/\\") {
			return ""
		}
		root = filepath.Join(home, ".hermes"+suffix)
		if runtime.GOOS == "windows" {
			local := os.Getenv("LOCALAPPDATA")
			if local == "" {
				local = filepath.Join(home, "AppData", "Local")
			}
			native := filepath.Join(local, "hermes"+suffix)
			if _, err := os.Stat(native); !os.IsNotExist(err) || !collectRegular(filepath.Join(root, "state.db")) {
				root = native
			}
		}
	} else if strings.HasPrefix(root, "~/") {
		root = filepath.Join(home, root[2:])
	}
	if !filepath.IsAbs(root) || (runtime.GOOS == "windows" && len(filepath.VolumeName(root)) != 2) {
		return ""
	}
	root = filepath.Clean(root)
	if filepath.Base(filepath.Dir(root)) != "profiles" {
		value, err := os.ReadFile(filepath.Join(root, "active_profile"))
		if err != nil && !os.IsNotExist(err) {
			return ""
		}
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(string(value), "\uFEFF")))
		if name != "" && name != "default" {
			if !hermesProfile.MatchString(name) || !filepath.IsLocal(name) {
				return ""
			}
			root = filepath.Join(root, "profiles", name)
		}
	}
	return filepath.Join(root, "state.db")
}

func hermesColumns(db *Store, write bool) (map[string]bool, map[string]bool, error) {
	sessions, err := sessionColumns(db, "sessions", "id", "source", "started_at")
	if err != nil {
		return nil, nil, err
	}
	if write && (!sessions["title"] || !sessions["cwd"] || !sessions["message_count"]) {
		return nil, nil, errSessionLayout
	}
	messages, err := sessionColumns(db, "messages", "id", "session_id", "role", "content", "timestamp")
	return sessions, messages, err
}

// 压缩前的历史仍可阅读。同一显示位置优先采用活动版本，不带入撤回、隐藏或只给模型看的消息。
func hermesHistorySQL(columns map[string]bool) string {
	where := " WHERE session_id=?"
	visible := "role IN ('user','assistant')"
	if columns["active"] {
		if columns["compacted"] {
			where += " AND (active=1 OR compacted=1)"
		} else {
			where += " AND active=1"
		}
	}
	if columns["display_kind"] {
		visible += " AND COALESCE(display_kind,'') NOT IN ('hidden','failed_turn')"
	}
	if columns["_compressed_summary"] {
		visible += " AND COALESCE(_compressed_summary,0)=0"
	}
	if columns["display_metadata"] {
		where += " AND CASE WHEN json_valid(display_metadata) THEN COALESCE(json_extract(display_metadata,'$.model_only'),0)=0 ELSE 1 END"
	}
	fields := "id,role,content,timestamp"
	if columns["display_order"] {
		priority := "id DESC"
		if columns["active"] {
			priority = "active DESC," + priority
		}
		return "SELECT " + fields + " FROM (SELECT " + fields + ",display_order," + visible + " AS visible," +
			"row_number() OVER (PARTITION BY display_order,CASE WHEN display_order IS NULL THEN id END ORDER BY " + priority + ") AS choice" +
			" FROM messages" + where + ") WHERE choice=1 AND visible ORDER BY COALESCE(display_order,id),id"
	}
	return "SELECT " + fields + " FROM messages" + where + " AND " + visible + " ORDER BY id"
}

func hermesMessage(row M) (M, error) {
	body := str(row["content"])
	var media collectMedia
	// Hermes 只对带标记的多模态内容解码，用户粘贴的 JSON 原样保留。
	if raw, ok := strings.CutPrefix(body, "\x00json:"); ok {
		var parts []any
		if err := json.Unmarshal([]byte(raw), &parts); err != nil {
			return nil, errLogGap
		}
		text, _ := collectBlocks(parts)
		body = strings.Join(text, "\n")
		for _, part := range maps(parts) {
			switch part["type"] {
			case "image_url", "input_image":
				image := part["image_url"]
				media.codexImage(collectFilename(str(part["filename"])), pickText(obj(image)["url"], image))
			case "image", "document":
				media.claudeBlock(part)
			}
		}
	}
	if strings.TrimSpace(body) == "" {
		if len(media.files) == 0 {
			return nil, nil
		}
		body = media.placeholder()
	}
	msg := collectMessage(collectID(row["id"]), str(row["role"]), body, "", collectTime(row["timestamp"]))
	if len(media.files) != 0 {
		msg["attachments"] = media.files
	}
	return msg, nil
}

func collectHermes(db *Store, path string) ([]*collectChat, error) {
	sessions, messages, err := hermesColumns(db, false)
	if err != nil {
		return nil, err
	}
	fields := "id,started_at"
	for _, col := range []string{"title", "model", "cwd", "ended_at"} {
		if sessions[col] {
			fields += "," + col
		}
	}
	query := "SELECT " + fields + " FROM sessions"
	if sessions["hidden"] {
		query += " WHERE hidden=0"
	}
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	history := hermesHistorySQL(messages)
	prefix := "hermes-" + hash(filepath.Dir(path))[:16] + "-"
	var chats []*collectChat
	for _, row := range rows {
		id := str(row["id"])
		if id == "" {
			continue
		}
		c := &collectChat{id: prefix + id, model: str(row["model"]), title: str(row["title"]), cwd: str(row["cwd"]), first: collectTime(row["started_at"])}
		lines, err := db.Query(history, id)
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			msg, err := hermesMessage(line)
			if err != nil {
				return nil, err
			}
			if msg != nil {
				c.stamp(str(msg["createdAt"]))
				c.messages = append(c.messages, msg)
			}
		}
		if len(c.messages) > 0 {
			c.last = pickText(c.last, collectTime(row["ended_at"]), c.first)
			chats = append(chats, c)
		}
	}
	return chats, nil
}

func (e localSession) installHermes() (result M, err error) {
	db, err := sessionDatabase(e.root)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	err = db.Transaction(func(tx *Store) error {
		sessions, messages, err := hermesColumns(tx, true)
		if err != nil {
			return err
		}
		// 时间前缀遵循 Hermes 会话编号，固定后缀由来源、正文和工作目录共同决定。
		suffix := strings.ReplaceAll(e.id, "-", "")[:24]
		fields := "id,cwd,title"
		for _, col := range []string{"hidden", "archived"} {
			if sessions[col] {
				fields += "," + col
			}
		}
		hits, err := tx.Query("SELECT "+fields+" FROM sessions WHERE id GLOB ? LIMIT 2", strings.Repeat("[0-9]", 8)+"_"+strings.Repeat("[0-9]", 6)+"_"+suffix)
		if err != nil {
			return err
		}
		existing := len(hits) > 0
		if existing {
			row := hits[0]
			if len(hits) != 1 || !sameProject(str(row["cwd"]), e.cwd) || truth(row["hidden"]) || truth(row["archived"]) {
				return errSessionMismatch
			}
			e.id, e.title = str(row["id"]), pickText(row["title"], e.title)
		} else {
			stamp := time.Now()
			e.id = stamp.Format("20060102_150405_") + suffix
			name, err := tx.One("SELECT 1 FROM sessions WHERE title=? COLLATE NOCASE LIMIT 1", e.title)
			if err != nil {
				return err
			}
			if name != nil {
				e.title += " (" + suffix[:12] + ")"
			}
			// Hermes 可将无路由的 CLI 历史接入本机运行时。账号、权限和模型由客户端在恢复时选择。
			first := stamp.UnixMilli() - int64(len(e.lines)-1)
			if err := tx.Exec("INSERT INTO sessions(id,source,cwd,title,started_at,message_count) VALUES(?,?,?,?,?,?)",
				e.id, "cli", e.cwd, e.title, float64(first)/1000, len(e.lines)); err != nil {
				return err
			}
			for i, line := range e.lines {
				if err := tx.Exec("INSERT INTO messages(session_id,role,content,timestamp) VALUES(?,?,?,?)",
					e.id, line.role, line.text, float64(first+int64(i))/1000); err != nil {
					return err
				}
			}
		}
		rows, err := tx.Query(hermesHistorySQL(messages)+" LIMIT ?", e.id, len(e.lines)+1)
		if err != nil {
			return err
		}
		if !sameTranscript(rows, e.lines) || !existing && len(rows) != len(e.lines) {
			return errSessionMismatch
		}
		result = e.receipt(e.root, existing)
		return nil
	})
	return result, err
}
