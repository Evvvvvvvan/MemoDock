import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { trustedImportOrigin } from './import-origin.js';
import { makeStableId } from './stable-id.js';
import { readSourceReport, saveWorkspaces, SourceScan, SOURCE_ARCHIVE_SQL } from './source-inventory.js';
import { workBuddyPreview, workBuddyStaleTitle, workBuddyTitle, workBuddyWrapped } from './workbuddy.js';
import { RELAY_SCHEMA } from './relay.js';
import { buildFtsMatchQuery, extractHighlightSnippet, tokenizeForFts } from './tokenizer.js';
import {
  AgentSyncItem,
  AttachmentInput,
  AttachmentQueryOptions,
  AttachmentQueryResult,
  AttachmentRecord,
  AttachmentSearchItem,
  BackupEntry,
  BackupRestoreResult,
  ConversationDetail,
  ConversationDiscoveryItem,
  ConversationDiscoveryResult,
  ConversationSummary,
  DEFAULT_CONFIG,
  DiagnoseReport,
  ImportOrigin,
  LocalAgentId,
  MemoDockConfig,
  MessageInput,
  MessageRecord,
  OrphanCleanupResult,
  PLATFORM_META,
  PlatformId,
  RecallActivityEvidence,
  RecallActivityItem,
  SearchQuery,
  SearchResultItem,
  StatsSummary,
  SourceArchive,
  SourceReport,
  TagCountItem,
  UpdateConversationPatch,
  UpsertConversationInput,
} from './types.js';

const MIME_TO_EXT: Record<string, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/jpg': 'jpg',
  'image/webp': 'webp',
  'image/gif': 'gif',
  'image/svg+xml': 'svg',
  'image/avif': 'avif',
  'application/pdf': 'pdf',
  'text/plain': 'txt',
  'text/markdown': 'md',
};

const SLEEP_ARRAY = new Int32Array(new SharedArrayBuffer(4));

function sleepSync(ms: number): void {
  if (ms <= 0) return;
  try {
    Atomics.wait(SLEEP_ARRAY, 0, 0, ms);
  } catch {
    const end = Date.now() + ms;
    while (Date.now() < end) {
      // fallback wait
    }
  }
}

function sanitizeExtension(rawExt: string): string {
  const cleaned = (rawExt || '').replace(/^\.+/, '').toLowerCase();
  return /^[a-z0-9]{1,10}$/.test(cleaned) ? cleaned : 'bin';
}

function getSqliteErrorText(err: unknown): string {
  if (!err) return '';
  if (typeof err === 'string') return err.toLowerCase();
  if (err instanceof Error) {
    const extra = err as Error & { errstr?: string; code?: string | number; errcode?: number };
    return `${err.message || ''} ${extra.errstr || ''} ${extra.code ?? ''}`.toLowerCase();
  }
  return String(err).toLowerCase();
}

function isBusyOrLockedError(err: unknown): boolean {
  const text = getSqliteErrorText(err);
  const code = (err as { errcode?: number } | null)?.errcode;
  if (code === 5 || code === 6) return true; // SQLITE_BUSY / SQLITE_LOCKED
  return (
    text.includes('sqlite_busy') ||
    text.includes('sqlite_locked') ||
    text.includes('database is locked') ||
    text.includes('database is busy') ||
    text.includes('database table is locked') ||
    text.includes('database schema is locked')
  );
}

function isCorruptionError(err: unknown): boolean {
  const text = getSqliteErrorText(err);
  const code = (err as { errcode?: number } | null)?.errcode;
  if (code === 11 || code === 26) return true; // SQLITE_CORRUPT / SQLITE_NOTADB
  return (
    text.includes('corrupt') ||
    text.includes('malformed') ||
    text.includes('not a database') ||
    text.includes('sqlite integrity failure') ||
    text.includes('sqlite_corrupt') ||
    text.includes('sqlite_notadb')
  );
}

function escapeSqlLike(value: string): string {
  return value.replace(/\\/g, '\\\\').replace(/%/g, '\\%').replace(/_/g, '\\_');
}

function normalizeMessageText(text: string): string {
  return (text || '').replace(/\s+/g, ' ').trim();
}

export function resolveDefaultDataDir(): string {
  return process.env.MEMODOCK_DATA_DIR || path.join(os.homedir(), '.memodock');
}

function nowIso(): string {
  return new Date().toISOString();
}

