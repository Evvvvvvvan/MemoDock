package backend

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	gomaps "maps"
	"os"
	"path/filepath"
	"strings"
)

// 文件、分卷与会话不是一一对应的。按来源路径保存最近一次识别出的稳定ID，
// 即使本机对话被删除，也可以区分已识别和已收录，且无需在打开同步页时重读原文。
type sourceEntry struct{ state, reason string }
type sourceEntries map[string]sourceEntry

type sourceScan struct {
	agent      string
	workspaces map[string][]string
	rescan     bool
	old, next  map[string]sourceEntries
	archive    map[string]string
}

func archiveFlag(v any) string {
	switch v {
	case true, int64(1), 1, float64(1):
		return "archived"
	case false, int64(0), 0, float64(0):
		return "active"
	}
	return "unknown"
}

func archiveMetadata(row M) string {
	for _, key := range []string{"archived", "isArchived", "is_archived"} {
		if value, ok := row[key]; ok {
			return archiveFlag(value)
		}
	}
	if value, ok := row["time_archived"]; ok {
		return archiveTime(value)
	}
	return "unknown"
}

func archiveTime(v any) string {
	if v == nil || v == int64(0) || v == float64(0) {
		return "active"
	}
	if num(v) > 0 {
		return "archived"
	}
	return "unknown"
}

func (s *Store) startScan(agent string, files []string, rescan bool) (*sourceScan, error) {
	scan := &sourceScan{agent: agent, rescan: rescan, old: map[string]sourceEntries{}, next: map[string]sourceEntries{}}
	rows, err := s.Query("SELECT source_path,conversation_id,archive_state,reason FROM source_inventory WHERE agent=?", agent)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		path := str(row["source_path"])
		if scan.old[path] == nil {
			scan.old[path] = sourceEntries{}
		}
		scan.old[path][str(row["conversation_id"])] = sourceEntry{str(row["archive_state"]), str(row["reason"])}
	}
	for _, path := range files {
		if prior := scan.old[path]; prior != nil {
			scan.next[path] = prior
		}
	}
	// 首次接管旧缓存时，用已保存的会话号补齐文件映射，不重解码大型日志或恢复用户删过的正文。
	if len(scan.old) == 0 && !rescan && !databaseAgent(agent) && agent != "opencode" {
		stored, err := s.Query("SELECT id,external_id,source_path FROM conversations WHERE platform=? AND source_path!=''", agent)
		if err != nil {
			return nil, err
		}
		known := map[string]sourceEntries{}
		for _, row := range stored {
			path := str(row["source_path"])
			// 旧记录可能误指继承父会话ID的子任务，文件名与会话号不符时重新读头核对。
			if agent == "codex" {
				match := codexRollout.FindStringSubmatch(filepath.Base(path))
				if match != nil && match[1] != row["external_id"] && !strings.HasPrefix(str(row["external_id"]), match[1]+"/thread/") {
					continue
				}
			}
			if known[path] == nil {
				known[path] = sourceEntries{}
			}
			known[path][str(row["id"])] = sourceEntry{state: "unknown"}
		}
		for _, path := range files {
			if known[path] != nil {
				scan.next[path] = known[path]
			}
		}
	}
	return scan, nil
}

func (scan *sourceScan) skip(path, reason string) {
	scan.next[path] = sourceEntries{"": {state: "unknown", reason: reason}}
}

func (scan *sourceScan) record(path string, inputs []M) {
	entries := sourceEntries{}
	for _, input := range inputs {
		id := StableID(scan.agent, strings.TrimSpace(str(input["externalId"])))
		state := str(input["sourceArchive"])
		// 索引不可用时，只有日志路径和会话号都没变才能沿用旧状态。
		if scan.agent == "codex" && scan.archive[path] == "" {
			state = scan.old[path][id].state
		}
		entries[id] = sourceEntry{state: pickText(state, "unknown")}
	}
	if len(entries) == 0 {
		scan.skip(path, "empty")
		return
	}
	scan.next[path] = entries
}

func (scan *sourceScan) recordDuplicate(path string, inputs []M) {
	entries := sourceEntries{}
	for _, input := range inputs {
		id := StableID(scan.agent, strings.TrimSpace(str(input["externalId"])))
		entries[id] = sourceEntry{state: pickText(str(input["sourceArchive"]), "unknown"), reason: "duplicate"}
	}
	if len(entries) == 0 {
		scan.skip(path, "duplicate")
		return
	}
	scan.next[path] = entries
}

