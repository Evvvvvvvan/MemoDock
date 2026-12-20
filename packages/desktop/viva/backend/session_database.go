package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func sessionColumns(db *Store, table string, required ...string) (map[string]bool, error) {
	rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	columns := map[string]bool{}
	for _, row := range rows {
		columns[str(row["name"])] = true
	}
	for _, name := range required {
		if !columns[name] {
			return nil, errSessionLayout
		}
	}
	return columns, nil
}

// 表名和候选字段仅来自各适配器的固定集合。未识别的必填字段交给 SQLite 报错并回滚整段写入。
func insertSessionRow(db *Store, table string, columns map[string]bool, fields M) error {
	var names []string
	for k := range fields {
		if columns[k] {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	values := make([]any, len(names))
	for i, k := range names {
		values[i] = fields[k]
	}
	sql := "INSERT INTO " + table + " (" + strings.Join(names, ",") + ") VALUES (?" + strings.Repeat(",?", len(names)-1) + ")"
	return db.Exec(sql, values...)
}

func (e localSession) installParts() (M, error) {
	db, err := sessionDatabase(e.root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tables, err := sessionColumns(db, "session", "id", "title", "directory", "time_created", "time_updated")
	if err != nil {
		return nil, err
	}
	messages, err := sessionColumns(db, "message", "id", "session_id", "time_created", "data")
	if err != nil {
		return nil, err
	}
	parts, err := sessionColumns(db, "part", "id", "session_id", "message_id", "data")
	if err != nil {
		return nil, err
	}
	e.id = "ses_" + hash(e.id)[:26]
	var existing bool
	err = db.Transaction(func(tx *Store) error {
		old, err := tx.One("SELECT directory FROM session WHERE id=?", e.id)
		if err != nil {
			return err
		}
		existing = old != nil
		if existing && !sameProject(str(old["directory"]), e.cwd) {
			return errSessionMismatch
		}
		if !existing {
			if err = e.insertParts(tx, tables, messages, parts); err != nil {
				return err
			}
		}
		order := "m.time_created,m.id,p.id"
		if messages["sequence"] && parts["sequence"] {
			order = "m.sequence,p.sequence"
		}
		rows, err := tx.Query("SELECT m.data AS message,p.data AS part FROM message m JOIN part p ON p.message_id=m.id AND p.session_id=m.session_id WHERE m.session_id=? ORDER BY "+order+" LIMIT ?", e.id, len(e.lines))
		if err != nil {
			return err
		}
		if len(rows) != len(e.lines) {
			return errSessionMismatch
		}
		for i, row := range rows {
			var msg, part M
			if json.Unmarshal([]byte(str(row["message"])), &msg) != nil || json.Unmarshal([]byte(str(row["part"])), &part) != nil || msg["role"] != e.lines[i].role || part["type"] != "text" || part["text"] != e.lines[i].text {
				return errSessionMismatch
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return e.receipt(e.root, existing), nil
}

func (e localSession) insertParts(tx *Store, tables, messages, parts map[string]bool) error {
	nowMS := time.Now().UnixMilli()
	first := nowMS - int64(len(e.lines))
	fields := M{"id": e.id, "slug": "memodock-" + e.id[4:12], "title": e.title, "directory": e.cwd, "time_created": first, "time_updated": nowMS, "task_type": "interactive", "cost": 0, "tokens_input": 0, "tokens_output": 0, "tokens_reasoning": 0, "tokens_cache_read": 0, "tokens_cache_write": 0}
	// 使用同一项目已有的归属和客户端版本。不能把新会话挂在最近打开的其他项目下。
	var names []string
	for _, name := range []string{"project_id", "version", "workspace_id"} {
		if tables[name] {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		prior, err := tx.One("SELECT "+strings.Join(names, ",")+" FROM session WHERE directory=? ORDER BY time_updated DESC LIMIT 1", e.cwd)
		if err != nil {
			return err
		}
		if prior == nil {
			return errProjectSession
		}
		for _, name := range names {
			fields[name] = prior[name]
		}
	}
	model, err := tx.One("SELECT json_extract(m.data,'$.providerID') AS provider,json_extract(m.data,'$.modelID') AS model FROM message m JOIN session s ON s.id=m.session_id WHERE s.directory=? AND json_valid(m.data) AND json_extract(m.data,'$.role')='assistant' ORDER BY m.time_created DESC LIMIT 1", e.cwd)
	if err != nil {
		return err
	}
	if err = insertSessionRow(tx, "session", tables, fields); err != nil {
		return err
	}
	var parent string
	for i, line := range e.lines {
		stamp := first + int64(i)
		suffix := fmt.Sprintf("%012x%s", stamp<<4, hash(e.id + fmt.Sprint(i))[:14])
		id := "msg_" + suffix
		msg := M{"role": line.role, "time": M{"created": stamp}, "agent": "build"}
		if line.role == "user" {
			parent = id
			if model != nil {
				msg["model"] = M{"providerID": model["provider"], "modelID": model["model"]}
			}
		} else {
			msg["parentID"] = parent
			msg["modelID"] = pickText(model["model"], "import")
			msg["providerID"] = pickText(model["provider"], "memodock")
			msg["mode"] = "build"
			msg["path"] = M{"cwd": e.cwd, "root": e.cwd}
			msg["tokens"] = M{"input": 0, "output": 0, "reasoning": 0, "cache": M{"read": 0, "write": 0}}
			msg["cost"] = 0
			msg["finish"] = "stop"
			obj(msg["time"])["completed"] = stamp
		}
		row := M{"id": id, "session_id": e.id, "sequence": i + 1, "time_created": stamp, "time_updated": stamp, "data": jsonText(msg)}
		if err = insertSessionRow(tx, "message", messages, row); err != nil {
			return err
		}
		part := M{"id": "prt_" + suffix, "session_id": e.id, "message_id": id, "sequence": i + 1, "time_created": stamp, "time_updated": stamp, "data": jsonText(M{"type": "text", "text": line.text})}
		if err = insertSessionRow(tx, "part", parts, part); err != nil {
			return err
		}
	}
	return nil
}

func (e localSession) cursorWorkspace() (string, error) {
	dirs, err := os.ReadDir(e.root)
	if err != nil {
		return "", err
	}
	path := ""
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		folder := filepath.Join(e.root, dir.Name())
		if sameProject(cursorProject(folder), e.cwd) {
			if path != "" {
				return "", errors.New("找到多个相同路径的 Cursor 工作区，已停止写入。")
			}
			path = filepath.Join(folder, "state.vscdb")
		}
	}
	if path == "" {
		return "", errProjectSession
	}
	return path, nil
}

func (e localSession) installCursor() (M, error) {
	path, err := e.cursorWorkspace()
	if err != nil {
		return nil, err
	}
	global := filepath.Join(filepath.Dir(e.root), "globalStorage", "state.vscdb")
	db, err := sessionDatabase(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if !collectRegular(global) {
		return nil, errSessionLayout
	}
	if err = db.Exec("ATTACH DATABASE ? AS shared", global); err != nil {
		return nil, err
	}
	var existing bool
	err = db.Transaction(func(tx *Store) error {
		const key = "composer.composerData"
		old, err := tx.One("SELECT CAST(value AS TEXT) AS data FROM ItemTable WHERE key=?", key)
		if err != nil {
			return err
		}
		var index M
		if json.Unmarshal([]byte(str(old["data"])), &index) != nil {
			return errSessionLayout
		}
		list, ok := index["allComposers"].([]any)
		if !ok {
			return errSessionLayout
		}
		for _, item := range list {
			if obj(item)["composerId"] == e.id {
				existing = true
				break
			}
		}
		if !existing {
			stamp := time.Now().UnixMilli()
			var headers []M
			for i, line := range e.lines {
				role := 1
				if line.role == "assistant" {
					role = 2
				}
				id := importUUID()
				headers = append(headers, M{"bubbleId": id, "type": role})
				bubble := M{"bubbleId": id, "type": role, "text": line.text, "createdAt": iso(time.UnixMilli(stamp - int64(len(e.lines)-i)))}
				if err = tx.Exec("INSERT INTO shared.cursorDiskKV(key,value) VALUES(?,?)", "bubbleId:"+e.id+":"+id, jsonText(bubble)); err != nil {
					return err
				}
			}
			meta := M{"composerId": e.id, "name": e.title, "createdAt": stamp, "lastUpdatedAt": stamp, "unifiedMode": "agent"}
			index["allComposers"] = append([]any{json.RawMessage(jsonText(meta))}, list...)
			meta["fullConversationHeadersOnly"] = headers
			meta["text"] = ""
			if err = tx.Exec("INSERT INTO shared.cursorDiskKV(key,value) VALUES(?,?)", "composerData:"+e.id, jsonText(meta)); err != nil {
				return err
			}
			n, err := tx.Changes("UPDATE ItemTable SET value=? WHERE key=? AND CAST(value AS TEXT)=?", jsonText(index), key, old["data"])
			if err != nil {
				return err
			}
			if n != 1 {
				return errSessionBusy
			}
		}
		record, err := tx.One("SELECT CAST(value AS TEXT) AS data FROM shared.cursorDiskKV WHERE key=?", "composerData:"+e.id)
		if err != nil {
			return err
		}
		var data M
		if json.Unmarshal([]byte(str(record["data"])), &data) != nil || data["composerId"] != e.id {
			return errSessionMismatch
		}
		chat, err := cursorChat(data, "", tx)
		if err != nil {
			return err
		}
		if chat == nil || chat.bad || !sameTranscript(chat.messages, e.lines) {
			return errSessionMismatch
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return e.receipt(path, existing), nil
}
