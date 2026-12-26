import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { DatabaseSync } from 'node:sqlite';
import { makeStableId } from './stable-id.js';
import type { LocalAgentId, SourceArchive, SourceReport, UpsertConversationInput } from './types.js';

export type CollectedChat = UpsertConversationInput & { sourceArchive?: SourceArchive };
type Entry = { id: string; state: SourceArchive; reason: string };

export const SOURCE_ARCHIVE_SQL = `COALESCE((SELECT MIN(i.archive_state) FROM source_inventory i
  WHERE i.agent=c.platform AND i.conversation_id=c.id AND i.reason='' AND i.archive_state IN ('active','archived')
  HAVING MIN(i.archive_state)=MAX(i.archive_state)),'unknown')`;

// 以只读方式打开数据库仍可能生成空日志或修改共享索引。只有冷关闭的 WAL 库需要私有副本。
export function openSourceDatabase(file: string) {
  const original = fs.realpathSync(file);
  const wal = fs.lstatSync(original + '-wal', { throwIfNoEntry: false });
  if (wal && !wal.isFile()) throw new Error('来源日志不是普通文件');
  const index = wal && fs.lstatSync(original + '-shm', { throwIfNoEntry: false });
  let cold = false;
  if (!index?.isFile() || !index.size) {
    if (wal?.size) throw new Error('来源有未写回的日志，无法读取共享索引，请稍后重试');
    const header = Buffer.alloc(20);
    const fd = fs.openSync(original, 'r');
    try {
      fs.readSync(fd, header);
    } finally {
      fs.closeSync(fd);
    }
    cold = header.toString('latin1', 0, 16) === 'SQLite format 3\0' && (header[18] === 2 || header[19] === 2);
  }

  let temporary: string | undefined;
  const cleanup = () => {
    if (temporary) fs.rmSync(temporary, { recursive: true, force: true });
  };
  try {
    let target = original;
    if (cold) {
      const clean = () => ['-wal', '-journal'].every(suffix => {
        const info = fs.lstatSync(original + suffix, { throwIfNoEntry: false });
        return !info || (info.isFile() && !info.size);
      });
      const before = fs.statSync(original, { bigint: true });
      if (!clean()) throw new Error('读取时源库已变化，请重试');
      temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-snapshot-'));
      target = path.join(temporary, 'snapshot.db');
      fs.copyFileSync(original, target, fs.constants.COPYFILE_FICLONE);
      const after = fs.statSync(original, { bigint: true });
      if (before.dev !== after.dev || before.ino !== after.ino || before.size !== after.size
          || before.mtimeNs !== after.mtimeNs || !clean()) {
        throw new Error('读取时源库已变化，请重试');
      }
    }
    const db = new DatabaseSync(pathToFileURL(target).href + (cold ? '?immutable=1' : '?readonly_shm=1'), { readOnly: true });
    return {
      db,
      close() {
        try {
          db.close();
        } finally {
          cleanup();
        }
      },
    };
  } catch (error) {
    cleanup();
    throw error;
  }
}

export function archiveMetadata(row: Record<string, unknown> | null): SourceArchive {
  if (!row) return 'unknown';
  for (const key of ['archived', 'isArchived', 'is_archived']) {
    if (!(key in row)) continue;
    const flag = row[key];
    if (flag === true || flag === 1) return 'archived';
    if (flag === false || flag === 0) return 'active';
    return 'unknown';
  }
  if (row.time_archived === null || row.time_archived === 0) return 'active';
  return Number(row.time_archived) > 0 ? 'archived' : 'unknown';
}

export function readSourceReport(db: DatabaseSync, agent: LocalAgentId, detectedFiles: number): SourceReport {
  const row = db.prepare(`SELECT h.checked_at AS scanCheckedAt, h.failed_files AS parseFailed, h.suspected_gaps AS partial,
  COUNT(i.agent) AS entries,
  COUNT(DISTINCT CASE WHEN i.reason='' THEN i.conversation_id END) AS recognizedSessions,
  COUNT(DISTINCT CASE WHEN i.reason='' THEN c.id END) AS matchedSessions,
  COUNT(CASE WHEN i.reason='' THEN 1 END) - COUNT(DISTINCT CASE WHEN i.reason='' THEN i.conversation_id END) AS duplicates,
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
WHERE h.agent=? GROUP BY h.agent`).get(agent);
  if (!row || (detectedFiles > 0 && !row.entries)) return {};
  const reasons: Record<string, number> = { notStored: Number(row.recognizedSessions) - Number(row.matchedSessions) };
  for (const key of ['missingFiles', 'indexOnly', 'emptyRecords', 'duplicates', 'subagents', 'joinedFiles', 'parseFailed', 'partial']) {
    reasons[key] = Number(row[key]);
  }
  return {
    recognizedSessions: Number(row.recognizedSessions),
    matchedSessions: Number(row.matchedSessions),
    scanCheckedAt: String(row.scanCheckedAt),
    uncollectedReasons: reasons,
  };
}