func (scan *sourceScan) needsRead(path string) bool {
	return scan != nil && (scan.rescan || scan.next[path] == nil || scan.next[path][""].reason == "unreadable")
}

// 只信任扫描根目录中实际枚举到的日志，绝不按外部索引里的任意路径打开文件。
// 客户端可能只压缩了原文件而未更新索引，也可能只切换了标记，没有移动日志。
func (scan *sourceScan) codexIndex(roots, files []string) (err error) {
	defer func() {
		if err != nil {
			// 目录只在索引不存在时提供默认值。已存在的索引读取失败不能覆盖上次的归档判断。
			clear(scan.archive)
			delete(scan.next, "")
		}
	}()
	scan.archive = map[string]string{}
	byName := map[string]bool{}
	for _, file := range files {
		state := "active"
		if len(roots) > 1 && roots[1] != "" && strings.HasPrefix(file, roots[1]+string(os.PathSeparator)) {
			state = "archived"
		}
		scan.archive[file] = state
		byName[strings.TrimSuffix(filepath.Base(file), ".zst")] = true
	}
	var dbPath string
	for _, root := range roots {
		if root != "" {
			dbPath = filepath.Join(filepath.Dir(root), "state_5.sqlite")
			break
		}
	}
	if dbPath == "" {
		return nil
	}
	info, err := os.Stat(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("来源索引不是普通文件")
	}
	db, err := OpenSourceDB(dbPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	cols, err := sessionColumns(db, "threads", "id", "archived", "rollout_path")
	if err != nil {
		return err
	}
	sql := "SELECT id,archived,rollout_path FROM threads"
	if cols["source"] {
		sql += " WHERE instr(lower(COALESCE(source,'')),'subagent')=0"
	}
	rows, err := db.Query(sql)
	if err != nil {
		return err
	}
	for _, row := range rows {
		path := filepath.Clean(str(row["rollout_path"]))
		if scan.archive[path] == "" && scan.archive[path+".zst"] != "" {
			path += ".zst"
		}
		if scan.archive[path] != "" {
			if state := archiveFlag(row["archived"]); state != "unknown" {
				scan.archive[path] = state
			}
		} else if id := str(row["id"]); id != "" && !byName[strings.TrimSuffix(filepath.Base(path), ".zst")] {
			if scan.next[""] == nil {
				scan.next[""] = sourceEntries{}
			}
			scan.next[""][StableID("codex", id)] = sourceEntry{state: "unknown", reason: "index"}
		}
	}
	return nil
}

func (scan *sourceScan) save(s *Store, item M, gaps int) error {
	for path, state := range scan.archive {
		for id, entry := range scan.next[path] {
			if entry.reason == "" && state != entry.state {
				scan.next[path] = gomaps.Clone(scan.next[path])
				scan.next[path][id] = sourceEntry{state: state}
			}
		}
	}
	return s.Transaction(func(tx *Store) error {
		for path, old := range scan.old {
			if !gomaps.Equal(old, scan.next[path]) {
				if err := tx.Exec("DELETE FROM source_inventory WHERE agent=? AND source_path=?", scan.agent, path); err != nil {
					return err
				}
			}
		}
		for path, entries := range scan.next {
			if gomaps.Equal(entries, scan.old[path]) {
				continue
			}
			for id, entry := range entries {
				if err := tx.Exec("INSERT INTO source_inventory(agent,source_path,conversation_id,archive_state,reason) VALUES(?,?,?,?,?)", scan.agent, path, id, entry.state, entry.reason); err != nil {
					return err
				}
			}
		}
		if err := tx.RecordSourceHealth(item, gaps); err != nil {
			return err
		}
		return tx.sourceReport(item)
	})
}

func (s *Store) sourceReport(item M) error {
	row, err := s.One(`SELECT h.checked_at AS scanCheckedAt, h.failed_files AS parseFailed, h.suspected_gaps AS partial,
  COUNT(i.agent) AS entries,
	  COUNT(DISTINCT CASE WHEN i.reason IN ('','duplicate') THEN i.conversation_id END) AS recognizedSessions,
	  COUNT(DISTINCT CASE WHEN i.reason IN ('','duplicate') THEN c.id END) AS matchedSessions,
	  COUNT(CASE WHEN i.reason IN ('','duplicate') THEN 1 END) - COUNT(DISTINCT CASE WHEN i.reason IN ('','duplicate') THEN i.conversation_id END) AS duplicates,
  COUNT(CASE WHEN i.reason='empty' THEN 1 END) AS emptyRecords,
  COUNT(CASE WHEN i.reason='subagent' THEN 1 END) AS subagents,
  COUNT(CASE WHEN i.reason='volume' THEN 1 END) AS joinedFiles,
  COUNT(CASE WHEN i.reason='index' THEN 1 END) AS indexOnly,
  (SELECT COUNT(DISTINCT stored.source_path) FROM conversations stored
   WHERE stored.platform=h.agent AND stored.source_path!='' AND NOT EXISTS
   (SELECT 1 FROM source_inventory f WHERE f.agent=h.agent AND f.source_path=stored.source_path)
   AND NOT EXISTS (SELECT 1 FROM source_inventory f WHERE f.agent=h.agent AND f.conversation_id=stored.id AND f.reason='')) AS missingFiles
FROM source_sync_health h LEFT JOIN source_inventory i ON i.agent=h.agent
LEFT JOIN conversations c ON c.id=i.conversation_id AND c.platform=h.agent
WHERE h.agent=? GROUP BY h.agent`, item["agent"])
	if err != nil || row == nil {
		return err
	}
	// 旧版本只有上次检查时间。尚未生成清单时不能把全部源文件误报为缺失。
	if integer(item["detectedFiles"]) > 0 && integer(row["entries"]) == 0 {
		return nil
	}
	reasons := M{}
	for _, k := range []string{"missingFiles", "indexOnly", "emptyRecords", "duplicates", "subagents", "joinedFiles", "parseFailed", "partial"} {
		reasons[k] = integer(row[k])
	}
	item["recognizedSessions"] = integer(row["recognizedSessions"])
	item["matchedSessions"] = integer(row["matchedSessions"])
	reasons["notStored"] = integer(row["recognizedSessions"]) - integer(row["matchedSessions"])
	item["scanCheckedAt"] = row["scanCheckedAt"]
	item["uncollectedReasons"] = reasons
	return nil
}

// 一个数据库共用一个修改时间。只比较实际会展示的会话和消息字段，避免另一个会话的写入使续聊稿失效。
func (s *Store) sameSourceHistory(in M) (bool, error) {
	id := StableID(str(in["platform"]), str(in["externalId"]))
	rows := maps(in["messages"])
	found, err := s.One(`SELECT attachment_count FROM conversations WHERE id=? AND source_path=? AND (title=? OR ?)
		AND workspace_cwd=? AND model=? AND message_count=?`,
		id, in["sourcePath"], in["title"], truth(in["preserveSourceTitle"]), in["workspaceCwd"], in["model"], len(rows))
	if err != nil || found == nil {
		return false, err
	}
	old, err := s.Query(`SELECT external_id,role,content,thinking,created_at FROM messages WHERE conversation_id=? ORDER BY seq`, id)
	if err != nil || len(old) != len(rows) {
		return false, err
	}
	var files []M
	if integer(found["attachment_count"]) > 0 {
		files, err = s.Query(`SELECT m.seq,a.filename,a.sha256,a.local_path FROM attachments a
			JOIN messages m ON m.id=a.message_id WHERE a.conversation_id=? ORDER BY m.seq,a.rowid`, id)
		if err != nil {
			return false, err
		}
	}
	for i, row := range rows {
		prev := old[i]
		if prev["external_id"] != row["externalId"] || prev["role"] != row["role"] || prev["content"] != row["content"] ||
			str(prev["thinking"]) != str(row["thinking"]) || row["createdAt"] != nil && prev["created_at"] != row["createdAt"] {
			return false, nil
		}
		// 本机副本缺失或同名文件内容改变时，重扫仍需进入原有的附件保存流程。
		for _, f := range maps(row["attachments"]) {
			if len(files) == 0 || integer(files[0]["seq"]) != i || files[0]["filename"] != f["filename"] {
				return false, nil
			}
			if raw := str(f["dataUrl"]); raw != "" {
				_, data, ok := strings.Cut(raw, ";base64,")
				if !ok || !storeFileExists(str(files[0]["local_path"])) {
					return false, nil
				}
				sum := sha256.New()
				if _, err := io.Copy(sum, base64.NewDecoder(base64.StdEncoding, strings.NewReader(data))); err != nil {
					return false, err
				}
				if hex.EncodeToString(sum.Sum(nil)) != files[0]["sha256"] {
					return false, nil
				}
			}
			files = files[1:]
		}
	}
	return len(files) == 0, nil
}
