package backend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 保留归档、召回和接力的原表名及字段，允许直接读取已有用户目录。
const archiveSchema = `
      CREATE TABLE IF NOT EXISTS conversations (
        id TEXT PRIMARY KEY,
        external_id TEXT NOT NULL,
        platform TEXT NOT NULL,
        title TEXT NOT NULL,
        url TEXT NOT NULL DEFAULT '',
        model TEXT NOT NULL DEFAULT '',
        workspace_cwd TEXT NOT NULL DEFAULT '',
        tags_json TEXT NOT NULL DEFAULT '[]',
        starred INTEGER NOT NULL DEFAULT 0,
        message_count INTEGER NOT NULL DEFAULT 0,
        attachment_count INTEGER NOT NULL DEFAULT 0,
        preview TEXT NOT NULL DEFAULT '',
        created_at TEXT NOT NULL,
        updated_at TEXT NOT NULL,
        synced_at TEXT NOT NULL,
        source_path TEXT NOT NULL DEFAULT '',
        source_mtime_ms REAL NOT NULL DEFAULT 0,
        import_origin TEXT NOT NULL DEFAULT '',
        UNIQUE(platform, external_id)
      );

      CREATE INDEX IF NOT EXISTS idx_conv_platform_updated
        ON conversations(platform, updated_at DESC);
      CREATE INDEX IF NOT EXISTS idx_conv_updated
        ON conversations(updated_at DESC);
      CREATE INDEX IF NOT EXISTS idx_conv_source_path
        ON conversations(source_path);

      CREATE TABLE IF NOT EXISTS manual_titles (
        conversation_id TEXT PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE
      );

      CREATE TABLE IF NOT EXISTS messages (
        id TEXT PRIMARY KEY,
        conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
        seq INTEGER NOT NULL,
        external_id TEXT NOT NULL DEFAULT '',
        role TEXT NOT NULL,
        content TEXT NOT NULL,
        thinking TEXT NOT NULL DEFAULT '',
        created_at TEXT NOT NULL
      );

      CREATE INDEX IF NOT EXISTS idx_msg_conv_seq
        ON messages(conversation_id, seq ASC);

      CREATE INDEX IF NOT EXISTS idx_msg_conv_role_time
        ON messages(conversation_id, role, created_at);

      CREATE TABLE IF NOT EXISTS attachments (
        id TEXT PRIMARY KEY,
        conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
        message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
        sha256 TEXT NOT NULL,
        filename TEXT NOT NULL,
        mime_type TEXT NOT NULL,
        size_bytes INTEGER NOT NULL DEFAULT 0,
        local_path TEXT NOT NULL DEFAULT '',
        source_url TEXT NOT NULL DEFAULT '',
        created_at TEXT NOT NULL
      );

      CREATE INDEX IF NOT EXISTS idx_att_conv ON attachments(conversation_id);
      CREATE INDEX IF NOT EXISTS idx_att_msg ON attachments(message_id);

      CREATE TABLE IF NOT EXISTS source_scan_cache (
        source_path TEXT PRIMARY KEY,
        mtime_ms REAL NOT NULL,
        status TEXT NOT NULL,
        updated_at TEXT NOT NULL
      );

      CREATE TABLE IF NOT EXISTS source_inventory (
        agent TEXT NOT NULL,
        source_path TEXT NOT NULL,
        conversation_id TEXT NOT NULL,
        archive_state TEXT NOT NULL,
        reason TEXT NOT NULL DEFAULT '',
        PRIMARY KEY(agent, source_path, conversation_id)
      ) WITHOUT ROWID;

      CREATE INDEX IF NOT EXISTS idx_source_identity
        ON source_inventory(agent,conversation_id) WHERE reason='';

      CREATE TABLE IF NOT EXISTS source_sync_health (
        agent TEXT PRIMARY KEY,
        checked_at TEXT NOT NULL,
        last_success_at TEXT,
        skipped_unchanged INTEGER NOT NULL,
        suspected_gaps INTEGER NOT NULL,
        failed_files INTEGER NOT NULL
      );

      CREATE TABLE IF NOT EXISTS recall_contexts (
        process_id TEXT PRIMARY KEY,
        caller_id TEXT NOT NULL DEFAULT 'unknown',
        created_at TEXT NOT NULL,
        updated_at TEXT NOT NULL
      );

      CREATE TABLE IF NOT EXISTS recall_deliveries (
        id TEXT PRIMARY KEY,
        process_id TEXT NOT NULL,
        caller_id TEXT NOT NULL DEFAULT 'unknown',
        query TEXT NOT NULL,
        alternatives_json TEXT NOT NULL DEFAULT '[]',
        delivered_units_json TEXT NOT NULL DEFAULT '[]',
        evidence_json TEXT NOT NULL DEFAULT '[]',
        delivered_tokens INTEGER NOT NULL DEFAULT 0,
        hit_count INTEGER NOT NULL DEFAULT 0,
        status TEXT NOT NULL DEFAULT 'ok',
        created_at TEXT NOT NULL
      );

      CREATE INDEX IF NOT EXISTS idx_recall_deliveries_proc
        ON recall_deliveries(process_id, created_at DESC);
      CREATE INDEX IF NOT EXISTS idx_recall_deliveries_created
        ON recall_deliveries(created_at DESC);

      CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
        conversation_id UNINDEXED,
        title_tokens,
        body_tokens,
        attachment_tokens,
        tokenize = 'unicode61'
      );
  CREATE TABLE IF NOT EXISTS relay_links (
    conversation_id TEXT PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE,
    project TEXT NOT NULL
  );
  CREATE TABLE IF NOT EXISTS relay_marks (
    project TEXT NOT NULL, stamp TEXT NOT NULL,
    conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    message_id TEXT NOT NULL, kind TEXT NOT NULL, summary TEXT NOT NULL,
    retired_by TEXT NOT NULL, changed_at TEXT NOT NULL,
    PRIMARY KEY(project, stamp)
  );
  CREATE INDEX IF NOT EXISTS idx_relay_message ON relay_marks(message_id);
  CREATE TABLE IF NOT EXISTS relay_progress (
    id INTEGER PRIMARY KEY, project TEXT NOT NULL, goal TEXT NOT NULL, created_at TEXT NOT NULL
  );
  CREATE INDEX IF NOT EXISTS idx_relay_progress ON relay_progress(project, id DESC);
  CREATE TABLE IF NOT EXISTS relay_items (
    progress_id INTEGER NOT NULL REFERENCES relay_progress(id) ON DELETE CASCADE,
    message_id TEXT NOT NULL, stamp TEXT NOT NULL, kind TEXT NOT NULL, PRIMARY KEY(progress_id, stamp)
  );
  CREATE TABLE IF NOT EXISTS relay_proposals (
    id TEXT PRIMARY KEY, project TEXT NOT NULL, conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    message_id TEXT NOT NULL, stamp TEXT NOT NULL, kind TEXT NOT NULL, summary TEXT NOT NULL, created_at TEXT NOT NULL
  );
  CREATE INDEX IF NOT EXISTS idx_relay_proposals ON relay_proposals(project);
  -- 首次识别多目录时仅复查已有反重力会话的目录，保持旧缓存与其他来源的同步状态。
  INSERT INTO source_scan_cache(source_path,mtime_ms,status,updated_at)
    SELECT source_path,source_mtime_ms,'recheck',synced_at FROM conversations
    WHERE NOT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='conversation_folders')
      AND platform='antigravity' AND source_path<>''
    ON CONFLICT(source_path) DO UPDATE SET status='recheck'
      WHERE source_scan_cache.status IN ('synced','synced-media-v1');
  CREATE TABLE IF NOT EXISTS conversation_folders (
    conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    folder TEXT NOT NULL, PRIMARY KEY(conversation_id,folder)
  );
  CREATE TABLE IF NOT EXISTS project_folders (
    folder TEXT PRIMARY KEY, project TEXT NOT NULL CHECK(project<>folder)
  );
  CREATE TABLE IF NOT EXISTS project_options (
    project TEXT PRIMARY KEY, automatic INTEGER NOT NULL DEFAULT 1,
    personal INTEGER NOT NULL DEFAULT 0
  );
  CREATE TABLE IF NOT EXISTS project_hidden (
    project TEXT NOT NULL, item TEXT NOT NULL, PRIMARY KEY(project,item)
  );
  CREATE TABLE IF NOT EXISTS personal_rules (
    project TEXT NOT NULL, message_id TEXT NOT NULL, approved_hash TEXT NOT NULL,
    PRIMARY KEY(project,message_id)
  );
  CREATE TABLE IF NOT EXISTS relay_cursor (
    project TEXT NOT NULL, conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL, PRIMARY KEY(project, conversation_id)
  );
`

