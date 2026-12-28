package backend

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func storeFileSize(path string) int64 {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return info.Size()
	}
	return 0
}

type attachmentScan struct {
	files              int
	bytes, orphanBytes int64
	orphan             []os.FileInfo
}

func (s *Store) scanFiles(references bool) (attachmentScan, error) {
	var scan attachmentScan
	names := map[string]bool{}
	if references {
		rows, err := s.Query("SELECT DISTINCT local_path FROM attachments WHERE local_path!=''")
		if err != nil {
			return scan, err
		}
		for _, row := range rows {
			names[filepath.Base(str(row["local_path"]))] = true
		}
	}
	dir := filepath.Join(s.Dir, "attachments")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return scan, nil
	}
	if err != nil {
		return scan, err
	}
	for _, file := range entries {
		if !file.Type().IsRegular() {
			continue
		}
		info, err := file.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return scan, err
		}
		scan.files++
		scan.bytes += info.Size()
		if references && !names[file.Name()] {
			scan.orphan = append(scan.orphan, info)
			scan.orphanBytes += info.Size()
		}
	}
	return scan, nil
}

func (s *Store) Stats() (M, error) {
	var result M
	err := s.View(func(tx *Store) error {
		counts, err := tx.One(`SELECT count(*) totalConversations,
			coalesce(sum(message_count),0) totalMessages,
			coalesce(sum(attachment_count),0) totalAttachments,
			coalesce(sum(starred=1),0) starredCount FROM conversations`)
		if err != nil {
			return err
		}
		rows, err := tx.Query("SELECT platform,count(*) cnt FROM conversations GROUP BY platform")
		if err != nil {
			return err
		}
		byPlatform := M{}
		for _, row := range rows {
			byPlatform[str(row["platform"])] = integer(row["cnt"])
		}
		result = counts
		result["byPlatform"] = byPlatform
		result["dbIntegrity"] = tx.conn.integrity
		return nil
	})
	if err != nil {
		return nil, err
	}
	scan, err := s.scanFiles(false)
	if err != nil {
		return nil, err
	}
	result["dataDir"] = s.Dir
	result["attachmentsSizeBytes"] = scan.bytes
	result["dbSizeBytes"] = storeFileSize(filepath.Join(s.Dir, "memodock.db"))
	result["lastBackupAt"] = nil
	backups, err := s.Backups()
	if err != nil {
		return nil, err
	}
	for _, backup := range backups {
		if strings.HasPrefix(str(backup["filename"]), "memodock-") {
			result["lastBackupAt"] = backup["createdAt"]
			break
		}
	}
	return result, nil
}

func (s *Store) indexCounts() (M, error) {
	r, err := s.One(`SELECT
		(SELECT count(*) FROM conversations) AS conversationCount,
		(SELECT count(*) FROM messages) AS messageCount,
		(SELECT count(*) FROM attachments) AS attachmentRowCount,
		(SELECT count(*) FROM search_fts) AS ftsDocumentCount,
		EXISTS(SELECT id FROM conversations EXCEPT SELECT conversation_id FROM search_fts) AS missing`)
	if err != nil {
		return nil, err
	}
	r["ftsConsistent"] = !truth(r["missing"]) && r["conversationCount"] == r["ftsDocumentCount"]
	delete(r, "missing")
	return r, nil
}

func (s *Store) Diagnose() (M, error) {
	var report M
	err := s.View(func(tx *Store) error {
		journal, err := tx.One("PRAGMA journal_mode")
		if err != nil {
			return err
		}
		check, err := tx.One("PRAGMA quick_check(1)")
		if err != nil {
			return err
		}
		report, err = tx.indexCounts()
		if err != nil {
			return err
		}
		scan, err := tx.scanFiles(true)
		if err != nil {
			return err
		}
		report["journalMode"] = journal["journal_mode"]
		report["quickCheck"] = check["quick_check"]
		report["ok"] = check["quick_check"] == "ok" && truth(report["ftsConsistent"])
		report["integrityStatus"] = tx.conn.integrity
		report["attachmentsSizeBytes"] = scan.bytes
		report["diskAttachmentCount"] = scan.files
		report["orphanAttachmentCount"] = len(scan.orphan)
		report["orphanAttachmentBytes"] = scan.orphanBytes
		return nil
	})
	if err != nil {
		return nil, err
	}
	path := filepath.Join(s.Dir, "memodock.db")
	report["dbSizeBytes"] = storeFileSize(path)
	report["walSizeBytes"] = storeFileSize(path + "-wal")
	backups, err := s.Backups()
	if err != nil {
		return nil, err
	}
	count := 0
	for _, b := range backups {
		if strings.HasPrefix(str(b["filename"]), "memodock-") {
			count++
		}
	}
	report["backupCount"] = count
	report["checkedAt"] = now()
	return report, nil
}

func (s *Store) Cleanup() (M, error) {
	var result M
	// 写锁覆盖引用扫描和清理，避免把另一个写入事务正在登记的附件视为孤立文件。
	err := s.Transaction(func(tx *Store) error {
		dir := filepath.Join(tx.Dir, "attachments")
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("附件目录无效")
		}
		scan, err := tx.scanFiles(true)
		if err != nil {
			return err
		}
		removed := 0
		var freed int64
		failures := []string{}
		for _, entry := range scan.orphan {
			path := filepath.Join(dir, entry.Name())
			current, err := os.Lstat(path)
			if err == nil && !os.SameFile(entry, current) {
				err = errors.New("扫描后文件已更换")
			}
			if err == nil {
				err = os.Remove(path)
			}
			if err != nil {
				failures = append(failures, entry.Name()+": "+err.Error())
				continue
			}
			removed++
			freed += entry.Size()
		}
		result = M{"removedFiles": removed, "freedBytes": freed, "remainingFiles": scan.files - removed, "errors": failures}
		return nil
	})
	return result, err
}

