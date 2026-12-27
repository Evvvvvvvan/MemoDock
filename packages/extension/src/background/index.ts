import { cleanMessages, mergeWebDomMessages } from '../../../core/src/web-history';
import { ui } from '../shared/language';
import {
  buildContinuationPromptFromConversation,
  buildMarkdownFromConversation,
} from '../shared/formatters';
import {
  AttachmentInput,
  BackgroundRequest,
  ContentRequest,
  ConversationDetail,
  ConversationDetailResponse,
  CurrentTabStatus,
  FetchImageDataUrlResponse,
  HealthResponse,
  InsertTextResponse,
  LocalSnapshotRecord,
  PairResponse,
  PlatformId,
  SearchResponse,
  SyncResponse,
  ToggleStarResponse,
  UpsertConversationInput,
} from '../shared/types';
import {
  enqueuePendingSync,
  findLocalSnapshotById,
  getLatestLocalSnapshot,
  getLocalSnapshots,
  getPendingQueue,
  getSettings,
  lastGeminiTitle,
  makeConversationKey,
  removePendingSync,
  searchLocalSnapshots,
  setLocalSnapshotStar,
  toggleLocalSnapshotStar,
  updatePendingSyncStar,
  updateSettings,
  upsertLocalSnapshot,
} from './storage';

const DRAIN_ALARM_NAME = 'memodock-drain-queue';
const CONTEXT_MENU_OPEN_PANEL = 'memodock-open-side-panel';

const PORT_SCAN_START = 43127;
const PORT_SCAN_END = 43137;
const PORT_PROBE_TIMEOUT_MS = 800;
const MAX_IMAGE_BYTES = 8 * 1024 * 1024; // 8MB
const MAX_IMAGE_REDIRECTS = 3;
const MAX_HYDRATE_IMAGES_PER_SYNC = 12;
const IMAGE_FETCH_CONCURRENCY = 3;

interface ProbedDesktopPort {
  port: number;
  version: string;
  pairingRequired: boolean;
}

// 同一会话的重试和新消息按提交顺序执行。不同会话可并行请求，只在更新共享缓存时排队。
const syncJobs = new Map<string, Promise<unknown>>();

function inSyncOrder<T>(keys: string[], action: () => Promise<T>): Promise<T> {
  const job = Promise.allSettled(keys.map((key) => syncJobs.get(key))).then(action);
  for (const key of keys) syncJobs.set(key, job);
  return job.finally(() => {
    for (const key of keys) {
      if (syncJobs.get(key) === job) syncJobs.delete(key);
    }
  });
}

let isDraining = false;
let inflightPortDiscovery: Promise<ProbedDesktopPort | null> | null = null;

function apiBase(port: number): string {
  return `http://127.0.0.1:${port}`;
}

function buildDesktopHeaders(
  authToken?: string,
  extra?: Record<string, string>
): Record<string, string> {
  const headers: Record<string, string> = { ...(extra || {}) };
  const token = (authToken || '').trim();
  if (token) {
    headers['X-MemoDock-Token'] = token;
  }
  return headers;
}

async function fetchWithTimeout(
  url: string,
  init: RequestInit = {},
  timeoutMs = 6000
): Promise<Response> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...init, signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}

async function updateBadgeForPendingCount(pendingCount: number): Promise<void> {
  try {
    if (pendingCount > 0) {
      await chrome.action.setBadgeText({ text: String(pendingCount > 99 ? '99+' : pendingCount) });
      await chrome.action.setBadgeBackgroundColor({ color: '#d97706' });
    } else {
      await chrome.action.setBadgeText({ text: '' });
    }
  } catch {
    // ignore badge errors in restricted contexts
  }
}

// ============================================================================
// Dynamic Port Auto-Discovery (43127..43137)
// ============================================================================

async function probeDesktopPort(
  port: number,
  timeoutMs = PORT_PROBE_TIMEOUT_MS
): Promise<ProbedDesktopPort | null> {
  try {
    const resp = await fetchWithTimeout(`${apiBase(port)}/api/health`, { method: 'GET' }, timeoutMs);
    if (!resp.ok) return null;
    const data = (await resp.json()) as {
      ok?: boolean;
      app?: string;
      version?: string;
      pairingRequired?: boolean;
    };
    if (data && data.ok === true && data.app === 'MemoDock') {
      return {
        port,
        version: data.version || '1.0.0',
        pairingRequired: Boolean(data.pairingRequired),
      };
    }
    return null;
  } catch {
    return null;
  }
}

async function discoverDesktopPort(excludePort?: number): Promise<ProbedDesktopPort | null> {
  if (inflightPortDiscovery) {
    return inflightPortDiscovery;
  }

  const run = async (): Promise<ProbedDesktopPort | null> => {
    const candidates: number[] = [];
    for (let p = PORT_SCAN_START; p <= PORT_SCAN_END; p++) {
      if (p !== excludePort) candidates.push(p);
    }

    const results = await Promise.all(
      candidates.map((p) => probeDesktopPort(p, PORT_PROBE_TIMEOUT_MS))
    );
    const found = results.find((r): r is ProbedDesktopPort => r !== null) || null;
    if (found) {
      const current = await getSettings();
      if (current.port !== found.port) {
        await updateSettings({ port: found.port });
      }
    }
    return found;
  };

  inflightPortDiscovery = run().finally(() => {
    inflightPortDiscovery = null;
  });
  return inflightPortDiscovery;
}

async function ensureActiveDesktopPort(
  preferredPort: number,
  allowAutoDiscover = true
): Promise<(ProbedDesktopPort & { discovered: boolean }) | null> {
  const direct = await probeDesktopPort(preferredPort, 1000);
  if (direct) {
    return { ...direct, discovered: false };
  }
  if (!allowAutoDiscover) return null;

  const discovered = await discoverDesktopPort(preferredPort);
  if (discovered) {
    return { ...discovered, discovered: discovered.port !== preferredPort };
  }
  return null;
}

// ============================================================================
// Cross-Origin CDN Image Hydration (Service Worker credentials: 'include')
// ============================================================================

function isPrivateIpv4Octets(a: number, b: number, c: number, d: number): boolean {
  if (
    !Number.isInteger(a) ||
    !Number.isInteger(b) ||
    !Number.isInteger(c) ||
    !Number.isInteger(d) ||
    a < 0 || a > 255 ||
    b < 0 || b > 255 ||
    c < 0 || c > 255 ||
    d < 0 || d > 255
  ) {
    return true;
  }
  if (a === 0) return true; // 0.0.0.0/8
  if (a === 10) return true; // 10.0.0.0/8
  if (a === 100 && b >= 64 && b <= 127) return true; // 100.64.0.0/10 (CGNAT)
  if (a === 127) return true; // 127.0.0.0/8 loopback
  if (a === 169 && b === 254) return true; // 169.254.0.0/16 link-local / metadata
  if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12
  if (a === 192 && b === 0 && (c === 0 || c === 2)) return true; // 192.0.0.0/24, 192.0.2.0/24
  if (a === 192 && b === 168) return true; // 192.168.0.0/16
  if (a === 198 && (b === 18 || b === 19)) return true; // 198.18.0.0/15
  if (a >= 224) return true; // 224.0.0.0/4 multicast + 240.0.0.0/4 reserved
  return false;
}

