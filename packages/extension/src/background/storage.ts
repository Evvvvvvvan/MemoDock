import { useLiteralSearch } from '../../../core/src/memory-search';
import { mergeWebDomMessages } from '../../../core/src/web-history';
import { buildSnippetAroundQuery, hashString } from '../shared/formatters';
import {
  DEFAULT_EXTENSION_SETTINGS,
  ExtensionSettings,
  LocalSnapshotRecord,
  PendingSyncItem,
  PlatformId,
  SearchResultItem,
  UpsertConversationInput,
} from '../shared/types';

const SETTINGS_KEY = 'memodock_settings';
const AUTH_TOKEN_KEY = 'memodock_auth_token';
const PENDING_QUEUE_KEY = 'memodock_pending_queue';
const SNAPSHOTS_KEY = 'memodock_local_snapshots';
const GEMINI_TITLES_KEY = 'memodock_gemini_titles';

const MAX_LOCAL_SNAPSHOTS = 150;
const MAX_PENDING_ITEMS = 80;

export function makeConversationKey(platform: PlatformId, externalId: string): string {
  return `${platform}:${externalId}`;
}

function normalizePausedPlatforms(raw: unknown): Record<string, boolean> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
  const out: Record<string, boolean> = {};
  for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
    if (k && v === true) {
      out[k] = true;
    }
  }
  return out;
}

function normalizeAuthToken(raw: unknown): string {
  return typeof raw === 'string' ? raw.trim() : '';
}

export async function getSettings(): Promise<ExtensionSettings> {
  const data = await chrome.storage.local.get([SETTINGS_KEY, AUTH_TOKEN_KEY]);
  const stored = (data[SETTINGS_KEY] || {}) as Partial<ExtensionSettings>;
  const authToken =
    data[AUTH_TOKEN_KEY] !== undefined
      ? normalizeAuthToken(data[AUTH_TOKEN_KEY])
      : normalizeAuthToken(stored.authToken);
  return {
    ...DEFAULT_EXTENSION_SETTINGS,
    ...stored,
    port: normalizePort(stored.port ?? DEFAULT_EXTENSION_SETTINGS.port),
    pausedPlatforms: normalizePausedPlatforms(stored.pausedPlatforms),
    authToken,
  };
}

export function normalizePort(port: unknown): number {
  const n = Number(port);
  if (Number.isInteger(n) && n >= 1024 && n <= 65535) return n;
  return DEFAULT_EXTENSION_SETTINGS.port;
}

export async function updateSettings(patch: Partial<ExtensionSettings>): Promise<ExtensionSettings> {
  const current = await getSettings();
  const nextToken =
    patch.authToken !== undefined
      ? normalizeAuthToken(patch.authToken)
      : normalizeAuthToken(current.authToken);

  const nextPublic: Omit<ExtensionSettings, 'authToken'> = {
    port: patch.port !== undefined ? normalizePort(patch.port) : current.port,
    autoSync: patch.autoSync !== undefined ? Boolean(patch.autoSync) : current.autoSync,
    showFloatingPill:
      patch.showFloatingPill !== undefined
        ? Boolean(patch.showFloatingPill)
        : current.showFloatingPill,
    theme: patch.theme !== undefined ? patch.theme : current.theme,
    pausedPlatforms:
      patch.pausedPlatforms !== undefined
        ? normalizePausedPlatforms(patch.pausedPlatforms)
        : current.pausedPlatforms,
  };

  const hasPublicPatch =
    patch.port !== undefined ||
    patch.autoSync !== undefined ||
    patch.showFloatingPill !== undefined ||
    patch.theme !== undefined ||
    patch.pausedPlatforms !== undefined;

  // Store authToken strictly in its dedicated key so memodock_settings never leaks it via storage.onChanged
  const toWrite: Record<string, unknown> = {};
  if (hasPublicPatch) {
    toWrite[SETTINGS_KEY] = nextPublic;
  }
  if (patch.authToken !== undefined) {
    toWrite[AUTH_TOKEN_KEY] = nextToken;
  }
  if (Object.keys(toWrite).length > 0) {
    await chrome.storage.local.set(toWrite);
  }

  return {
    ...nextPublic,
    authToken: nextToken,
  };
}

