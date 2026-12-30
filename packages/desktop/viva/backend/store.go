package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

func StableID(platform, externalID string) string { return hash(platform + "::" + externalID)[:24] }

func storeTags(raw any) []string {
	var out []string
	if json.Unmarshal([]byte(str(raw)), &out) != nil || out == nil {
		return []string{}
	}
	return out
}

func storeUnique(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, value := range items {
		v := strings.TrimSpace(value)
		if v != "" && !seen[v] {
			out = append(out, v)
			seen[v] = true
		}
	}
	return out
}

// 来源没有明确的归档信息时不能把历史记录算作未归档。
const sourceArchiveSQL = `COALESCE((SELECT MIN(i.archive_state) FROM source_inventory i
  WHERE i.agent=c.platform AND i.conversation_id=c.id AND i.reason='' AND i.archive_state IN ('active','archived')
  HAVING MIN(i.archive_state)=MAX(i.archive_state)),'unknown')`
const conversationColumns = "c.*," + sourceArchiveSQL + " AS source_archive"

func storeSummary(row M) M {
	if row == nil {
		return nil
	}
	return M{"id": row["id"], "externalId": row["external_id"], "platform": row["platform"], "importOrigin": str(row["import_origin"]),
		"title": row["title"], "url": row["url"], "model": row["model"], "workspaceCwd": row["workspace_cwd"],
		"tags": storeTags(row["tags_json"]), "starred": truth(row["starred"]), "messageCount": integer(row["message_count"]),
		"attachmentCount": integer(row["attachment_count"]), "preview": row["preview"], "createdAt": row["created_at"],
		"updatedAt": row["updated_at"], "syncedAt": row["synced_at"], "sourcePath": row["source_path"],
		"sourceArchive": pickText(row["source_archive"], "unknown")}
}

const attachmentCols = `a.id,a.conversation_id AS conversationId,a.message_id AS messageId,a.sha256,a.filename,
	a.mime_type AS mimeType,a.size_bytes AS sizeBytes,a.local_path AS localPath,a.source_url AS sourceUrl,a.created_at AS createdAt`

func (s *Store) Conversation(id string) (M, error) {
	var out M
	err := s.View(func(tx *Store) error {
		row, err := tx.One("SELECT "+conversationColumns+" FROM conversations c WHERE c.id=?", id)
		if err != nil || row == nil {
			return err
		}
		files, err := tx.Query("SELECT "+attachmentCols+" FROM attachments a WHERE a.conversation_id=?", id)
		if err != nil {
			return err
		}
		byMessage := map[string][]M{}
		for _, file := range files {
			key := str(file["messageId"])
			byMessage[key] = append(byMessage[key], file)
		}
		messages, err := tx.Query(`SELECT id,conversation_id AS conversationId,seq,external_id AS externalId,
			role,content,thinking,created_at AS createdAt FROM messages WHERE conversation_id=? ORDER BY seq`, id)
		if err != nil {
			return err
		}
		for _, msg := range messages {
			items := byMessage[str(msg["id"])]
			if items == nil {
				items = []M{}
			}
			msg["attachments"] = items
			msg["seq"] = integer(msg["seq"])
		}
		out = storeSummary(row)
		out["messages"] = messages
		return nil
	})
	return out, err
}

func (s *Store) Attachment(id string) (M, error) {
	return s.One("SELECT "+attachmentCols+" FROM attachments a WHERE a.id=?", id)
}

func (s *Store) HasAttachment(platform, externalID, sourceURL string) (bool, error) {
	if externalID == "" || sourceURL == "" {
		return false, nil
	}
	r, err := s.One("SELECT local_path FROM attachments WHERE conversation_id=? AND source_url=? AND local_path!='' LIMIT 1", StableID(platform, strings.TrimSpace(externalID)), sourceURL)
	if err != nil || r == nil {
		return false, err
	}
	info, err := os.Stat(str(r["local_path"]))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && info.Mode().IsRegular(), err
}