function parseIpv6ToGroups(raw: string): number[] | null {
  let addr = raw.toLowerCase().split('%')[0];
  if (!addr) return null;

  // Handle trailing dotted IPv4 embedded in IPv6 (e.g. ::ffff:127.0.0.1)
  const lastColon = addr.lastIndexOf(':');
  if (lastColon !== -1 && addr.slice(lastColon + 1).includes('.')) {
    const ipv4Part = addr.slice(lastColon + 1);
    const octets = ipv4Part.split('.').map((x) => Number.parseInt(x, 10));
    if (octets.length !== 4 || octets.some((o) => !Number.isInteger(o) || o < 0 || o > 255)) {
      return null;
    }
    const hi = ((octets[0] << 8) | octets[1]).toString(16);
    const lo = ((octets[2] << 8) | octets[3]).toString(16);
    addr = `${addr.slice(0, lastColon + 1)}${hi}:${lo}`;
  }

  const doubleColonParts = addr.split('::');
  if (doubleColonParts.length > 2) return null;

  const parseSide = (side: string): number[] | null => {
    if (!side) return [];
    const tokens = side.split(':');
    const out: number[] = [];
    for (const tok of tokens) {
      if (!/^[0-9a-f]{1,4}$/.test(tok)) return null;
      out.push(Number.parseInt(tok, 16));
    }
    return out;
  };

  if (doubleColonParts.length === 1) {
    const groups = parseSide(doubleColonParts[0]);
    return groups && groups.length === 8 ? groups : null;
  }

  const left = parseSide(doubleColonParts[0]);
  const right = parseSide(doubleColonParts[1]);
  if (!left || !right) return null;
  const missing = 8 - (left.length + right.length);
  if (missing < 1) return null;
  return [...left, ...new Array<number>(missing).fill(0), ...right];
}

function isPrivateOrBlockedHost(hostname: string): boolean {
  const host = hostname.toLowerCase().replace(/^\[|\]$/g, '').replace(/\.+$/, '');
  if (!host) return true;
  if (
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host.endsWith('.local') ||
    host.endsWith('.internal') ||
    host.endsWith('.home.arpa')
  ) {
    return true;
  }

  // IPv4 dotted-decimal check
  const ipv4Match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (ipv4Match) {
    return isPrivateIpv4Octets(
      Number.parseInt(ipv4Match[1], 10),
      Number.parseInt(ipv4Match[2], 10),
      Number.parseInt(ipv4Match[3], 10),
      Number.parseInt(ipv4Match[4], 10)
    );
  }

  // IPv6 check (covers ::, ::1, 0:0:0:0:0:0:0:1, ::ffff:7f00:1, ::ffff:169.254.169.254, fc00::/7, fe80::/10, 64:ff9b::/96, etc.)
  if (host.includes(':')) {
    const g = parseIpv6ToGroups(host);
    if (!g) return true; // Fail closed on malformed IPv6

    const isAllZero = g.every((v) => v === 0);
    if (isAllZero) return true; // :: unspecified

    const isLoopback = g.slice(0, 7).every((v) => v === 0) && g[7] === 1;
    if (isLoopback) return true; // ::1

    if ((g[0] & 0xfe00) === 0xfc00) return true; // fc00::/7 unique local
    if ((g[0] & 0xffc0) === 0xfe80) return true; // fe80::/10 link-local
    if ((g[0] & 0xffc0) === 0xfec0) return true; // fec0::/10 site-local
    if ((g[0] & 0xff00) === 0xff00) return true; // ff00::/8 multicast

    // IPv4-mapped (::ffff:0:0/96), IPv4-compatible (::/96), IPv4-translated (::ffff:0:0:0/96), NAT64 (64:ff9b::/96)
    const isIpv4Mapped = g.slice(0, 5).every((v) => v === 0) && g[5] === 0xffff;
    const isIpv4Compat = g.slice(0, 6).every((v) => v === 0);
    const isIpv4Translated = g.slice(0, 4).every((v) => v === 0) && g[4] === 0xffff && g[5] === 0;
    const isNat64 = g[0] === 0x0064 && g[1] === 0xff9b && g.slice(2, 6).every((v) => v === 0);

    if (isIpv4Mapped || isIpv4Compat || isIpv4Translated || isNat64) {
      const a = (g[6] >> 8) & 0xff;
      const b = g[6] & 0xff;
      const c = (g[7] >> 8) & 0xff;
      const d = g[7] & 0xff;
      return isPrivateIpv4Octets(a, b, c, d);
    }
    return false;
  }

  return false;
}

function detectImageMimeFromBytes(bytes: Uint8Array): string | null {
  if (bytes.length < 12) return null;
  // PNG: 89 50 4E 47 0D 0A 1A 0A
  if (bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47) {
    return 'image/png';
  }
  // JPEG: FF D8 FF
  if (bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'image/jpeg';
  }
  // GIF: 47 49 46 38
  if (bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x38) {
    return 'image/gif';
  }
  // WEBP: RIFF....WEBP
  if (
    bytes[0] === 0x52 &&
    bytes[1] === 0x49 &&
    bytes[2] === 0x46 &&
    bytes[3] === 0x46 &&
    bytes[8] === 0x57 &&
    bytes[9] === 0x45 &&
    bytes[10] === 0x42 &&
    bytes[11] === 0x50
  ) {
    return 'image/webp';
  }
  // BMP: 42 4D
  if (bytes[0] === 0x42 && bytes[1] === 0x4d) {
    return 'image/bmp';
  }
  return null;
}

function arrayBufferToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  const chunkSize = 0x8000;
  const chunks: string[] = [];
  for (let i = 0; i < bytes.length; i += chunkSize) {
    const sub = bytes.subarray(i, Math.min(i + chunkSize, bytes.length));
    chunks.push(String.fromCharCode(...sub));
  }
  return btoa(chunks.join(''));
}

function replaceGenericFilenameExt(filename: string | undefined, mimeType: string): string | undefined {
  if (!filename) return filename;
  const ext =
    mimeType === 'image/png'
      ? 'png'
      : mimeType === 'image/webp'
        ? 'webp'
        : mimeType === 'image/gif'
          ? 'gif'
          : mimeType === 'image/jpeg'
            ? 'jpg'
            : '';
  if (!ext) return filename;
  if (/^image-\d+\.(png|jpe?g|webp|gif)$/i.test(filename)) {
    return filename.replace(/\.(png|jpe?g|webp|gif)$/i, `.${ext}`);
  }
  return filename;
}

function validatePublicImageUrl(rawUrl: string): { ok: true; url: URL } | { ok: false; error: string } {
  if (!rawUrl || typeof rawUrl !== 'string') {
    return { ok: false, error: ui('invalidImage') };
  }
  let parsed: URL;
  try {
    parsed = new URL(rawUrl);
  } catch {
    return { ok: false, error: ui('imageUrlFailed') };
  }
  if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
    return { ok: false, error: ui('imageProtocol') };
  }
  if (isPrivateOrBlockedHost(parsed.hostname)) {
    return { ok: false, error: ui('imageNetwork') };
  }
  return { ok: true, url: parsed };
}