// 只改星标的操作不携带正文，重连后不应把旧快照覆盖回桌面。
type PendingStar = Pick<PendingSyncItem, 'key' | 'queuedAt' | 'retryCount'> & { remoteId: string; starred: boolean };
type PendingQueue = Record<string, PendingSyncItem | PendingStar>;

export async function getPendingQueue(): Promise<PendingQueue> {
  const data = await chrome.storage.local.get(PENDING_QUEUE_KEY);
  return (data[PENDING_QUEUE_KEY] || {}) as PendingQueue;
}

export async function savePendingQueue(queue: PendingQueue): Promise<number> {
  // Enforce bounded LRU queue size
  const entries = Object.entries(queue);
  if (entries.length > MAX_LOCAL_SNAPSHOTS) {
    entries.sort((a, b) => (b[1].queuedAt || '').localeCompare(a[1].queuedAt || ''));
    // 星标只占用快照对应的名额，不能挤掉尚未送达的聊天正文。
    let stars = 0;
    queue = Object.fromEntries(entries.filter(([, item]) =>
      'payload' in item || ++stars <= MAX_LOCAL_SNAPSHOTS
    ));
  }
  await chrome.storage.local.set({ [PENDING_QUEUE_KEY]: queue });
  return Object.keys(queue).length;
}

