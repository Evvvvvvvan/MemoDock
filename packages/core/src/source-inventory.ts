import { constants as bufferLimits } from 'node:buffer';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { DatabaseSync } from 'node:sqlite';
import { deserialize, serialize } from 'node:v8';
import { makeStableId } from './stable-id.js';
import type { LocalAgentId, SourceArchive, SourceReport, UpsertConversationInput } from './types.js';

export type CollectedChat = UpsertConversationInput & { sourceArchive?: SourceArchive };
type Entry = { id: string; state: SourceArchive; reason: string };

export const SOURCE_ARCHIVE_SQL = `COALESCE((SELECT MIN(i.archive_state) FROM source_inventory i
  WHERE i.agent=c.platform AND i.conversation_id=c.id AND i.reason='' AND i.archive_state IN ('active','archived')
  HAVING MIN(i.archive_state)=MAX(i.archive_state)),'unknown')`;

type IndexRequest = { kind: 'codex' | 'antigravity'; file: string };
export type SourceRequest = IndexRequest
  | { kind: 'hermes'; file: string; sourceMtimeMs: number }
  | { kind: 'cursor' | 'zcode'; file: string }
  | { kind: 'snapshot'; file: string; target: string };

export class LogGapError extends Error {
  readonly name = 'LogGapError';
}

function sourceReaderPath(): string {
  // 兼容桌面桥同目录的 CJS 入口和独立核心包的 ESM 模块。
  try {
    return fileURLToPath(new URL('./collectors.js', import.meta.url));
  } catch {
    return path.join(__dirname, 'sqlite-reader.cjs');
  }
}

const readerPath = sourceReaderPath();
export const readingSource = process.argv[1] === readerPath && process.argv[2] === '--read-sqlite-source';

// WAL 连接可能共用可写索引。POSIX 上另开文件再关闭还会释放本进程已有的数据库锁。
function needsSourceReader(file: string): boolean {
  if (fs.existsSync(file + '-wal')) return true;
  if (process.platform === 'win32') return false;
  const target = fs.statSync(file, { bigint: true });
  try {
    for (const name of fs.readdirSync('/dev/fd')) {
      if (!/^\d+$/.test(name)) continue;
      try {
        const info = fs.fstatSync(Number(name), { bigint: true });
        if (info.dev === target.dev && info.ino === target.ino) return true;
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'EBADF') return true;
      }
    }
    return false;
  } catch {
    // 无法确认进程持有哪些文件时使用独立读取进程。
    return true;
  }
}

// 只返回所需的行或会话，避免每轮扫描复制整库。路径和内容均不写入命令行。
function readInSourceProcess<T>(request: SourceRequest): T {
  const output = execFileSync(process.execPath, [readerPath, '--read-sqlite-source'], {
    input: serialize(request), windowsHide: true, timeout: 30000, maxBuffer: bufferLimits.MAX_LENGTH,
    stdio: ['pipe', 'pipe', 'ignore'], env: { ...process.env, NODE_OPTIONS: '', NODE_PATH: '' },
  });
  const result = deserialize(output);
  if (result.gap) throw new LogGapError(result.error);
  if ('error' in result) throw new Error(result.error);
  if (request.kind === 'snapshot' ? result.value !== true : !Array.isArray(result.value)) {
    throw new Error('来源读取结果不完整，请重试');
  }
  return result.value;
}

export function readLiveSource<T>(request: SourceRequest): T | undefined {
  if (readingSource || !needsSourceReader(fs.realpathSync(request.file))) return;
  return readInSourceProcess<T>(request);
}

