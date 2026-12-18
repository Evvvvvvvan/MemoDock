import type {
  AgentStatusInfo,
  AgentSyncSummary,
  AttachmentSearchItem,
  AuthStatusInfo,
  BackupFileInfo,
  BackupRestoreResult,
  CleanupOrphansResult,
  ConversationDetail,
  DiagnoseReport,
  EntitlementsInfo,
  ImportFormatHint,
  ImportSummary,
  LocalAgentId,
  McpClientId,
  McpConfigResponse,
  McpInstallResult,
  McpTransportMode,
  McpUninstallResult,
  MemoDockConfig,
  PairingCodeResult,
  PlatformId,
  RecallActivityItem,
  RecallResult,
  SearchResultItem,
  ServerUpdateEvent,
  StatsSummary,
  TagCount,
} from './types';

let apiBase = 'http://127.0.0.1:43127';
let apiAuthToken = '';

export function setApiBaseUrl(url: string): void {
  apiBase = url.replace(/\/+$/, '');
}

export function getApiBaseUrl(): string {
  return apiBase;
}

export function setApiAuthToken(token: string): void {
  apiAuthToken = (token || '').trim();
}

export function getApiAuthToken(): string {
  return apiAuthToken;
}

function buildAuthHeaders(extra?: HeadersInit): Record<string, string> {
  const merged: Record<string, string> = {};
  if (extra instanceof Headers) {
    extra.forEach((v, k) => {
      merged[k] = v;
    });
  } else if (Array.isArray(extra)) {
    for (const [k, v] of extra) {
      merged[k] = v;
    }
  } else if (extra) {
    Object.assign(merged, extra);
  }
  if (apiAuthToken) {
    merged['X-MemoDock-Token'] = apiAuthToken;
  }
  return merged;
}

export async function initApiBase(): Promise<{
  apiBaseUrl: string;
  port: number;
  dataDir: string;
  authToken: string;
}> {
  if (window.memodockDesktop) {
    const rt = await window.memodockDesktop.getRuntime();
    setApiBaseUrl(rt.apiBaseUrl);
    setApiAuthToken(rt.authToken || '');
    return {
      apiBaseUrl: rt.apiBaseUrl,
      port: rt.port,
      dataDir: rt.dataDir,
      authToken: rt.authToken || '',
    };
  }
  const params = new URLSearchParams(window.location.search);
  const customApi = params.get('api');
  if (customApi && /^https?:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?\/?$/.test(customApi)) {
    setApiBaseUrl(customApi);
  }
  const customToken = params.get('token');
  if (customToken) {
    setApiAuthToken(customToken);
    const url = new URL(window.location.href);
    url.searchParams.delete('token');
    window.history.replaceState(null, '', url);
  }
  return {
    apiBaseUrl: apiBase,
    port: Number(new URL(apiBase).port || 43127),
    dataDir: '',
    authToken: apiAuthToken,
  };
}

async function requestJson<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = buildAuthHeaders(init?.headers);
  if (init?.body && !(init.body instanceof ArrayBuffer) && !(init.body instanceof Uint8Array)) {
    if (!headers['Content-Type'] && !headers['content-type']) {
      headers['Content-Type'] = 'application/json';
    }
  }
  const res = await fetch(`${apiBase}${path}`, {
    ...init,
    headers,
  });
  await checkResponse(res, '请求失败');
  return (await res.json()) as T;
}

async function checkResponse(res: Response, fallback: string): Promise<void> {
  if (!res.ok) {
    let msg = `${fallback} (${res.status})`;
    try {
      const errBody = (await res.json()) as { error?: string };
      if (errBody?.error) msg = errBody.error;
    } catch {
      // ignore json parse error
    }
    throw new Error(msg);
  }
}

export function getAttachmentUrl(id: string): string {
  return `${apiBase}/api/attachments/${encodeURIComponent(id)}`;
}

export async function fetchAttachmentBlobUrl(
  id: string,
  signal?: AbortSignal
): Promise<string> {
  const res = await fetch(getAttachmentUrl(id), {
    headers: buildAuthHeaders(),
    signal,
  });
  if (!res.ok) {
    throw new Error(`Attachment fetch failed (${res.status})`);
  }
  const blob = await res.blob();
  return URL.createObjectURL(blob);
}