async function fetchImageAsDataUrl(rawUrl: string): Promise<FetchImageDataUrlResponse> {
  const initial = validatePublicImageUrl(rawUrl);
  if (!initial.ok) {
    return { ok: false, error: initial.error };
  }

  try {
    let currentUrl = initial.url;
    let resp: Response | null = null;

    // Handle redirects manually (max 3 hops) and re-validate every hop against SSRF rules
    for (let hop = 0; hop <= MAX_IMAGE_REDIRECTS; hop++) {
      resp = await fetchWithTimeout(
        currentUrl.toString(),
        {
          method: 'GET',
          credentials: 'include',
          redirect: 'manual',
        },
        8000
      );

      if (resp.type === 'opaqueredirect') {
        return { ok: false, error: ui('imageRedirectBlocked') };
      }

      if (resp.status >= 300 && resp.status < 400) {
        if (hop === MAX_IMAGE_REDIRECTS) {
          return { ok: false, error: ui('imageRedirectLimit') };
        }
        const locationHeader = resp.headers.get('location');
        if (!locationHeader) {
          return { ok: false, error: ui('imageLocation') };
        }
        let nextUrlStr: string;
        try {
          nextUrlStr = new URL(locationHeader, currentUrl).toString();
        } catch {
          return { ok: false, error: ui('imageRedirectInvalid') };
        }
        const checkedNext = validatePublicImageUrl(nextUrlStr);
        if (!checkedNext.ok) {
          return { ok: false, error: checkedNext.error };
        }
        currentUrl = checkedNext.url;
        continue;
      }

      break;
    }

    if (!resp) {
      return { ok: false, error: ui('imageFailed') };
    }
    if (resp.url) {
      const checkedFinal = validatePublicImageUrl(resp.url);
      if (!checkedFinal.ok) {
        return { ok: false, error: checkedFinal.error };
      }
    }
    if (!resp.ok) {
      return { ok: false, error: `HTTP ${resp.status}` };
    }

    const contentLengthHeader = resp.headers.get('content-length');
    if (contentLengthHeader) {
      const declaredSize = Number.parseInt(contentLengthHeader, 10);
      if (Number.isFinite(declaredSize) && declaredSize > MAX_IMAGE_BYTES) {
        return { ok: false, error: ui('imageSize') };
      }
    }

    const rawHeaderMime = (resp.headers.get('content-type') || '').split(';')[0].trim().toLowerCase();
    const buf = await resp.arrayBuffer();
    if (buf.byteLength === 0) {
      return { ok: false, error: ui('emptyImage') };
    }
    if (buf.byteLength > MAX_IMAGE_BYTES) {
      return { ok: false, error: ui('imageSize') };
    }

    let mimeType = rawHeaderMime;
    if (!mimeType || mimeType === 'application/octet-stream' || mimeType === 'binary/octet-stream') {
      mimeType = detectImageMimeFromBytes(new Uint8Array(buf)) || '';
    }
    if (!mimeType.startsWith('image/') || mimeType === 'image/svg+xml') {
      return { ok: false, error: ui('unsupportedImage', mimeType || 'unknown') };
    }

    const base64 = arrayBufferToBase64(buf);
    return {
      ok: true,
      mimeType,
      dataUrl: `data:${mimeType};base64,${base64}`,
    };
  } catch (err) {
    return {
      ok: false,
      error: err instanceof Error ? err.message : ui('imageFailed'),
    };
  }
}

async function hydratePayloadImages(payload: UpsertConversationInput): Promise<UpsertConversationInput> {
  const urlsToFetch: string[] = [];
  const seen = new Set<string>();

  for (const msg of payload.messages || []) {
    if (!msg.attachments || msg.attachments.length === 0) continue;
    for (const att of msg.attachments) {
      if (att.dataUrl || !att.sourceUrl) continue;
      if (!/^https?:\/\//i.test(att.sourceUrl)) continue;
      if (seen.has(att.sourceUrl)) continue;
      seen.add(att.sourceUrl);
      urlsToFetch.push(att.sourceUrl);
      if (urlsToFetch.length >= MAX_HYDRATE_IMAGES_PER_SYNC) break;
    }
    if (urlsToFetch.length >= MAX_HYDRATE_IMAGES_PER_SYNC) break;
  }

  if (urlsToFetch.length === 0) {
    return payload;
  }

  const resolvedMap = new Map<string, { dataUrl: string; mimeType: string }>();
  let cursor = 0;

  const worker = async (): Promise<void> => {
    while (cursor < urlsToFetch.length) {
      const idx = cursor++;
      const url = urlsToFetch[idx];
      const res = await fetchImageAsDataUrl(url);
      if (res.ok && res.dataUrl && res.mimeType) {
        resolvedMap.set(url, { dataUrl: res.dataUrl, mimeType: res.mimeType });
      }
    }
  };

  const workers = Array.from(
    { length: Math.min(IMAGE_FETCH_CONCURRENCY, urlsToFetch.length) },
    () => worker()
  );
  await Promise.all(workers);

  if (resolvedMap.size === 0) {
    return payload;
  }

  return {
    ...payload,
    messages: payload.messages.map((msg) => {
      if (!msg.attachments || msg.attachments.length === 0) return msg;
      const nextAtts: AttachmentInput[] = msg.attachments.map((att) => {
        if (att.dataUrl || !att.sourceUrl) return att;
        const fetched = resolvedMap.get(att.sourceUrl);
        if (!fetched) return att;
        return {
          ...att,
          mimeType: fetched.mimeType,
          filename: replaceGenericFilenameExt(att.filename, fetched.mimeType),
          dataUrl: fetched.dataUrl,
        };
      });
      return { ...msg, attachments: nextAtts };
    }),
  };
}

// ============================================================================
// Desktop API Operations
// ============================================================================

async function checkDesktopHealth(portOverride?: number): Promise<HealthResponse> {
  const settings = await getSettings();
  const preferredPort = portOverride ?? settings.port;
  const allowAutoDiscover = portOverride === undefined;
  const [queue, snapshots] = await Promise.all([getPendingQueue(), getLocalSnapshots()]);
  const pendingCount = Object.keys(queue).length;
  const localCount = Object.keys(snapshots).length;

  const alive = await ensureActiveDesktopPort(preferredPort, allowAutoDiscover);
  if (!alive) {
    return {
      online: false,
      port: preferredPort,
      pendingCount,
      localCount,
      error: ui('desktopMissing'),
    };
  }

  let totalConversations: number | undefined;
  let pairingRequired = alive.pairingRequired;
  let authenticated = !alive.pairingRequired;

  try {
    const statsResp = await fetchWithTimeout(
      `${apiBase(alive.port)}/api/stats`,
      { method: 'GET', headers: buildDesktopHeaders(settings.authToken) },
      2500
    );
    if (statsResp.status === 401) {
      pairingRequired = true;
      authenticated = false;
    } else if (statsResp.ok) {
      authenticated = true;
      const statsJson = (await statsResp.json()) as { stats?: { totalConversations?: number } };
      totalConversations = statsJson.stats?.totalConversations;
    }
  } catch {
    // stats optional
  }

  // Opportunistically drain pending queue whenever desktop is confirmed healthy & authenticated
  if (authenticated && pendingCount > 0 && !isDraining) {
    void flushPendingQueue(alive.port);
  }

  return {
    online: true,
    port: alive.port,
    version: alive.version,
    pendingCount,
    localCount,
    totalConversations,
    discovered: alive.discovered,
    pairingRequired,
    authenticated,
  };
}

async function handlePairWithCode(rawCode: string): Promise<PairResponse> {
  const code = (rawCode || '').replace(/\s+/g, '').trim();
  if (!/^\d{6}$/.test(code)) {
    return { ok: false, error: ui('codeHint') };
  }

  const settings = await getSettings();
  const alive = await ensureActiveDesktopPort(settings.port, true);
  if (!alive) {
    return { ok: false, error: ui('desktopUnavailable') };
  }

  try {
    const resp = await fetchWithTimeout(
      `${apiBase(alive.port)}/api/auth/pair`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code }),
      },
      6000
    );
    const data = (await resp.json().catch(() => ({}))) as {
      ok?: boolean;
      token?: string;
      authToken?: string;
      error?: string;
    };
    if (!resp.ok) {
      return {
        ok: false,
        port: alive.port,
        error: resp.status === 401 || (resp.status === 400 && !data.error)
          ? ui('codeExpired')
          : data.error || ui('pairHttp', resp.status),
      };
    }

    const token = (data.token || data.authToken || '').trim();
    if (!token) {
      return { ok: false, port: alive.port, error: ui('missingToken') };
    }

    await updateSettings({ authToken: token, port: alive.port });
    // Flush any pending offline queue immediately now that we are authenticated
    void flushPendingQueue(alive.port);
    return { ok: true, port: alive.port };
  } catch (err) {
    return {
      ok: false,
      port: alive.port,
      error: err instanceof Error ? err.message : ui('pairRequestFailed'),
    };
  }
}

