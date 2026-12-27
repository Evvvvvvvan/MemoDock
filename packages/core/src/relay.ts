import { createHash } from 'node:crypto';
import { label, redactSecrets } from './relay-format.js';
import { PLATFORM_META } from './types.js';
import { getRelayStats, type RelayStats } from './relay-stats.js';
import { suggestMemory } from './relay-digest.js';
import { embeddingEnabled, similarities } from './local-embedding.js';
import { memoryTerms, rankMemory, sourceMatch } from './memory-search.js';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import type { MessageRecord, MessageRole, PlatformId } from './types.js';

export const RELAY_SCHEMA = `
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
`;

const kinds = ['note', 'decision', 'verified', 'pending', 'next', 'fact', 'rule', 'skill'] as const;
export type RelayKind = typeof kinds[number];
type Ref = { id: string; stamp: string };
type Action =
  | { type: 'read' }
  | { type: 'embedding'; enabled: boolean }
  | { type: 'confirmRules'; rules: (Ref & { summary: string })[] }
  | { type: 'review'; ids: string[]; approve: boolean; summary?: string }
  | { type: 'attach' | 'detach'; conversationId: string }
  | { type: 'mark'; ref: Ref; kind: RelayKind; summary: string }
  | { type: 'retire'; ref: Ref; replacement?: Ref }
  | { type: 'save'; goal: string; refs: Ref[] };
export type RelayRequest = Action & {
  project?: string; focusId?: string; limit?: number; conversationIdFilter?: string;
  query?: string; includeRecent?: boolean; include?: string[]; snapshot?: number;
};

interface Conversation {
  id: string; platform: PlatformId; title: string; url: string; project: string;
  manual: boolean; tags: string;
}
interface Original {
  id: string; conversationId: string; seq: number; createdAt: string;
  role: MessageRole; content: string; thinking: string; fresh: number;
}
interface Mark extends Ref {
  kind: RelayKind; summary: string; retiredBy: string; changedAt: string;
}
export interface RelayEntry extends Original, Mark {
  files: string[]; source: Conversation;
}
interface Snapshot {
  id: number; createdAt: string; goal: string; count: number;
}
interface Proposal {
  id: string; messageId: string; stamp: string; kind: RelayKind; summary: string; createdAt: string;
}
export interface RelayBoard {
  stats: RelayStats;
  proposals: Proposal[];
  projects: { key: string; count: number }[]; project: string;
  conversations: Conversation[]; loose: Conversation[]; entries: RelayEntry[];
  snapshots: Snapshot[]; saved: { id: string; stamp: string; kind: RelayKind }[]; hasMore: boolean;
  invalid: number;
  embedding: boolean;
  search?: { query: string; order: string[]; fallback: boolean };
}

function rootOf(value: string) {
  if (!value || !path.isAbsolute(value)) return '';
  const root = path.resolve(value);
  return root === path.parse(root).root ? '' : root;
}

// 同步可能重建消息并沿用序号。正文、角色或位置变化后，旧决定不能套用到新原文。
function fingerprint(row: Omit<Original, 'fresh'>) {
  return createHash('sha256').update(JSON.stringify([
    row.conversationId, row.id, row.seq, row.role, row.content, row.thinking,
  ])).digest('hex');
}

// 在同一事务中只移动已核对原文的引用，旧指纹失效的标记不能因补齐网页历史重新生效。
export function realignRelay(db: DatabaseSync, id: string, shifted: Map<number, MessageRecord>) {
  const refs = db.prepare(`SELECT message_id FROM relay_marks WHERE conversation_id=?
    UNION SELECT message_id FROM relay_proposals WHERE conversation_id=?
    UNION SELECT i.message_id FROM relay_items i JOIN messages m ON m.id=i.message_id WHERE m.conversation_id=?`)
    .all(id, id, id);
  const needed = new Set(refs.map((r) => r.message_id));
  const positions: Record<number, number> = {};
  const updates = [
    db.prepare('UPDATE relay_marks SET stamp=? WHERE stamp=?'),
    db.prepare('UPDATE relay_marks SET retired_by=? WHERE retired_by=?'),
    db.prepare('UPDATE relay_items SET stamp=? WHERE stamp=?'),
    db.prepare('UPDATE relay_proposals SET stamp=? WHERE stamp=?'),
  ];
  for (const [seq, old] of shifted) {
    positions[old.seq] = seq;
    if (!needed.has(old.id)) continue;
    const before = fingerprint(old);
    const after = fingerprint({ ...old, seq });
    for (const update of updates) update.run(after, before);
  }
  db.prepare(`UPDATE relay_cursor SET seq=COALESCE((SELECT value FROM json_each(?) WHERE key=CAST(seq AS TEXT)),seq)
    WHERE conversation_id=?`).run(JSON.stringify(positions), id);
}