var storeOpenMu sync.Mutex

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("缺少归档目录")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for _, sub := range []string{"attachments", "backups"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0700); err != nil {
			return nil, err
		}
	}
	storeOpenMu.Lock()
	defer storeOpenMu.Unlock()
	started := time.Now()
	for attempt := 0; ; attempt++ {
		s, err := openArchive(dir)
		if err == nil {
			return s, nil
		}
		switch sqliteCode(err) {
		case 5, 6:
			if attempt >= 3 || time.Since(started) >= 8*time.Second {
				return nil, err
			}
			time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
		case 11, 26:
			return recoverArchive(dir, err)
		default:
			return nil, err
		}
	}
}

func openArchive(dir string) (*Store, error) {
	s, err := openSQLite(dir, filepath.Join(dir, "memodock.db"), false)
	if err != nil {
		return nil, err
	}
	if err = s.Exec("PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA foreign_keys=ON"); err == nil {
		err = s.quickCheck()
	}
	if err == nil {
		err = s.ensureArchiveSchema()
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// 打开旧库和恢复快照共用迁移。旧记录不根据标签或外部 ID 猜测来源。
func (s *Store) ensureArchiveSchema() error {
	if err := s.Exec(archiveSchema); err != nil {
		return err
	}
	return s.Transaction(func(tx *Store) error {
		col, err := tx.One("SELECT 1 FROM pragma_table_info('conversations') WHERE name='import_origin'")
		if err != nil || col != nil {
			return err
		}
		return tx.Exec("ALTER TABLE conversations ADD COLUMN import_origin TEXT NOT NULL DEFAULT ''")
	})
}

func (s *Store) quickCheck() error {
	r, err := s.One("PRAGMA quick_check(1)")
	if err != nil {
		return err
	}
	if result := str(r["quick_check"]); result != "ok" {
		return &sqliteError{11, "integrity failure: " + result}
	}
	return nil
}

// 只有明确的损坏错误才能进入隔离流程。日志与共享内存和主库一并隔离，保留可救援的事务。
func recoverArchive(dir string, cause error) (*Store, error) {
	path := filepath.Join(dir, "memodock.db")
	dest := filepath.Join(dir, "backups", fmt.Sprintf("corrupt-%d-%x.db", time.Now().UnixMilli(), time.Now().UnixNano()&0xffff))
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return nil, errors.Join(cause, err)
	}
	var moved []string
	for _, suffix := range []string{"", "-wal", "-shm"} {
		err := os.Rename(path+suffix, dest+suffix)
		if suffix != "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			for _, previous := range moved {
				err = errors.Join(err, os.Rename(dest+previous, path+previous))
			}
			return nil, errors.Join(cause, err)
		}
		moved = append(moved, suffix)
	}
	s, err := openArchive(dir)
	if err != nil {
		return nil, errors.Join(cause, err)
	}
	conv, msgs, err := s.salvage(dest)
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.conn.integrity = fmt.Sprintf("recovered (salvaged %d conversations, %d messages; %s)", conv, msgs, cause)
	return s, nil
}