async function postUpsertToDesktop(
  payload: UpsertConversationInput,
  port: number,
  authToken?: string
): Promise<
  | { ok: true; id: string; port: number }
  | { ok: false; error: string; networkError: boolean; authRequired?: boolean }
> {
  try {
    const resp = await fetchWithTimeout(
      `${apiBase(port)}/api/conversations/upsert`,
      {
        method: 'POST',
        headers: buildDesktopHeaders(authToken, { 'Content-Type': 'application/json' }),
        body: JSON.stringify(payload),
      },
      12000
    );
    if (resp.status === 401) {
      return {
        ok: false,
        error: ui('authCodeRequired'),
        networkError: false,
        authRequired: true,
      };
    }
    if (!resp.ok) {
      const txt = await resp.text().catch(() => '');
      return {
        ok: false,
        error: `HTTP ${resp.status}${txt ? `: ${txt.slice(0, 120)}` : ''}`,
        networkError: resp.status === 404 || resp.status >= 502,
      };
    }
    const data = (await resp.json()) as { id?: string; ok?: boolean };
    return {
      ok: true,
      id: data.id || makeConversationKey(payload.platform, payload.externalId),
      port,
    };
  } catch (err) {
    return {
      ok: false,
      error: err instanceof Error ? err.message : ui('connectFailed'),
      networkError: true,
    };
  }
}

async function handleSyncConversation(rawPayload: UpsertConversationInput): Promise<SyncResponse> {
  const messages = Array.isArray(rawPayload?.messages) ? cleanMessages(rawPayload.messages) : [];
  if (!rawPayload?.externalId || !rawPayload.platform || !messages.length) {
    return {
      ok: false,
      status: 'error',
      pendingCount: Object.keys(await getPendingQueue()).length,
      desktopOnline: false,
      error: ui('nothingToSave'),
    };
  }

  const keys = [makeConversationKey(rawPayload.platform, rawPayload.externalId)];
  if (rawPayload.previousExternalId) {
    keys.push(makeConversationKey(rawPayload.platform, rawPayload.previousExternalId));
  }
  return inSyncOrder(keys, () => syncConversation({ ...rawPayload, messages }, keys));
}

async function syncConversation(rawPayload: UpsertConversationInput, keys: string[]): Promise<SyncResponse> {
  const queue = await getPendingQueue();
  const pending = keys.map((key) => queue[key]).find(Boolean);
  const previous = pending && 'payload' in pending ? pending.payload : pending;
  const queued = previous && 'messages' in previous ? previous : undefined;
  const sourceKind = rawPayload.sourceKind || 'web_dom';
  const normalizedPayload: UpsertConversationInput = {
    ...rawPayload,
    sourceKind,
    starred: rawPayload.starred ?? previous?.starred,
    previousExternalId: rawPayload.previousExternalId || queued?.previousExternalId,
  };
  // 首次送达前，只有待发正文能补回网页已滚出视口的消息。已送达的搜索快照不能覆盖桌面编辑。
  if (queued && sourceKind === 'web_dom' && (!queued.sourceKind || queued.sourceKind === 'web_dom')) {
    normalizedPayload.messages = mergeWebDomMessages(queued.messages, rawPayload.messages).messages;
  }

  // Hydrate cross-origin CDN images in Service Worker (with cookies) before persisting
  const payload = await hydratePayloadImages(normalizedPayload);

  if (payload.platform === 'gemini' && payload.sourceKind === 'web_dom') {
    // 只用同一会话成功送达桌面端的快照核对，待重试的网页标题不能当作已保存的旧名。
    payload.previousWebTitle = await lastGeminiTitle(keys) ?? queued?.previousWebTitle;
  }

  const settings = await getSettings();
  let targetPort = settings.port;
  let posted = await postUpsertToDesktop(payload, targetPort, settings.authToken);

  // Dynamic port self-healing if configured port is unreachable
  if (!posted.ok && posted.networkError) {
    const discovered = await discoverDesktopPort(targetPort);
    if (discovered && discovered.port !== targetPort) {
      targetPort = discovered.port;
      posted = await postUpsertToDesktop(payload, targetPort, settings.authToken);
    }
  }

  if (posted.ok) {
    const { remaining, warning } = await saveSynced(payload, posted.id);
    await updateBadgeForPendingCount(remaining);

    // Desktop is confirmed online -> quietly flush any previously cached conversations
    if (remaining > 0 && !isDraining) {
      void flushPendingQueue(targetPort);
    }

    return {
      ok: true,
      status: 'synced',
      remoteId: posted.id,
      pendingCount: remaining,
      cacheWarning: warning,
      desktopOnline: true,
      port: targetPort,
      syncedAt: new Date().toISOString(),
    };
  }

  // Desktop unreachable or requires pairing -> store local searchable snapshot & queue for self-healing retry
  let cacheWarning: string | undefined;
  const pendingCount = await inSyncOrder(['cache'], async () => {
    const count = await enqueuePendingSync(payload, posted.error);
    if (count === null) return null;
    try {
      await upsertLocalSnapshot(payload, { pendingSync: true });
    } catch {
      // 待发正文已经写入，搜索快照失败不能让用户重复发送。
      cacheWarning = ui('queuedWithoutCache');
    }
    return count;
  });
  if (pendingCount === null) {
    return {
      ok: false,
      status: 'error',
      pendingCount: Object.keys(await getPendingQueue()).length,
      desktopOnline: Boolean(posted.authRequired),
      error: ui('queueFull'),
    };
  }
  await updateBadgeForPendingCount(pendingCount);

  return {
    ok: true,
    status: 'cached',
    cacheWarning,
    pendingCount,
    desktopOnline: Boolean(posted.authRequired),
    authRequired: Boolean(posted.authRequired),
    port: targetPort,
    syncedAt: new Date().toISOString(),
    error: posted.error,
  };
}