func (s *Store) Update(id string, patch M) (M, error) {
	var out M
	err := s.Transaction(func(tx *Store) error {
		r, err := tx.One("SELECT "+conversationColumns+" FROM conversations c WHERE c.id=?", id)
		if err != nil || r == nil {
			return err
		}
		refresh := false
		if value, ok := patch["title"]; ok {
			title := storeClip(strings.TrimSpace(str(value)), 200)
			if title == "" {
				return errors.New("标题不能为空")
			}
			if err := tx.Exec("INSERT OR IGNORE INTO manual_titles(conversation_id) VALUES(?)", id); err != nil {
				return err
			}
			r["title"] = title
			refresh = true
		}
		if value, ok := patch["tags"]; ok {
			tags := storeUnique(texts(value))
			r["tags_json"] = jsonText(tags[:min(20, len(tags))])
			refresh = true
		}
		if value, ok := patch["starred"]; ok {
			r["starred"] = truth(value)
		}
		if err := tx.Exec("UPDATE conversations SET title=?,tags_json=?,starred=? WHERE id=?", r["title"], r["tags_json"], r["starred"], id); err != nil {
			return err
		}
		if refresh {
			if err := tx.rebuildOne(id, true); err != nil {
				return err
			}
		}
		out = storeSummary(r)
		return nil
	})
	return out, err
}

func (s *Store) ToggleStar(id string) (*bool, error) {
	var value *bool
	err := s.Transaction(func(tx *Store) error {
		row, err := tx.One("SELECT starred FROM conversations WHERE id=?", id)
		if err != nil || row == nil {
			return err
		}
		next := !truth(row["starred"])
		value = &next
		return tx.Exec("UPDATE conversations SET starred=? WHERE id=?", next, id)
	})
	return value, err
}

func (s *Store) Tags() ([]M, error) {
	rows, err := s.Query("SELECT tags_json FROM conversations WHERE tags_json!='[]' AND tags_json!=''")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, row := range rows {
		for _, v := range storeUnique(storeTags(row["tags_json"])) {
			counts[v]++
		}
	}
	result := make([]M, 0, len(counts))
	for tag, count := range counts {
		result = append(result, M{"tag": tag, "count": count})
	}
	slices.SortFunc(result, func(a, b M) int {
		if delta := integer(b["count"]) - integer(a["count"]); delta != 0 {
			return delta
		}
		return storeTagOrder(str(a["tag"]), str(b["tag"]))
	})
	return result, nil
}

func (s *Store) Delete(id string) (bool, error) {
	n, err := s.Batch("delete", []string{id}, "")
	return n > 0, err
}