func (s *Store) Backup() (M, error) { return s.makeBackup("memodock") }

func (s *Store) makeBackup(prefix string) (M, error) {
	if s.Readonly {
		return nil, errors.New("只读连接不能创建备份")
	}
	ts := strings.NewReplacer(":", "-", ".", "-").Replace(now())
	var nonce [3]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	path := filepath.Join(s.Dir, "backups", fmt.Sprintf("%s-%s-%x.db", prefix, ts, nonce))
	if err := s.Exec("VACUUM INTO ?", path); err != nil {
		return nil, err
	}
	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return M{"path": path, "sizeBytes": stat.Size(), "createdAt": now()}, nil
}

func (s *Store) Backups() ([]M, error) {
	dir := filepath.Join(s.Dir, "backups")
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []M{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := make([]M, 0, len(files))
	for _, f := range files {
		name := f.Name()
		if !f.Type().IsRegular() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".db") {
			continue
		}
		info, err := f.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		kind := "snapshot"
		if strings.HasPrefix(name, "corrupt-") {
			kind = "corrupt"
		} else if strings.HasPrefix(name, "pre-restore-") {
			kind = "pre-restore"
		}
		result = append(result, M{"filename": name, "path": filepath.Join(dir, name), "sizeBytes": info.Size(), "createdAt": iso(info.ModTime()), "kind": kind})
	}
	slices.SortFunc(result, func(a, b M) int {
		if delta := strings.Compare(str(b["createdAt"]), str(a["createdAt"])); delta != 0 {
			return delta
		}
		return strings.Compare(str(b["filename"]), str(a["filename"]))
	})
	return result, nil
}

func (s *Store) Restore(filename string) (M, error) {
	filename = strings.TrimSpace(filename)
	if s.Readonly || s.inTx {
		return nil, errors.New("当前连接不支持恢复")
	}
	if filename == "" || strings.Contains(filename, "..") || strings.ContainsAny(filename, "/\\\x00") || !strings.HasSuffix(filename, ".db") {
		return nil, errors.New("非法的备份文件名")
	}
	path := filepath.Join(s.Dir, "backups", filename)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("未找到备份文件：%s: %w", filename, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("备份文件无效或为空")
	}
	source, err := OpenSourceDB(path)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	if err := source.quickCheck(); err != nil {
		return nil, fmt.Errorf("备份库完整性校验失败：%w", err)
	}
	for _, table := range []string{"conversations", "messages", "attachments"} {
		row, err := source.One("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", table)
		if err != nil {
			return nil, err
		}
		if row == nil {
			return nil, fmt.Errorf("备份库缺少必要数据表：%s", table)
		}
	}
	// 在临时库内补齐旧版结构与索引。全部检查通过后才允许触碰当前库。
	file, err := os.CreateTemp(s.Dir, ".restore-*.db")
	if err != nil {
		return nil, err
	}
	tmp := file.Name()
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		defer os.Remove(tmp + suffix)
	}
	if err = file.Close(); err != nil {
		return nil, err
	}
	staged, err := openSQLite(s.Dir, tmp, false)
	if err != nil {
		return nil, err
	}
	defer staged.Close()
	if err = staged.copyDatabaseFrom(source); err != nil {
		return nil, err
	}
	if err = staged.Exec("PRAGMA trusted_schema=OFF; PRAGMA foreign_keys=ON;" + archiveSchema + workSchema); err != nil {
		return nil, err
	}
	if err = staged.rebaseSnapshot(); err != nil {
		return nil, err
	}
	if _, err = staged.Query("SELECT " + attachmentCols + " FROM attachments a LIMIT 0"); err != nil {
		return nil, err
	}
	if _, err = staged.Query("SELECT external_id,title,url,model,workspace_cwd,tags_json,starred,message_count,attachment_count,preview,created_at,updated_at,synced_at,source_path,source_mtime_ms FROM conversations LIMIT 0"); err != nil {
		return nil, err
	}
	if _, err = staged.Query("SELECT id,conversation_id,seq,external_id,role,content,thinking,created_at FROM messages LIMIT 0"); err != nil {
		return nil, err
	}
	// 索引行数一致也可能缺少检索字段，先确认来源状态和全文搜索都能读取。
	if _, err = staged.Query("SELECT agent,source_path,conversation_id,archive_state,reason FROM source_inventory LIMIT 0"); err != nil {
		return nil, err
	}
	if _, err = staged.Query("SELECT conversation_id,title_tokens,body_tokens,attachment_tokens FROM search_fts WHERE search_fts MATCH 'memodock' LIMIT 0"); err != nil {
		return nil, err
	}
	counts, err := staged.indexCounts()
	if err != nil {
		return nil, err
	}
	if !truth(counts["ftsConsistent"]) {
		if _, err = staged.RebuildIndex(); err != nil {
			return nil, err
		}
	}
	if err = staged.quickCheck(); err != nil {
		return nil, err
	}
	var result M
	err = s.withConn(func(tx *Store) error {
		backup, err := tx.makeBackup("pre-restore")
		if err != nil {
			return err
		}
		if err = tx.copyDatabaseFrom(staged); err != nil {
			return err
		}
		tx.conn.integrity = "ok"
		stats, err := tx.Stats()
		if err != nil {
			return err
		}
		result = M{"ok": true, "restoredFrom": filename, "preRestoreBackup": backup["path"], "stats": stats}
		return nil
	})
	return result, err
}