function saveSynced(payload: UpsertConversationInput, remoteId: string): Promise<{ remaining: number; warning?: string }> {
  return inSyncOrder(['cache'], async () => {
    // Clean up any superseded fallback pending key immediately
    if (payload.previousExternalId && payload.previousExternalId !== payload.externalId) {
      const oldKey = makeConversationKey(payload.platform, payload.previousExternalId);
      await removePendingSync(oldKey);
    }
    // 桌面端已确认写入，先释放待送达的原件，避免写搜索快照时空间不足而重复补送。
    const remaining = await removePendingSync(makeConversationKey(payload.platform, payload.externalId));
    try {
      await upsertLocalSnapshot(payload, { pendingSync: false, remoteId });
      return { remaining };
    } catch {
      // 搜索缓存失败不能让已送达的正文重新进入补送流程。
      return { remaining, warning: ui('syncedWithoutCache') };
    }
  });
}

async function flushPendingQueue(portOverride?: number): Promise<{
  flushed: number;
  remaining: number;
  online: boolean;
  authRequired?: boolean;
  port?: number;
}> {
  if (isDraining) {
    const q = await getPendingQueue();
    return { flushed: 0, remaining: Object.keys(q).length, online: false };
  }

  isDraining = true;
  try {
    const settings = await getSettings();
    const preferredPort = portOverride ?? settings.port;
    const queue = await getPendingQueue();
    const keys = Object.keys(queue);
    if (keys.length === 0) {
      await updateBadgeForPendingCount(0);
      return { flushed: 0, remaining: 0, online: true, port: preferredPort };
    }

    const alive = await ensureActiveDesktopPort(preferredPort, portOverride === undefined);
    if (!alive) {
      return { flushed: 0, remaining: keys.length, online: false, port: preferredPort };
    }

    let flushed = 0;
    let authRequired = false;
    for (const key of keys) {
      const res = await inSyncOrder([key], async () => {
        // 等待期间该条可能已经更新或送达，不能把旧快照覆盖回桌面端。
        const item = (await getPendingQueue())[key];
        if (!item) return;
        if (!('payload' in item)) {
          const headers = buildDesktopHeaders(settings.authToken);
          let response: Response;
          try {
            response = await sendStar(alive.port, headers, item.remoteId, item.starred);
          } catch {
            return { ok: false, authRequired: false };
          }
          // 桌面端已删除的会话不应由星标重试重新创建，也不能阻塞其他会话。
          if (response.ok || response.status === 404) {
            await inSyncOrder(['cache'], () => removePendingSync(key));
            return response.ok ? { ok: true } : undefined;
          }
          return { ok: false, authRequired: response.status === 401 };
        }
        const hydrated = await hydratePayloadImages({
          ...item.payload,
          sourceKind: item.payload.sourceKind || 'web_dom',
        });
        const result = await postUpsertToDesktop(hydrated, alive.port, settings.authToken);
        if (result.ok) await saveSynced(hydrated, result.id);
        return result;
      });
      if (!res) continue;
      if (res.ok) {
        flushed++;
      } else {
        if (res.authRequired) {
          authRequired = true;
        }
        // Desktop likely went down or rejected token; stop immediately and retry later
        break;
      }
    }

    const after = await getPendingQueue();
    const remaining = Object.keys(after).length;
    await updateBadgeForPendingCount(remaining);
    return { flushed, remaining, online: true, authRequired, port: alive.port };
  } finally {
    isDraining = false;
  }
}

type DesktopRunnerResult<T> =
  | { ok: true; data: T }
  | { ok: false; unauthorized?: boolean };

type DesktopFetchOutcome<T> =
  | { status: 'ok'; data: T; port: number }
  | { status: 'unauthorized'; port: number }
  | { status: 'offline' };

async function tryFetchOnDesktop<T>(
  runner: (
    port: number,
    headers: Record<string, string>
  ) => Promise<DesktopRunnerResult<T>>
): Promise<DesktopFetchOutcome<T>> {
  const settings = await getSettings();
  const headers = buildDesktopHeaders(settings.authToken);

  try {
    const first = await runner(settings.port, headers);
    if (first.ok) {
      return { status: 'ok', data: first.data, port: settings.port };
    }
    if (first.unauthorized) {
      return { status: 'unauthorized', port: settings.port };
    }
  } catch {
    // try dynamic discovery below
  }

  const discovered = await discoverDesktopPort(settings.port);
  if (discovered && discovered.port !== settings.port) {
    try {
      const second = await runner(discovered.port, headers);
      if (second.ok) {
        return { status: 'ok', data: second.data, port: discovered.port };
      }
      if (second.unauthorized) {
        return { status: 'unauthorized', port: discovered.port };
      }
    } catch {
      // fall through
    }
  }
  return { status: 'offline' };
}

async function handleSearchConversations(query: {
  q?: string;
  platform?: PlatformId | 'all';
  starred?: boolean;
  limit?: number;
  offset?: number;
}): Promise<SearchResponse> {
  const queue = await getPendingQueue();
  const pendingCount = Object.keys(queue).length;

  const params = new URLSearchParams();
  if (query.q && query.q.trim()) params.set('q', query.q.trim());
  if (query.platform && query.platform !== 'all') params.set('platform', query.platform);
  if (query.starred) params.set('starred', 'true');
  params.set('limit', String(query.limit ?? 50));
  params.set('offset', String(query.offset ?? 0));

  const remote = await tryFetchOnDesktop<{
    total: number;
    items: SearchResponse['items'];
    byPlatform?: Record<string, number>;
  }>(async (port, headers) => {
    const [searchResp, statsResp] = await Promise.all([
      fetchWithTimeout(`${apiBase(port)}/api/search?${params.toString()}`, { method: 'GET', headers }, 4500),
      fetchWithTimeout(`${apiBase(port)}/api/stats`, { method: 'GET', headers }, 3000).catch(() => null),
    ]);
    if (searchResp.status === 401 || statsResp?.status === 401) {
      return { ok: false, unauthorized: true };
    }
    if (!searchResp.ok) return { ok: false };
    const data = (await searchResp.json()) as { total?: number; items?: SearchResponse['items'] };
    let byPlatform: Record<string, number> | undefined;
    if (statsResp && statsResp.ok) {
      const statsData = (await statsResp.json()) as { stats?: { byPlatform?: Record<string, number> } };
      byPlatform = statsData.stats?.byPlatform;
    }
    return {
      ok: true,
      data: {
        total: data.total ?? (data.items?.length || 0),
        items: data.items || [],
        byPlatform,
      },
    };
  });

  if (remote.status === 'ok') {
    if (pendingCount > 0 && !isDraining) {
      void flushPendingQueue(remote.port);
    }
    return {
      online: true,
      authRequired: false,
      total: remote.data.total,
      items: remote.data.items,
      pendingCount,
      port: remote.port,
      byPlatform: remote.data.byPlatform,
    };
  }

  const local = await searchLocalSnapshots({
    q: query.q,
    platform: query.platform || 'all',
    starred: query.starred,
    limit: query.limit,
    offset: query.offset,
  });

  return {
    online: remote.status === 'unauthorized',
    authRequired: remote.status === 'unauthorized',
    port: remote.status === 'unauthorized' ? remote.port : undefined,
    total: local.total,
    items: local.items,
    pendingCount,
    byPlatform: local.byPlatform,
  };
}