func (s *Store) Batch(action string, ids []string, tag string) (int, error) {
	ids = storeUnique(ids)
	tag = strings.TrimSpace(tag)
	if len(ids) == 0 || action == "addTag" && tag == "" {
		return 0, nil
	}
	count := 0
	err := s.Transaction(func(tx *Store) error {
		for batch := range slices.Chunk(ids, 500) {
			args := array(batch)
			where := " IN (" + sqlSlots(len(batch)) + ")"
			switch action {
			case "delete":
				// 清单会随目录移除而收缩。以稳定会话号单独记住本机删除，避免新路径的旧副本自动补回。
				if err := tx.Exec("INSERT OR REPLACE INTO source_scan_cache(source_path,mtime_ms,status,updated_at) "+
					"SELECT 'deleted:' || id,source_mtime_ms,'deleted',? FROM conversations "+
					"WHERE platform IN ('claude_code','antigravity','codex') AND source_path<>'' AND id"+where, append([]any{now()}, args...)...); err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM search_fts WHERE conversation_id"+where, args...); err != nil {
					return err
				}
				n, err := tx.Changes("DELETE FROM conversations WHERE id"+where, args...)
				if err != nil {
					return err
				}
				count += n
			case "star", "unstar":
				n, err := tx.Changes("UPDATE conversations SET starred=? WHERE id"+where, append([]any{action == "star"}, args...)...)
				if err != nil {
					return err
				}
				count += n
			case "addTag":
				rows, err := tx.Query("SELECT id,tags_json FROM conversations WHERE id"+where, args...)
				if err != nil {
					return err
				}
				for _, row := range rows {
					current := storeUnique(storeTags(row["tags_json"]))
					if slices.Contains(current, tag) || len(current) >= 20 {
						continue
					}
					id := str(row["id"])
					if err := tx.Exec("UPDATE conversations SET tags_json=? WHERE id=?", jsonText(append(current, tag)), id); err != nil {
						return err
					}
					if err := tx.rebuildOne(id, true); err != nil {
						return err
					}
					count++
				}
			default:
				return fmt.Errorf("无效批量操作 %q", action)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SourceRecord(path string) (M, error) {
	return s.One("SELECT mtime_ms AS mtimeMs,status,updated_at AS updatedAt FROM source_scan_cache WHERE source_path=?", path)
}

func (s *Store) SetSourceScanMtime(path string, mtimeMs float64, status string) error {
	if status == "" {
		status = "synced"
	}
	return s.Exec(`INSERT INTO source_scan_cache(source_path,mtime_ms,status,updated_at) VALUES(?,?,?,?)
		ON CONFLICT(source_path) DO UPDATE SET mtime_ms=excluded.mtime_ms,status=excluded.status,updated_at=excluded.updated_at`, path, mtimeMs, status, now())
}

// 旧标题可能在系统提示中间就被截断。用归档的完整发言回填，避免依赖原文件仍在或时间戳变化。
func (s *Store) repairWorkBuddyTitles() error {
	rows, err := s.Query(`SELECT id,title,preview FROM conversations WHERE platform='workbuddy'
		AND (title LIKE '<system-reminder%' OR preview LIKE '<system-reminder%'
			OR title LIKE '<user_query%' OR preview LIKE '<user_query%'
			OR title LIKE '<query%' OR preview LIKE '<query%')`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.Transaction(func(tx *Store) error {
			id := str(row["id"])
			msgs, err := tx.Query("SELECT role,content FROM messages WHERE conversation_id=? ORDER BY seq", id)
			if err != nil {
				return err
			}
			title, preview := str(row["title"]), str(row["preview"])
			if workBuddyStaleTitle(title, msgs) {
				title = collectTitle(workBuddyTitle("", msgs), "WorkBuddy "+id[:min(8, len(id))])
			}
			if workBuddyWrapped(preview) {
				preview = workBuddyPreview(msgs)
			}
			if title == row["title"] && preview == row["preview"] {
				return nil
			}
			n, err := tx.Changes("UPDATE conversations SET title=?,preview=? WHERE id=? AND title=? AND preview=?", title, preview, id, row["title"], row["preview"])
			if err != nil || n == 0 || title == row["title"] {
				return err
			}
			return tx.rebuildOne(id, true)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) PrepareSourceCheck(agent string) error {
	if agent == "workbuddy" {
		return s.repairWorkBuddyTitles()
	}
	if agent != "antigravity" && agent != "deepseek_harness" {
		return nil
	}
	return s.Exec(`INSERT INTO source_scan_cache(source_path,mtime_ms,status,updated_at)
		SELECT source_path,source_mtime_ms,'recheck',synced_at FROM conversations
		WHERE platform=? AND source_path!='' AND (platform='deepseek_harness' OR workspace_cwd='')
		AND NOT EXISTS (SELECT 1 FROM source_sync_health WHERE agent=?)
		ON CONFLICT(source_path) DO UPDATE SET status='recheck' WHERE source_scan_cache.status='synced'`, agent, agent)
}

func (s *Store) FillSourceWorkspace(agent, path, cwd string) (int, error) {
	return s.Changes("UPDATE conversations SET workspace_cwd=? WHERE platform=? AND source_path=? AND workspace_cwd=''", cwd, agent, path)
}

func (s *Store) RecordSourceHealth(item M, suspectedGaps int) error {
	checked := now()
	var success any
	failed := len(array(item["errors"]))
	if integer(item["scannedFiles"]) > 0 && failed == 0 {
		success = checked
	}
	return s.Exec(`INSERT INTO source_sync_health (agent,checked_at,last_success_at,skipped_unchanged,suspected_gaps,failed_files)
		VALUES (?,?,?,?,?,?) ON CONFLICT(agent) DO UPDATE SET checked_at=excluded.checked_at,
		last_success_at=COALESCE(excluded.last_success_at,source_sync_health.last_success_at),
		skipped_unchanged=excluded.skipped_unchanged,suspected_gaps=excluded.suspected_gaps,failed_files=excluded.failed_files`,
		str(item["agent"]), checked, success, integer(item["skippedUnchanged"]), suspectedGaps, max(0, failed-suspectedGaps))
}

func (s *Store) SourceHealth() ([]M, error) {
	return s.Query(`SELECT agent,checked_at AS checkedAt,last_success_at AS lastSuccessAt,
		skipped_unchanged AS skippedUnchanged,suspected_gaps AS suspectedGaps,failed_files AS failedFiles
		FROM source_sync_health ORDER BY agent`)
}