export async function enqueuePendingSync(
  payload: UpsertConversationInput,
  lastError?: string
): Promise<number | null> {
  const key = makeConversationKey(payload.platform, payload.externalId);
  const queue = await getPendingQueue();

  // Remove any superseded fallback key so offline queue doesn't duplicate ghost entries
  if (payload.previousExternalId && payload.previousExternalId !== payload.externalId) {
    const oldKey = makeConversationKey(payload.platform, payload.previousExternalId);
    if (oldKey in queue) {
      delete queue[oldKey];
    }
  }

  const prev = queue[key];
  // 队满时仍允许更新原对话或迁移临时编号，不能静默淘汰尚未送达的正文和附件。
  if ((!prev || !('payload' in prev)) && Object.values(queue).filter((item) => 'payload' in item).length >= MAX_PENDING_ITEMS) {
    return null;
  }
  queue[key] = {
    key,
    payload,
    queuedAt: new Date().toISOString(),
    retryCount: (prev?.retryCount ?? 0) + 1,
    lastError,
  };
  try {
    return await savePendingQueue(queue);
  } catch (error) {
    if (!/quota/i.test(String(error))) throw error;
    // Quota fallback: strip heavy base64 attachments from queued payload so text is never lost
    // 补送时可重试加载网络来源，没有可用链接的原件不能只保留文件名。
    const slimPayload: UpsertConversationInput = {
      ...payload,
      messages: payload.messages.map((m) => ({
        ...m,
        attachments: m.attachments?.map((a) => {
          if (!a.sourceUrl || !/^https?:\/\//i.test(a.sourceUrl)) return a;
          return { filename: a.filename, mimeType: a.mimeType, sourceUrl: a.sourceUrl };
        }),
      })),
    };
    queue[key].payload = slimPayload;
    return savePendingQueue(queue);
  }
}

export async function removePendingSync(key: string): Promise<number> {
  const queue = await getPendingQueue();
  if (key in queue) {
    delete queue[key];
    await savePendingQueue(queue);
  }
  return Object.keys(queue).length;
}

export async function updatePendingSyncStar(key: string, starred: boolean, remoteId?: string): Promise<void> {
  const queue = await getPendingQueue();
  const item = queue[key];
  if (item && 'payload' in item) {
    item.payload.starred = starred;
  } else if (remoteId) {
    queue[key] = { key, remoteId, starred, queuedAt: new Date().toISOString(), retryCount: 0 };
  } else if (item) {
    delete queue[key];
  } else {
    return;
  }
  await savePendingQueue(queue);
}

// 标题回执不依赖离线正文是否放得下。存储暂时拒写时，当前后台仍能核对刚送达的标题。
let deliveredTitles: Map<string, string> | undefined;

async function geminiTitles(): Promise<Map<string, string>> {
  if (deliveredTitles) return deliveredTitles;
  const data = await chrome.storage.local.get(GEMINI_TITLES_KEY);
  return deliveredTitles ??= new Map(Object.entries(data[GEMINI_TITLES_KEY] || {}));
}

export async function lastGeminiTitle(keys: string[]): Promise<string | undefined> {
  const titles = await geminiTitles();
  for (const key of keys) {
    if (titles.has(key)) return titles.get(key);
  }
  // 兼容只有搜索快照的旧扩展。
  const snapshots = await getLocalSnapshots();
  const saved = keys.map(key => snapshots[key]).find(Boolean);
  return saved?.pendingSync ? saved.previousWebTitle : saved?.remoteId ? saved.title : undefined;
}

export async function getLocalSnapshots(): Promise<Record<string, LocalSnapshotRecord>> {
  const data = await chrome.storage.local.get(SNAPSHOTS_KEY);
  return (data[SNAPSHOTS_KEY] || {}) as Record<string, LocalSnapshotRecord>;
}

// Keep only the most recent MAX_LOCAL_SNAPSHOTS entries
async function writeSnapshots(
  snapshots: Record<string, LocalSnapshotRecord>,
  receipt: Record<string, Record<string, string>>,
  current?: string
): Promise<void> {
  const entries = Object.entries(snapshots);
  const removable = entries.filter(([id, snap]) => id !== current && !snap.pendingSync)
    .sort(([, a], [, b]) => (a.syncedAt || '').localeCompare(b.syncedAt || ''));
  let trim = entries.length - MAX_LOCAL_SNAPSHOTS;
  for (;;) {
    // 只淘汰已经送达的旧缓存。整批写入失败时，浏览器仍持有原快照和待发队列。
    for (const [id] of removable.splice(0, Math.max(trim, 0))) delete snapshots[id];
    try {
      await chrome.storage.local.set({ [SNAPSHOTS_KEY]: snapshots, ...receipt });
      return;
    } catch (error) {
      if (!/quota/i.test(String(error)) || !removable.length) throw error;
      trim = Math.max(1, trim * 2);
    }
  }
}

export async function upsertLocalSnapshot(
  payload: UpsertConversationInput,
  meta: { pendingSync: boolean; remoteId?: string }
): Promise<LocalSnapshotRecord> {
  const key = makeConversationKey(payload.platform, payload.externalId);
  const snapshots = await getLocalSnapshots();
  const existing = snapshots[key];

  // Clean up superseded fallback snapshot when a new chat gains its explicit URL conversation ID
  let migratedFrom: LocalSnapshotRecord | undefined;
  if (payload.previousExternalId && payload.previousExternalId !== payload.externalId) {
    const oldKey = makeConversationKey(payload.platform, payload.previousExternalId);
    if (snapshots[oldKey]) {
      migratedFrom = snapshots[oldKey];
      delete snapshots[oldKey];
    }
  }

  const now = new Date().toISOString();

  // 离线检索保留已见过的网页片段。合并结果仅写入快照，不能用于补送正文。
  const saved = existing || migratedFrom;
  // Strip heavy base64 dataUrls in local search cache to stay lightweight
  const compact = payload.messages.map((m) => ({
    ...m,
    attachments: m.attachments?.map((a) => ({
      filename: a.filename,
      mimeType: a.mimeType,
      sourceUrl: a.sourceUrl,
      // 纯图片没有链接时只保留短指纹，避免同名图片在离线搜索里串到另一问。
      ...((!a.sourceUrl || m.role === 'user') && a.dataUrl?.startsWith('data:image/') ? { _imageKey: hashString(a.dataUrl) } : {}),
    })),
  }));
  const compactMessages = saved?.messages?.length && (!payload.sourceKind || payload.sourceKind === 'web_dom')
    ? mergeWebDomMessages(saved.messages, compact).messages : compact;

  const attachmentCount = compactMessages.reduce(
    (sum, m) => sum + (m.attachments?.length || 0),
    0
  );
  const firstText =
    compactMessages.find((m) => m.content && m.content.trim().length > 0)?.content || '';
  const preview = firstText.replace(/\s+/g, ' ').trim().slice(0, 180);

  const starred =
    payload.starred !== undefined
      ? Boolean(payload.starred)
      : Boolean(existing?.starred ?? migratedFrom?.starred ?? false);

  const tags =
    Array.isArray(payload.tags) && payload.tags.length > 0
      ? payload.tags
      : existing?.tags || migratedFrom?.tags || [];

  const record: LocalSnapshotRecord = {
    id: key,
    remoteId: meta.remoteId || existing?.remoteId,
    platform: payload.platform,
    externalId: payload.externalId,
    title: payload.title || existing?.title || migratedFrom?.title || '未命名对话',
    url: payload.url || existing?.url || migratedFrom?.url || '',
    model: payload.model || existing?.model || migratedFrom?.model || '',
    starred,
    tags,
    messages: compactMessages,
    messageCount: compactMessages.length,
    attachmentCount,
    preview,
    createdAt: existing?.createdAt || migratedFrom?.createdAt || payload.createdAt || now,
    updatedAt: payload.updatedAt || now,
    syncedAt: now,
    pendingSync: meta.pendingSync,
  };
  if (payload.platform === 'gemini' && meta.pendingSync && payload.previousWebTitle) {
    record.previousWebTitle = payload.previousWebTitle;
  }

  snapshots[key] = record;

  const receipt: Record<string, Record<string, string>> = {};
  if (!meta.pendingSync && payload.platform === 'gemini' && payload.title?.trim()) {
    const titles = await geminiTitles();
    if (payload.previousExternalId) titles.delete(makeConversationKey('gemini', payload.previousExternalId));
    titles.delete(key);
    titles.set(key, payload.title.trim());
    if (titles.size > MAX_LOCAL_SNAPSHOTS) titles.delete(titles.keys().next().value!);
    receipt[GEMINI_TITLES_KEY] = Object.fromEntries(titles);
  }

  try {
    await writeSnapshots(snapshots, receipt, key);
  } catch (cacheError) {
    if (receipt[GEMINI_TITLES_KEY]) {
      try {
        await chrome.storage.local.set(receipt);
      } catch (error) {
        if (!/quota/i.test(String(error))) throw error;
        // 剩余空间连标题都放不下时，释放本条已经送达的旧正文，再原子保存回执。
        const prior = await getLocalSnapshots();
        delete prior[key];
        if (migratedFrom) delete prior[migratedFrom.id];
        await writeSnapshots(prior, receipt);
      }
    }
    throw cacheError;
  }

  return record;
}

export async function findLocalSnapshotById(id: string): Promise<LocalSnapshotRecord | null> {
  const snapshots = await getLocalSnapshots();
  if (snapshots[id]) return snapshots[id];
  for (const snap of Object.values(snapshots)) {
    if (snap.remoteId === id || snap.externalId === id) {
      return snap;
    }
  }
  return null;
}

export async function getLatestLocalSnapshot(
  excludeExternalId?: string
): Promise<LocalSnapshotRecord | null> {
  const snapshots = Object.values(await getLocalSnapshots());
  if (snapshots.length === 0) return null;
  snapshots.sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || ''));
  for (const snap of snapshots) {
    if (excludeExternalId && snap.externalId === excludeExternalId) continue;
    if (snap.messages && snap.messages.length > 0) return snap;
  }
  return snapshots[0] || null;
}