function snapshotToConversationDetail(snap: LocalSnapshotRecord): ConversationDetail {
  return {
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
    messages: (snap.messages || []).map((m, idx) => ({
      seq: idx + 1,
      externalId: m.externalId,
      role: m.role,
      content: m.content,
      thinking: m.thinking,
      createdAt: m.createdAt,
      attachments: m.attachments?.map((a) => ({
        filename: a.filename,
        mimeType: a.mimeType,
        sourceUrl: a.sourceUrl,
        dataUrl: a.dataUrl,
      })),
    })),
  };
}

async function handleFetchLocalAttachmentDataUrl(id: string): Promise<FetchImageDataUrlResponse> {
  if (!id || typeof id !== 'string') {
    return { ok: false, error: ui('invalidAttachment') };
  }
  const remote = await tryFetchOnDesktop<{ dataUrl: string; mimeType: string }>(async (port, headers) => {
    const resp = await fetchWithTimeout(
      `${apiBase(port)}/api/attachments/${encodeURIComponent(id)}`,
      { method: 'GET', headers },
      8000
    );
    if (resp.status === 401) return { ok: false, unauthorized: true };
    if (!resp.ok) return { ok: false };
    const buf = await resp.arrayBuffer();
    if (buf.byteLength === 0 || buf.byteLength > MAX_IMAGE_BYTES) return { ok: false };
    const rawHeaderMime = (resp.headers.get('content-type') || '').split(';')[0].trim().toLowerCase();
    const mimeType =
      rawHeaderMime && rawHeaderMime !== 'application/octet-stream'
        ? rawHeaderMime
        : detectImageMimeFromBytes(new Uint8Array(buf)) || '';
    if (!mimeType.startsWith('image/') || mimeType === 'image/svg+xml') return { ok: false };
    return {
      ok: true,
      data: {
        mimeType,
        dataUrl: `data:${mimeType};base64,${arrayBufferToBase64(buf)}`,
      },
    };
  });
  if (remote.status === 'ok') {
    return { ok: true, dataUrl: remote.data.dataUrl, mimeType: remote.data.mimeType };
  }
  return { ok: false, error: remote.status === 'unauthorized' ? ui('pairFirst') : ui('attachmentFailed') };
}

async function handleGetConversationDetail(
  id: string,
  isLocalOnly?: boolean
): Promise<ConversationDetailResponse> {
  let authRequired = false;
  if (!isLocalOnly) {
    const remote = await tryFetchOnDesktop<ConversationDetail>(async (port, headers) => {
      const resp = await fetchWithTimeout(
        `${apiBase(port)}/api/conversations/${encodeURIComponent(id)}`,
        { method: 'GET', headers },
        5000
      );
      if (resp.status === 401) return { ok: false, unauthorized: true };
      if (!resp.ok) return { ok: false };
      const data = (await resp.json()) as { conversation?: ConversationDetail };
      return data.conversation ? { ok: true, data: data.conversation } : { ok: false };
    });
    if (remote.status === 'ok') {
      return {
        ok: true,
        online: true,
        apiBase: apiBase(remote.port),
        conversation: remote.data,
      };
    }
    if (remote.status === 'unauthorized') {
      authRequired = true;
    }
  }

  const snap = await findLocalSnapshotById(id);
  if (snap) {
    return {
      ok: true,
      online: false,
      authRequired,
      conversation: snapshotToConversationDetail(snap),
    };
  }
  return {
    ok: false,
    online: authRequired,
    authRequired,
    error: authRequired ? ui('pairRead') : ui('detailMissing'),
  };
}

function sendStar(port: number, headers: Record<string, string>, id: string, starred?: boolean) {
  const url = `${apiBase(port)}/api/conversations/${encodeURIComponent(id)}`;
  if (starred === undefined) return fetchWithTimeout(url + '/star', { method: 'POST', headers }, 4500);
  return fetchWithTimeout(url, {
    method: 'PATCH',
    headers: { ...headers, 'Content-Type': 'application/json' },
    body: JSON.stringify({ starred }),
  }, 4500);
}

async function handleToggleConversationStar(
  id: string,
  isLocalOnly?: boolean,
  key?: string
): Promise<ToggleStarResponse> {
  let authRequired = false;
  if (!isLocalOnly) {
    const item = key ? (await getPendingQueue())[key] : undefined;
    const desired = item && !('payload' in item) ? !item.starred : undefined;
    const remote = await tryFetchOnDesktop<boolean>(async (port, headers) => {
      const resp = await sendStar(port, headers, id, desired);
      if (resp.status === 401) return { ok: false, unauthorized: true };
      if (!resp.ok) return { ok: false };
      const data = (await resp.json()) as { starred?: boolean; conversation?: { starred?: boolean } };
      const starred = data.starred ?? data.conversation?.starred;
      return typeof starred === 'boolean' ? { ok: true, data: starred } : { ok: false };
    });
    if (remote.status === 'ok') {
      await inSyncOrder(['cache'], async () => {
        const stored = await setLocalSnapshotStar(id, remote.data);
        if (stored) await updatePendingSyncStar(stored.id, remote.data);
      });
      return { ok: true, online: true, starred: remote.data };
    }
    if (remote.status === 'unauthorized') {
      authRequired = true;
    }
  }

  const localRes = await inSyncOrder(['cache'], () => toggleLocalSnapshotStar(id));
  if (localRes.ok) {
    await updateBadgeForPendingCount(Object.keys(await getPendingQueue()).length);
    return { ok: true, online: false, authRequired, starred: localRes.starred };
  }
  return {
    ok: false,
    online: authRequired,
    authRequired,
    error: authRequired ? ui('pairStar') : ui('starFailed'),
  };
}

async function handleGetContinuationPrompt(
  id: string,
  isLocalOnly?: boolean
): Promise<{ ok: boolean; prompt?: string; authRequired?: boolean; error?: string }> {
  let authRequired = false;
  if (!isLocalOnly) {
    const remote = await tryFetchOnDesktop<string>(async (port, headers) => {
      const resp = await fetchWithTimeout(
        `${apiBase(port)}/api/conversations/${encodeURIComponent(id)}/continue-prompt`,
        { method: 'GET', headers },
        5000
      );
      if (resp.status === 401) return { ok: false, unauthorized: true };
      if (!resp.ok) return { ok: false };
      const data = (await resp.json()) as { prompt?: string };
      return data.prompt ? { ok: true, data: data.prompt } : { ok: false };
    });
    if (remote.status === 'ok') {
      return { ok: true, prompt: remote.data };
    }
    if (remote.status === 'unauthorized') {
      authRequired = true;
    }
  }

  const snap = await findLocalSnapshotById(id);
  if (snap) {
    return { ok: true, prompt: buildContinuationPromptFromConversation(snap), authRequired };
  }
  return {
    ok: false,
    authRequired,
    error: authRequired ? ui('desktopPairRequired') : ui('draftUnavailable'),
  };
}