// 按文件缓存稳定会话号。归档状态与收录结果分开，保留的历史和已删除的本机副本都可单独核对。
export function saveWorkspaces(db: DatabaseSync, id: string, folders: string[]): void {
  db.prepare('DELETE FROM conversation_folders WHERE conversation_id=?').run(id);
  db.prepare('UPDATE conversations SET workspace_cwd=? WHERE id=?').run(folders.length === 1 ? folders[0] : '', id);
  if (folders.length > 1) {
    const insert = db.prepare('INSERT INTO conversation_folders(conversation_id,folder) VALUES(?,?)');
    for (const folder of folders) insert.run(id, folder);
  }
}

export class SourceScan {
  private readonly workspaces = new Map<string, string[]>();
  private readonly previous = new Map<string, Entry[]>();
  private readonly current = new Map<string, Entry[]>();
  private readonly states = new Map<string, SourceArchive>();
  private readonly titles = new Map<string, string>();

  constructor(db: DatabaseSync, private readonly agent: LocalAgentId, files: string[], readonly rescan: boolean) {
    const rows = db.prepare('SELECT source_path,conversation_id,archive_state,reason FROM source_inventory WHERE agent=?').all(agent);
    for (const row of rows) {
      const file = String(row.source_path);
      const entries = this.previous.get(file) ?? [];
      entries.push({ id: String(row.conversation_id), state: row.archive_state as SourceArchive, reason: String(row.reason) });
      this.previous.set(file, entries);
    }
    for (const file of files) {
      const prior = this.previous.get(file);
      if (prior) this.current.set(file, prior);
    }
    if (rescan) {
      for (const row of db.prepare('SELECT id,title FROM conversations WHERE platform=?').all(agent)) {
        this.titles.set(String(row.id), String(row.title));
      }
    } else if (!rows.length && !['zcode', 'hermes', 'cursor', 'opencode'].includes(agent)) {
      const found = new Set(files);
      for (const row of db.prepare("SELECT id,external_id,source_path FROM conversations WHERE platform=? AND source_path!=''").all(agent)) {
        const file = String(row.source_path);
        if (!found.has(file)) continue;
        if (agent === 'codex') {
          const sid = /-([0-9a-f-]{36})(?:_[0-9a-f-]{36})?\.jsonl(?:\.zst)?$/i.exec(path.basename(file))?.[1];
          if (sid && sid !== row.external_id && !String(row.external_id).startsWith(sid + '/thread/')) continue;
        }
        const entries = this.current.get(file) ?? [];
        entries.push({ id: String(row.id), state: 'unknown', reason: '' });
        this.current.set(file, entries);
      }
    }
  }

  needsRead(file: string): boolean {
    return this.rescan || !this.current.has(file) || this.current.get(file)?.[0]?.reason === 'unreadable';
  }

  skip(file: string, reason: string): void {
    this.current.set(file, [{ id: '', state: 'unknown', reason }]);
  }

  record(file: string, chats: CollectedChat[]): void {
    if (!chats.length) return this.skip(file, 'empty');
    const entries = new Map<string, Entry>();
    for (const input of chats) {
      const id = makeStableId(this.agent, input.externalId.trim());
      input.title = this.titles.get(id) ?? input.title;
      if (this.agent === 'antigravity') {
        const key = path.dirname(path.dirname(path.dirname(file)));
        const folders = this.workspaces.get(key);
        if (folders) {
          Object.assign(input, { workspaceFolders: folders, workspaceCwd: folders.length === 1 ? folders[0] : '' });
        } else if ('workspaceFolders' in input && Array.isArray(input.workspaceFolders) && input.workspaceFolders.length > 1) {
          this.workspaces.set(key, [...input.workspaceFolders].sort());
        }
      }
      const state = this.agent === 'codex' && !this.states.has(file)
        ? this.previous.get(file)?.find(row => row.id === id)?.state
        : input.sourceArchive;
      entries.set(id, { id, state: state ?? 'unknown', reason: '' });
    }
    this.current.set(file, [...entries.values()]);
  }

  // 索引可能保留压缩前的路径，不能把索引中的任意路径交给文件读取器。
  codexIndex(roots: string[], files: string[]): void {
    const names = new Set<string>();
    for (const file of files) {
      const archived = roots.some(dir => file.startsWith(dir + path.sep) && (path.basename(dir) === 'archived_sessions' ||
        path.relative(dir, file).split(path.sep)[0] === 'archived_sessions'));
      this.states.set(file, archived ? 'archived' : 'active');
      names.add(path.basename(file).replace(/\.zst$/, ''));
    }
    if (!roots.length || !['sessions', 'archived_sessions'].includes(path.basename(roots[0]))) return;
    const index = path.join(path.dirname(roots[0]), 'state_5.sqlite');
    try {
      this.readCodexIndex(index, names);
    } catch (err) {
      // 目录默认值和读到一半的结果都不应覆盖旧状态，交给同一路径下的原会话核对。
      this.states.clear();
      this.current.delete('');
      throw err;
    }
  }