// 以只读方式打开数据库仍可能生成空日志或修改共享索引。只有冷关闭的 WAL 库需要私有副本。
export function openSourceDatabase(file: string) {
  const original = fs.realpathSync(file);
  const wal = fs.lstatSync(original + '-wal', { throwIfNoEntry: false });
  if (wal && !wal.isFile()) throw new Error('来源日志不是普通文件');
  const index = wal && fs.lstatSync(original + '-shm', { throwIfNoEntry: false });
  const isolated = !readingSource && needsSourceReader(original);
  let cold = false;
  if (!isolated && (!index?.isFile() || !index.size)) {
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
    if (isolated || cold) {
      temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-snapshot-'));
      target = path.join(temporary, 'snapshot.db');
    }
    if (isolated) {
      // 需要直接持有数据库连接时才单独物化快照，常规收录只走上面的结果管道。
      readInSourceProcess({ kind: 'snapshot', file: original, target });
    } else if (cold) {
      const clean = () => ['-wal', '-journal'].every(suffix => {
        const info = fs.lstatSync(original + suffix, { throwIfNoEntry: false });
        return !info || (info.isFile() && !info.size);
      });
      const before = fs.statSync(original, { bigint: true });
      // 硬链接共用主文件，事务日志却按写入路径命名，不能把另一个名字旁缺少日志当成已写回。
      if (before.nlink > 1n) throw new Error('数据库有多个硬链接，无法确认最新记录。请改用客户端写入的原路径或独立副本。');
      if (!clean()) throw new Error('读取时源库已变化，请重试');
      fs.copyFileSync(original, target, fs.constants.COPYFILE_FICLONE);
      const after = fs.statSync(original, { bigint: true });
      if (before.dev !== after.dev || before.ino !== after.ino || before.nlink !== after.nlink || before.size !== after.size
          || before.mtimeNs !== after.mtimeNs || !clean()) {
        throw new Error('读取时源库已变化，请重试');
      }
    }
    const db = new DatabaseSync(pathToFileURL(target).href + (temporary ? '?immutable=1' : '?readonly_shm=1'), { readOnly: true });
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

export function copySourceDatabase(realCandidate: string, stagingPath: string): boolean {
  if (readLiveSource<boolean>({ kind: 'snapshot', file: realCandidate, target: stagingPath })) return true;
  const source = openSourceDatabase(realCandidate);
  try {
    // SQLite 读取最近提交的完整视图，直接复制主文件会漏掉尚未写回的 WAL。
    source.db.exec('PRAGMA trusted_schema = OFF;');
    const check = source.db.prepare('PRAGMA quick_check(1)').get();
    if (check?.quick_check !== 'ok') {
      throw new Error(`备份库完整性校验失败：${check?.quick_check || 'unknown'}`);
    }
    source.db.prepare('VACUUM INTO ?').run(stagingPath);
  } finally {
    source.close();
  }
  return true;
}

export function* readSourceIndex(request: IndexRequest): Generator<Record<string, unknown>> {
  const result = readLiveSource<Record<string, unknown>[]>(request);
  if (result) {
    yield* result;
    return;
  }
  const { db, close } = openSourceDatabase(request.file);
  try {
    db.exec('PRAGMA busy_timeout=3000; PRAGMA query_only=ON; PRAGMA trusted_schema=OFF; BEGIN');
    if (request.kind === 'antigravity') {
      yield* db.prepare('SELECT conversation_id,workspace_uris FROM conversation_summaries WHERE app_data_dir=?')
        .iterate(path.basename(path.dirname(request.file)));
      return;
    }
    const cols = new Set(db.prepare("SELECT name FROM pragma_table_info('threads')").all().map(row => row.name));
    const where = cols.has('source') ? " WHERE instr(lower(COALESCE(source,'')),'subagent')=0" : '';
    yield* db.prepare('SELECT id,archived,rollout_path FROM threads' + where).iterate();
  } finally {
    close();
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
    const missing: Entry[] = [];
    for (const row of readSourceIndex({ kind: 'codex', file: index })) {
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
  }

  // 只读客户端索引，按客户端目录和会话号同时匹配，避免同名会话互相覆盖。
  antigravityIndex(roots: string[]): void {
    for (const root of roots) {
      const dir = path.dirname(root);
      const index = path.join(dir, 'conversation_summaries.db');
      if (!fs.existsSync(index)) continue;
      for (const row of readSourceIndex({ kind: 'antigravity', file: index })) {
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