async function handleGetLatestContinuationPrompt(
  excludeExternalId?: string
): Promise<{ ok: boolean; prompt?: string; title?: string; error?: string }> {
  const remote = await tryFetchOnDesktop<{ prompt: string; title: string }>(async (port, headers) => {
    const resp = await fetchWithTimeout(
      `${apiBase(port)}/api/search?limit=5`,
      { method: 'GET', headers },
      3500
    );
    if (resp.status === 401) return { ok: false, unauthorized: true };
    if (!resp.ok) return { ok: false };
    const data = (await resp.json()) as { items?: SearchResponse['items'] };
    const list = data.items || [];
    const target =
      list.find((it) => (!excludeExternalId || it.externalId !== excludeExternalId) && it.messageCount > 0) ||
      list[0];
    if (!target) return { ok: false };
    const pResp = await fetchWithTimeout(
      `${apiBase(port)}/api/conversations/${encodeURIComponent(target.id)}/continue-prompt`,
      { method: 'GET', headers },
      5000
    );
    if (pResp.status === 401) return { ok: false, unauthorized: true };
    if (!pResp.ok) return { ok: false };
    const pData = (await pResp.json()) as { prompt?: string };
    if (!pData.prompt) return { ok: false };
    return { ok: true, data: { prompt: pData.prompt, title: target.title } };
  });

  if (remote.status === 'ok') {
    return { ok: true, prompt: remote.data.prompt, title: remote.data.title };
  }

  const snap = await getLatestLocalSnapshot(excludeExternalId);
  if (snap) {
    return {
      ok: true,
      prompt: buildContinuationPromptFromConversation(snap),
      title: snap.title,
    };
  }
  return { ok: false, error: ui('noRecentChat') };
}

async function handleGetConversationMarkdown(
  id: string,
  isLocalOnly?: boolean
): Promise<{ ok: boolean; markdown?: string; title?: string; authRequired?: boolean; error?: string }> {
  let authRequired = false;
  if (!isLocalOnly) {
    const remote = await tryFetchOnDesktop<{ markdown: string; title?: string }>(async (port, headers) => {
      const resp = await fetchWithTimeout(
        `${apiBase(port)}/api/conversations/${encodeURIComponent(id)}/markdown`,
        { method: 'GET', headers },
        5000
      );
      if (resp.status === 401) return { ok: false, unauthorized: true };
      if (!resp.ok) return { ok: false };
      const markdown = await resp.text();
      const disp = resp.headers.get('content-disposition') || '';
      const titleMatch = /filename="([^"]+)"/i.exec(disp);
      const title = titleMatch ? decodeURIComponent(titleMatch[1]).replace(/\.md$/i, '') : undefined;
      return { ok: true, data: { markdown, title } };
    });
    if (remote.status === 'ok') {
      return { ok: true, markdown: remote.data.markdown, title: remote.data.title };
    }
    if (remote.status === 'unauthorized') {
      authRequired = true;
    }
  }

  const snap = await findLocalSnapshotById(id);
  if (snap) {
    return {
      ok: true,
      markdown: buildMarkdownFromConversation(snap),
      title: snap.title,
      authRequired,
    };
  }
  return {
    ok: false,
    authRequired,
    error: authRequired ? ui('desktopPairRequired') : ui('markdownMissing'),
  };
}

async function getActiveTab(): Promise<chrome.tabs.Tab | null> {
  const tabs = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
  return tabs[0] || null;
}

async function sendToActiveTab<T>(message: ContentRequest): Promise<T | null> {
  const tab = await getActiveTab();
  if (!tab?.id) return null;
  try {
    return (await chrome.tabs.sendMessage(tab.id, message)) as T;
  } catch {
    return null;
  }
}

async function handleOpenSidePanel(senderTab?: chrome.tabs.Tab): Promise<{ ok: boolean; error?: string }> {
  try {
    const targetWindowId = senderTab?.windowId ?? (await getActiveTab())?.windowId;
    if (chrome.sidePanel && typeof chrome.sidePanel.open === 'function' && targetWindowId !== undefined) {
      await chrome.sidePanel.open({ windowId: targetWindowId });
      return { ok: true };
    }
    return { ok: false, error: ui('noPanelApi') };
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : ui('panelFailed') };
  }
}

async function handleTogglePlatformPause(
  platform: PlatformId,
  paused?: boolean
) {
  const current = await getSettings();
  const nextPaused = paused !== undefined ? paused : !Boolean(current.pausedPlatforms?.[platform]);
  const nextMap = { ...(current.pausedPlatforms || {}) };
  if (nextPaused) {
    nextMap[platform] = true;
  } else {
    delete nextMap[platform];
  }
  return updateSettings({ pausedPlatforms: nextMap });
}

// ============================================================================
// Chrome Extension Lifecycle & Event Listeners
// ============================================================================

chrome.runtime.onInstalled.addListener(() => {
  chrome.alarms.create(DRAIN_ALARM_NAME, { periodInMinutes: 1 });
  try {
    chrome.contextMenus.removeAll(() => {
      chrome.contextMenus.create({
        id: CONTEXT_MENU_OPEN_PANEL,
        title: ui('contextMenu'),
        contexts: ['page', 'action'],
      });
    });
  } catch {
    // ignore if contextMenus unavailable
  }
  void getPendingQueue().then((q) => updateBadgeForPendingCount(Object.keys(q).length));
});

chrome.runtime.onStartup.addListener(() => {
  chrome.alarms.create(DRAIN_ALARM_NAME, { periodInMinutes: 1 });
  void flushPendingQueue();
});

chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === DRAIN_ALARM_NAME) {
    void flushPendingQueue();
  }
});

chrome.contextMenus?.onClicked.addListener((info, tab) => {
  if (info.menuItemId === CONTEXT_MENU_OPEN_PANEL) {
    void handleOpenSidePanel(tab);
  }
});