function safeParseJson<T>(raw: unknown, fallback: T): T {
  if (typeof raw !== 'string' || !raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

interface InternalAttachmentInput extends AttachmentInput {
  _preserved?: AttachmentRecord;
}

interface InternalMessageInput extends Omit<MessageInput, 'attachments'> {
  attachments?: InternalAttachmentInput[];
}

function toPreserved(m: MessageRecord): InternalMessageInput {
  return {
    externalId: m.externalId,
    role: m.role,
    content: m.content,
    thinking: m.thinking,
    createdAt: m.createdAt,
    attachments: m.attachments.map((a) => ({
      filename: a.filename,
      mimeType: a.mimeType,
      sourceUrl: a.sourceUrl,
      _preserved: a,
    })),
  };
}

// 用有序消息ID定位日志缺口。出现重复ID或顺序冲突时，不猜测缺失片段的位置。
function mergeAgentHistory(previous: MessageRecord[], incoming: MessageInput[]): InternalMessageInput[] | null {
  const positions = new Map<string, number>();
  for (const [index, message] of previous.entries()) {
    if (!message.externalId || positions.has(message.externalId)) return null;
    positions.set(message.externalId, index);
  }

  const merged: InternalMessageInput[] = [];
  const seen = new Set<string>();
  let cursor = 0;
  for (const message of incoming) {
    if (!message.externalId || seen.has(message.externalId)) return null;
    seen.add(message.externalId);
    const index = positions.get(message.externalId);
    if (index === undefined) {
      merged.push(message);
      continue;
    }
    const old = previous[index];
    if (index < cursor || old.role !== message.role || !message.content.startsWith(old.content)) return null;
    while (cursor < index) merged.push(toPreserved(previous[cursor++]));
    merged.push({
      ...message,
      thinking: message.thinking || old.thinking,
      attachments: message.attachments?.length ? message.attachments : toPreserved(old).attachments,
    });
    cursor++;
  }
  if (cursor === 0) return null;
  while (cursor < previous.length) merged.push(toPreserved(previous[cursor++]));
  return merged;
}

export class ImportConflictError extends Error {}

export class MemoDockStore {
  public readonly dataDir: string;
  public readonly dbPath: string;
  public readonly attachmentsDir: string;
  public readonly backupsDir: string;
  public readonly configPath: string;
  public readonly authTokenPath: string;
  private readonly busyTimeoutMs: number;
  private db: DatabaseSync;
  private integrityStatus = 'ok';
  private cachedAuthToken: string | null = null;

  constructor(dataDir = resolveDefaultDataDir(), options?: { busyTimeoutMs?: number; readOnlySnapshot?: boolean }) {
    this.dataDir = dataDir;
    this.busyTimeoutMs = Math.max(Number(options?.busyTimeoutMs ?? 8000) || 8000, 50);
    this.dbPath = path.join(dataDir, 'memodock.db');
    this.attachmentsDir = path.join(dataDir, 'attachments');
    this.backupsDir = path.join(dataDir, 'backups');
    this.configPath = path.join(dataDir, 'config.json');
    this.authTokenPath = path.join(dataDir, 'auth-token');

    // 召回线程在同一个只读快照内读取候选和正文，不触发初始化、迁移或自愈。
    if (options?.readOnlySnapshot) {
      this.db = new DatabaseSync(this.dbPath, { readOnly: true });
      this.db.exec(`PRAGMA busy_timeout = ${this.busyTimeoutMs}; BEGIN;`);
      return;
    }

    fs.mkdirSync(this.dataDir, { recursive: true });
    fs.mkdirSync(this.attachmentsDir, { recursive: true });
    fs.mkdirSync(this.backupsDir, { recursive: true });

    this.db = this.openWithSelfHeal();
    this.initSchema(this.db);
  }

  private openConfiguredDb(): DatabaseSync {
    const db = new DatabaseSync(this.dbPath);
    try {
      // MUST set busy_timeout FIRST before WAL or any lock-acquiring PRAGMA
      db.exec(`PRAGMA busy_timeout = ${this.busyTimeoutMs};`);
      db.exec('PRAGMA journal_mode = WAL;');
      db.exec('PRAGMA synchronous = NORMAL;');
      db.exec('PRAGMA foreign_keys = ON;');
      const check = db.prepare('PRAGMA quick_check(1)').get() as { quick_check?: string } | undefined;
      if (check?.quick_check && check.quick_check !== 'ok') {
        throw new Error(`SQLite integrity failure: ${check.quick_check}`);
      }
      return db;
    } catch (err) {
      try {
        db.close();
      } catch {
        // ignore close error on failed open
      }
      throw err;
    }
  }

  private readSalvageRows(src: DatabaseSync, table: string, cols: string[]): Record<string, unknown>[] {
    const colList = cols.join(', ');
    try {
      return src.prepare(`SELECT ${colList} FROM ${table}`).all() as Record<string, unknown>[];
    } catch {
      // Page-level corruption fallback: probe individual rowids to rescue healthy pages
      const rescued: Record<string, unknown>[] = [];
      let rowIds: number[] = [];
      try {
        rowIds = (src.prepare(`SELECT rowid FROM ${table}`).all() as { rowid: number }[])
          .map((r) => Number(r.rowid))
          .filter((n) => Number.isInteger(n));
      } catch {
        // Last resort bounded scan of rowid 1..5000
        try {
          const maxRow = src.prepare(`SELECT MAX(rowid) AS m FROM ${table}`).get() as { m?: number } | undefined;
          const upper = Math.min(Math.max(Number(maxRow?.m || 0), 0), 5000);
          rowIds = Array.from({ length: upper }, (_, i) => i + 1);
        } catch {
          return rescued;
        }
      }
      let stmt: ReturnType<DatabaseSync['prepare']> | null = null;
      try {
        stmt = src.prepare(`SELECT ${colList} FROM ${table} WHERE rowid = ?`);
      } catch {
        return rescued;
      }
      for (const rid of rowIds) {
        try {
          const row = stmt.get(rid) as Record<string, unknown> | undefined;
          if (row) rescued.push(row);
        } catch {
          // skip unreadable corrupt row
        }
      }
      return rescued;
    }
  }

  private salvageFromCorruptDb(corruptDbPath: string, targetDb: DatabaseSync): { conversations: number; messages: number } {
    let salvagedConversations = 0;
    let salvagedMessages = 0;
    let src: DatabaseSync | null = null;

    try {
      src = new DatabaseSync(corruptDbPath, { readOnly: true });
      src.exec('PRAGMA query_only = ON;');
      src.exec('PRAGMA trusted_schema = OFF;');
      src.exec('PRAGMA busy_timeout = 1000;');

      const existingTables = new Set<string>();
      try {
        const rows = src
          .prepare("SELECT name FROM sqlite_master WHERE type = 'table'")
          .all() as { name: string }[];
        for (const r of rows) existingTables.add(r.name);
      } catch {
        // Fallback: try reading core tables directly even if sqlite_master scan fails
        existingTables.add('conversations');
        existingTables.add('messages');
        existingTables.add('attachments');
      }

      const convCols = [
        'id',
        'external_id',
        'platform',
        'title',
        'url',
        'model',
        'workspace_cwd',
        'tags_json',
        'starred',
        'message_count',
        'attachment_count',
        'preview',
        'created_at',
        'updated_at',
        'synced_at',
        'source_path',
        'source_mtime_ms',
      ];
      const msgCols = ['id', 'conversation_id', 'seq', 'external_id', 'role', 'content', 'thinking', 'created_at'];
      const attCols = [
        'id',
        'conversation_id',
        'message_id',
        'sha256',
        'filename',
        'mime_type',
        'size_bytes',
        'local_path',
        'source_url',
        'created_at',
      ];

      targetDb.exec('PRAGMA foreign_keys = OFF;');
      targetDb.exec('BEGIN');
      try {
        if (existingTables.has('conversations')) {
          if (src.prepare('PRAGMA table_info(conversations)').all().some(col => col.name === 'import_origin')) {
            convCols.push('import_origin');
          }
          const rows = this.readSalvageRows(src, 'conversations', convCols);
          const ins = targetDb.prepare(
            `INSERT OR IGNORE INTO conversations (${convCols.join(', ')})
             VALUES (${convCols.map(() => '?').join(', ')})`
          );
          for (const row of rows) {
            try {
              const res = ins.run(...convCols.map((c) => (row[c] ?? null) as string | number | null));
              salvagedConversations += Number(res.changes || 0);
            } catch {
              // skip invalid row
            }
          }
        }

        if (existingTables.has('messages')) {
          const rows = this.readSalvageRows(src, 'messages', msgCols);
          const ins = targetDb.prepare(
            `INSERT OR IGNORE INTO messages (${msgCols.join(', ')})
             VALUES (${msgCols.map(() => '?').join(', ')})`
          );
          for (const row of rows) {
            try {
              const res = ins.run(...msgCols.map((c) => (row[c] ?? null) as string | number | null));
              salvagedMessages += Number(res.changes || 0);
            } catch {
              // skip invalid row
            }
          }
        }

        if (existingTables.has('attachments')) {
          const rows = this.readSalvageRows(src, 'attachments', attCols);
          const ins = targetDb.prepare(
            `INSERT OR IGNORE INTO attachments (${attCols.join(', ')})
             VALUES (${attCols.map(() => '?').join(', ')})`
          );
          for (const row of rows) {
            try {
              ins.run(...attCols.map((c) => (row[c] ?? null) as string | number | null));
            } catch {
              // skip invalid row
            }
          }
        }

        // 先恢复父记录，缺少原对话或快照的引用交由外键过滤。
        for (const table of ['manual_titles', 'relay_links', 'relay_marks', 'relay_progress', 'relay_items', 'relay_cursor', 'relay_proposals', 'project_folders', 'conversation_folders', 'project_options', 'project_hidden', 'personal_rules']) {
          if (!existingTables.has(table)) continue;
          const cols = targetDb.prepare(`PRAGMA table_info(${table})`).all().map((col) => String(col.name));
          const insert = targetDb.prepare(
            `INSERT OR IGNORE INTO ${table} (${cols.join(', ')}) VALUES (${cols.map(() => '?').join(', ')})`
          );
          for (const row of this.readSalvageRows(src, table, cols)) {
            try {
              insert.run(...cols.map((col) => (row[col] ?? null) as string | number | null));
            } catch (error) {
              if (!String(error).includes('FOREIGN KEY')) throw error;
            }
          }
        }

        if (existingTables.has('recall_contexts')) {
          const cols = ['process_id', 'caller_id', 'created_at', 'updated_at'];
          const rows = this.readSalvageRows(src, 'recall_contexts', cols);
          const ins = targetDb.prepare(
            `INSERT OR IGNORE INTO recall_contexts (${cols.join(', ')}) VALUES (?, ?, ?, ?)`
          );
          for (const row of rows) {
            try {
              ins.run(...cols.map((c) => (row[c] ?? null) as string | number | null));
            } catch {
              // skip
            }
          }
        }

        if (existingTables.has('recall_deliveries')) {
          const cols = [
            'id',
            'process_id',
            'caller_id',
            'query',
            'alternatives_json',
            'delivered_units_json',
            'evidence_json',
            'delivered_tokens',
            'hit_count',
            'status',
            'created_at',
          ];
          const rows = this.readSalvageRows(src, 'recall_deliveries', cols);
          const ins = targetDb.prepare(
            `INSERT OR IGNORE INTO recall_deliveries (${cols.join(', ')})
             VALUES (${cols.map(() => '?').join(', ')})`
          );
          for (const row of rows) {
            try {
              ins.run(...cols.map((c) => (row[c] ?? null) as string | number | null));
            } catch {
              // skip
            }
          }
        }

        // Remove orphaned children whose parent conversation/message did not survive salvage
        targetDb.exec(
          'DELETE FROM attachments WHERE conversation_id NOT IN (SELECT id FROM conversations) OR message_id NOT IN (SELECT id FROM messages)'
        );
        targetDb.exec('DELETE FROM messages WHERE conversation_id NOT IN (SELECT id FROM conversations)');
        // Reconcile message_count & attachment_count to match actual salvaged rows
        targetDb.exec(`
          UPDATE conversations
          SET
            message_count = (SELECT COUNT(*) FROM messages m WHERE m.conversation_id = conversations.id),
            attachment_count = (SELECT COUNT(*) FROM attachments a WHERE a.conversation_id = conversations.id)
        `);
        targetDb.exec('COMMIT');
      } catch {
        targetDb.exec('ROLLBACK');
      } finally {
        targetDb.exec('PRAGMA foreign_keys = ON;');
      }
    } catch {
      // Unreadable binary garbage: 0 rows salvaged, safe fallback
    } finally {
      try {
        src?.close();
      } catch {
        // ignore
      }
    }

    return { conversations: salvagedConversations, messages: salvagedMessages };
  }

  private openWithSelfHeal(): DatabaseSync {
    const maxBusyRetries = 3;
    const startedAt = Date.now();
    let lastErr: unknown;

    for (let attempt = 0; attempt <= maxBusyRetries; attempt++) {
      try {
        const db = this.openConfiguredDb();
        this.integrityStatus = 'ok';
        return db;
      } catch (err) {
        lastErr = err;
        if (isBusyOrLockedError(err)) {
          const elapsed = Date.now() - startedAt;
          if (attempt < maxBusyRetries && elapsed < this.busyTimeoutMs) {
            sleepSync(100 * (attempt + 1));
            continue;
          }
          // Never delete -wal/-shm or rename DB on BUSY/locked!
          throw err;
        }
        if (!isCorruptionError(err)) {
          // Non-corruption IO/permission error: rethrow untouched
          throw err;
        }
        break;
      }
    }

    // Confirmed corruption: isolate damaged DB file before opening a fresh healthy DB
    let corruptBackup = '';
    if (fs.existsSync(this.dbPath)) {
      corruptBackup = path.join(
        this.backupsDir,
        `corrupt-${Date.now()}-${crypto.randomBytes(2).toString('hex')}.db`
      );
      try {
        fs.renameSync(this.dbPath, corruptBackup);
      } catch {
        corruptBackup = '';
      }
    }
    for (const suffix of ['-wal', '-shm']) {
      const sidecar = `${this.dbPath}${suffix}`;
      if (fs.existsSync(sidecar)) {
        try {
          fs.unlinkSync(sidecar);
        } catch {
          // ignore
        }
      }
    }

    const fresh = new DatabaseSync(this.dbPath);
    fresh.exec(`PRAGMA busy_timeout = ${this.busyTimeoutMs};`);
    fresh.exec('PRAGMA journal_mode = WAL;');
    fresh.exec('PRAGMA synchronous = NORMAL;');
    fresh.exec('PRAGMA foreign_keys = ON;');
    this.initSchema(fresh);

    let salvageSummary = '';
    if (corruptBackup && fs.existsSync(corruptBackup)) {
      const salvaged = this.salvageFromCorruptDb(corruptBackup, fresh);
      if (salvaged.conversations > 0) {
        this.db = fresh;
        try {
          this.rebuildSearchIndex();
        } catch {
          // ignore secondary FTS rebuild error
        }
        salvageSummary = `salvaged ${salvaged.conversations} conversations, ${salvaged.messages} messages; `;
      }
    }

    this.integrityStatus = `recovered (${salvageSummary}${lastErr instanceof Error ? lastErr.message : 'unknown'})`;
    return fresh;
  }

  private initSchema(targetDb: DatabaseSync = this.db): void {
    targetDb.exec(`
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
    `);
    const hasOrigin = () => targetDb.prepare('PRAGMA table_info(conversations)').all()
      .some(column => column.name === 'import_origin');
    if (!hasOrigin()) {
      // Another process may migrate this shared library while we wait for the lock.
      targetDb.exec('BEGIN IMMEDIATE');
      try {
        if (!hasOrigin()) targetDb.exec("ALTER TABLE conversations ADD COLUMN import_origin TEXT NOT NULL DEFAULT ''");
        targetDb.exec('COMMIT');
      } catch (err) {
        targetDb.exec('ROLLBACK');
        throw err;
      }
    }
    targetDb.exec(RELAY_SCHEMA);
  }

  public close(): void {
    this.db.close();
  }

  public getAuthToken(): string {
    if (this.cachedAuthToken) return this.cachedAuthToken;
    try {
      if (fs.existsSync(this.authTokenPath)) {
        const existing = fs.readFileSync(this.authTokenPath, 'utf-8').trim();
        if (/^[a-f0-9]{32,128}$/i.test(existing)) {
          this.cachedAuthToken = existing;
          return existing;
        }
      }
    } catch {
      // regenerate below
    }
    const token = crypto.randomBytes(32).toString('hex');
    try {
      const tmp = `${this.authTokenPath}.tmp-${process.pid}-${Date.now()}`;
      fs.writeFileSync(tmp, `${token}\n`, { encoding: 'utf-8', mode: 0o600 });
      fs.renameSync(tmp, this.authTokenPath);
      try {
        fs.chmodSync(this.authTokenPath, 0o600);
      } catch {
        // ignore chmod errors on Windows
      }
    } catch {
      // fall back to in-memory token if disk write fails
    }
    this.cachedAuthToken = token;
    return token;
  }

  public getConfig(): MemoDockConfig {
    if (!fs.existsSync(this.configPath)) {
      return { ...DEFAULT_CONFIG, enabledAgents: { ...DEFAULT_CONFIG.enabledAgents } };
    }
    try {
      const parsed = JSON.parse(fs.readFileSync(this.configPath, 'utf-8')) as Partial<MemoDockConfig>;
      return {
        ...DEFAULT_CONFIG,
        ...parsed,
        enabledAgents: {
          ...DEFAULT_CONFIG.enabledAgents,
          ...(parsed.enabledAgents || {}),
        },
      };
    } catch {
      return { ...DEFAULT_CONFIG, enabledAgents: { ...DEFAULT_CONFIG.enabledAgents } };
    }
  }

  public saveConfig(partial: Partial<MemoDockConfig>): MemoDockConfig {
    const current = this.getConfig();
    const merged: MemoDockConfig = {
      ...current,
      ...partial,
      enabledAgents: {
        ...current.enabledAgents,
        ...(partial.enabledAgents || {}),
      },
    };
    fs.writeFileSync(this.configPath, JSON.stringify(merged, null, 2), 'utf-8');
    return merged;
  }

  public getSourceMtime(sourcePath: string): number | null {
    const row = this.db
      .prepare('SELECT source_mtime_ms FROM conversations WHERE source_path = ? LIMIT 1')
      .get(sourcePath) as { source_mtime_ms?: number } | undefined;
    return row?.source_mtime_ms ?? null;
  }

  public getSourceScanMtime(sourcePath: string): number | null {
    const row = this.db
      .prepare('SELECT mtime_ms FROM source_scan_cache WHERE source_path = ? LIMIT 1')
      .get(sourcePath) as { mtime_ms?: number } | undefined;
    return row?.mtime_ms ?? null;
  }

  /** 首次检查旧归档时，只回读缺少项目目录的转录和未检查事件序号的 DSH 会话。 */
  public prepareSourceCheck(agent: LocalAgentId): void {
    if (agent === 'workbuddy') {
      const bad = this.db.prepare(`SELECT id, title, preview FROM conversations WHERE platform='workbuddy'
        AND (title LIKE '<system-reminder%' OR preview LIKE '<system-reminder%'
          OR title LIKE '<user_query%' OR preview LIKE '<user_query%'
          OR title LIKE '<query%' OR preview LIKE '<query%')`).all();
      for (const row of bad) {
        const id = String(row.id);
        const messages = this.db.prepare('SELECT role,content FROM messages WHERE conversation_id=? ORDER BY seq')
          .all(id) as { role: string; content: string }[];
        const title = workBuddyStaleTitle(String(row.title), messages) ? workBuddyTitle(messages, '', id) : row.title;
        const preview = workBuddyWrapped(String(row.preview)) ? workBuddyPreview(messages) : row.preview;
        if (title === row.title && preview === row.preview) continue;
        this.db.exec('BEGIN IMMEDIATE');
        try {
          const saved = this.db.prepare('UPDATE conversations SET title=?,preview=? WHERE id=? AND title=? AND preview=?')
            .run(title, preview, id, row.title, row.preview);
          if (saved.changes && title !== row.title) this.rebuildConversationFts(id);
          this.db.exec('COMMIT');
        } catch (error) {
          this.db.exec('ROLLBACK');
          throw error;
        }
      }
      return;
    }
    if (agent !== 'antigravity' && agent !== 'deepseek_harness') return;
    if (this.db.prepare('SELECT 1 FROM source_sync_health WHERE agent = ?').get(agent)) return;
    this.db.prepare(
      `INSERT INTO source_scan_cache (source_path, mtime_ms, status, updated_at)
       SELECT source_path, source_mtime_ms, 'recheck', synced_at FROM conversations
       WHERE platform = ? AND source_path != '' AND (platform = 'deepseek_harness' OR workspace_cwd = '')
       ON CONFLICT(source_path) DO UPDATE SET status = 'recheck'
       WHERE source_scan_cache.status = 'synced'`
    ).run(agent);
  }

  public fillSourceWorkspace(agent: LocalAgentId, sourcePath: string, workspaceCwd: string): number {
    const result = this.db.prepare(
      `UPDATE conversations SET workspace_cwd = ?
       WHERE platform = ? AND source_path = ? AND workspace_cwd = ''`
    ).run(workspaceCwd, agent, sourcePath);
    return Number(result.changes);
  }

  public startSourceScan(agent: LocalAgentId, files: string[], rescan: boolean): SourceScan {
    return new SourceScan(this.db, agent, files, rescan);
  }

  public sourceReport(agent: LocalAgentId, detectedFiles = 0): SourceReport {
    return readSourceReport(this.db, agent, detectedFiles);
  }

  public finishSourceScan(scan: SourceScan, item: AgentSyncItem, suspectedGaps: number): void {
    this.db.exec('BEGIN IMMEDIATE');
    try {
      scan.write(this.db);
      this.recordSourceHealth(item, suspectedGaps);
      Object.assign(item, this.sourceReport(item.agent));
      this.db.exec('COMMIT');
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public recordSourceHealth(item: AgentSyncItem, suspectedGaps: number): void {
    const checkedAt = nowIso();
    const success = item.scannedFiles > 0 && item.errors.length === 0;
    this.db.prepare(
      `INSERT INTO source_sync_health
         (agent, checked_at, last_success_at, skipped_unchanged, suspected_gaps, failed_files)
       VALUES (?, ?, ?, ?, ?, ?)
       ON CONFLICT(agent) DO UPDATE SET
         checked_at = excluded.checked_at,
         last_success_at = COALESCE(excluded.last_success_at, source_sync_health.last_success_at),
         skipped_unchanged = excluded.skipped_unchanged,
         suspected_gaps = excluded.suspected_gaps,
         failed_files = excluded.failed_files`
    ).run(item.agent, checkedAt, success ? checkedAt : null, item.skippedUnchanged, suspectedGaps, item.errors.length - suspectedGaps);
  }

  public getSourceHealth(): Array<{
    agent: LocalAgentId;
    checkedAt: string;
    lastSuccessAt: string | null;
    skippedUnchanged: number;
    suspectedGaps: number;
    failedFiles: number;
  }> {
    return this.db.prepare(
      `SELECT agent, checked_at AS checkedAt, last_success_at AS lastSuccessAt,
              skipped_unchanged AS skippedUnchanged, suspected_gaps AS suspectedGaps, failed_files AS failedFiles
       FROM source_sync_health ORDER BY agent`
    ).all() as ReturnType<MemoDockStore['getSourceHealth']>;
  }

  public getSourceScanRecord(
    sourcePath: string
  ): { mtimeMs: number; status: string; updatedAt: string } | null {
    const row = this.db
      .prepare('SELECT mtime_ms, status, updated_at FROM source_scan_cache WHERE source_path = ? LIMIT 1')
      .get(sourcePath) as { mtime_ms?: number; status?: string; updated_at?: string } | undefined;
    if (!row || typeof row.mtime_ms !== 'number') return null;
    return {
      mtimeMs: row.mtime_ms,
      status: String(row.status || ''),
      updatedAt: String(row.updated_at || ''),
    };
  }

  public setSourceScanMtime(sourcePath: string, mtimeMs: number, status = 'synced'): void {
    this.db
      .prepare(
        `INSERT INTO source_scan_cache (source_path, mtime_ms, status, updated_at)
         VALUES (?, ?, ?, ?)
         ON CONFLICT(source_path) DO UPDATE SET
           mtime_ms = excluded.mtime_ms,
           status = excluded.status,
           updated_at = excluded.updated_at`
      )
      .run(sourcePath, mtimeMs, status, nowIso());
  }

  public hasPersistedAttachmentForSourceUrl(
    platform: PlatformId,
    externalId: string,
    sourceUrl: string
  ): boolean {
    if (!externalId || !sourceUrl) return false;
    const id = makeStableId(platform, externalId.trim());
    const row = this.db
      .prepare(
        `SELECT local_path FROM attachments
         WHERE conversation_id = ? AND source_url = ? AND local_path != ''
         LIMIT 1`
      )
      .get(id, sourceUrl) as { local_path?: string } | undefined;
    return Boolean(row?.local_path && fs.existsSync(row.local_path));
  }

  private persistAttachment(
    conversationId: string,
    messageId: string,
    att: InternalAttachmentInput,
    createdAt: string,
    existingBySourceUrl?: Map<string, AttachmentRecord>
  ): AttachmentRecord {
    let sha256 = '';
    let localPath = '';
    let sizeBytes = 0;
    let mimeType = att.mimeType || 'application/octet-stream';
    let filename = att.filename || 'attachment';

    if (att.dataUrl && att.dataUrl.startsWith('data:')) {
      const match = /^data:([^;,]+)?(;base64)?,(.*)$/s.exec(att.dataUrl);
      if (match) {
        mimeType = match[1] || mimeType;
        const isBase64 = Boolean(match[2]);
        const buf = isBase64
          ? Buffer.from(match[3], 'base64')
          : Buffer.from(decodeURIComponent(match[3]), 'utf-8');
        sha256 = crypto.createHash('sha256').update(buf).digest('hex');
        sizeBytes = buf.length;
        const rawExt = MIME_TO_EXT[mimeType] || path.extname(filename).replace(/^\./, '') || 'bin';
        const ext = sanitizeExtension(rawExt);
        if (!path.extname(filename)) {
          filename = `${filename}.${ext}`;
        }
        const diskFile = path.join(this.attachmentsDir, `${sha256}.${ext}`);
        if (!fs.existsSync(diskFile)) {
          fs.writeFileSync(diskFile, buf);
        }
        localPath = diskFile;
      }
    } else {
      const reused =
        att._preserved ||
        (att.sourceUrl && existingBySourceUrl ? existingBySourceUrl.get(att.sourceUrl) : undefined);
      if (reused && reused.localPath && fs.existsSync(reused.localPath)) {
        sha256 = reused.sha256;
        localPath = reused.localPath;
        sizeBytes = reused.sizeBytes;
        mimeType = reused.mimeType || mimeType;
        filename = att.filename || reused.filename || filename;
      }
    }

    if (!sha256) {
      sha256 = crypto
        .createHash('sha256')
        .update(`${att.sourceUrl || ''}:${filename}:${messageId}`)
        .digest('hex');
    }

    const id = crypto
      .createHash('sha256')
      .update(`${messageId}:${sha256}:${filename}`)
      .digest('hex')
      .slice(0, 20);

    return {
      id,
      conversationId,
      messageId,
      sha256,
      filename,
      mimeType,
      sizeBytes,
      localPath,
      sourceUrl: att.sourceUrl || '',
      createdAt,
    };
  }

  private mergeWebDomMessages(
    existingMessages: MessageRecord[],
    incomingMessages: MessageInput[]
  ): InternalMessageInput[] {
    const M = existingMessages.length;
    const K = incomingMessages.length;
    if (M === 0 || K === 0) return incomingMessages;

    const mergeAttachments = (
      existingAtts: AttachmentRecord[],
      incomingAtts?: AttachmentInput[]
    ): InternalAttachmentInput[] | undefined => {
      if (!incomingAtts || incomingAtts.length === 0) {
        return existingAtts.length > 0
          ? existingAtts.map((a) => ({
              filename: a.filename,
              mimeType: a.mimeType,
              sourceUrl: a.sourceUrl,
              _preserved: a,
            }))
          : undefined;
      }
      return incomingAtts.map((att, idx) => {
        if (att.dataUrl) return att;
        const matched =
          (att.sourceUrl && existingAtts.find((ea) => ea.sourceUrl && ea.sourceUrl === att.sourceUrl)) ||
          existingAtts[idx];
        return matched ? { ...att, _preserved: matched } : att;
      });
    };

    const msgMatches = (e: MessageRecord, n: MessageInput, allowStreamingGrowth: boolean): boolean => {
      if (e.role !== n.role) return false;
      const ec = normalizeMessageText(e.content);
      const nc = normalizeMessageText(n.content);
      if (ec && nc) {
        if (ec === nc) return true;
        if (allowStreamingGrowth && ec.length >= 16 && nc.startsWith(ec)) return true;
        return false;
      }
      if (!ec && !nc && e.attachments.length > 0 && (n.attachments?.length || 0) > 0) {
        return true;
      }
      return false;
    };

    // If incoming starts from message 0
    if (msgMatches(existingMessages[0], incomingMessages[0], M === 1)) {
      if (K < M) {
        // Check if incoming is a strict prefix of existing (page loaded only top half)
        let isPrefix = true;
        for (let i = 0; i < K; i++) {
          if (!msgMatches(existingMessages[i], incomingMessages[i], i === K - 1)) {
            isPrefix = false;
            break;
          }
        }
        if (isPrefix) {
          const merged: InternalMessageInput[] = [];
          for (let i = 0; i < K; i++) {
            const e = existingMessages[i];
            const n = incomingMessages[i];
            merged.push({
              ...n,
              thinking: n.thinking || e.thinking,
              createdAt: n.createdAt || e.createdAt,
              attachments: mergeAttachments(e.attachments, n.attachments),
            });
          }
          for (let i = K; i < M; i++) {
            merged.push(toPreserved(existingMessages[i]));
          }
          return merged;
        }
      }

      // Growth or same-length update from message 0: preserve persisted attachments & thinking on matching prefix
      const merged: InternalMessageInput[] = [];
      let prefixBroken = false;
      for (let i = 0; i < K; i++) {
        const n = incomingMessages[i];
        if (!prefixBroken && i < M && msgMatches(existingMessages[i], n, i === M - 1)) {
          const e = existingMessages[i];
          merged.push({
            ...n,
            thinking: n.thinking || e.thinking,
            createdAt: n.createdAt || e.createdAt,
            attachments: mergeAttachments(e.attachments, n.attachments),
          });
        } else {
          prefixBroken = true;
          merged.push(n);
        }
      }
      return merged;
    }

    // Search for a tail/middle overlap anchor > 0 inside existingMessages
    // (virtual scroll dropped earlier messages from the top of the DOM)
    let bestAnchor = -1;
    let bestOverlap = 0;

    for (let anchor = 1; anchor < M; anchor++) {
      const maxOverlap = Math.min(M - anchor, K);
      if (maxOverlap <= bestOverlap) continue;

      let allMatch = true;
      for (let j = 0; j < maxOverlap; j++) {
        const allowGrowth = anchor + j === M - 1;
        if (!msgMatches(existingMessages[anchor + j], incomingMessages[j], allowGrowth)) {
          allMatch = false;
          break;
        }
      }
      if (!allMatch) continue;

      const anchorTextLen = normalizeMessageText(existingMessages[anchor].content).length;
      if (K < M) {
        if (maxOverlap >= 2 || anchor === M - 1 || K === 1 || anchorTextLen >= 8) {
          bestAnchor = anchor;
          bestOverlap = maxOverlap;
        }
      } else {
        if (maxOverlap >= 2 || (maxOverlap === 1 && anchorTextLen >= 24)) {
          bestAnchor = anchor;
          bestOverlap = maxOverlap;
        }
      }
    }

    if (bestAnchor > 0) {
      const merged: InternalMessageInput[] = [];
      for (let i = 0; i < bestAnchor; i++) {
        merged.push(toPreserved(existingMessages[i]));
      }
      for (let j = 0; j < K; j++) {
        const n = incomingMessages[j];
        if (bestAnchor + j < M) {
          const e = existingMessages[bestAnchor + j];
          merged.push({
            ...n,
            thinking: n.thinking || e.thinking,
            createdAt: n.createdAt || e.createdAt,
            attachments: mergeAttachments(e.attachments, n.attachments),
          });
        } else {
          merged.push(n);
        }
      }
      for (let i = bestAnchor + K; i < M; i++) {
        merged.push(toPreserved(existingMessages[i]));
      }
      return merged;
    }

    return incomingMessages;
  }

  private linkAlma(id: string, messages: MessageInput[]) {
    const current = this.db.prepare(`SELECT title, tags_json, starred, message_count, attachment_count
      FROM conversations WHERE id=? AND platform='custom' AND external_id GLOB 'alma:*' AND import_origin='alma-pending'`
    ).get(id);
    if (!current) {
      throw new ImportConflictError('没有对应的待关联归档，未写入 / No matching pending Alma archive');
    }
    // Linking replaces the stored messages. Unlike a normal Alma refresh, even
    // insertions and continuations inside the saved prefix are ambiguous here.
    const mismatch = new ImportConflictError('Alma 关联要求非空纯文本历史逐条完全匹配，已保留原归档 / Expected an exact plain-text Alma history prefix; original kept');
    if (current.attachment_count || this.db.prepare('SELECT 1 FROM attachments WHERE conversation_id=? LIMIT 1').get(id)) {
      throw mismatch;
    }
    const history = this.db.prepare('SELECT external_id, role, content, thinking FROM messages WHERE conversation_id=? ORDER BY seq');
    let count = 0;
    for (const old of history.iterate(id)) {
      const next = messages[count++];
      if (!next || old.thinking || !String(old.content).trim() || !String(old.external_id).trim() ||
          old.external_id !== next.externalId || old.role !== next.role || old.content !== next.content) {
        throw mismatch;
      }
    }
    if (!count || count !== current.message_count) throw mismatch;
    this.db.prepare("UPDATE conversations SET import_origin='alma' WHERE id=?").run(id);
    // ZIPs carry the visible title but not the manual_titles table. Keep it on future refreshes too.
    this.db.prepare('INSERT OR IGNORE INTO manual_titles(conversation_id) VALUES(?)').run(id);
    return current;
  }

  private checkCustomImport(id: string, prevId: string, origin: ImportOrigin, messages: MessageInput[]): string | undefined {
    // Check both keys under the write lock, before saving attachments or deleting a redirect.
    const saved = this.db.prepare(`SELECT id, external_id, import_origin, title,
      EXISTS(SELECT 1 FROM manual_titles WHERE conversation_id=c.id) AS manual
      FROM conversations c WHERE id IN (?, ?)`
    ).all(id, prevId);
    for (const row of saved) {
      if (row.import_origin === 'alma-pending' && origin === 'alma' && row.id === id) {
        throw new ImportConflictError('请选「Alma 关联」并使用 Alma 原始导出核对历史 / Choose Alma: link with the original Alma export');
      }
      // Pending is a restore-only state, not a source that may update itself.
      if (row.import_origin !== origin || origin === 'alma-pending' ||
          ((!origin || row.id === prevId) && String(row.external_id).startsWith('alma:'))) {
        throw new ImportConflictError('对话来源冲突或来源不明，已保留原归档 / Import origin conflict or unknown origin; original kept');
      }
    }
    const current = saved.find(row => row.id === id);
    if (!current || origin !== 'alma') return;

    // New messages can mask a dropped reply. Allow insertions and continuations,
    // but require the complete old text in order, with the same IDs and roles.
    const history = this.db.prepare('SELECT external_id, role, content FROM messages WHERE conversation_id=? ORDER BY seq');
    let cursor = 0;
    for (const old of history.iterate(id)) {
      while (cursor < messages.length) {
        const next = messages[cursor];
        if (old.external_id === next.externalId && old.role === next.role && next.content.startsWith(String(old.content))) break;
        cursor++;
      }
      if (cursor === messages.length) {
        throw new ImportConflictError('Alma 消息缺失或正文不完整，已保留原归档 / Incomplete Alma history; original kept');
      }
      cursor++;
    }
    return current.manual ? String(current.title) : undefined;
  }

  public upsertConversation(input: UpsertConversationInput): { id: string; created: boolean } {
    const externalId = (input.externalId || '').trim();
    if (!externalId) {
      throw new Error('externalId is required');
    }
    const id = makeStableId(input.platform, externalId);
    const syncedAt = nowIso();
    const existing = this.db
      .prepare('SELECT id, starred, tags_json, created_at FROM conversations WHERE id = ?')
      .get(id) as { id: string; starred: number; tags_json: string; created_at: string } | undefined;

    // Optional migration from temporary pre-redirect externalId
    const prevExtId = (input.previousExternalId || '').trim();
    const prevId =
      prevExtId && prevExtId !== externalId ? makeStableId(input.platform, prevExtId) : '';
    const prevExisting = prevId
      ? (this.db
          .prepare('SELECT id, starred, tags_json, created_at FROM conversations WHERE id = ?')
          .get(prevId) as
          | { id: string; starred: number; tags_json: string; created_at: string }
          | undefined)
      : undefined;

    const rawCleanMessages = (input.messages || []).filter(
      (m) => (m.content && m.content.trim().length > 0) || (m.attachments && m.attachments.length > 0)
    );

    const request = input[trustedImportOrigin];
    const linking = request === 'alma-link';
    const importOrigin: ImportOrigin = linking ? 'alma' : request ?? '';
    // Alma text imports need only the ordered history check inside the transaction below.
    const existingDetail = importOrigin === 'alma' ? null :
      existing ? this.getConversation(id) : prevExisting ? this.getConversation(prevId) : null;

    if ((input.platform === 'pi' || input.platform === 'omp') && existingDetail?.messages.some((old, i) => {
      const next = rawCleanMessages[i];
      return !next || old.externalId !== next.externalId || old.role !== next.role || old.content !== next.content;
    })) {
      throw new Error((input.platform === 'pi' ? 'Pi' : 'oh-my-pi') + ' 会话较旧或正文冲突，已保留原归档');
    }

    let finalMessages: InternalMessageInput[] = rawCleanMessages;
    // Non-destructive guard for local agent collectors: if a file has corrupt/partial lines or drops message count sharply, preserve existing complete messages!
    if (input.sourceKind === 'agent_collector' && !input.forceReplace && existingDetail?.messages.length) {
      const previous = existingDetail.messages;
      const hasGap = previous.some((old, i) => old.externalId !== rawCleanMessages[i]?.externalId);
      if (hasGap || input.parseHadBadLines) {
        const merged = mergeAgentHistory(previous, rawCleanMessages);
        if (merged) {
          finalMessages = merged;
        } else if (input.parseHadBadLines || rawCleanMessages.length < previous.length) {
          return { id, created: false };
        }
      }
    }

    const existingBySourceUrl = new Map<string, AttachmentRecord>();
    if (existingDetail) {
      for (const m of existingDetail.messages) {
        for (const a of m.attachments) {
          if (a.sourceUrl && a.localPath && fs.existsSync(a.localPath)) {
            existingBySourceUrl.set(a.sourceUrl, a);
          }
        }
      }
    }

    if (
      input.sourceKind === 'web_dom' &&
      !input.forceReplace &&
      existingDetail &&
      existingDetail.messages.length > 0 &&
      rawCleanMessages.length > 0
    ) {
      finalMessages = this.mergeWebDomMessages(existingDetail.messages, rawCleanMessages);
    }

    const createdAt =
      input.createdAt ||
      existing?.created_at ||
      prevExisting?.created_at ||
      finalMessages[0]?.createdAt ||
      syncedAt;
    const updatedAt =
      input.updatedAt || finalMessages[finalMessages.length - 1]?.createdAt || createdAt;
    let title = (input.title || '未命名对话').trim().slice(0, 200);
    if (input.platform === 'workbuddy' && input.sourceKind === 'agent_collector' && existingDetail?.title &&
        !workBuddyStaleTitle(existingDetail.title, existingDetail.messages) &&
        existingDetail.title !== workBuddyTitle(existingDetail.messages, '', externalId)) {
      title = existingDetail.title;
    }
    let firstPreview = finalMessages[0]?.content?.replace(/\s+/g, ' ').trim().slice(0, 180) || '';
    if (input.platform === 'workbuddy' && workBuddyWrapped(firstPreview)) {
      firstPreview = workBuddyPreview(finalMessages);
    }

    const prevTags = safeParseJson<string[]>(prevExisting?.tags_json, []);
    const existingTags = safeParseJson<string[]>(existing?.tags_json, []);
    const tags = input.tags && !input.mergeTags ? [] : existingTags;
    let mergedTags = Array.from(new Set([...tags, ...prevTags, ...(input.tags ?? [])].map((t) => t.trim()).filter(Boolean)));
    let starred =
      input.starred !== undefined
        ? input.starred
          ? 1
          : 0
        : existing?.starred || prevExisting?.starred
          ? 1
          : 0;

    this.db.exec(input.platform === 'custom' ? 'BEGIN IMMEDIATE' : 'BEGIN');
    try {
      if (linking) {
        if (prevId) throw new ImportConflictError('Alma 关联不能迁移对话 ID / Cannot redirect an Alma link');
        const saved = this.linkAlma(id, finalMessages);
        title = String(saved.title);
        mergedTags = safeParseJson<string[]>(String(saved.tags_json), []);
        starred = Number(saved.starred);
      } else if (input.platform === 'custom') {
        title = this.checkCustomImport(id, prevId, importOrigin, finalMessages) ?? title;
      }
      const attachmentRecords: AttachmentRecord[] = [];
      const bodyParts: string[] = [];
      const attachmentNames: string[] = [];

      const preparedMessages = finalMessages.map((m, idx) => {
        const msgId = crypto
          .createHash('sha256')
          .update(`${id}:${idx}:${m.externalId || ''}`)
          .digest('hex')
          .slice(0, 24);
        const msgCreatedAt = m.createdAt || updatedAt;
        const msgContent = m.content || '';
        bodyParts.push(msgContent);
        if (m.thinking) {
          bodyParts.push(m.thinking);
        }
        const savedAtts = (m.attachments || []).map((att) => {
          const rec = this.persistAttachment(id, msgId, att, msgCreatedAt, existingBySourceUrl);
          attachmentRecords.push(rec);
          attachmentNames.push(rec.filename);
          return rec;
        });
        return {
          id: msgId,
          seq: idx,
          externalId: m.externalId || String(idx),
          role: m.role,
          content: msgContent,
          thinking: m.thinking || '',
          createdAt: msgCreatedAt,
          attachments: savedAtts,
        };
      });

      this.db.prepare('DELETE FROM attachments WHERE conversation_id = ?').run(id);
      // 在同一事务中核对主键，避免其他进程抢先写入时产生重复索引。
      const replacing = Boolean(existing || this.db.prepare('SELECT 1 FROM conversations WHERE id = ?').get(id));
      if (input.sourceKind === 'agent_collector' && existingDetail &&
          ((existingDetail.sourcePath && existingDetail.sourcePath !== input.sourcePath) ||
            this.db.prepare('SELECT 1 FROM manual_titles WHERE conversation_id=?').get(id))) {
        title = existingDetail.title;
      }
      let moveManualTitle = false;
      if (input.platform === 'gemini' && input.sourceKind === 'web_dom' && (replacing || prevId)) {
        // 在写入事务内核对旧名，保护手动改名和从临时编号迁移的标题。
        const saved = this.db.prepare(
          `SELECT c.id,c.title,m.conversation_id IS NOT NULL AS manual
           FROM conversations c LEFT JOIN manual_titles m ON m.conversation_id=c.id
           WHERE c.id IN (?,?) ORDER BY manual DESC,c.id=? DESC LIMIT 1`
        ).get(id, prevId, id) as { id: string; title: string; manual: number } | undefined;
        if (saved) {
          moveManualTitle = Boolean(saved.manual) && saved.id !== id;
          const last = typeof input.previousWebTitle === 'string' ? input.previousWebTitle.trim() : '';
          if (saved.manual || !last || last !== saved.title || !input.title?.trim()) {
            title = saved.title;
          }
        }
      }
      this.db
        .prepare(
          `INSERT INTO conversations (
            id, external_id, platform, title, url, model, workspace_cwd,
            tags_json, starred, message_count, attachment_count, preview,
            created_at, updated_at, synced_at, source_path, source_mtime_ms, import_origin
          ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
          ON CONFLICT(id) DO UPDATE SET
            title = excluded.title,
            url = CASE WHEN excluded.url != '' THEN excluded.url ELSE conversations.url END,
            model = CASE WHEN excluded.model != '' THEN excluded.model ELSE conversations.model END,
            workspace_cwd = CASE WHEN excluded.workspace_cwd != '' THEN excluded.workspace_cwd ELSE conversations.workspace_cwd END,
            tags_json = excluded.tags_json,
            starred = excluded.starred,
            message_count = excluded.message_count,
            attachment_count = excluded.attachment_count,
            preview = excluded.preview,
            updated_at = excluded.updated_at,
            synced_at = excluded.synced_at,
            source_path = CASE WHEN excluded.source_path != '' THEN excluded.source_path ELSE conversations.source_path END,
            source_mtime_ms = CASE WHEN excluded.source_mtime_ms > 0 THEN excluded.source_mtime_ms ELSE conversations.source_mtime_ms END`
        )
        .run(
          id,
          externalId,
          input.platform,
          title,
          input.url || '',
          input.model || '',
          input.workspaceCwd || '',
          JSON.stringify(mergedTags),
          starred,
          preparedMessages.length,
          attachmentRecords.length,
          firstPreview,
          createdAt,
          updatedAt,
          syncedAt,
          input.sourcePath || '',
          input.sourceMtimeMs || 0,
          importOrigin
        );

      if (input.platform === 'antigravity' && input.sourceKind === 'agent_collector' &&
          'workspaceFolders' in input && Array.isArray(input.workspaceFolders)) {
        saveWorkspaces(this.db, id, input.workspaceFolders);
      }
      if (moveManualTitle) {
        this.db.prepare('INSERT OR IGNORE INTO manual_titles(conversation_id) VALUES(?)').run(id);
      }
      this.db.prepare('DELETE FROM messages WHERE conversation_id = ?').run(id);

      const insertMsg = this.db.prepare(
        `INSERT INTO messages (id, conversation_id, seq, external_id, role, content, thinking, created_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
      );
      for (const m of preparedMessages) {
        insertMsg.run(m.id, id, m.seq, m.externalId, m.role, m.content, m.thinking, m.createdAt);
      }

      const insertAtt = this.db.prepare(
        `INSERT INTO attachments (id, conversation_id, message_id, sha256, filename, mime_type, size_bytes, local_path, source_url, created_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
      );
      for (const a of attachmentRecords) {
        insertAtt.run(
          a.id,
          a.conversationId,
          a.messageId,
          a.sha256,
          a.filename,
          a.mimeType,
          a.sizeBytes,
          a.localPath,
          a.sourceUrl,
          a.createdAt
        );
      }

      // FTS5的conversation_id未建索引，新会话无需全表查找旧记录。
      if (replacing) {
        this.db.prepare('DELETE FROM search_fts WHERE conversation_id = ?').run(id);
      }
      this.db
        .prepare(
          `INSERT INTO search_fts (conversation_id, title_tokens, body_tokens, attachment_tokens)
           VALUES (?, ?, ?, ?)`
        )
        .run(
          id,
          tokenizeForFts(`${title} ${mergedTags.join(' ')}`),
          tokenizeForFts(bodyParts.join('\n')),
          tokenizeForFts(attachmentNames.join(' '))
        );

      if (prevExisting && prevId && prevId !== id) {
        this.db.prepare('DELETE FROM search_fts WHERE conversation_id = ?').run(prevId);
        this.db.prepare('DELETE FROM conversations WHERE id = ?').run(prevId);
      }

      this.db.exec('COMMIT');
      return { id, created: !replacing };
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public updateConversation(id: string, patch: UpdateConversationPatch): ConversationSummary | null {
    const existing = this.db
      .prepare(`SELECT c.*, ${SOURCE_ARCHIVE_SQL} AS source_archive FROM conversations c WHERE c.id = ?`)
      .get(id) as Record<string, unknown> | undefined;
    if (!existing) return null;

    const updates: string[] = [];
    const params: (string | number)[] = [];
    let needsFtsRebuild = false;

    if (patch.title !== undefined) {
      const nextTitle = String(patch.title).trim().slice(0, 200);
      if (!nextTitle) {
        throw new Error('标题不能为空');
      }
      updates.push('title = ?');
      params.push(nextTitle);
      needsFtsRebuild = true;
    }

    if (patch.starred !== undefined) {
      updates.push('starred = ?');
      params.push(patch.starred ? 1 : 0);
    }

    if (patch.tags !== undefined) {
      const cleaned = Array.from(new Set(patch.tags.map((t) => String(t).trim()).filter(Boolean))).slice(0, 20);
      updates.push('tags_json = ?');
      params.push(JSON.stringify(cleaned));
      needsFtsRebuild = true;
    }

    if (updates.length > 0) {
      this.db.exec('BEGIN');
      try {
        this.db
          .prepare(`UPDATE conversations SET ${updates.join(', ')} WHERE id = ?`)
          .run(...params, id);
        if (patch.title !== undefined && (existing.import_origin === 'alma' || existing.platform === 'gemini' ||
            PLATFORM_META[existing.platform as PlatformId]?.category === 'agent')) {
          this.db.prepare('INSERT OR IGNORE INTO manual_titles(conversation_id) VALUES(?)').run(id);
        }
        if (needsFtsRebuild) {
          this.rebuildConversationFts(id);
        }
        this.db.exec('COMMIT');
      } catch (err) {
        this.db.exec('ROLLBACK');
        throw err;
      }
    }

    const updated = this.db
      .prepare(`SELECT c.*, ${SOURCE_ARCHIVE_SQL} AS source_archive FROM conversations c WHERE c.id = ?`)
      .get(id) as Record<string, unknown> | undefined;
    return updated ? this.mapSummaryRow(updated) : null;
  }

  private mapSummaryRow(row: Record<string, unknown>): ConversationSummary {
    return {
      id: String(row.id),
      externalId: String(row.external_id),
      importOrigin: row.import_origin === 'alma' || row.import_origin === 'custom' || row.import_origin === 'alma-pending'
        ? row.import_origin : '',
      platform: String(row.platform) as PlatformId,
      title: String(row.title),
      url: String(row.url || ''),
      model: String(row.model || ''),
      workspaceCwd: String(row.workspace_cwd || ''),
      tags: safeParseJson<string[]>(row.tags_json, []),
      starred: Boolean(row.starred),
      messageCount: Number(row.message_count || 0),
      attachmentCount: Number(row.attachment_count || 0),
      preview: String(row.preview || ''),
      createdAt: String(row.created_at),
      updatedAt: String(row.updated_at),
      syncedAt: String(row.synced_at),
      sourcePath: String(row.source_path || ''),
      sourceArchive: (row.source_archive ?? 'unknown') as SourceArchive,
    };
  }

  public search(query: SearchQuery = {}): { total: number; items: SearchResultItem[] } {
    const limit = Math.min(Math.max(query.limit ?? 50, 1), 200);
    const offset = Math.max(query.offset ?? 0, 0);
    const where: string[] = [];
    const params: (string | number)[] = [];

    if (query.platform && query.platform !== 'all') {
      where.push('c.platform = ?');
      params.push(query.platform);
    }
    if (query.sourceArchive && query.sourceArchive !== 'all') {
      where.push(SOURCE_ARCHIVE_SQL + ' = ?');
      params.push(query.sourceArchive);
    }
    if (query.starred) {
      where.push('c.starred = 1');
    }
    if (query.tag) {
      const cleanTag = query.tag.trim();
      if (cleanTag) {
        const jsonTag = JSON.stringify(cleanTag);
        where.push("c.tags_json LIKE ? ESCAPE '\\'");
        params.push(`%${escapeSqlLike(jsonTag)}%`);
      }
    }
    if (query.from) {
      where.push('c.updated_at >= ?');
      params.push(query.from);
    }
    if (query.to) {
      where.push('c.updated_at <= ?');
      params.push(query.to);
    }

    const q = (query.q || '').trim();
    const ftsQuery = buildFtsMatchQuery(q);

    if (q && ftsQuery) {
      const whereClause = where.length > 0 ? `AND ${where.join(' AND ')}` : '';
      const countRow = this.db
        .prepare(
          `SELECT COUNT(*) AS cnt
           FROM search_fts f
           JOIN conversations c ON c.id = f.conversation_id
           WHERE search_fts MATCH ? ${whereClause}`
        )
        .get(ftsQuery, ...params) as { cnt: number };

      const rows = this.db
        .prepare(
          `SELECT c.*, ${SOURCE_ARCHIVE_SQL} AS source_archive, bm25(search_fts, 0.0, 10.0, 2.0, 4.0) AS rank
           FROM search_fts f
           JOIN conversations c ON c.id = f.conversation_id
           WHERE search_fts MATCH ? ${whereClause}
           ORDER BY rank ASC, c.updated_at DESC
           LIMIT ? OFFSET ?`
        )
        .all(ftsQuery, ...params, limit, offset) as Record<string, unknown>[];

      const items = rows.map((row) => {
        const base = this.mapSummaryRow(row);
        const matchInfo = this.findBestSnippet(
          base.id,
          base.title,
          base.preview,
          base.attachmentCount,
          q
        );
        return {
          ...base,
          snippet: matchInfo.snippet || base.preview,
          matchedField: matchInfo.matchedField,
        };
      });

      return { total: Number(countRow?.cnt || 0), items };
    }

    const whereClause = where.length > 0 ? `WHERE ${where.join(' AND ')}` : '';
    const countRow = this.db
      .prepare(`SELECT COUNT(*) AS cnt FROM conversations c ${whereClause}`)
      .get(...params) as { cnt: number };

    const rows = this.db
      .prepare(
        `SELECT c.*, ${SOURCE_ARCHIVE_SQL} AS source_archive
         FROM conversations c
         ${whereClause}
         ORDER BY c.updated_at DESC
         LIMIT ? OFFSET ?`
      )
      .all(...params, limit, offset) as Record<string, unknown>[];

    return {
      total: Number(countRow?.cnt || 0),
      items: rows.map((row) => {
        const base = this.mapSummaryRow(row);
        return {
          ...base,
          snippet: base.preview,
          matchedField: 'none' as const,
        };
      }),
    };
  }

  public getCandidateConversationIdsForRecall(options: {
    queries: string[];
    platforms?: PlatformId[];
    from?: string;
    to?: string;
    maxCandidates?: number;
  }): string[] {
    // 这里只取ID，续页需要覆盖已经交付的候选，正文加载量由召回批次限制。
    const maxCandidates = Math.max(options.maxCandidates ?? 60, 1);
    const where: string[] = [];
    const params: (string | number)[] = [];

    if (options.platforms && options.platforms.length > 0) {
      const placeholders = options.platforms.map(() => '?').join(',');
      where.push(`c.platform IN (${placeholders})`);
      params.push(...options.platforms);
    }
    if (options.from) {
      where.push('c.updated_at >= ?');
      params.push(options.from);
    }
    if (options.to) {
      where.push('c.updated_at <= ?');
      params.push(options.to);
    }

    const candidateRank = new Map<string, number>();
    const cleanQueries = options.queries.map((q) => q.trim()).filter(Boolean);

    // 1. FTS5 pre-filter across main query & alternatives
    if (cleanQueries.length > 0) {
      const whereClause = where.length > 0 ? `AND ${where.join(' AND ')}` : '';
      const ftsStmt = this.db.prepare(
        `SELECT c.id, bm25(search_fts, 0.0, 10.0, 2.0, 4.0) AS rank
         FROM search_fts f
         JOIN conversations c ON c.id = f.conversation_id
         WHERE search_fts MATCH ? ${whereClause}
         ORDER BY rank ASC, c.updated_at DESC, c.id ASC
         LIMIT ?`
      );

      for (let qi = 0; qi < cleanQueries.length; qi++) {
        const q = cleanQueries[qi];
        const ftsMatch = buildFtsMatchQuery(q);
        if (!ftsMatch) continue;
        const weight = qi === 0 ? 1.0 : 0.72;
        try {
          const rows = ftsStmt.all(ftsMatch, ...params, maxCandidates) as Array<{ id: string; rank: number }>;
          for (let idx = 0; idx < rows.length; idx++) {
            const r = rows[idx];
            const score = weight * (1 / (idx + 1));
            candidateRank.set(r.id, (candidateRank.get(r.id) || 0) + score);
          }
        } catch {
          // ignore malformed FTS expression on odd punctuation
        }

        // Also run per-term OR pre-filter when multi-term AND returns few hits (e.g. mixed phrasing across turns)
        if (candidateRank.size < 15) {
          const parts = q.split(/\s+/).filter((p) => p.length >= 1).slice(0, 6);
          if (parts.length > 1) {
            for (const part of parts) {
              const partMatch = buildFtsMatchQuery(part);
              if (!partMatch) continue;
              try {
                const rows = ftsStmt.all(partMatch, ...params, 25) as Array<{ id: string; rank: number }>;
                for (let idx = 0; idx < rows.length; idx++) {
                  const r = rows[idx];
                  const score = weight * 0.45 * (1 / (idx + 1));
                  candidateRank.set(r.id, (candidateRank.get(r.id) || 0) + score);
                }
              } catch {
                // ignore
              }
            }
          }
        }
      }

      if (candidateRank.size > 0) {
        return Array.from(candidateRank.entries())
          .sort((a, b) => b[1] - a[1])
          .slice(0, maxCandidates)
          .map(([id]) => id);
      }
      // Non-empty query with 0 FTS hits: do NOT load 60 unrelated conversations!
      return [];
    }

    // 2. Non-FTS date/platform browsing fallback (ONLY when cleanQueries is empty)
    const whereClause = where.length > 0 ? `WHERE ${where.join(' AND ')}` : '';
    const rows = this.db
      .prepare(
        `SELECT c.id FROM conversations c
         ${whereClause}
         ORDER BY c.updated_at DESC, c.id ASC
         LIMIT ?`
      )
      .all(...params, maxCandidates) as Array<{ id: string }>;
    return rows.map((r) => r.id);
  }

  public getDeliveredUnitsForProcess(processId: string, callerId?: string): Set<string> {
    const out = new Set<string>();
    if (!processId) return out;
    const query = 'SELECT delivered_units_json FROM recall_deliveries WHERE process_id = ?';
    const rows = (callerId
      ? this.db.prepare(query + ' AND caller_id = ?').all(processId, callerId)
      : this.db.prepare(query).all(processId)) as Array<{ delivered_units_json: string }>;
    for (const row of rows) {
      const ids = safeParseJson<string[]>(row.delivered_units_json, []);
      for (const uid of ids) {
        if (typeof uid === 'string' && uid) out.add(uid);
      }
    }
    return out;
  }

  public recordRecallDelivery(entry: {
    processId: string;
    callerId: string;
    query: string;
    alternatives: string[];
    deliveredUnitIds: string[];
    evidence: RecallActivityEvidence[];
    deliveredTokens: number;
    hitCount: number;
    status: string;
  }): string {
    const id = `rd_${crypto.randomUUID().replace(/-/g, '').slice(0, 16)}`;
    const ts = nowIso();
    this.db.exec('BEGIN');
    try {
      this.db
        .prepare(
          `INSERT INTO recall_contexts (process_id, caller_id, created_at, updated_at)
           VALUES (?, ?, ?, ?)
           ON CONFLICT(process_id) DO UPDATE SET
             caller_id = excluded.caller_id,
             updated_at = excluded.updated_at`
        )
        .run(entry.processId, entry.callerId || 'unknown', ts, ts);

      this.db
        .prepare(
          `INSERT INTO recall_deliveries (
            id, process_id, caller_id, query, alternatives_json,
            delivered_units_json, evidence_json, delivered_tokens,
            hit_count, status, created_at
          ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
        )
        .run(
          id,
          entry.processId,
          entry.callerId || 'unknown',
          entry.query,
          JSON.stringify(entry.alternatives || []),
          JSON.stringify(entry.deliveredUnitIds || []),
          JSON.stringify(entry.evidence || []),
          entry.deliveredTokens,
          entry.hitCount,
          entry.status || 'ok',
          ts
        );
      this.db.exec('COMMIT');
      return id;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public listRecallActivity(limit = 50): RecallActivityItem[] {
    const safeLimit = Math.min(Math.max(Number(limit) || 50, 1), 200);
    const rows = this.db
      .prepare(
        `SELECT id, process_id, caller_id, query, alternatives_json,
                evidence_json, delivered_tokens, hit_count, status, created_at
         FROM recall_deliveries
         ORDER BY created_at DESC, rowid DESC
         LIMIT ?`
      )
      .all(safeLimit) as Record<string, unknown>[];

    return rows.map((r) => ({
      id: String(r.id),
      processId: String(r.process_id),
      callerId: String(r.caller_id || 'unknown'),
      query: String(r.query || ''),
      alternatives: safeParseJson<string[]>(r.alternatives_json, []),
      evidence: safeParseJson<RecallActivityEvidence[]>(r.evidence_json, []),
      deliveredTokens: Number(r.delivered_tokens || 0),
      hitCount: Number(r.hit_count || 0),
      status: String(r.status || 'ok'),
      createdAt: String(r.created_at),
    }));
  }

  public listConversationsForDiscovery(options?: {
    from?: string;
    to?: string;
    platforms?: PlatformId[];
    limit?: number;
    offset?: number;
    maxBytes?: number;
  }): ConversationDiscoveryResult {
    const limit = Math.min(Math.max(Number(options?.limit ?? 50) || 50, 1), 200);
    const offset = Math.max(Number(options?.offset ?? 0) || 0, 0);
    const maxBytes = Math.min(Math.max(Number(options?.maxBytes ?? 24000) || 24000, 1024), 200000);

    const where: string[] = [];
    const params: (string | number)[] = [];

    if (options?.platforms && options.platforms.length > 0) {
      const placeholders = options.platforms.map(() => '?').join(',');
      where.push(`platform IN (${placeholders})`);
      params.push(...options.platforms);
    }
    if (options?.from) {
      where.push('updated_at >= ?');
      params.push(options.from);
    }
    if (options?.to) {
      where.push('updated_at <= ?');
      params.push(options.to);
    }

    const whereClause = where.length > 0 ? `WHERE ${where.join(' AND ')}` : '';
    const countRow = this.db
      .prepare(`SELECT COUNT(*) AS cnt FROM conversations ${whereClause}`)
      .get(...params) as { cnt: number };

    const rows = this.db
      .prepare(
        `SELECT id, platform, title, updated_at, created_at, message_count, preview, url, workspace_cwd
         FROM conversations
         ${whereClause}
         ORDER BY updated_at DESC
         LIMIT ? OFFSET ?`
      )
      .all(...params, limit, offset) as Record<string, unknown>[];

    const items: ConversationDiscoveryItem[] = [];
    let usedBytes = 128;
    let truncatedByBytes = false;

    for (const r of rows) {
      const platform = String(r.platform) as PlatformId;
      const item: ConversationDiscoveryItem = {
        id: String(r.id),
        platform,
        platformName: PLATFORM_META[platform]?.name || platform,
        title: String(r.title || ''),
        updatedAt: String(r.updated_at || ''),
        createdAt: String(r.created_at || ''),
        messageCount: Number(r.message_count || 0),
        preview: String(r.preview || '').slice(0, 140),
        ...(r.url ? { url: String(r.url) } : {}),
        ...(r.workspace_cwd ? { workspaceCwd: String(r.workspace_cwd) } : {}),
      };
      const itemBytes = Buffer.byteLength(JSON.stringify(item), 'utf-8') + 2;
      if (items.length > 0 && usedBytes + itemBytes > maxBytes) {
        truncatedByBytes = true;
        break;
      }
      usedBytes += itemBytes;
      items.push(item);
    }

    return {
      total: Number(countRow?.cnt || 0),
      returned: items.length,
      truncatedByBytes,
      items,
    };
  }

  private findBestSnippet(
    conversationId: string,
    title: string,
    preview: string,
    attachmentCount: number,
    q: string
  ): { snippet: string; matchedField: 'title' | 'content' | 'attachment' | 'none' } {
    const terms = q.toLowerCase().split(/\s+/).filter(Boolean);
    const subTerms = Array.from(
      new Set(
        terms.flatMap((t) => {
          const parts: string[] = [t];
          for (const m of t.matchAll(/[\u3400-\u9fff\uf900-\ufaff]+|[a-z0-9_]+/gi)) {
            if (m[0]) parts.push(m[0]);
          }
          return parts;
        })
      )
    );
    const needles = Array.from(new Set([...terms, ...subTerms])).slice(0, 8);

    if (needles.length > 0) {
      const msgConds: string[] = [];
      const msgParams: string[] = [conversationId];
      for (const needle of needles) {
        const likePat = `%${escapeSqlLike(needle)}%`;
        msgConds.push("LOWER(content) LIKE ? ESCAPE '\\'");
        msgParams.push(likePat);
        msgConds.push("LOWER(thinking) LIKE ? ESCAPE '\\'");
        msgParams.push(likePat);
      }

      const hitMsg = this.db
        .prepare(
          `SELECT content, thinking FROM messages
           WHERE conversation_id = ? AND (${msgConds.join(' OR ')})
           ORDER BY seq ASC
           LIMIT 1`
        )
        .get(...msgParams) as { content?: string; thinking?: string } | undefined;

      if (hitMsg) {
        const lowerContent = (hitMsg.content || '').toLowerCase();
        if (needles.some((t) => lowerContent.includes(t))) {
          return {
            snippet: extractHighlightSnippet(hitMsg.content || '', q),
            matchedField: 'content',
          };
        }
        if (hitMsg.thinking) {
          return {
            snippet: extractHighlightSnippet(hitMsg.thinking, q),
            matchedField: 'content',
          };
        }
      }

      if (attachmentCount > 0) {
        const attConds: string[] = [];
        const attParams: string[] = [conversationId];
        for (const needle of needles) {
          attConds.push("LOWER(filename) LIKE ? ESCAPE '\\'");
          attParams.push(`%${escapeSqlLike(needle)}%`);
        }
        const hitAtt = this.db
          .prepare(
            `SELECT filename FROM attachments
             WHERE conversation_id = ? AND (${attConds.join(' OR ')})
             LIMIT 1`
          )
          .get(...attParams) as { filename?: string } | undefined;
        if (hitAtt?.filename) {
          return {
            snippet: `附件命中：${hitAtt.filename}`,
            matchedField: 'attachment',
          };
        }
      }
    }

    const lowerTitle = title.toLowerCase();
    if (terms.some((t) => lowerTitle.includes(t)) || subTerms.some((t) => lowerTitle.includes(t))) {
      const titleContext = preview ? `${title} · ${preview}` : title;
      return {
        snippet: extractHighlightSnippet(titleContext, q),
        matchedField: 'title',
      };
    }

    return { snippet: preview.slice(0, 160), matchedField: 'none' };
  }

  public findMatchingMessages(conversationId: string, q: string): number[] {
    const cleaned = (q || '').trim().toLowerCase();
    if (!cleaned) return [];

    const terms = cleaned.split(/\s+/).filter(Boolean);
    const subTerms = Array.from(
      new Set(
        terms.flatMap((t) => {
          const out: string[] = [];
          for (const m of t.matchAll(/[\u3400-\u9fff\uf900-\ufaff]+|[a-z0-9_]+/gi)) {
            if (m[0]) out.push(m[0]);
          }
          return out.length > 0 ? out : [t];
        })
      )
    );

    const msgRows = this.db
      .prepare('SELECT id, seq, content, thinking FROM messages WHERE conversation_id = ? ORDER BY seq ASC')
      .all(conversationId) as Array<{ id: string; seq: number; content: string; thinking: string }>;

    if (msgRows.length === 0) return [];

    const attRows = this.db
      .prepare('SELECT message_id, filename FROM attachments WHERE conversation_id = ?')
      .all(conversationId) as Array<{ message_id: string; filename: string }>;
    const attNamesByMsg = new Map<string, string[]>();
    for (const a of attRows) {
      const list = attNamesByMsg.get(a.message_id) || [];
      list.push(a.filename);
      attNamesByMsg.set(a.message_id, list);
    }

    const haystacks = msgRows.map((m) => {
      const attStr = (attNamesByMsg.get(m.id) || []).join(' ');
      return {
        seq: Number(m.seq),
        text: `${m.content || ''}\n${m.thinking || ''}\n${attStr}`.toLowerCase(),
      };
    });

    const allMatch = haystacks
      .filter((h) => terms.every((t) => h.text.includes(t)))
      .map((h) => h.seq);
    if (allMatch.length > 0) return allMatch;

    const allSubMatch = haystacks
      .filter((h) => subTerms.every((t) => h.text.includes(t)))
      .map((h) => h.seq);
    if (allSubMatch.length > 0) return allSubMatch;

    return haystacks
      .filter((h) => terms.some((t) => h.text.includes(t)) || subTerms.some((t) => h.text.includes(t)))
      .map((h) => h.seq);
  }

  public getConversation(id: string): ConversationDetail | null {
    const row = this.db
      .prepare(`SELECT c.*, ${SOURCE_ARCHIVE_SQL} AS source_archive FROM conversations c WHERE c.id = ?`)
      .get(id) as Record<string, unknown> | undefined;
    if (!row) return null;

    const summary = this.mapSummaryRow(row);
    const attRows = this.db
      .prepare('SELECT * FROM attachments WHERE conversation_id = ?')
      .all(id) as Record<string, unknown>[];

    const attsByMsg = new Map<string, AttachmentRecord[]>();
    for (const a of attRows) {
      const rec: AttachmentRecord = {
        id: String(a.id),
        conversationId: String(a.conversation_id),
        messageId: String(a.message_id),
        sha256: String(a.sha256),
        filename: String(a.filename),
        mimeType: String(a.mime_type),
        sizeBytes: Number(a.size_bytes || 0),
        localPath: String(a.local_path || ''),
        sourceUrl: String(a.source_url || ''),
        createdAt: String(a.created_at),
      };
      const list = attsByMsg.get(rec.messageId) || [];
      list.push(rec);
      attsByMsg.set(rec.messageId, list);
    }

    const msgRows = this.db
      .prepare('SELECT * FROM messages WHERE conversation_id = ? ORDER BY seq ASC')
      .all(id) as Record<string, unknown>[];

    const messages: MessageRecord[] = msgRows.map((m) => ({
      id: String(m.id),
      conversationId: String(m.conversation_id),
      seq: Number(m.seq),
      externalId: String(m.external_id || ''),
      role: String(m.role) as MessageRecord['role'],
      content: String(m.content || ''),
      thinking: String(m.thinking || ''),
      attachments: attsByMsg.get(String(m.id)) || [],
      createdAt: String(m.created_at),
    }));

    return { ...summary, messages };
  }

  public getAttachment(id: string): AttachmentRecord | null {
    const a = this.db
      .prepare('SELECT * FROM attachments WHERE id = ?')
      .get(id) as Record<string, unknown> | undefined;
    if (!a) return null;
    return {
      id: String(a.id),
      conversationId: String(a.conversation_id),
      messageId: String(a.message_id),
      sha256: String(a.sha256),
      filename: String(a.filename),
      mimeType: String(a.mime_type),
      sizeBytes: Number(a.size_bytes || 0),
      localPath: String(a.local_path || ''),
      sourceUrl: String(a.source_url || ''),
      createdAt: String(a.created_at),
    };
  }

  public queryAttachments(options: AttachmentQueryOptions = {}): AttachmentQueryResult {
    const q = (options.q || '').trim();
    const kind = options.kind === 'image' || options.kind === 'doc' ? options.kind : 'all';
    const limit = Math.min(Math.max(Number(options.limit ?? 60) || 60, 1), 200);
    const offset = Math.max(Number(options.offset ?? 0) || 0, 0);

    const where: string[] = [];
    const params: (string | number)[] = [];

    if (q) {
      const like = `%${escapeSqlLike(q.toLowerCase())}%`;
      where.push("(LOWER(a.filename) LIKE ? ESCAPE '\\' OR LOWER(a.mime_type) LIKE ? ESCAPE '\\')");
      params.push(like, like);
    }

    if (kind === 'image') {
      where.push("LOWER(a.mime_type) LIKE 'image/%'");
    } else if (kind === 'doc') {
      where.push("LOWER(a.mime_type) NOT LIKE 'image/%'");
    }

    const whereClause = where.length > 0 ? `WHERE ${where.join(' AND ')}` : '';
    const countRow = this.db
      .prepare(
        `SELECT COUNT(*) AS cnt
         FROM attachments a
         JOIN conversations c ON c.id = a.conversation_id
         ${whereClause}`
      )
      .get(...params) as { cnt: number };

    const rows = this.db
      .prepare(
        `SELECT a.*, c.title AS conv_title, c.platform AS conv_platform
         FROM attachments a
         JOIN conversations c ON c.id = a.conversation_id
         ${whereClause}
         ORDER BY a.created_at DESC, a.id ASC
         LIMIT ? OFFSET ?`
      )
      .all(...params, limit, offset) as Record<string, unknown>[];

    const items: AttachmentSearchItem[] = rows.map((a) => ({
      id: String(a.id),
      conversationId: String(a.conversation_id),
      messageId: String(a.message_id),
      sha256: String(a.sha256),
      filename: String(a.filename),
      mimeType: String(a.mime_type),
      sizeBytes: Number(a.size_bytes || 0),
      localPath: String(a.local_path || ''),
      sourceUrl: String(a.source_url || ''),
      createdAt: String(a.created_at),
      conversationTitle: String(a.conv_title || ''),
      platform: String(a.conv_platform || 'custom') as PlatformId,
    }));

    return {
      total: Number(countRow?.cnt || 0),
      items,
    };
  }

  public searchAttachments(q: string, limit = 30): AttachmentSearchItem[] {
    return this.queryAttachments({ q, limit: Math.min(Math.max(limit, 1), 200), offset: 0 }).items;
  }

  public toggleStar(id: string): boolean | null {
    const row = this.db
      .prepare('SELECT starred FROM conversations WHERE id = ?')
      .get(id) as { starred?: number } | undefined;
    if (!row) return null;
    const next = row.starred ? 0 : 1;
    this.db.prepare('UPDATE conversations SET starred = ? WHERE id = ?').run(next, id);
    return Boolean(next);
  }

  public updateTags(id: string, tags: string[]): string[] | null {
    const row = this.db
      .prepare('SELECT title FROM conversations WHERE id = ?')
      .get(id) as { title?: string } | undefined;
    if (!row) return null;
    const cleaned = Array.from(new Set(tags.map((t) => t.trim()).filter(Boolean))).slice(0, 20);
    this.db
      .prepare('UPDATE conversations SET tags_json = ? WHERE id = ?')
      .run(JSON.stringify(cleaned), id);
    this.rebuildConversationFts(id);
    return cleaned;
  }

  public listTags(): TagCountItem[] {
    const rows = this.db
      .prepare("SELECT tags_json FROM conversations WHERE tags_json != '[]' AND tags_json != ''")
      .all() as { tags_json: string }[];
    const counts = new Map<string, number>();
    for (const row of rows) {
      const tags = safeParseJson<string[]>(row.tags_json, []);
      const uniqueInConv = new Set(tags.map((t) => (typeof t === 'string' ? t.trim() : '')).filter(Boolean));
      for (const tag of uniqueInConv) {
        counts.set(tag, (counts.get(tag) || 0) + 1);
      }
    }
    return Array.from(counts.entries())
      .map(([tag, count]) => ({ tag, count }))
      .sort((a, b) => b.count - a.count || a.tag.localeCompare(b.tag, 'zh-CN'));
  }

  public deleteConversation(id: string): boolean {
    this.db.exec('BEGIN');
    try {
      this.db.prepare('DELETE FROM search_fts WHERE conversation_id = ?').run(id);
      const res = this.db.prepare('DELETE FROM conversations WHERE id = ?').run(id);
      this.db.exec('COMMIT');
      return Number(res.changes) > 0;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public batchDelete(ids: string[]): number {
    const uniqueIds = Array.from(new Set(ids.map((id) => String(id || '').trim()).filter(Boolean)));
    if (uniqueIds.length === 0) return 0;

    this.db.exec('BEGIN');
    try {
      const delFts = this.db.prepare('DELETE FROM search_fts WHERE conversation_id = ?');
      const delConv = this.db.prepare('DELETE FROM conversations WHERE id = ?');
      let affected = 0;
      for (const id of uniqueIds) {
        delFts.run(id);
        const res = delConv.run(id);
        affected += Number(res.changes || 0);
      }
      this.db.exec('COMMIT');
      return affected;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public batchStar(ids: string[], starred: boolean): number {
    const uniqueIds = Array.from(new Set(ids.map((id) => String(id || '').trim()).filter(Boolean)));
    if (uniqueIds.length === 0) return 0;

    const val = starred ? 1 : 0;
    this.db.exec('BEGIN');
    try {
      const stmt = this.db.prepare('UPDATE conversations SET starred = ? WHERE id = ?');
      let affected = 0;
      for (const id of uniqueIds) {
        const res = stmt.run(val, id);
        affected += Number(res.changes || 0);
      }
      this.db.exec('COMMIT');
      return affected;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  public batchAddTag(ids: string[], tag: string): number {
    const cleanTag = (tag || '').trim();
    const uniqueIds = Array.from(new Set(ids.map((id) => String(id || '').trim()).filter(Boolean)));
    if (!cleanTag || uniqueIds.length === 0) return 0;

    this.db.exec('BEGIN');
    try {
      const selectStmt = this.db.prepare('SELECT tags_json FROM conversations WHERE id = ?');
      const updateStmt = this.db.prepare('UPDATE conversations SET tags_json = ? WHERE id = ?');
      let affected = 0;
      for (const id of uniqueIds) {
        const row = selectStmt.get(id) as { tags_json?: string } | undefined;
        if (!row) continue;
        const current = safeParseJson<string[]>(row.tags_json, [])
          .map((t) => (typeof t === 'string' ? t.trim() : ''))
          .filter(Boolean);
        if (current.includes(cleanTag)) continue;
        const next = Array.from(new Set([...current, cleanTag])).slice(0, 20);
        updateStmt.run(JSON.stringify(next), id);
        this.rebuildConversationFts(id);
        affected += 1;
      }
      this.db.exec('COMMIT');
      return affected;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  private getReferencedAttachmentKeys(): { paths: Set<string>; basenames: Set<string> } {
    const rows = this.db
      .prepare("SELECT DISTINCT local_path FROM attachments WHERE local_path != ''")
      .all() as { local_path: string }[];
    const paths = new Set<string>();
    const basenames = new Set<string>();
    for (const r of rows) {
      if (!r.local_path) continue;
      paths.add(path.resolve(r.local_path));
      basenames.add(path.basename(r.local_path));
    }
    return { paths, basenames };
  }

  private scanAttachmentFiles(): {
    diskFiles: Array<{ fullPath: string; name: string; sizeBytes: number; isOrphan: boolean }>;
    totalBytes: number;
    orphanCount: number;
    orphanBytes: number;
  } {
    const refs = this.getReferencedAttachmentKeys();
    const diskFiles: Array<{ fullPath: string; name: string; sizeBytes: number; isOrphan: boolean }> = [];
    let totalBytes = 0;
    let orphanCount = 0;
    let orphanBytes = 0;

    if (!fs.existsSync(this.attachmentsDir)) {
      return { diskFiles, totalBytes, orphanCount, orphanBytes };
    }

    let entries: fs.Dirent[] = [];
    try {
      entries = fs.readdirSync(this.attachmentsDir, { withFileTypes: true });
    } catch {
      return { diskFiles, totalBytes, orphanCount, orphanBytes };
    }

    for (const entry of entries) {
      if (!entry.isFile() || entry.name.startsWith('.')) continue;
      const fullPath = path.join(this.attachmentsDir, entry.name);
      let sizeBytes = 0;
      try {
        sizeBytes = fs.statSync(fullPath).size;
      } catch {
        continue;
      }
      totalBytes += sizeBytes;
      const referenced = refs.paths.has(path.resolve(fullPath)) || refs.basenames.has(entry.name);
      const isOrphan = !referenced;
      if (isOrphan) {
        orphanCount += 1;
        orphanBytes += sizeBytes;
      }
      diskFiles.push({ fullPath, name: entry.name, sizeBytes, isOrphan });
    }

    return { diskFiles, totalBytes, orphanCount, orphanBytes };
  }

  public diagnose(): DiagnoseReport {
    const journalRow = this.db.prepare('PRAGMA journal_mode').get() as { journal_mode?: string } | undefined;
    const quickRow = this.db.prepare('PRAGMA quick_check(1)').get() as { quick_check?: string } | undefined;
    const journalMode = String(journalRow?.journal_mode || 'unknown').toLowerCase();
    const quickCheck = String(quickRow?.quick_check || 'unknown');

    const convRow = this.db.prepare('SELECT COUNT(*) AS cnt FROM conversations').get() as { cnt: number };
    const msgRow = this.db.prepare('SELECT COUNT(*) AS cnt FROM messages').get() as { cnt: number };
    const attRow = this.db.prepare('SELECT COUNT(*) AS cnt FROM attachments').get() as { cnt: number };
    const ftsRow = this.db.prepare('SELECT COUNT(*) AS cnt FROM search_fts').get() as { cnt: number };

    const missingInFts = this.db
      .prepare(
        `SELECT COUNT(*) AS cnt
         FROM conversations c
         LEFT JOIN search_fts f ON f.conversation_id = c.id
         WHERE f.conversation_id IS NULL`
      )
      .get() as { cnt: number };
    const extraInFts = this.db
      .prepare(
        `SELECT COUNT(*) AS cnt
         FROM search_fts f
         LEFT JOIN conversations c ON c.id = f.conversation_id
         WHERE c.id IS NULL`
      )
      .get() as { cnt: number };

    const conversationCount = Number(convRow?.cnt || 0);
    const messageCount = Number(msgRow?.cnt || 0);
    const attachmentRowCount = Number(attRow?.cnt || 0);
    const ftsDocumentCount = Number(ftsRow?.cnt || 0);
    const ftsConsistent =
      ftsDocumentCount === conversationCount &&
      Number(missingInFts?.cnt || 0) === 0 &&
      Number(extraInFts?.cnt || 0) === 0;

    const attScan = this.scanAttachmentFiles();

    let dbSizeBytes = 0;
    try {
      dbSizeBytes = fs.statSync(this.dbPath).size;
    } catch {
      dbSizeBytes = 0;
    }

    let walSizeBytes = 0;
    try {
      const walPath = `${this.dbPath}-wal`;
      if (fs.existsSync(walPath)) {
        walSizeBytes = fs.statSync(walPath).size;
      }
    } catch {
      walSizeBytes = 0;
    }

    let backupCount = 0;
    try {
      backupCount = fs
        .readdirSync(this.backupsDir)
        .filter((f) => f.startsWith('memodock-') && f.endsWith('.db')).length;
    } catch {
      backupCount = 0;
    }

    return {
      ok: quickCheck === 'ok' && ftsConsistent,
      checkedAt: nowIso(),
      journalMode,
      quickCheck,
      integrityStatus: this.integrityStatus,
      conversationCount,
      messageCount,
      attachmentRowCount,
      ftsDocumentCount,
      ftsConsistent,
      diskAttachmentCount: attScan.diskFiles.length,
      orphanAttachmentCount: attScan.orphanCount,
      orphanAttachmentBytes: attScan.orphanBytes,
      dbSizeBytes,
      walSizeBytes,
      attachmentsSizeBytes: attScan.totalBytes,
      backupCount,
    };
  }

  public cleanupOrphanAttachments(): OrphanCleanupResult {
    const scan = this.scanAttachmentFiles();
    let removedFiles = 0;
    let freedBytes = 0;
    const errors: string[] = [];

    for (const file of scan.diskFiles) {
      if (!file.isOrphan) continue;
      try {
        fs.unlinkSync(file.fullPath);
        removedFiles += 1;
        freedBytes += file.sizeBytes;
      } catch (err) {
        errors.push(`${file.name}: ${err instanceof Error ? err.message : String(err)}`);
      }
    }

    return {
      removedFiles,
      freedBytes,
      remainingFiles: scan.diskFiles.length - removedFiles,
      errors,
    };
  }

  private rebuildConversationFts(id: string): void {
    const conv = this.getConversation(id);
    if (!conv) return;
    const body = conv.messages.map((m) => `${m.content}\n${m.thinking}`).join('\n');
    const attNames = conv.messages.flatMap((m) => m.attachments.map((a) => a.filename)).join(' ');
    this.db.prepare('DELETE FROM search_fts WHERE conversation_id = ?').run(id);
    this.db
      .prepare(
        `INSERT INTO search_fts (conversation_id, title_tokens, body_tokens, attachment_tokens)
         VALUES (?, ?, ?, ?)`
      )
      .run(
        id,
        tokenizeForFts(`${conv.title} ${conv.tags.join(' ')}`),
        tokenizeForFts(body),
        tokenizeForFts(attNames)
      );
  }

  public rebuildSearchIndex(): number {
    const ids = this.db.prepare('SELECT id FROM conversations').all() as { id: string }[];
    this.db.exec('BEGIN');
    try {
      this.db.exec('DELETE FROM search_fts');
      for (const { id } of ids) {
        this.rebuildConversationFts(id);
      }
      this.db.exec('COMMIT');
      return ids.length;
    } catch (err) {
      this.db.exec('ROLLBACK');
      throw err;
    }
  }

  private createVacuumBackupWithPrefix(prefix: string): { path: string; sizeBytes: number; createdAt: string } {
    const ts = new Date().toISOString().replace(/[:.]/g, '-');
    const rand = crypto.randomBytes(3).toString('hex');
    const dest = path.join(this.backupsDir, `${prefix}-${ts}-${rand}.db`);
    const escaped = dest.replace(/'/g, "''");
    this.db.exec(`VACUUM INTO '${escaped}'`);
    const stat = fs.statSync(dest);
    return { path: dest, sizeBytes: stat.size, createdAt: nowIso() };
  }

  public createSnapshotBackup(): { path: string; sizeBytes: number; createdAt: string } {
    return this.createVacuumBackupWithPrefix('memodock');
  }

  public listBackups(): BackupEntry[] {
    if (!fs.existsSync(this.backupsDir)) return [];
    let entries: fs.Dirent[] = [];
    try {
      entries = fs.readdirSync(this.backupsDir, { withFileTypes: true });
    } catch {
      return [];
    }

    const backups: Array<BackupEntry & { mtimeMs: number }> = [];
    for (const entry of entries) {
      if (!entry.isFile() || entry.name.startsWith('.') || !entry.name.endsWith('.db')) continue;
      const fullPath = path.join(this.backupsDir, entry.name);
      try {
        const stat = fs.statSync(fullPath);
        const kind: BackupEntry['kind'] = entry.name.startsWith('pre-restore-')
          ? 'pre-restore'
          : entry.name.startsWith('corrupt-')
            ? 'corrupt'
            : 'snapshot';
        backups.push({
          filename: entry.name,
          path: fullPath,
          sizeBytes: stat.size,
          createdAt: stat.mtime.toISOString(),
          kind,
          mtimeMs: stat.mtimeMs,
        });
      } catch {
        // skip unreadable file
      }
    }

    backups.sort((a, b) => b.mtimeMs - a.mtimeMs || b.filename.localeCompare(a.filename));
    return backups.map(({ mtimeMs: _m, ...rest }) => rest);
  }

  public restoreBackup(filename: string): BackupRestoreResult {
    const trimmed = typeof filename === 'string' ? filename.trim() : '';
    if (
      !trimmed ||
      trimmed !== path.basename(trimmed) ||
      trimmed.includes('/') ||
      trimmed.includes('\\') ||
      trimmed.includes('..') ||
      trimmed.includes('\0') ||
      !trimmed.endsWith('.db')
    ) {
      throw new Error('非法的备份文件名');
    }

    const resolvedBackupsDir = fs.realpathSync(this.backupsDir);
    const candidatePath = path.resolve(resolvedBackupsDir, trimmed);
    if (path.dirname(candidatePath) !== resolvedBackupsDir || !fs.existsSync(candidatePath)) {
      throw new Error(`未找到备份文件：${trimmed}`);
    }
    const realCandidate = fs.realpathSync(candidatePath);
    if (!realCandidate.startsWith(`${resolvedBackupsDir}${path.sep}`)) {
      throw new Error('非法的备份文件路径');
    }
    const candStat = fs.statSync(realCandidate);
    if (!candStat.isFile() || candStat.size === 0) {
      throw new Error('备份文件无效或为空');
    }

    let verifyDb: DatabaseSync | null = null;
    try {
      verifyDb = new DatabaseSync(realCandidate, { readOnly: true });
      verifyDb.exec('PRAGMA query_only = ON;');
      verifyDb.exec('PRAGMA trusted_schema = OFF;');
      const check = verifyDb.prepare('PRAGMA quick_check(1)').get() as { quick_check?: string } | undefined;
      if (check?.quick_check !== 'ok') {
        throw new Error(`备份库完整性校验失败：${check?.quick_check || 'unknown'}`);
      }
      const tables = new Set(
        (
          verifyDb
            .prepare("SELECT name FROM sqlite_master WHERE type = 'table'")
            .all() as { name: string }[]
        ).map((r) => r.name)
      );
      for (const reqTable of ['conversations', 'messages', 'attachments']) {
        if (!tables.has(reqTable)) {
          throw new Error(`备份库缺少必要数据表：${reqTable}`);
        }
      }
    } finally {
      try {
        verifyDb?.close();
      } catch {
        // ignore
      }
    }

    const preRestore = this.createVacuumBackupWithPrefix('pre-restore');
    const stagingPath = path.join(
      this.dataDir,
      `.restore-${process.pid}-${Date.now()}-${crypto.randomBytes(2).toString('hex')}.db`
    );
    fs.copyFileSync(realCandidate, stagingPath);

    try {
      this.db.close();
      for (const suffix of ['-wal', '-shm']) {
        const sidecar = `${this.dbPath}${suffix}`;
        if (fs.existsSync(sidecar)) {
          try {
            fs.unlinkSync(sidecar);
          } catch {
            // ignore
          }
        }
      }
      fs.renameSync(stagingPath, this.dbPath);
      this.db = this.openWithSelfHeal();
      this.initSchema(this.db);
      if (!this.diagnose().ftsConsistent) {
        this.rebuildSearchIndex();
      }
    } catch (err) {
      if (fs.existsSync(stagingPath)) {
        try {
          fs.unlinkSync(stagingPath);
        } catch {
          // ignore
        }
      }
      try {
        this.db = this.openWithSelfHeal();
        this.initSchema(this.db);
      } catch {
        // ignore secondary recovery error
      }
      throw err;
    }

    return {
      ok: true,
      restoredFrom: trimmed,
      preRestoreBackup: preRestore.path,
      stats: this.getStats(),
    };
  }

  public getStats(): StatsSummary {
    const counts = this.db
      .prepare(
        `SELECT
          COUNT(*) AS totalConversations,
          COALESCE(SUM(message_count), 0) AS totalMessages,
          COALESCE(SUM(attachment_count), 0) AS totalAttachments,
          COALESCE(SUM(CASE WHEN starred = 1 THEN 1 ELSE 0 END), 0) AS starredCount
         FROM conversations`
      )
      .get() as Record<string, number>;

    const byPlatformRows = this.db
      .prepare('SELECT platform, COUNT(*) AS cnt FROM conversations GROUP BY platform')
      .all() as { platform: string; cnt: number }[];
    const byPlatform: Record<string, number> = {};
    for (const r of byPlatformRows) {
      byPlatform[r.platform] = Number(r.cnt);
    }

    let dbSizeBytes = 0;
    try {
      dbSizeBytes = fs.statSync(this.dbPath).size;
    } catch {
      dbSizeBytes = 0;
    }

    let attachmentsSizeBytes = 0;
    try {
      for (const f of fs.readdirSync(this.attachmentsDir)) {
        const s = fs.statSync(path.join(this.attachmentsDir, f));
        if (s.isFile()) attachmentsSizeBytes += s.size;
      }
    } catch {
      attachmentsSizeBytes = 0;
    }

    let lastBackupAt: string | null = null;
    try {
      const backups = fs
        .readdirSync(this.backupsDir)
        .filter((f) => f.startsWith('memodock-') && f.endsWith('.db'))
        .map((f) => fs.statSync(path.join(this.backupsDir, f)).mtime.toISOString())
        .sort();
      if (backups.length > 0) {
        lastBackupAt = backups[backups.length - 1];
      }
    } catch {
      lastBackupAt = null;
    }

    return {
      totalConversations: Number(counts.totalConversations || 0),
      totalMessages: Number(counts.totalMessages || 0),
      totalAttachments: Number(counts.totalAttachments || 0),
      starredCount: Number(counts.starredCount || 0),
      byPlatform,
      dbSizeBytes,
      attachmentsSizeBytes,
      dataDir: this.dataDir,
      dbIntegrity: this.integrityStatus,
      lastBackupAt,
    };
  }

  public getAllConversations(ids?: string[]): ConversationDetail[] {
    let rows: { id: string }[];
    if (ids && ids.length > 0) {
      const placeholders = ids.map(() => '?').join(',');
      rows = this.db
        .prepare(`SELECT id FROM conversations WHERE id IN (${placeholders}) ORDER BY updated_at DESC`)
        .all(...ids) as { id: string }[];
    } else {
      rows = this.db
        .prepare('SELECT id FROM conversations ORDER BY updated_at DESC')
        .all() as { id: string }[];
    }
    return rows
      .map((r) => this.getConversation(r.id))
      .filter((c): c is ConversationDetail => c !== null);
  }
}