// 目录关系仅由桌面端确认。查询按主目录合并，写入仍使用原始目录，移出目录后标记可以继续使用。
function projectFolders(db: DatabaseSync, list = false) {
  const roots = new Set<string>();
  const parents = new Map<string, string>();
  const shared = new Map<string, string>();
  const root = (folder: string) => parents.get(folder) || folder;
  if (db.prepare("SELECT 1 FROM sqlite_schema WHERE type='table' AND name='project_folders'").get()) {
    for (const row of db.prepare('SELECT folder,project FROM project_folders').all()) {
      parents.set(String(row.folder), String(row.project));
    }
    if (list) {
      for (const row of db.prepare('SELECT DISTINCT folder FROM conversation_folders UNION SELECT project folder FROM project_folders').all()) {
        const folder = root(String(row.folder));
        if (rootOf(folder) === folder && folder) roots.add(folder);
      }
    }
    if (parents.size) {
      for (const row of db.prepare('SELECT conversation_id,folder FROM conversation_folders').all()) {
        const id = String(row.conversation_id);
        const project = root(String(row.folder));
        shared.set(id, shared.has(id) && shared.get(id) !== project ? '' : project);
      }
    }
  }
  const origin = (row: Record<string, unknown>) =>
    rootOf(String(row.cwd)) || String(row.linked || shared.get(String(row.conversationId || row.id)) || '');
  const members = (project: string) => JSON.stringify([project, ...Array.from(parents.keys()).filter(p => root(p) === project)]);
  return { root, origin, members, roots };
}