async function receiveHandoff(tabId: number, port: number, id: string, landing: string): Promise<void> {
  const settings = await getSettings();
  if (port !== settings.port || !settings.authToken) return;
  async function exchange(action: string, options: Record<string, string> = {}) {
    const response = await fetchWithTimeout(`${apiBase(port)}/api/handoff`, {
      method: 'POST',
      headers: buildDesktopHeaders(settings.authToken, { 'Content-Type': 'application/json' }),
      redirect: 'error',
      cache: 'no-store',
      body: JSON.stringify({ id, action, ...options }),
    });
    if (!response.ok) throw new Error('Handoff expired');
    return response.json() as Promise<{ target: PlatformId; url: string; text: string }>;
  }

  const { target, url } = await exchange('prepare');
  const destination = new URL(url);
  let status = 'missing';
  try {
    if (destination.protocol !== 'https:' || (await chrome.tabs.get(tabId)).url !== landing) {
      status = 'wrongPage';
      return;
    }
    await chrome.tabs.update(tabId, { url });
    // 只等新打开的标签加载；先确认页面与空输入框，再从本机领取一次正文。
    const message = { type: 'WEB_HANDOFF', target, origin: destination.origin } as const;
    let readyURL = '';
    let readySince = 0;
    for (let i = 0; i < 75; i++) {
      await new Promise((resolve) => setTimeout(resolve, 400));
      const current = (await chrome.tabs.get(tabId)).url;
      if (!current || current === landing) continue;
      if (new URL(current).origin !== destination.origin) {
        status = 'wrongPage';
        break;
      }
      const state = await chrome.tabs.sendMessage(tabId, message).catch(() => 'missing');
      if (!state || state === 'missing') {
        readyURL = '';
        continue;
      }
      if (state !== 'ready') {
        status = state === 'occupied' || state === 'wrongPage' ? state : 'rejected';
        break;
      }
      // 等首屏重定向和编辑器初始化完成。确认仍为空白新对话后才领取正文。
      if (readyURL !== current) {
        readyURL = current;
        readySince = Date.now();
        continue;
      }
      if (Date.now() - readySince < 1600) continue;
      const claim = await exchange('take', { target });
      status = 'rejected';
      if (claim.target !== target || !claim.text) break;
      const after = await chrome.tabs.sendMessage(tabId, { ...message, text: claim.text });
      if (typeof after === 'string' && ['filled', 'occupied', 'wrongPage', 'truncated', 'missing'].includes(after)) status = after;
      break;
    }
  } finally {
    await exchange('finish', { status });
  }
}

chrome.tabs.onUpdated.addListener((tabId, changeInfo, tab) => {
  if (changeInfo.status === 'complete' && tab.url) {
    const handoff = /^http:\/\/127\.0\.0\.1:(\d{1,5})\/handoff#([a-f0-9-]{36})$/.exec(tab.url);
    if (handoff) {
      void receiveHandoff(tabId, Number(handoff[1]), handoff[2], tab.url).catch(() => {
        // 原标签已关闭或配对已失效，桌面端会回收过期交接。
      });
    }
  }
  if (changeInfo.url) {
    chrome.tabs
      .sendMessage(tabId, { type: 'URL_CHANGED', url: changeInfo.url } as ContentRequest)
      .catch(() => {
        // content script not injected on this tab
      });
  }
});

chrome.runtime.onMessage.addListener(
  (
    message: BackgroundRequest,
    sender: chrome.runtime.MessageSender,
    sendResponse: (response: unknown) => void
  ) => {
    // 扩展页也可能在标签页内打开，特权操作仅信任本扩展的两个入口。
    const isPanel = sender.id === chrome.runtime.id &&
      (sender.url === chrome.runtime.getURL('panel.html') || sender.url === chrome.runtime.getURL('popup.html'));
    const handle = async (): Promise<unknown> => {
      switch (message.type) {
        case 'SYNC_CONVERSATION':
          return handleSyncConversation(message.payload);

        case 'FETCH_IMAGE_DATA_URL':
          return fetchImageAsDataUrl(message.url);

        case 'FETCH_ATTACHMENT_DATA_URL':
          if (!isPanel) {
            return { ok: false, error: ui('attachmentAccess') };
          }
          return handleFetchLocalAttachmentDataUrl(message.id);

        case 'HEALTH_CHECK':
          return checkDesktopHealth(message.portOverride);

        case 'PAIR_WITH_CODE':
          if (!isPanel) {
            return { ok: false, error: ui('pairAccess') };
          }
          return handlePairWithCode(message.code);

        case 'CLEAR_AUTH_TOKEN':
          if (!isPanel) {
            return { ok: false, error: ui('unpairAccess') };
          }
          return updateSettings({ authToken: '' });

        case 'SEARCH_CONVERSATIONS':
          return handleSearchConversations(message.query);

        case 'GET_CONVERSATION_DETAIL':
          return handleGetConversationDetail(message.id, message.isLocalOnly);

        case 'TOGGLE_CONVERSATION_STAR': {
          const snap = await findLocalSnapshotById(message.id);
          return inSyncOrder([snap?.id || message.id], () => handleToggleConversationStar(message.id, message.isLocalOnly, snap?.id));
        }

        case 'GET_CONTINUATION_PROMPT':
          return handleGetContinuationPrompt(message.id, message.isLocalOnly);

        case 'GET_LATEST_CONTINUATION_PROMPT':
          return handleGetLatestContinuationPrompt(message.excludeExternalId);

        case 'GET_CONVERSATION_MARKDOWN':
          return handleGetConversationMarkdown(message.id, message.isLocalOnly);

        case 'INSERT_TEXT_TO_ACTIVE_TAB': {
          const res = await sendToActiveTab<InsertTextResponse>({
            type: 'INSERT_TEXT_TO_INPUT',
            text: message.text,
          });
          return res || ({ ok: false, inserted: false, error: ui('unsupportedPage') } as InsertTextResponse);
        }

        case 'GET_SETTINGS': {
          const settings = await getSettings();
          return !isPanel ? { ...settings, authToken: undefined } : settings;
        }

        case 'UPDATE_SETTINGS': {
          // Content scripts from web pages cannot mutate authToken or desktop port
          const safePatch = !isPanel
            ? {
                ...(message.patch.autoSync !== undefined ? { autoSync: message.patch.autoSync } : {}),
                ...(message.patch.showFloatingPill !== undefined
                  ? { showFloatingPill: message.patch.showFloatingPill }
                  : {}),
                ...(message.patch.theme !== undefined ? { theme: message.patch.theme } : {}),
                ...(message.patch.pausedPlatforms !== undefined
                  ? { pausedPlatforms: message.patch.pausedPlatforms }
                  : {}),
              }
            : message.patch;
          const updated = await updateSettings(safePatch);
          // Notify active tab if floating pill visibility changed
          if (safePatch.showFloatingPill !== undefined) {
            void sendToActiveTab({
              type: 'SET_PILL_VISIBLE',
              visible: safePatch.showFloatingPill,
            });
          }
          return !isPanel ? { ...updated, authToken: undefined } : updated;
        }

        case 'TOGGLE_PLATFORM_PAUSE': {
          const updated = await handleTogglePlatformPause(message.platform, message.paused);
          return !isPanel ? { ...updated, authToken: undefined } : updated;
        }

        case 'FLUSH_QUEUE':
          return flushPendingQueue();

        case 'OPEN_SIDE_PANEL':
          return handleOpenSidePanel(sender.tab);

        case 'GET_ACTIVE_TAB_STATUS': {
          const res = await sendToActiveTab<CurrentTabStatus>({ type: 'GET_TAB_STATUS' });
          return res || ({ supported: false, messageCount: 0, syncState: 'idle' } as CurrentTabStatus);
        }

        case 'TRIGGER_ACTIVE_TAB_ACTION': {
          if (message.action === 'SHOW_PILL') {
            await updateSettings({ showFloatingPill: true });
            return sendToActiveTab({ type: 'SET_PILL_VISIBLE', visible: true });
          }
          return sendToActiveTab({ type: message.action });
        }

        default:
          return { ok: false, error: 'Unknown message type' };
      }
    };

    handle()
      .then((res) => sendResponse(res))
      .catch((err) =>
        sendResponse({
          ok: false,
          error: err instanceof Error ? err.message : 'Background error',
        })
      );

    return true; // keep async message channel open
  }
);