func (s *Store) salvage(path string) (int, int, error) {
	src, err := OpenSourceDB(path)
	if err != nil {
		if sqliteCode(err) == 26 || sqliteCode(err) == 11 {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	defer src.Close()
	counts := map[string]int{}
	err = s.Transaction(func(tx *Store) error {
		for _, table := range []string{"conversations", "manual_titles", "messages", "attachments", "relay_links", "relay_marks", "relay_progress", "relay_items", "relay_cursor", "relay_proposals", "conversation_folders", "project_folders", "project_options", "project_hidden", "personal_rules", "recall_contexts", "recall_deliveries"} {
			info, err := tx.Query("PRAGMA table_info(" + table + ")")
			if err != nil {
				return err
			}
			cols := make([]string, 0, len(info))
			for _, field := range info {
				if table == "conversations" && field["name"] == "import_origin" {
					// 旧库打捞时不能因缺少新列而跳过整个会话表。
					if _, err := src.Query("SELECT import_origin FROM conversations LIMIT 0"); err != nil {
						continue
					}
				}
				cols = append(cols, str(field["name"]))
			}
			fields := strings.Join(cols, ",")
			insert := "INSERT OR IGNORE INTO " + table + " (" + fields + ") VALUES (" + sqlSlots(len(cols)) + ")"
			save := func(rows []M) error {
				for _, row := range rows {
					args := make([]any, len(cols))
					for i, key := range cols {
						args[i] = row[key]
					}
					n, err := tx.Changes(insert, args...)
					if err != nil && sqliteCode(err) != 19 {
						return err
					}
					counts[table] += n
				}
				return nil
			}
			if err := salvageTable(src, table, fields, save); err != nil {
				return err
			}
		}
		if counts["conversations"] > 0 {
			if err := tx.Exec("UPDATE conversations SET message_count=(SELECT COUNT(*) FROM messages m WHERE m.conversation_id=conversations.id),attachment_count=(SELECT COUNT(*) FROM attachments a WHERE a.conversation_id=conversations.id)"); err != nil {
				return err
			}
			_, err := tx.RebuildIndex()
			return err
		}
		return nil
	})
	return counts["conversations"], counts["messages"], err
}

func sqlSlots(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

// 正常页按 rowid 分批打捞，稀疏 ID 不逐个探测。损坏页拆分为较小区间，
// 个别记录不可读时仍保留同一页的其他数据。原始损坏库始终保留。
func salvageTable(src *Store, table, fields string, save func([]M) error) error {
	query := "SELECT rowid AS __rid," + fields + " FROM " + table
	var cursor int64
	for {
		rows, err := src.Query(query+" WHERE rowid>? ORDER BY rowid LIMIT 128", cursor)
		switch sqliteCode(err) {
		case 1, 26:
			return nil
		case 11:
			upper, _ := src.One("SELECT max(rowid) last FROM " + table)
			last, _ := upper["last"].(int64)
			if last <= cursor || last-cursor > 100000 {
				last = cursor + 100000
			}
			return salvageRange(src, query, cursor+1, last, save)
		}
		if err != nil {
			return err
		}
		if err := save(rows); err != nil {
			return err
		}
		if len(rows) < 128 {
			return nil
		}
		cursor = rows[len(rows)-1]["__rid"].(int64)
	}
}

func salvageRange(src *Store, query string, from, to int64, save func([]M) error) error {
	if to < from {
		return nil
	}
	if to-from < 128 {
		rows, err := src.Query(query+" WHERE rowid BETWEEN ? AND ?", from, to)
		if err == nil {
			return save(rows)
		}
		if sqliteCode(err) != 11 && sqliteCode(err) != 26 {
			return err
		}
		if from == to {
			return nil
		}
	}
	mid := from + (to-from)/2
	if err := salvageRange(src, query, from, mid, save); err != nil {
		return err
	}
	return salvageRange(src, query, mid+1, to, save)
}