export async function fetchHealth(): Promise<{
  ok: boolean;
  version: string;
  port: number;
  dataDir: string;
}> {
  return requestJson('/api/health');
}

export async function fetchStats(): Promise<{
  stats: StatsSummary;
  lastSync: AgentSyncSummary | null;
}> {
  return requestJson('/api/stats');
}

export async function fetchConfig(): Promise<MemoDockConfig> {
  const data = await requestJson<{ config: MemoDockConfig }>('/api/config');
  return data.config;
}

export async function updateConfig(partial: Partial<MemoDockConfig>): Promise<MemoDockConfig> {
  const data = await requestJson<{ config: MemoDockConfig }>('/api/config', {
    method: 'PATCH',
    body: JSON.stringify(partial),
  });
  return data.config;
}

export async function searchConversations(params: {
  q?: string;
  platform?: PlatformId | 'all';
  starred?: boolean;
  tag?: string;
  from?: string;
  to?: string;
  limit?: number;
  offset?: number;
}): Promise<{ total: number; items: SearchResultItem[] }> {
  const sp = new URLSearchParams();
  if (params.q?.trim()) sp.set('q', params.q.trim());
  if (params.platform && params.platform !== 'all') sp.set('platform', params.platform);
  if (params.starred) sp.set('starred', 'true');
  if (params.tag) sp.set('tag', params.tag);
  if (params.from) sp.set('from', params.from);
  if (params.to) sp.set('to', params.to);
  if (params.limit) sp.set('limit', String(params.limit));
  if (params.offset) sp.set('offset', String(params.offset));
  const qs = sp.toString();
  return requestJson(`/api/conversations${qs ? `?${qs}` : ''}`);
}

export async function fetchConversation(id: string): Promise<ConversationDetail> {
  const data = await requestJson<{ conversation: ConversationDetail }>(
    `/api/conversations/${encodeURIComponent(id)}`
  );
  return data.conversation;
}

export async function toggleConversationStar(id: string): Promise<{ id: string; starred: boolean }> {
  return requestJson(`/api/conversations/${encodeURIComponent(id)}/star`, { method: 'POST' });
}

export async function updateConversationTags(
  id: string,
  tags: string[]
): Promise<{ id: string; tags: string[] }> {
  return requestJson(`/api/conversations/${encodeURIComponent(id)}/tags`, {
    method: 'PATCH',
    body: JSON.stringify({ tags }),
  });
}