function board(db: DatabaseSync, dbPath: string, req: RelayRequest): RelayBoard {
  const folders = projectFolders(db, true);
  const owners = new Map<string, string>();
  const all = db.prepare(`SELECT c.id, c.platform, c.title, c.url, c.tags_json tags,
    c.workspace_cwd cwd, l.project linked FROM conversations c
    LEFT JOIN relay_links l ON l.conversation_id=c.id ORDER BY c.updated_at DESC, c.id`)
    .all().map(({ cwd, linked, ...row }) => {
      const native = rootOf(String(cwd));
      const folder = folders.origin({ ...row, cwd, linked });
      owners.set(String(row.id), folder);
      return { ...row, project: folders.root(folder), manual: !native && !!linked } as unknown as Conversation;
    });
  const counts = new Map<string, number>();
  for (const c of all) if (c.project) counts.set(c.project, (counts.get(c.project) || 0) + 1);
  for (const key of [...folders.roots].sort()) if (!counts.has(key)) counts.set(key, 0);
  const focus = req.focusId && db.prepare('SELECT conversation_id FROM messages WHERE id=?').get(req.focusId);
  const focused = focus ? all.find((c) => c.id === focus.conversation_id) : undefined;
  const project = (req.type === 'read' && focused?.project) || folders.root(req.project || '') || counts.keys().next().value || '';
  if (req.type !== 'read' && (!req.project || folders.root(req.project) !== project || rootOf(project) !== project)) {
    throw new Error('请先选择项目目录');
  }
  // 写操作完成后释放写锁，再从同一连接的新读快照装载列表。
  const reload = (next: RelayRequest) => {
    db.exec('COMMIT; BEGIN');
    return board(db, dbPath, next);
  };
  if (req.type === 'attach' || req.type === 'detach') {
    const target = all.find((c) => c.id === req.conversationId);
    if (!target || (req.type === 'attach' ? target.project : !target.manual || target.project !== project)) {
      throw new Error('此对话已有工作目录或关联已变化，请刷新');
    }
    if (req.type === 'attach') {
      db.prepare('INSERT INTO relay_links VALUES (?, ?)').run(target.id, project);
    } else {
      db.prepare('DELETE FROM personal_rules WHERE project=? AND message_id IN (SELECT id FROM messages WHERE conversation_id=?)')
        .run(owners.get(target.id)!, target.id);
      db.prepare('DELETE FROM relay_links WHERE conversation_id=?').run(target.id);
      db.prepare('DELETE FROM relay_cursor WHERE conversation_id=?').run(target.id);
    }
    const reset = req.type === 'detach' && counts.get(project) === 1;
    return reload({ ...req, type: 'read', project: reset ? undefined : project, focusId: undefined });
  }
  const conversations = all.filter((c) => project && c.project === project);
  const scope = new Map(conversations.map((c) => [c.id, c]));
  const scopedIds = JSON.stringify([...scope.keys()]);
  const scopedFolders = folders.members(project);
  const current = (r: Record<string, unknown>) => r.owner === owners.get(String(r.cid));
  const marks = db.prepare(`SELECT project owner,conversation_id cid,message_id id, stamp, kind, summary, retired_by retiredBy, changed_at changedAt
    FROM relay_marks WHERE project IN (SELECT value FROM json_each(?)) AND conversation_id IN (SELECT value FROM json_each(?))`)
    .all(scopedFolders, scopedIds).filter(current) as unknown as Mark[];
  const byStamp = new Map(marks.map((m) => [m.stamp, m]));
  const fields = `m.id, m.conversation_id conversationId, m.seq, m.created_at createdAt,
    m.role, m.content, m.thinking, (m.seq > COALESCE(cur.seq, -1)) fresh`;
  const from = `FROM messages m LEFT JOIN relay_cursor cur ON cur.project=? AND cur.conversation_id=m.conversation_id`;
  const read = db.prepare(`SELECT ${fields} ${from} WHERE m.id=?`);
  const get = (id: string) => {
    const row = read.get(project, id) as unknown as Original;
    return row && scope.has(row.conversationId) ? row : undefined;
  };
  const validate = (ref: Ref) => {
    const row = get(ref.id);
    if (!row || fingerprint(row) !== ref.stamp) throw new Error('原文已变化或不属于当前项目，请刷新后重选');
    return byStamp.get(ref.stamp) || { id: ref.id, stamp: ref.stamp, kind: 'note' as const, summary: '', retiredBy: '', changedAt: '' };
  };
  const now = new Date().toISOString();
  const proposals = db.prepare(`SELECT project owner,conversation_id cid,id, message_id messageId, stamp, kind, summary, created_at createdAt
    FROM relay_proposals WHERE project IN (SELECT value FROM json_each(?)) AND conversation_id IN (SELECT value FROM json_each(?))
    ORDER BY created_at DESC`).all(scopedFolders, scopedIds).filter(current) as unknown as (Proposal & { owner: string; cid: string })[];
  if (req.type === 'confirmRules') {
    if (!req.rules.length || req.rules.length > 40) throw new Error('请选择1至40条用户要求');
    const existing = new Set(marks.map((m) => m.summary));
    const insert = db.prepare('INSERT INTO relay_marks VALUES (?, ?, ?, ?, ?, ?, ?, ?)');
    const files = db.prepare('SELECT filename FROM attachments WHERE message_id=? ORDER BY filename');
    for (const ref of req.rules) {
      const mark = validate(ref);
      const row = get(ref.id)!;
      const suggestion = suggestMemory({
        ...row, ...mark, source: scope.get(row.conversationId)!,
        files: files.all(ref.id).map((f) => String(f.filename)),
      });
      if (row.role !== 'user' || mark.changedAt || suggestion?.kind !== 'rule' || suggestion.summary !== ref.summary ||
          existing.has(ref.summary) || proposals.some((p) => p.stamp === ref.stamp)) {
        throw new Error('建议已变化或存在其他候选，请刷新后核对');
      }
      insert.run(owners.get(row.conversationId)!, ref.stamp, row.conversationId, ref.id, suggestion.kind, suggestion.summary, '', now);
      existing.add(ref.summary);
    }
    return reload({ ...req, type: 'read' });
  }
  if (req.type === 'review') {
    if (req.ids.length > 100 || !req.ids.length) throw new Error('请选择1至100条候选');
    const seen = new Set<string>();
    for (const id of req.ids) {
      const proposal = proposals.find((p) => p.id === id);
      if (!proposal) throw new Error('候选已处理，请刷新');
      if (req.approve) {
        const ref = { id: proposal.messageId, stamp: proposal.stamp };
        const mark = validate(ref);
        if (mark.changedAt || seen.has(mark.stamp)) throw new Error('该原文已有标记或候选冲突，请逐条核对');
        const summary = req.ids.length === 1 && req.summary !== undefined ? req.summary.trim() : proposal.summary;
        if (!summary || summary.length > 2000) throw new Error('请检查记忆摘要');
        db.prepare('INSERT INTO relay_marks VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
          .run(proposal.owner, mark.stamp, get(mark.id)!.conversationId, mark.id, proposal.kind, redactSecrets(summary).value, '', now);
        seen.add(mark.stamp);
      }
      db.prepare('DELETE FROM relay_proposals WHERE id=? AND project=?').run(id, proposal.owner);
    }
    return reload({ ...req, type: 'read' });
  }
  if (req.type === 'mark' || req.type === 'retire') {
    const mark = validate(req.ref);
    const origin = owners.get(get(mark.id)!.conversationId)!;
    if (req.type === 'mark') {
      if (!kinds.includes(req.kind) || typeof req.summary !== 'string' || req.summary.length > 2000) {
        throw new Error('请检查记忆类型及摘要长度');
      }
      mark.kind = req.kind;
      mark.summary = redactSecrets(req.summary.trim()).value;
    } else {
      const next = req.replacement && validate(req.replacement);
      if (next && (next.retiredBy || next.stamp === mark.stamp || next.kind !== 'decision' || mark.kind !== 'decision')) {
        throw new Error('请选择另一条有效决定');
      }
      mark.retiredBy = next?.stamp || '';
    }
    db.prepare('DELETE FROM personal_rules WHERE project=? AND message_id=?').run(origin, mark.id);
    if (mark.kind === 'note' && !mark.summary && !mark.retiredBy) {
      const content = JSON.stringify([origin, mark.id, get(mark.id)!.content]);
      const key = createHash('sha256').update('context::' + content).digest('hex').slice(0, 24);
      db.prepare('INSERT OR IGNORE INTO project_hidden(project,item) VALUES(?,?)').run(origin, key);
      db.prepare('DELETE FROM relay_marks WHERE project=? AND stamp=?').run(origin, mark.stamp);
    } else {
      db.prepare(`INSERT INTO relay_marks VALUES (?, ?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT(project,stamp) DO UPDATE SET kind=excluded.kind,summary=excluded.summary,
        retired_by=excluded.retired_by,changed_at=excluded.changed_at`)
        .run(origin, mark.stamp, get(mark.id)!.conversationId, mark.id, mark.kind, mark.summary, mark.retiredBy, now);
    }
    return reload({ ...req, type: 'read' });
  }
  if (req.type === 'save') {
    if (!req.refs.length || req.refs.length > 40 || typeof req.goal !== 'string' || req.goal.length > 1000) {
      throw new Error('请选择1至40条原文，目标不超过1000字');
    }
    const id = db.prepare('INSERT INTO relay_progress(project,goal,created_at) VALUES (?,?,?)')
      .run(project, redactSecrets(req.goal.trim()).value, now).lastInsertRowid;
    const insert = db.prepare('INSERT INTO relay_items VALUES (?,?,?,?)');
    for (const ref of req.refs) {
      const item = validate(ref);
      if (item.retiredBy) throw new Error('已替代的决定不能加入接力');
      insert.run(id, item.id, item.stamp, item.kind);
    }
    // 记录各会话已看到的序号，晚导入的旧对话也应算作新增内容。
    const cursor = db.prepare(`INSERT OR REPLACE INTO relay_cursor SELECT ?, ?, COALESCE(MAX(seq), -1)
      FROM messages WHERE conversation_id=?`);
    for (const c of conversations) cursor.run(project, c.id, c.id);
    return reload({ ...req, type: 'read' });
  }
  const snapshots = scope.size ? db.prepare(`SELECT p.id, p.created_at createdAt, p.goal,
    (SELECT COUNT(*) FROM relay_items WHERE progress_id=p.id) count
    FROM relay_progress p WHERE p.project=? ORDER BY id DESC LIMIT 100`).all(project) as unknown as Snapshot[] : [];
  const snapshot = snapshots.find((s) => s.id === req.snapshot) || snapshots[0];
  const saved = snapshot ? db.prepare('SELECT message_id id, stamp, kind FROM relay_items WHERE progress_id=?')
    .all(snapshot.id) as unknown as RelayBoard['saved'] : [];
  const limit = Math.min(1000, Math.max(1, Math.floor(req.limit || 80)));
  const ids = req.conversationIdFilter ? [...scope.keys()].filter((id) => id === req.conversationIdFilter) : [...scope.keys()];
  const query = req.query?.trim().toLowerCase() || '';
  const embedding = embeddingEnabled(dbPath, project);
  const parsed = memoryTerms(query);
  const titleMatches = query ? conversations.filter((c) =>
    sourceMatch(parsed.text, parsed.target, PLATFORM_META[c.platform]?.name) === 'direct' ||
    [c.title, c.tags, PLATFORM_META[c.platform]?.name || ''].some((s) => s.toLowerCase().includes(query))
  ).map((c) => c.id) : [];
  const rows = db.prepare(`SELECT ${fields} ${from}
    WHERE m.conversation_id IN (SELECT value FROM json_each(?)) AND m.role IN ('user', 'assistant')
    AND (?='' OR instr(lower(m.content), ?) OR m.conversation_id IN (SELECT value FROM json_each(?)))
    ORDER BY m.created_at DESC, m.seq DESC, m.id LIMIT ?`)
    .all(project, JSON.stringify(ids), query, query, JSON.stringify(titleMatches), limit + 1) as unknown as Original[];
  let hasMore = rows.length > limit;
  const chosen = new Map(rows.slice(0, limit).map((row) => [row.id, row]));
  if (query && ids.length) {
    // 保留按原文直查的分页结果，另取分词匹配和本机语义检索所需的候选。
    const { terms, groups } = parsed;
    const words = [...new Set([...terms, ...groups.flat()])].slice(0, 48);
    const candidates = `SELECT ${fields} ${from}
      WHERE m.conversation_id IN (SELECT value FROM json_each(?)) AND m.role IN ('user', 'assistant')`;
    const order = 'ORDER BY m.created_at DESC, m.seq DESC, m.id LIMIT ?';
    if (words.length) {
      db.function('matches_word', (value) => {
        const text = String(value).normalize('NFKC').toLowerCase();
        return Number(words.some((word) => text.includes(word)));
      });
      const matches = db.prepare(`${candidates} AND matches_word(m.content) ${order}`)
        .all(project, JSON.stringify(ids), limit + 1) as unknown as Original[];
      hasMore ||= matches.length > limit;
      for (const row of matches.slice(0, limit)) chosen.set(row.id, row);
    }
    if (embedding) {
      const recent = db.prepare(`${candidates} ${order}`).all(project, JSON.stringify(ids), 160) as unknown as Original[];
      for (const row of recent) chosen.set(row.id, row);
    }
  }
  const include = new Set([req.focusId, ...(req.include || []).slice(0, 40), ...marks.map((m) => m.id), ...saved.map((m) => m.id), ...proposals.map((p) => p.messageId)]);
  // 活跃工具可能填满整页。为其他来源补齐最近一次问答，便于断点交接。
  if (req.includeRecent && !query && !req.conversationIdFilter) {
    const recent = db.prepare(`SELECT m.id FROM messages m JOIN conversations c ON c.id=m.conversation_id
      WHERE m.conversation_id IN (SELECT value FROM json_each(?)) AND c.platform=? AND m.role=?
      ORDER BY m.created_at DESC, m.seq DESC LIMIT 1`);
    for (const platform of new Set(conversations.map((c) => c.platform))) {
      for (const role of ['user', 'assistant']) {
        if (rows.slice(0, limit).some((m) => scope.get(m.conversationId)?.platform === platform && m.role === role)) continue;
        const row = recent.get(scopedIds, platform, role);
        if (row) include.add(String(row.id));
      }
    }
  }
  for (const id of include) {
    if (!id || chosen.has(id)) continue;
    const row = get(id);
    if (row) chosen.set(id, row);
  }
  const files = db.prepare('SELECT filename FROM attachments WHERE message_id=? ORDER BY filename');
  const entries = [...chosen.values()].map((row) => {
    const stamp = fingerprint(row);
    const mark = byStamp.get(stamp);
    return {
      ...row, stamp, kind: mark?.kind || 'note' as const, summary: mark?.summary || '',
      retiredBy: mark?.retiredBy || '', changedAt: mark?.changedAt || '', source: scope.get(row.conversationId)!,
      files: files.all(row.id).map((f) => String(f.filename)),
    };
  });
  const stamps = new Set(entries.map((e) => e.stamp));
  return {
    embedding, projects: [...counts].map(([key, count]) => ({ key, count })), project, conversations,
    stats: getRelayStats(db, [...scope.keys()]),
    proposals: proposals.map(({owner, cid, ...rest}) => rest), loose: all.filter((c) => !c.project), entries, snapshots, saved, hasMore,
    invalid: marks.filter((m) => !stamps.has(m.stamp)).length,
  };
}

export function runRelay(dbPath: string, req: RelayRequest): RelayBoard {
  const db = new DatabaseSync(dbPath);
  try {
    db.exec('PRAGMA busy_timeout=2500; PRAGMA foreign_keys=ON;');
    db.exec(req.type === 'read' || req.type === 'embedding' ? 'BEGIN' : 'BEGIN IMMEDIATE');
    const result = board(db, dbPath, req);
    db.exec('COMMIT');
    return result;
  } finally {
    db.close();
  }
}

type MemoryInput = {
  project: string; conversationId: string; seq: number; kind: Exclude<RelayKind, 'note'>; summary: string;
};

function projectPath(value: string) {
  if (!rootOf(value) || rootOf(value) !== value) throw new Error('请提供完整项目目录');
  return value;
}

const originalSql = `SELECT m.id, m.conversation_id conversationId, m.seq, m.role, m.content, m.thinking,
  c.workspace_cwd cwd, c.platform, l.project linked FROM messages m
  JOIN conversations c ON c.id=m.conversation_id LEFT JOIN relay_links l ON c.id=l.conversation_id`;

export function proposeProjectMemory(dbPath: string, input: MemoryInput) {
  const requested = projectPath(input.project);
  const summary = redactSecrets(input.summary.trim()).value;
  if (!summary || summary.length > 2000 || !kinds.includes(input.kind)) throw new Error('请检查候选类型和摘要');
  const db = new DatabaseSync(dbPath);
  try {
    db.exec('PRAGMA busy_timeout=2500; BEGIN IMMEDIATE');
    const row = db.prepare(`${originalSql} WHERE c.id=? AND m.seq=? AND m.role IN ('user','assistant')`)
      .get(input.conversationId, input.seq);
    const folders = projectFolders(db);
    const project = row ? folders.origin(row) : '';
    if (!row || !project || folders.root(project) !== folders.root(requested)) throw new Error('当前项目没有可引用的原文');
    const stamp = fingerprint(row as unknown as Original);
    const id = createHash('sha256').update(JSON.stringify([project, stamp, input.kind, summary])).digest('hex');
    const existing = db.prepare('SELECT 1 FROM relay_marks WHERE stamp=? AND project=?').get(stamp, project);
    if (existing) throw new Error('此原文已有标记，请在桌面端核对');
    const pending = db.prepare(`SELECT p.id, p.stamp, p.kind, p.summary, p.project owner, c.id conversationId, c.workspace_cwd cwd, l.project linked
      FROM relay_proposals p JOIN conversations c ON c.id=p.conversation_id
      LEFT JOIN relay_links l ON c.id=l.conversation_id WHERE p.project IN (SELECT value FROM json_each(?))`).all(folders.members(folders.root(project)))
      .filter((p) => folders.origin(p) === p.owner);
    const same = pending.find((p) => p.id === id || (p.stamp === stamp && p.kind === input.kind && p.summary === summary));
    if (same) {
      db.exec('COMMIT');
      return { status: 'pending' as const, id: String(same.id) };
    }
    if (pending.length >= 100) {
      throw new Error('请先在桌面端处理待审核记忆');
    }
    db.prepare('INSERT OR IGNORE INTO relay_proposals VALUES (?,?,?,?,?,?,?,?)')
      .run(id, project, input.conversationId, row.id, stamp, input.kind, summary, new Date().toISOString());
    db.exec('COMMIT');
    return { status: 'pending' as const, id };
  } finally {
    db.close();
  }
}

type MemoryQuery = { project: string; query?: string; limit?: number };

export function readProjectMemory(dbPath: string, input: MemoryQuery) {
  return readConfirmed(dbPath, input, Math.min(50, Math.max(1, input.limit ?? 12)));
}

export async function searchProjectMemory(dbPath: string, input: MemoryQuery) {
  const query = input.query?.trim();
  const project = projectPath(input.project);
  if (!query || !embeddingEnabled(dbPath, project)) return readProjectMemory(dbPath, input);
  const texts = readConfirmed(dbPath, { project }, 160).memories.map((m) => m.summary);
  if (!texts.length) return { memories: [] };
  let scores: number[];
  try {
    scores = await similarities(query, texts, () => embeddingEnabled(dbPath, project));
  } catch {
    console.warn('本机语义检索不可用，已回退到关键词检索');
    return readProjectMemory(dbPath, input);
  }
  // 模型运行期间不持有数据库事务。读回时重新核对项目、撤销状态、原文指纹和摘要。
  const weights = new Map(texts.map((text, i) => [text, scores[i]]));
  return readConfirmed(dbPath, input, Math.min(50, Math.max(1, input.limit ?? 12)), weights);
}

function readConfirmed(dbPath: string, input: MemoryQuery, limit: number, weights?: Map<string, number>) {
  const project = projectPath(input.project);
  const db = new DatabaseSync(dbPath, { readOnly: true });
  try {
    db.exec('BEGIN');
    const query = input.query?.trim().toLowerCase().slice(0, 512) || '';
    const folders = projectFolders(db);
    const rows = db.prepare(`SELECT a.project owner, a.message_id id, a.stamp, a.kind, a.summary, a.changed_at changedAt, c.platform
      FROM relay_marks a JOIN conversations c ON a.conversation_id=c.id
      WHERE a.project IN (SELECT value FROM json_each(?)) AND a.summary<>'' AND a.retired_by='' ORDER BY a.changed_at DESC, a.stamp`)
      .all(folders.members(folders.root(project))) as unknown as (Mark & { platform: PlatformId; owner: string })[];
    // 按名次融合摘要、类型和来源。相同相关度保留最近确认的记忆，原文只用于核对版本。
    const candidates = rankMemory(rows.map((row) => ({
      row, text: row.summary, source: PLATFORM_META[row.platform]?.name, category: `${label[row.kind]} ${row.kind} ${PLATFORM_META[row.platform]?.name || ''}`,
    })), query, weights && rows.map((row) => weights.get(row.summary) || 0));
    const original = db.prepare(`${originalSql} WHERE m.id=?`);
    const memories = [];
    const seen = new Set<string>();
    for (const { row } of candidates) {
      const summary = redactSecrets(row.summary).value;
      if (seen.has(summary)) continue;
      const source = original.get(row.id);
      if (!source || folders.origin(source) !== row.owner || fingerprint(source as unknown as Original) !== row.stamp) continue;
      seen.add(summary);
      const { kind, platform, changedAt } = row;
      memories.push({ summary, kind, conversationId: String(source.conversationId), seq: Number(source.seq), platform, changedAt });
      if (memories.length >= limit) break;
    }
    return { memories };
  } finally {
    db.close();
  }
}