export async function setLocalSnapshotStar(
  id: string,
  starred: boolean
): Promise<LocalSnapshotRecord | null> {
  const snapshots = await getLocalSnapshots();
  let targetKey: string | null = null;
  if (snapshots[id]) {
    targetKey = id;
  } else {
    for (const [k, snap] of Object.entries(snapshots)) {
      if (snap.remoteId === id || snap.externalId === id) {
        targetKey = k;
        break;
      }
    }
  }
  if (!targetKey) return null;
  snapshots[targetKey] = {
    ...snapshots[targetKey],
    starred,
  };
  await chrome.storage.local.set({ [SNAPSHOTS_KEY]: snapshots });
  return snapshots[targetKey];
}

export async function toggleLocalSnapshotStar(
  id: string
): Promise<{ ok: boolean; starred?: boolean; key?: string }> {
  const snap = await findLocalSnapshotById(id);
  if (!snap) return { ok: false };
  const nextStarred = !Boolean(snap.starred);
  const updated = await setLocalSnapshotStar(snap.id, nextStarred);
  if (!updated) return { ok: false };
  await updatePendingSyncStar(snap.id, nextStarred, snap.remoteId);
  return { ok: true, starred: nextStarred, key: snap.id };
}

export async function searchLocalSnapshots(query: {
  q?: string;
  platform?: PlatformId | 'all';
  starred?: boolean;
  limit?: number;
  offset?: number;
}): Promise<{ total: number; items: SearchResultItem[]; byPlatform: Record<string, number> }> {
  const snapshots = Object.values(await getLocalSnapshots());
  const byPlatform: Record<string, number> = {};
  for (const snap of snapshots) {
    byPlatform[snap.platform] = (byPlatform[snap.platform] || 0) + 1;
  }

  const trimmedQ = (query.q || '').trim();
  const terms = useLiteralSearch(trimmedQ)
    ? [trimmedQ.toLowerCase()]
    : trimmedQ.toLowerCase().split(/\s+/).filter(Boolean);

  const matched: {
    snap: LocalSnapshotRecord;
    score: number;
    snippet: string;
    matchedField: SearchResultItem['matchedField'];
  }[] = [];

  for (const snap of snapshots) {
    if (query.platform && query.platform !== 'all' && snap.platform !== query.platform) {
      continue;
    }

    if (query.starred && !snap.starred) {
      continue;
    }

    if (terms.length === 0) {
      matched.push({
        snap,
        score: 0,
        snippet: snap.preview,
        matchedField: 'none',
      });
      continue;
    }

    const titleLower = snap.title.toLowerCase();
    const fullBody = snap.messages
      .map((m) => [m.content, m.thinking].filter(Boolean).join('\n'))
      .join('\n');
    const bodyLower = fullBody.toLowerCase();

    const names = snap.messages.flatMap((m) => (m.attachments || []).map((a) => a.filename || ''));
    const nameText = names.join('\n').toLowerCase();
    const tagText = (snap.tags || []).join('\n').toLowerCase();
    const allHit = terms.every((t) =>
      titleLower.includes(t) || bodyLower.includes(t) || nameText.includes(t) || tagText.includes(t)
    );
    if (!allHit) continue;

    let score = 0;
    let titleHit = false;
    let bodyHit = false;
    for (const t of terms) {
      if (titleLower.includes(t)) {
        score += 5;
        titleHit = true;
      }
      if (bodyLower.includes(t)) {
        score += 2;
        bodyHit = true;
      }
      if (nameText.includes(t)) score += 4;
      if (tagText.includes(t)) score += 5;
    }

    const file = names.find((name) => terms.some((t) => name.toLowerCase().includes(t)));
    const source = bodyHit ? fullBody : file || (titleHit ? snap.title : snap.preview);
    matched.push({
      snap,
      score,
      snippet: buildSnippetAroundQuery(source, trimmedQ),
      matchedField: bodyHit ? 'content' : file ? 'attachment' : titleHit ? 'title' : 'none',
    });
  }

  matched.sort((a, b) => {
    if (b.score !== a.score) return b.score - a.score;
    return (b.snap.updatedAt || '').localeCompare(a.snap.updatedAt || '');
  });

  const offset = Math.max(0, query.offset ?? 0);
  const limit = Math.min(Math.max(query.limit ?? 50, 1), 100);
  const sliced = matched.slice(offset, offset + limit);

  const items: SearchResultItem[] = sliced.map(({ snap, snippet, matchedField }) => ({
    id: snap.remoteId || snap.id,
    externalId: snap.externalId,
    platform: snap.platform,
    title: snap.title,
    url: snap.url,
    model: snap.model,
    workspaceCwd: '',
    tags: snap.tags || [],
    starred: Boolean(snap.starred),
    messageCount: snap.messageCount,
    attachmentCount: snap.attachmentCount,
    preview: snap.preview,
    createdAt: snap.createdAt,
    updatedAt: snap.updatedAt,
    syncedAt: snap.syncedAt,
    isLocalOnly: snap.pendingSync || !snap.remoteId,
    snippet,
    matchedField,
  }));

  return { total: matched.length, items, byPlatform };
}