export async function patchConversation(
  id: string,
  patch: { title?: string; starred?: boolean; tags?: string[] }
): Promise<{
  id: string;
  title?: string;
  starred?: boolean;
  tags?: string[];
  conversation?: ConversationDetail;
}> {
  const data = await requestJson<Record<string, unknown>>(
    `/api/conversations/${encodeURIComponent(id)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }
  );
  const conv = (data.conversation as ConversationDetail | undefined) || undefined;
  return {
    id: String(conv?.id || data.id || id),
    title: conv?.title ?? (typeof data.title === 'string' ? data.title : patch.title),
    starred: conv?.starred ?? (typeof data.starred === 'boolean' ? data.starred : patch.starred),
    tags: conv?.tags ?? (Array.isArray(data.tags) ? (data.tags as string[]) : patch.tags),
    conversation: conv,
  };
}

export async function deleteConversation(id: string): Promise<{ ok: boolean }> {
  return requestJson(`/api/conversations/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function batchOperateConversations(payload: {
  ids: string[];
  action: 'delete' | 'star' | 'unstar' | 'addTag';
  tag?: string;
}): Promise<{ ok: boolean; affected?: number }> {
  try {
    return await requestJson('/api/conversations/batch', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  } catch {
    // Graceful client fallback if server predates batch route
    let affected = 0;
    for (const id of payload.ids) {
      if (payload.action === 'delete') {
        await deleteConversation(id);
        affected += 1;
      } else if (payload.action === 'star' || payload.action === 'unstar') {
        const conv = await fetchConversation(id);
        const want = payload.action === 'star';
        if (conv.starred !== want) {
          await toggleConversationStar(id);
        }
        affected += 1;
      } else if (payload.action === 'addTag' && payload.tag) {
        const conv = await fetchConversation(id);
        await updateConversationTags(id, [...conv.tags, payload.tag]);
        affected += 1;
      }
    }
    return { ok: true, affected };
  }
}

export async function fetchTags(): Promise<TagCount[]> {
  try {
    const data = await requestJson<{ tags?: TagCount[] } | TagCount[]>('/api/tags');
    if (Array.isArray(data)) return data;
    return Array.isArray(data.tags) ? data.tags : [];
  } catch {
    return [];
  }
}

export async function fetchContinuePrompt(
  id: string,
  options?: { goal?: string; maxMessages?: number; seqs?: number[] }
): Promise<string> {
  const sp = new URLSearchParams();
  if (options?.goal?.trim()) sp.set('goal', options.goal.trim());
  if (options?.maxMessages) sp.set('maxMessages', String(options.maxMessages));
  if (options?.seqs && options.seqs.length > 0) sp.set('seqs', options.seqs.join(','));
  const qs = sp.toString();
  const data = await requestJson<{ prompt: string }>(
    `/api/conversations/${encodeURIComponent(id)}/continue-prompt${qs ? `?${qs}` : ''}`
  );
  return data.prompt;
}

export async function fetchConversationMarkdown(id: string): Promise<string> {
  const res = await fetch(`${apiBase}/api/conversations/${encodeURIComponent(id)}/markdown`, {
    headers: buildAuthHeaders(),
  });
  if (!res.ok) throw new Error(`导出Markdown失败 (${res.status})`);
  return res.text();
}

export async function exportZipBlob(ids?: string[]): Promise<Blob> {
  const res = await fetch(`${apiBase}/api/export/zip`, {
    method: 'POST',
    headers: buildAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify(ids && ids.length > 0 ? { ids } : {}),
  });
  await checkResponse(res, '导出ZIP失败');
  return res.blob();
}

export async function fetchAttachments(params?: {
  q?: string;
  kind?: 'all' | 'image' | 'doc';
  limit?: number;
  offset?: number;
}): Promise<{ total: number; items: AttachmentSearchItem[] }> {
  const sp = new URLSearchParams();
  if (params?.q?.trim()) sp.set('q', params.q.trim());
  if (params?.kind && params.kind !== 'all') sp.set('kind', params.kind);
  if (params?.limit) sp.set('limit', String(params.limit));
  if (params?.offset) sp.set('offset', String(params.offset));
  const qs = sp.toString();
  const data = await requestJson<{ total?: number; items?: AttachmentSearchItem[] }>(
    `/api/attachments${qs ? `?${qs}` : ''}`
  );
  const items = Array.isArray(data.items) ? data.items : [];
  const total = typeof data.total === 'number' ? data.total : items.length;
  return { total, items };
}

export async function syncLocalAgentsNow(agent?: LocalAgentId): Promise<AgentSyncSummary> {
  const data = await requestJson<{ summary: AgentSyncSummary }>('/api/sync/agents', {
    method: 'POST',
    body: agent ? JSON.stringify({ agent }) : JSON.stringify({}),
  });
  return data.summary;
}

export async function fetchConversationMatches(
  id: string,
  q: string
): Promise<number[]> {
  if (!q.trim()) return [];
  try {
    const data = await requestJson<{ seqs?: number[] }>(
      `/api/conversations/${encodeURIComponent(id)}/matches?q=${encodeURIComponent(q.trim())}`
    );
    return Array.isArray(data.seqs) ? data.seqs : [];
  } catch {
    return [];
  }
}

export async function fetchAgentsStatus(): Promise<AgentStatusInfo[]> {
  try {
    const raw = await requestJson<Record<string, unknown>>('/api/agents/status');
    const list = (raw.agents || raw.items || raw.status || []) as Record<string, unknown>[];
    if (!Array.isArray(list)) return [];
    return list.map((item) => ({
      agent: String(item.agent || item.id) as LocalAgentId,
      path: String(item.rootPath || item.path || item.dir || item.rootDir || ''),
      exists: Boolean(item.exists),
      detectedFiles: Number(item.detectedFiles ?? item.fileCount ?? item.scannedFiles ?? 0),
      estimatedConversations: Number(
        item.estimatedSessions ??
          item.estimatedConversations ??
          item.estimatedCount ??
          item.detectedFiles ??
          0
      ),
      syncedConversations:
        item.syncedConversations !== undefined ? Number(item.syncedConversations) : undefined,
    }));
  } catch {
    return [];
  }
}

export async function importArchiveFile(
  file: File,
  format: ImportFormatHint = 'auto'
): Promise<ImportSummary> {
  const buf = await file.arrayBuffer();
  const res = await fetch(`${apiBase}/api/import`, {
    method: 'POST',
    headers: buildAuthHeaders({
      'Content-Type': 'application/octet-stream',
      'X-MemoDock-Filename': encodeURIComponent(file.name),
      'X-MemoDock-Format': format,
    }),
    body: buf,
  });
  if (!res.ok) {
    let msg = `导入失败 (${res.status})`;
    try {
      const err = (await res.json()) as { error?: string };
      if (err?.error) msg = err.error;
    } catch {
      // ignore
    }
    throw new Error(msg);
  }
  const data = (await res.json()) as { summary: ImportSummary };
  return data.summary;
}

export async function fetchMcpConfig(): Promise<McpConfigResponse> {
  return requestJson('/api/mcp-config');
}

export async function installMcpConfig(
  target: McpClientId,
  options?: boolean | { dryRun?: boolean; transport?: McpTransportMode; installSkill?: boolean }
): Promise<McpInstallResult> {
  const opts =
    typeof options === 'boolean'
      ? { dryRun: options }
      : options || {};
  return requestJson<McpInstallResult>('/api/mcp/install', {
    method: 'POST',
    body: JSON.stringify({
      target,
      dryRun: Boolean(opts.dryRun),
      ...(opts.transport ? { transport: opts.transport } : {}),
      ...(opts.installSkill !== undefined ? { installSkill: opts.installSkill } : {}),
    }),
  });
}

export async function uninstallMcpConfig(
  target: McpClientId,
  options?: { removeSkill?: boolean }
): Promise<McpUninstallResult> {
  return requestJson<McpUninstallResult>('/api/mcp/uninstall', {
    method: 'POST',
    body: JSON.stringify({
      target,
      ...(options?.removeSkill !== undefined ? { removeSkill: options.removeSkill } : {}),
    }),
  });
}

export async function runRecallSearch(params: {
  query: string;
  alternatives?: string[];
  processId?: string;
  platforms?: PlatformId[];
  from?: string;
  to?: string;
  globalBudget?: number;
  callerId?: string;
}): Promise<RecallResult> {
  return requestJson<RecallResult>('/api/recall', {
    method: 'POST',
    body: JSON.stringify({
      query: params.query,
      alternatives: params.alternatives && params.alternatives.length > 0 ? params.alternatives : undefined,
      processId: params.processId || undefined,
      process_id: params.processId || undefined,
      platforms: params.platforms && params.platforms.length > 0 ? params.platforms : undefined,
      from: params.from || undefined,
      to: params.to || undefined,
      globalBudget: params.globalBudget || undefined,
      callerId: params.callerId || 'desktop-playground',
    }),
  });
}

export async function fetchRecallActivity(limit = 50): Promise<RecallActivityItem[]> {
  try {
    const raw = await requestJson<Record<string, unknown>>(`/api/recall/activity?limit=${limit}`);
    const list = (raw.activities || raw.items || raw.activity || []) as Record<string, unknown>[];
    if (!Array.isArray(list)) return [];
    return list.map((row) => ({
      id: String(row.id || ''),
      processId: String(row.processId || row.process_id || ''),
      callerId: String(row.callerId || row.caller_id || 'unknown'),
      query: String(row.query || ''),
      alternatives: Array.isArray(row.alternatives) ? (row.alternatives as string[]) : [],
      evidence: Array.isArray(row.evidence) ? (row.evidence as RecallActivityItem['evidence']) : [],
      deliveredTokens: Number(row.deliveredTokens ?? row.delivered_tokens ?? 0),
      hitCount: Number(row.hitCount ?? row.hit_count ?? 0),
      status: String(row.status || 'ok'),
      createdAt: String(row.createdAt || row.created_at || ''),
    }));
  } catch {
    return [];
  }
}

export async function fetchAuthStatus(): Promise<AuthStatusInfo | null> {
  try {
    const raw = await requestJson<Record<string, unknown>>('/api/auth/status');
    return {
      requirePairingToken: Boolean(raw.requirePairingToken ?? raw.pairingRequired ?? false),
      pairingRequired: Boolean(raw.pairingRequired ?? raw.requirePairingToken ?? false),
      authenticated: Boolean(raw.authenticated),
      tokenConfigured: Boolean(raw.tokenConfigured ?? true),
      hasActivePairingCode: Boolean(raw.hasActivePairingCode ?? false),
      pairingCodeExpiresAt:
        typeof raw.pairingCodeExpiresAt === 'string' ? raw.pairingCodeExpiresAt : null,
    };
  } catch {
    return null;
  }
}

export async function pairBrowser(code: string): Promise<void> {
  const result = await requestJson<{ token: string }>('/api/auth/pair', {
    method: 'POST',
    body: JSON.stringify({ code }),
  });
  if (!result.token) throw new Error('桌面端未返回配对凭据，请重新生成配对码');
  setApiAuthToken(result.token);
}

export async function createPairingCode(): Promise<PairingCodeResult> {
  const raw = await requestJson<Record<string, unknown>>('/api/auth/pairing-code', {
    method: 'POST',
  });
  return {
    code: String(raw.code || ''),
    expiresAt: String(raw.expiresAt || ''),
    ttlSec: Number(raw.ttlSec ?? raw.expiresInSec ?? 120),
  };
}

export async function fetchEntitlements(): Promise<EntitlementsInfo | null> {
  try {
    const raw = await requestJson<Record<string, unknown>>('/api/entitlements');
    const ent = (raw.entitlements || raw) as Record<string, unknown>;
    return {
      account: (ent.account as EntitlementsInfo['account']) ?? null,
      plan: String(ent.plan || 'free_all_access'),
      planLabel: typeof ent.planLabel === 'string' ? ent.planLabel : undefined,
      billingEnabled: Boolean(ent.billingEnabled ?? false),
      localOnly: typeof ent.localOnly === 'boolean' ? ent.localOnly : true,
      capabilities:
        ent.capabilities && typeof ent.capabilities === 'object'
          ? (ent.capabilities as Record<string, boolean>)
          : {},
      upgradeHint: typeof ent.upgradeHint === 'string' ? ent.upgradeHint : undefined,
    };
  } catch {
    return null;
  }
}

export async function testMcpSearch(
  q: string,
  platform: PlatformId | 'all' = 'all',
  limit = 6
): Promise<unknown> {
  try {
    return await requestJson('/api/mcp/test-search', {
      method: 'POST',
      body: JSON.stringify({ query: q, q, platform: platform === 'all' ? undefined : platform, limit }),
    });
  } catch {
    // Fallback to standard /api/search formatted as MCP tool result
    const res = await searchConversations({ q, platform, limit });
    return {
      total: res.total,
      items: res.items.map((item) => ({
        id: item.id,
        platform: item.platform,
        title: item.title,
        updatedAt: item.updatedAt,
        matchedField: item.matchedField,
        snippet: item.snippet,
        tags: item.tags,
      })),
    };
  }
}

export async function createSnapshotBackup(): Promise<{
  path: string;
  sizeBytes: number;
  createdAt: string;
}> {
  const data = await requestJson<{ backup: { path: string; sizeBytes: number; createdAt: string } }>(
    '/api/backup',
    { method: 'POST' }
  );
  return data.backup;
}

export async function fetchBackups(): Promise<BackupFileInfo[]> {
  try {
    const data = await requestJson<{ backups?: BackupFileInfo[] }>('/api/backups');
    return Array.isArray(data.backups) ? data.backups : [];
  } catch {
    return [];
  }
}

export async function restoreBackup(filename: string): Promise<BackupRestoreResult> {
  return requestJson<BackupRestoreResult>('/api/backups/restore', {
    method: 'POST',
    body: JSON.stringify({ filename }),
  });
}

export function subscribeServerEvents(
  onEvent: (event: ServerUpdateEvent) => void,
  onConnectionChange?: (connected: boolean) => void
): () => void {
  if (typeof EventSource === 'undefined') {
    return () => {};
  }

  let closed = false;
  let es: EventSource | null = null;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let retryMs = 1500;

  const cleanupEs = () => {
    if (es) {
      es.close();
      es = null;
    }
  };

  const handlePayload = (raw: string) => {
    if (!raw) return;
    try {
      const parsed = JSON.parse(raw) as ServerUpdateEvent;
      if (parsed && typeof parsed.type === 'string') {
        onEvent(parsed);
      }
    } catch {
      // ignore malformed SSE payloads
    }
  };

  const scheduleReconnect = () => {
    if (closed || reconnectTimer !== null) return;
    const delay = retryMs;
    retryMs = Math.min(Math.round(retryMs * 1.6), 10000);
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      connect();
    }, delay);
  };

  const connect = () => {
    if (closed) return;
    cleanupEs();
    try {
      const eventsUrl = apiAuthToken
        ? `${apiBase}/api/events?token=${encodeURIComponent(apiAuthToken)}`
        : `${apiBase}/api/events`;
      const source = new EventSource(eventsUrl);
      es = source;
      source.onopen = () => {
        retryMs = 1500;
        onConnectionChange?.(true);
      };
      source.addEventListener('update', (ev) => {
        const msgEvent = ev as MessageEvent<string>;
        handlePayload(msgEvent.data);
      });
      source.onmessage = (ev) => {
        handlePayload(ev.data);
      };
      source.onerror = () => {
        onConnectionChange?.(false);
        cleanupEs();
        scheduleReconnect();
      };
    } catch {
      onConnectionChange?.(false);
      scheduleReconnect();
    }
  };

  connect();

  return () => {
    closed = true;
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    cleanupEs();
  };
}

export async function rebuildSearchIndex(): Promise<{ indexedConversations: number }> {
  return requestJson('/api/rebuild-index', { method: 'POST' });
}

export async function fetchDiagnose(): Promise<DiagnoseReport | null> {
  try {
    const raw = await requestJson<Record<string, unknown>>('/api/diagnose');
    const d = (raw.diagnose || raw.report || raw) as Record<string, unknown>;
    const convCount = Number(d.conversationCount ?? d.conversationsCount ?? 0);
    const ftsCount = Number(d.ftsDocumentCount ?? d.ftsCount ?? d.ftsDocuments ?? 0);
    return {
      ok: d.ok !== undefined ? Boolean(d.ok) : String(d.quickCheck || 'ok') === 'ok',
      journalMode: String(d.journalMode || d.walMode || 'wal'),
      quickCheck: String(d.quickCheck || d.integrity || 'ok'),
      integrityStatus: String(d.integrityStatus || d.quickCheck || 'ok'),
      conversationsCount: convCount,
      ftsCount,
      ftsConsistent: d.ftsConsistent !== undefined ? Boolean(d.ftsConsistent) : convCount === ftsCount,
      diskAttachmentCount: Number(d.diskAttachmentCount ?? 0),
      orphanAttachments: Number(
        d.orphanAttachmentCount ?? d.orphanAttachments ?? d.orphanCount ?? d.orphanFiles ?? 0
      ),
      orphanBytes: Number(d.orphanAttachmentBytes ?? d.orphanBytes ?? d.orphanSizeBytes ?? 0),
      walSizeBytes: Number(d.walSizeBytes ?? 0),
      backupCount: Number(d.backupCount ?? 0),
    };
  } catch {
    return null;
  }
}

export async function cleanupOrphanAttachments(): Promise<CleanupOrphansResult> {
  const raw = await requestJson<Record<string, unknown>>('/api/cleanup-orphans', {
    method: 'POST',
  });
  const r = (raw.result || raw) as Record<string, unknown>;
  return {
    removedFiles: Number(r.removedFiles ?? r.removed ?? r.deletedCount ?? 0),
    freedBytes: Number(r.freedBytes ?? r.reclaimedBytes ?? 0),
  };
}

export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    if (window.memodockDesktop?.writeClipboard) {
      return await window.memodockDesktop.writeClipboard(text);
    }
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(ta);
    return ok;
  }
}

export async function openSafeExternal(url: string): Promise<void> {
  if (!/^https?:\/\//i.test(url)) return;
  if (window.memodockDesktop?.openExternal) {
    await window.memodockDesktop.openExternal(url);
  } else {
    window.open(url, '_blank', 'noopener,noreferrer');
  }
}

export function triggerBrowserDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  setTimeout(() => URL.revokeObjectURL(url), 1500);
}