  private readCodexIndex(index: string, names: Set<string>): void {
    const info = fs.statSync(index, { throwIfNoEntry: false });
    if (!info) return;
    if (!info.isFile()) throw new Error('来源索引不是普通文件');
    const { db, close } = openSourceDatabase(index);
    try {
      db.exec('PRAGMA busy_timeout=3000; PRAGMA query_only=ON; PRAGMA trusted_schema=OFF; BEGIN');
      const cols = new Set(db.prepare("SELECT name FROM pragma_table_info('threads')").all().map(row => row.name));
      const where = cols.has('source') ? " WHERE instr(lower(COALESCE(source,'')),'subagent')=0" : '';
      const missing: Entry[] = [];
      for (const row of db.prepare('SELECT id,archived,rollout_path FROM threads' + where).iterate()) {
        let file = path.normalize(String(row.rollout_path || ''));
        if (!this.states.has(file) && this.states.has(file + '.zst')) file += '.zst';
        if (this.states.has(file)) {
          const state = archiveMetadata(row);
          if (state !== 'unknown') this.states.set(file, state);
        } else if (row.id && !names.has(path.basename(file).replace(/\.zst$/, ''))) {
          missing.push({ id: makeStableId('codex', String(row.id)), state: 'unknown', reason: 'index' });
        }
      }
      if (missing.length) this.current.set('', missing);
    } finally {
      close();
    }
  }

  // 只读客户端索引，按客户端目录和会话号同时匹配，避免同名会话互相覆盖。
  antigravityIndex(roots: string[]): void {
    for (const root of roots) {
      const dir = path.dirname(root);
      const index = path.join(dir, 'conversation_summaries.db');
      if (!fs.existsSync(index)) continue;
      const { db, close } = openSourceDatabase(index);
      try {
        db.exec('PRAGMA busy_timeout=3000; PRAGMA query_only=ON; PRAGMA trusted_schema=OFF');
        const query = db.prepare('SELECT conversation_id,workspace_uris FROM conversation_summaries WHERE app_data_dir=?');
        for (const row of query.iterate(path.basename(dir))) {
          const id = String(row.conversation_id);
          if (!id || id === '.' || id === '..' || path.basename(id) !== id) continue;
          const key = path.join(root, id);
          try {
            const uris = JSON.parse(String(row.workspace_uris));
            if (!Array.isArray(uris)) {
              this.workspaces.set(key, []);
              continue;
            }
            const folders = new Set<string>();
            for (const raw of uris) {
              const uri = new URL(raw);
              const folder = path.resolve(fileURLToPath(uri));
              if (uri.host || uri.search || uri.hash || /[\0\r\n]/.test(folder) || folder === path.parse(folder).root) {
                throw new Error('无效的工作区目录');
              }
              folders.add(folder);
            }
            this.workspaces.set(key, [...folders].sort());
          } catch {
            // 不能将解析成功的部分目录当成完整的工作区。
            this.workspaces.set(key, []);
          }
        }
      } finally {
        close();
      }
    }
  }

  private refreshWorkspaces(db: DatabaseSync): void {
    if (!this.workspaces.size) return;
    const rows = db.prepare(`SELECT c.id,c.source_path,c.workspace_cwd,
      (SELECT json_group_array(folder) FROM (SELECT folder FROM conversation_folders WHERE conversation_id=c.id ORDER BY folder)) folders
      FROM conversations c WHERE c.platform='antigravity' AND c.source_path<>''`).all();
    for (const row of rows) {
      const key = path.dirname(path.dirname(path.dirname(String(row.source_path))));
      const folders = this.workspaces.get(key);
      if (!folders) continue;
      const cwd = folders.length === 1 ? folders[0] : '';
      const multi = folders.length > 1 ? folders : [];
      if (row.workspace_cwd === cwd && JSON.stringify(multi) === row.folders) continue;
      saveWorkspaces(db, String(row.id), folders);
    }
  }

  write(db: DatabaseSync): void {
    this.refreshWorkspaces(db);
    const remove = db.prepare('DELETE FROM source_inventory WHERE agent=? AND source_path=?');
    const add = db.prepare('INSERT INTO source_inventory(agent,source_path,conversation_id,archive_state,reason) VALUES(?,?,?,?,?)');
    for (const file of this.previous.keys()) {
      if (!this.current.has(file)) remove.run(this.agent, file);
    }
    for (const [file, entries] of this.current) {
      const state = this.states.get(file);
      const prior = this.previous.get(file);
      if (prior === entries && (!state || entries.every(row => row.reason || row.state === state))) continue;
      if (prior) remove.run(this.agent, file);
      for (const row of entries) add.run(this.agent, file, row.id, row.reason ? row.state : state ?? row.state, row.reason);
    }
  }
}
