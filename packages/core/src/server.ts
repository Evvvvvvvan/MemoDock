import crypto from 'node:crypto';
import dns from 'node:dns';
import fs from 'node:fs';
import http from 'node:http';
import net, { type AddressInfo } from 'node:net';
import path from 'node:path';
import { pipeline } from 'node:stream/promises';
import { fileURLToPath, URL } from 'node:url';
import { StreamableHTTPServerTransport } from '@modelcontextprotocol/sdk/server/streamableHttp.js';
import {
  CollectorRoots,
  detectLocalAgents,
  isLocalAgentId,
  syncLocalAgents,
  syncLocalAgentsAsync,
} from './collectors.js';
import { ImportConflictError, MemoDockStore } from './db.js';
import { getEntitlements } from './entitlements.js';
import {
  buildContinuationPrompt,
  exportConversationMarkdown,
} from './exporter.js';
import { withExportZip } from './zip-export.js';
import { importBufferIntoStore } from './importers.js';
import {
  buildMcpConfig,
  installMcpConfig,
  isValidMcpClient,
  uninstallMcpConfig,
} from './mcp-config.js';
import { createMcpWithSync, runMcpSearch } from './mcp-server.js';
import { HttpRecall } from './http-recall.js';
import {
  AgentSyncSummary,
  AttachmentInput,
  AttachmentKindFilter,
  BatchAction,
  ImportFormatHint,
  LocalAgentId,
  McpTransportKind,
  MemoDockConfig,
  PLATFORM_META,
  PlatformId,
  RuntimeInfo,
  ServerUpdateEvent,
  UpdateConversationPatch,
  UpsertConversationInput,
} from './types.js';

const MAX_BODY_BYTES = 200 * 1024 * 1024; // 200MB for large exports & attachments
const MAX_REMOTE_IMAGE_BYTES = 10 * 1024 * 1024; // 10MB per downloaded image
const REMOTE_IMAGE_TIMEOUT_MS = 5000;
const MAX_REMOTE_REDIRECTS = 3;
const PAIRING_CODE_TTL_MS = 120_000;
const PAIRING_MAX_FAILURES = 5;
const SERVER_VERSION = '1.0.0';
const DEFAULT_PORT_START = 43127;
const DEFAULT_PORT_END = 43137;

class HttpError extends Error {
  public readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

function safeDecodeURIComponent(raw: string, fallback?: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    if (fallback !== undefined) return fallback;
    throw new HttpError(400, '无效的URL编码参数');
  }
}

function timingSafeEqualsStr(a: string, b: string): boolean {
  const bufA = Buffer.from(a, 'utf-8');
  const bufB = Buffer.from(b, 'utf-8');
  if (bufA.length !== bufB.length) return false;
  return crypto.timingSafeEqual(bufA, bufB);
}

const ALLOWED_HOST_RE = /^(?:127\.0\.0\.1|localhost|\[::1\])(?::\d{1,5})?$/i;

export function isAllowedHostHeader(host: string | undefined): boolean {
  if (!host || typeof host !== 'string') return false;
  return ALLOWED_HOST_RE.test(host.trim());
}

export function isAllowedOrigin(origin: string | undefined): boolean {
  if (!origin) return true; // Non-browser / local CLI / Electron main
  if (origin === 'file://' || origin.startsWith('file://')) return true;
  let parsed: URL;
  try {
    parsed = new URL(origin);
  } catch {
    return false;
  }
  if (
    parsed.protocol === 'chrome-extension:' ||
    parsed.protocol === 'edge-extension:' ||
    parsed.protocol === 'moz-extension:'
  ) {
    return parsed.hostname.length > 0;
  }
  if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
    return (
      parsed.hostname === '127.0.0.1' ||
      parsed.hostname === 'localhost' ||
      parsed.hostname === '[::1]'
    );
  }
  return false;
}

function hasBrowserContext(headers: http.IncomingHttpHeaders): boolean {
  // 同源读取和扩展后台请求可能不带 Origin。Node 的 fetch 也会单独发送 Sec-Fetch-Mode: cors。
  return headers.origin !== undefined || headers.referer !== undefined ||
    headers['sec-fetch-site'] !== undefined || headers['sec-fetch-dest'] !== undefined ||
    headers['sec-fetch-user'] !== undefined || headers['sec-ch-ua'] !== undefined ||
    (headers['sec-fetch-mode'] !== undefined && headers['sec-fetch-mode'] !== 'cors') ||
    /Mozilla\/|Chrome\/|Firefox\/|Safari\/|Electron\//i.test(headers['user-agent'] || '');
}

function parseIpv6Hextets(ip: string): number[] | null {
  let working = ip.toLowerCase();
  const lastColon = working.lastIndexOf(':');
  if (lastColon !== -1 && working.slice(lastColon + 1).includes('.')) {
    const v4Part = working.slice(lastColon + 1);
    if (!net.isIPv4(v4Part)) return null;
    const octets = v4Part.split('.').map(Number);
    const hi = ((octets[0] << 8) | octets[1]).toString(16);
    const lo = ((octets[2] << 8) | octets[3]).toString(16);
    working = `${working.slice(0, lastColon + 1)}${hi}:${lo}`;
  }

  const doubleColonParts = working.split('::');
  if (doubleColonParts.length > 2) return null;

  const parsePart = (part: string): number[] | null => {
    if (!part) return [];
    const groups = part.split(':');
    const out: number[] = [];
    for (const g of groups) {
      if (!/^[0-9a-f]{1,4}$/.test(g)) return null;
      out.push(parseInt(g, 16));
    }
    return out;
  };

  if (doubleColonParts.length === 1) {
    const groups = parsePart(doubleColonParts[0]);
    return groups && groups.length === 8 ? groups : null;
  }

  const left = parsePart(doubleColonParts[0]);
  const right = parsePart(doubleColonParts[1]);
  if (!left || !right) return null;
  const missing = 8 - left.length - right.length;
  if (missing < 1) return null;
  return [...left, ...Array<number>(missing).fill(0), ...right];
}

export function isPrivateOrReservedIp(rawIp: string): boolean {
  const ip = rawIp.trim().replace(/^\[|\]$/g, '').split('%')[0].toLowerCase();
  if (!ip) return true;

  if (net.isIPv4(ip)) {
    const parts = ip.split('.').map(Number);
    if (parts.length !== 4 || parts.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) {
      return true;
    }
    const [a, b, c] = parts;
    if (a === 0) return true; // 0.0.0.0/8
    if (a === 10) return true; // 10.0.0.0/8
    if (a === 100 && b >= 64 && b <= 127) return true; // 100.64.0.0/10 CGNAT
    if (a === 127) return true; // 127.0.0.0/8 loopback
    if (a === 169 && b === 254) return true; // 169.254.0.0/16 link-local / cloud metadata
    if (a === 172 && b >= 16 && b <= 31) return true; // 172.16.0.0/12
    if (a === 192 && b === 0 && (c === 0 || c === 2)) return true; // 192.0.0.0/24, 192.0.2.0/24
    if (a === 192 && b === 168) return true; // 192.168.0.0/16
    if (a === 198 && (b === 18 || b === 19)) return true; // 198.18.0.0/15
    if (a === 198 && b === 51 && c === 100) return true; // TEST-NET-2
    if (a === 203 && b === 0 && c === 113) return true; // TEST-NET-3
    if (a >= 224) return true; // multicast & reserved & broadcast
    return false;
  }

  if (net.isIPv6(ip)) {
    const h = parseIpv6Hextets(ip);
    if (!h) return true;

    // Fail-closed per IANA IPv6 Global Unicast allocation: only 2000::/3 is publicly routable.
    // Automatically blocks ::, ::1, ::ffff:0:0/96, ::ffff:0:0:0/96, 64:ff9b::/96, 100::/64, fc00::/7, fe80::/10, fec0::/10, ff00::/8.
    if ((h[0] & 0xe000) !== 0x2000) return true;

    // Block special-purpose ranges inside 2000::/3
    if (h[0] === 0x2001 && h[1] === 0x0db8) return true; // 2001:db8::/32 documentation
    if (h[0] === 0x2001 && h[1] === 0x0000) return true; // 2001::/32 Teredo tunneling
    if (h[0] === 0x2001 && (h[1] & 0xfff0) === 0x0010) return true; // 2001:10::/28 ORCHID
    if (h[0] === 0x2001 && (h[1] & 0xfff0) === 0x0020) return true; // 2001:20::/28 ORCHIDv2
    if (h[0] === 0x2002) {
      // 6to4 2002::/16 embedding IPv4 in h[1..2]
      const v4 = `${(h[1] >> 8) & 0xff}.${h[1] & 0xff}.${(h[2] >> 8) & 0xff}.${h[2] & 0xff}`;
      if (isPrivateOrReservedIp(v4)) return true;
    }
    return false;
  }

  return true;
}

export async function isSafePublicImageUrl(rawUrl: string): Promise<URL | null> {
  let parsed: URL;
  try {
    parsed = new URL(rawUrl);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
    return null;
  }
  if (parsed.username || parsed.password) {
    return null;
  }

  const host = parsed.hostname.replace(/^\[|\]$/g, '').replace(/\.+$/, '').toLowerCase();
  if (!host) return null;

  if (
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host.endsWith('.local') ||
    host.endsWith('.internal') ||
    host === 'metadata' ||
    host === 'metadata.google.internal'
  ) {
    return null;
  }

  if (net.isIP(host) !== 0) {
    return isPrivateOrReservedIp(host) ? null : parsed;
  }

  if (!host.includes('.')) {
    return null;
  }

  try {
    const records = await dns.promises.lookup(host, { all: true });
    if (!records || records.length === 0) return null;
    for (const rec of records) {
      if (isPrivateOrReservedIp(rec.address)) {
        return null;
      }
    }
    return parsed;
  } catch {
    return null;
  }
}

function sniffRasterImageMime(buf: Buffer): string | null {
  if (buf.length >= 8 && buf[0] === 0x89 && buf[1] === 0x50 && buf[2] === 0x4e && buf[3] === 0x47) {
    return 'image/png';
  }
  if (buf.length >= 3 && buf[0] === 0xff && buf[1] === 0xd8 && buf[2] === 0xff) {
    return 'image/jpeg';
  }
  if (buf.length >= 4 && buf[0] === 0x47 && buf[1] === 0x49 && buf[2] === 0x46 && buf[3] === 0x38) {
    return 'image/gif';
  }
  if (
    buf.length >= 12 &&
    buf[0] === 0x52 &&
    buf[1] === 0x49 &&
    buf[2] === 0x46 &&
    buf[3] === 0x46 &&
    buf[8] === 0x57 &&
    buf[9] === 0x45 &&
    buf[10] === 0x42 &&
    buf[11] === 0x50
  ) {
    return 'image/webp';
  }
  return null;
}

async function downloadRemoteImageSafe(
  rawUrl: string
): Promise<{ dataUrl: string; mimeType: string } | null> {
  let currentUrl = rawUrl;
  const deadline = Date.now() + REMOTE_IMAGE_TIMEOUT_MS;

  for (let hop = 0; hop <= MAX_REMOTE_REDIRECTS; hop++) {
    const safeUrl = await isSafePublicImageUrl(currentUrl);
    if (!safeUrl) return null;

    const remainingMs = deadline - Date.now();
    if (remainingMs <= 0) return null;

    let response: Response;
    try {
      response = await fetch(safeUrl.href, {
        method: 'GET',
        redirect: 'manual',
        signal: AbortSignal.timeout(remainingMs),
        headers: {
          Accept: 'image/*,*/*;q=0.5',
        },
      });
    } catch {
      return null;
    }

    if (response.status >= 300 && response.status < 400) {
      const location = response.headers.get('location');
      try {
        await response.body?.cancel();
      } catch {
        // ignore
      }
      if (!location || hop === MAX_REMOTE_REDIRECTS) return null;
      try {
        currentUrl = new URL(location, safeUrl).href;
      } catch {
        return null;
      }
      continue;
    }

    if (!response.ok) {
      try {
        await response.body?.cancel();
      } catch {
        // ignore
      }
      return null;
    }

    const rawContentType = (response.headers.get('content-type') || '').split(';')[0].trim().toLowerCase();
    const isDirectSafeImage = rawContentType.startsWith('image/') && rawContentType !== 'image/svg+xml';
    const allowMagicSniff = !rawContentType || rawContentType === 'application/octet-stream';
    if (!isDirectSafeImage && !allowMagicSniff) {
      try {
        await response.body?.cancel();
      } catch {
        // ignore
      }
      return null;
    }

    const contentLength = Number(response.headers.get('content-length') || 0);
    if (contentLength > MAX_REMOTE_IMAGE_BYTES) {
      try {
        await response.body?.cancel();
      } catch {
        // ignore
      }
      return null;
    }

    if (!response.body) return null;
    const reader = response.body.getReader();
    const chunks: Uint8Array[] = [];
    let total = 0;

    try {
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        if (!value) continue;
        total += value.byteLength;
        if (total > MAX_REMOTE_IMAGE_BYTES) {
          await reader.cancel();
          return null;
        }
        chunks.push(value);
      }
    } catch {
      return null;
    }

    if (total === 0) return null;
    const buf = Buffer.concat(chunks.map((c) => Buffer.from(c.buffer, c.byteOffset, c.byteLength)), total);
    let finalMime = rawContentType;
    if (!isDirectSafeImage) {
      const sniffed = sniffRasterImageMime(buf);
      if (!sniffed) return null;
      finalMime = sniffed;
    }
    return {
      mimeType: finalMime,
      dataUrl: `data:${finalMime};base64,${buf.toString('base64')}`,
    };
  }

  return null;
}

async function enrichPayloadRemoteImages(
  store: MemoDockStore,
  payload: UpsertConversationInput
): Promise<void> {
  if (!Array.isArray(payload.messages) || payload.messages.length === 0) return;

  const pendingByUrl = new Map<string, AttachmentInput[]>();
  for (const msg of payload.messages) {
    if (!Array.isArray(msg.attachments)) continue;
    for (const att of msg.attachments) {
      if (!att || att.dataUrl || !att.sourceUrl) continue;
      if (store.hasPersistedAttachmentForSourceUrl(payload.platform, payload.externalId, att.sourceUrl)) {
        continue;
      }
      const list = pendingByUrl.get(att.sourceUrl) || [];
      list.push(att);
      pendingByUrl.set(att.sourceUrl, list);
    }
  }

  const urls = Array.from(pendingByUrl.keys());
  if (urls.length === 0) return;

  const concurrency = Math.min(4, urls.length);
  let cursor = 0;
  const worker = async () => {
    while (cursor < urls.length) {
      const idx = cursor++;
      const url = urls[idx];
      const downloaded = await downloadRemoteImageSafe(url);
      if (!downloaded) continue;
      const targets = pendingByUrl.get(url) || [];
      for (const att of targets) {
        att.dataUrl = downloaded.dataUrl;
        if (!att.mimeType) {
          att.mimeType = downloaded.mimeType;
        }
      }
    }
  };
  await Promise.all(Array.from({ length: concurrency }, () => worker()));
}

function validateConfigPatch(body: Record<string, unknown>): Partial<MemoDockConfig> {
  const allowedTopKeys = new Set([
    'port',
    'autoSyncAgents',
    'syncIntervalSec',
    'requirePairingToken',
    'enabledAgents',
    'theme',
  ]);
  for (const key of Object.keys(body)) {
    if (!allowedTopKeys.has(key)) {
      throw new HttpError(400, `不允许的配置字段：${key}`);
    }
  }

  const patch: Partial<MemoDockConfig> = {};
  if (body.port !== undefined) {
    if (typeof body.port !== 'number' || !Number.isInteger(body.port) || body.port < 1024 || body.port > 65535) {
      throw new HttpError(400, 'port必须为1024~65535之间的整数');
    }
    patch.port = body.port;
  }
  if (body.autoSyncAgents !== undefined) {
    if (typeof body.autoSyncAgents !== 'boolean') {
      throw new HttpError(400, 'autoSyncAgents必须为布尔值');
    }
    patch.autoSyncAgents = body.autoSyncAgents;
  }
  if (body.requirePairingToken !== undefined) {
    if (typeof body.requirePairingToken !== 'boolean') {
      throw new HttpError(400, 'requirePairingToken必须为布尔值');
    }
    patch.requirePairingToken = body.requirePairingToken;
  }
  if (body.syncIntervalSec !== undefined) {
    if (
      typeof body.syncIntervalSec !== 'number' ||
      !Number.isInteger(body.syncIntervalSec) ||
      body.syncIntervalSec < 15 ||
      body.syncIntervalSec > 86400
    ) {
      throw new HttpError(400, 'syncIntervalSec必须为15~86400之间的整数');
    }
    patch.syncIntervalSec = body.syncIntervalSec;
  }
  if (body.theme !== undefined) {
    if (body.theme !== 'system' && body.theme !== 'light' && body.theme !== 'dark') {
      throw new HttpError(400, 'theme仅支持 system | light | dark');
    }
    patch.theme = body.theme;
  }
  if (body.enabledAgents !== undefined) {
    if (!body.enabledAgents || typeof body.enabledAgents !== 'object' || Array.isArray(body.enabledAgents)) {
      throw new HttpError(400, 'enabledAgents必须为对象');
    }
    const agentPatch: Record<string, boolean> = {};
    for (const [k, v] of Object.entries(body.enabledAgents as Record<string, unknown>)) {
      if (!isLocalAgentId(k)) {
        throw new HttpError(400, `非法的本地Agent配置键：${k}`);
      }
      if (typeof v !== 'boolean') {
        throw new HttpError(400, `enabledAgents.${k}必须为布尔值`);
      }
      agentPatch[k] = v;
    }
    patch.enabledAgents = agentPatch as MemoDockConfig['enabledAgents'];
  }

  return patch;
}

function resolveDefaultMcpEntryPath(explicitPath?: string): string {
  if (explicitPath) return explicitPath;
  const candidates: string[] = [];
  try {
    const selfDir = path.dirname(fileURLToPath(import.meta.url));
    candidates.push(path.resolve(selfDir, '..', '..', 'mcp', 'dist', 'index.js'));
  } catch {
    // import.meta.url may be unavailable in CJS bundles
  }
  candidates.push(
    path.resolve(process.cwd(), 'packages', 'mcp', 'dist', 'index.js'),
    path.resolve(process.cwd(), '..', 'mcp', 'dist', 'index.js')
  );
  for (const cand of candidates) {
    if (fs.existsSync(cand)) return cand;
  }
  return candidates[0];
}

function sendJson(res: http.ServerResponse, status: number, body: unknown): void {
  const payload = JSON.stringify(body);
  res.writeHead(status, {
    'Content-Type': 'application/json; charset=utf-8',
    'Content-Length': Buffer.byteLength(payload),
  });
  res.end(payload);
}

async function readBody(req: http.IncomingMessage): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let total = 0;
    req.on('data', (chunk: Buffer) => {
      total += chunk.length;
      if (total > MAX_BODY_BYTES) {
        reject(new HttpError(413, 'Request payload exceeds 200MB limit'));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => resolve(Buffer.concat(chunks)));
    req.on('error', reject);
  });
}

async function readJsonBody<T = Record<string, unknown>>(req: http.IncomingMessage): Promise<T> {
  const buf = await readBody(req);
  const raw = buf.toString('utf-8').trim();
  if (!raw) return {} as T;
  try {
    return JSON.parse(raw) as T;
  } catch (err) {
    throw new HttpError(400, `无效的JSON请求体：${err instanceof Error ? err.message : String(err)}`);
  }
}

export interface ServerHandle {
  server: http.Server;
  readonly port: number;
  readonly runtimePath: string;
  readonly authToken: string;
  ready: Promise<number>;
  close: () => Promise<void>;
  triggerAgentSync: (only?: LocalAgentId[]) => AgentSyncSummary;
  triggerAgentSyncAsync: (only?: LocalAgentId[]) => Promise<AgentSyncSummary>;
  resetAutoSyncTimer: () => void;
  getLastSync: () => AgentSyncSummary | null;
}

export function createMemoDockServer(
  store: MemoDockStore,
  options?: {
    port?: number;
    mcpEntryPath?: string;
    maxPort?: number;
    homeDir?: string;
    roots?: CollectorRoots;
  }
): ServerHandle {
  const requestedPort = options?.port ?? store.getConfig().port ?? DEFAULT_PORT_START;
  const maxRetryPort =
    requestedPort === 0
      ? 0
      : options?.maxPort !== undefined
        ? Math.max(options.maxPort, requestedPort)
        : requestedPort >= DEFAULT_PORT_START && requestedPort <= DEFAULT_PORT_END
          ? DEFAULT_PORT_END
          : requestedPort + (DEFAULT_PORT_END - DEFAULT_PORT_START);

  const authToken = store.getAuthToken();
  let activePairing: { code: string; expiresAt: number; used: boolean; failures: number } | null = null;

  let activePort = requestedPort;
  let isListening = false;
  let lastSync: AgentSyncSummary | null = null;
  let syncTimer: NodeJS.Timeout | null = null;
  let inFlightFullSync: Promise<AgentSyncSummary> | null = null;
  const pendingSyncs = new Map<Promise<AgentSyncSummary>, LocalAgentId[] | undefined>();
  let closing: Promise<void> | undefined;
  const runtimePath = path.join(store.dataDir, 'runtime.json');
  let runtimeWritten = false;

  // SSE connected clients & heartbeat
  const sseClients = new Set<http.ServerResponse>();
  const sseHeartbeat = setInterval(() => {
    for (const client of sseClients) {
      if (client.writableEnded || client.destroyed) {
        sseClients.delete(client);
        continue;
      }
      try {
        client.write(': ping\n\n');
      } catch {
        sseClients.delete(client);
      }
    }
  }, 25000);
  sseHeartbeat.unref();

  const broadcastEvent = (event: Omit<ServerUpdateEvent, 'timestamp'>) => {
    if (sseClients.size === 0) return;
    const payload: ServerUpdateEvent = {
      ...event,
      timestamp: new Date().toISOString(),
    };
    const chunk = `event: update\ndata: ${JSON.stringify(payload)}\n\n`;
    for (const client of sseClients) {
      if (client.writableEnded || client.destroyed) {
        sseClients.delete(client);
        continue;
      }
      try {
        client.write(chunk);
      } catch {
        sseClients.delete(client);
      }
    }
  };

  const recall = new HttpRecall(store, (callerId) => broadcastEvent({ type: 'recall_recorded', callerId }));

  const extractRequestToken = (req: http.IncomingMessage, urlObj: URL, allowQueryToken: boolean): string => {
    const headerTok = req.headers['x-memodock-token'];
    if (typeof headerTok === 'string' && headerTok.trim()) {
      return headerTok.trim();
    }
    const authHeader = req.headers.authorization;
    if (typeof authHeader === 'string' && authHeader.toLowerCase().startsWith('bearer ')) {
      return authHeader.slice(7).trim();
    }
    if (allowQueryToken) {
      const qTok = urlObj.searchParams.get('token');
      if (qTok && qTok.trim()) return qTok.trim();
    }
    return '';
  };

  const isRequestAuthenticated = (req: http.IncomingMessage, urlObj: URL, allowQueryToken = false): boolean => {
    const supplied = extractRequestToken(req, urlObj, allowQueryToken);
    if (!supplied) return false;
    return timingSafeEqualsStr(supplied, authToken);
  };

  const writeRuntimeFile = (boundPort: number) => {
    const runtime: RuntimeInfo = {
      port: boundPort,
      pid: process.pid,
      startedAt: new Date().toISOString(),
      version: SERVER_VERSION,
      dataDir: store.dataDir,
    };
    try {
      fs.mkdirSync(store.dataDir, { recursive: true });
      fs.writeFileSync(runtimePath, JSON.stringify(runtime, null, 2), 'utf-8');
      runtimeWritten = true;
    } catch {
      // ignore non-fatal runtime file write issues
    }
  };

  const cleanupRuntimeFile = () => {
    if (!runtimeWritten) return;
    runtimeWritten = false;
    try {
      if (!fs.existsSync(runtimePath)) return;
      const raw = fs.readFileSync(runtimePath, 'utf-8');
      const parsed = JSON.parse(raw) as Partial<RuntimeInfo>;
      if (parsed.pid === process.pid && parsed.port === activePort) {
        fs.unlinkSync(runtimePath);
      }
    } catch {
      // if unparseable or already removed, ignore safely
    }
  };

  const triggerAgentSync = (only?: LocalAgentId[]): AgentSyncSummary => {
    if (closing) throw new HttpError(503, '服务正在关闭，无法开始同步');
    const summary = syncLocalAgents(store, {
      roots: options?.roots,
      only,
    });
    lastSync = summary;
    broadcastEvent({
      type: 'sync_completed',
      totalSynced: summary.totalSynced,
      ...(only && only.length === 1 ? { agent: only[0] } : {}),
    });
    return summary;
  };

  const triggerAgentSyncAsync = async (only?: LocalAgentId[], rescan = false): Promise<AgentSyncSummary> => {
    if (closing) throw new HttpError(503, '服务正在关闭，无法开始同步');
    const isFull = !only || only.length === 0;
    if (isFull && inFlightFullSync) {
      return inFlightFullSync;
    }
    // 重扫和定时同步不能用两份不同的文件清单覆盖同一来源，互不相交的来源可以并行。
    const conflicts = [...pendingSyncs].filter(([, active]) =>
      isFull || !active?.length || only?.some(agent => active.includes(agent))
    ).map(([running]) => running);
    const sync = () => syncLocalAgentsAsync(store, {
      roots: options?.roots,
      only,
      rescan,
    });
    const runPromise = (conflicts.length ? Promise.allSettled(conflicts).then(sync) : sync()).then((summary) => {
      lastSync = summary;
      broadcastEvent({
        type: 'sync_completed',
        totalSynced: summary.totalSynced,
        ...(only && only.length === 1 ? { agent: only[0] } : {}),
      });
      return summary;
    });

    pendingSyncs.set(runPromise, only);
    if (isFull) inFlightFullSync = runPromise;
    try {
      return await runPromise;
    } finally {
      pendingSyncs.delete(runPromise);
      if (isFull) inFlightFullSync = null;
    }
  };

  const resetAutoSyncTimer = (notify = false) => {
    if (closing) return;
    if (syncTimer) {
      clearInterval(syncTimer);
      syncTimer = null;
    }
    const cfg = store.getConfig();
    if (cfg.autoSyncAgents) {
      const ms = Math.max(cfg.syncIntervalSec || 60, 15) * 1000;
      syncTimer = setInterval(() => {
        void triggerAgentSyncAsync().catch(() => {
          // keep daemon resilient
        });
      }, ms);
      syncTimer.unref();
    }
    if (notify) {
      broadcastEvent({ type: 'config_changed' });
    }
  };

  const server = http.createServer(async (req, res) => {
    // 1. Strict DNS Rebinding protection via Host header check on ALL routes
    if (!isAllowedHostHeader(req.headers.host)) {
      sendJson(res, 403, { error: 'Forbidden host' });
      return;
    }

    // 2. Strict Origin allowlist check
    const origin = req.headers.origin;
    if (!isAllowedOrigin(origin)) {
      sendJson(res, 403, { error: 'Forbidden origin' });
      return;
    }
    if (origin) {
      res.setHeader('Access-Control-Allow-Origin', origin);
      res.setHeader('Vary', 'Origin');
    }
    res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PATCH, DELETE, OPTIONS');
    res.setHeader(
      'Access-Control-Allow-Headers',
      'Content-Type, X-MemoDock-Filename, X-MemoDock-Format, X-MemoDock-Token, Authorization, Mcp-Session-Id, Accept'
    );

    if (req.method === 'OPTIONS') {
      res.writeHead(204);
      res.end();
      return;
    }

    const urlObj = new URL(req.url || '/', `http://127.0.0.1:${activePort || DEFAULT_PORT_START}`);
    const pathname = urlObj.pathname;

    try {
      const pairingRequired = hasBrowserContext(req.headers) || Boolean(store.getConfig().requirePairingToken);
      // 3. Public health & auth routes (no conversation data exposed)
      if (req.method === 'GET' && pathname === '/api/health') {
        sendJson(res, 200, {
          ok: true,
          app: 'MemoDock',
          version: SERVER_VERSION,
          port: activePort,
          dataDir: !pairingRequired || isRequestAuthenticated(req, urlObj) ? store.dataDir : undefined,
          pairingRequired,
        });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/auth/status') {
        const hasActive = Boolean(activePairing && !activePairing.used && Date.now() < activePairing.expiresAt);
        sendJson(res, 200, {
          pairingRequired,
          authenticated: isRequestAuthenticated(req, urlObj, false),
          hasActivePairingCode: hasActive,
          pairingCodeExpiresAt: hasActive && activePairing ? new Date(activePairing.expiresAt).toISOString() : null,
        });
        return;
      }

      if (req.method === 'POST' && pathname === '/api/auth/pairing-code') {
        // Strictly requires valid local auth token (Desktop / authorized local caller only)
        if (!isRequestAuthenticated(req, urlObj, false)) {
          sendJson(res, 401, { error: 'Unauthorized: valid X-MemoDock-Token required' });
          return;
        }
        const code = String(crypto.randomInt(100000, 1000000));
        const expiresAt = Date.now() + PAIRING_CODE_TTL_MS;
        activePairing = { code, expiresAt, used: false, failures: 0 };
        sendJson(res, 200, {
          code,
          expiresAt: new Date(expiresAt).toISOString(),
          ttlSec: Math.round(PAIRING_CODE_TTL_MS / 1000),
        });
        return;
      }

      if (req.method === 'POST' && pathname === '/api/auth/pair') {
        const body = await readJsonBody<{ code?: unknown }>(req);
        const submitted = typeof body.code === 'string' ? body.code.trim() : String(body.code ?? '').trim();
        if (
          !activePairing ||
          activePairing.used ||
          Date.now() >= activePairing.expiresAt ||
          !/^\d{6}$/.test(submitted)
        ) {
          sendJson(res, 401, { error: '配对码无效或已过期' });
          return;
        }
        if (!timingSafeEqualsStr(submitted, activePairing.code)) {
          activePairing.failures += 1;
          if (activePairing.failures >= PAIRING_MAX_FAILURES) {
            activePairing = null;
          }
          sendJson(res, 401, { error: '配对码无效或已过期' });
          return;
        }
        activePairing.used = true;
        sendJson(res, 200, { ok: true, token: authToken });
        return;
      }

      // 4. 业务API与HTTP MCP共用配对鉴权，仅SSE允许查询参数传递令牌。
      if (pairingRequired) {
        const allowQueryToken = pathname === '/api/events';
        if (!isRequestAuthenticated(req, urlObj, allowQueryToken)) {
          sendJson(res, 401, {
            error: 'Pairing token required',
            pairingRequired: true,
          });
          return;
        }
      }

      // 5. 本地HTTP MCP入口 /mcp 和 /mcp/:clientId
      const mcpMatch = /^\/mcp(?:\/([^/]+))?\/?$/.exec(pathname);
      if (mcpMatch) {
        if (req.method !== 'POST' && req.method !== 'GET' && req.method !== 'DELETE') {
          sendJson(res, 405, { error: 'Method not allowed' });
          return;
        }
        const rawClientId = mcpMatch[1] ? safeDecodeURIComponent(mcpMatch[1], 'http-mcp') : 'http-mcp';
        const callerId = rawClientId.replace(/[^a-zA-Z0-9._-]/g, '').slice(0, 64) || 'http-mcp';

        // Ensure standard JSON-RPC callers that omit text/event-stream in Accept still work smoothly
        const currentAccept = String(req.headers.accept || '');
        if (
          req.method === 'POST' &&
          (!currentAccept.includes('application/json') || !currentAccept.includes('text/event-stream'))
        ) {
          req.headers.accept = 'application/json, text/event-stream';
        }

        const mcpServer = createMcpWithSync(store, {
          callerId,
          recall: (request) => recall.execute(res, request),
        }, triggerAgentSyncAsync);
        const transport = new StreamableHTTPServerTransport({
          sessionIdGenerator: undefined,
          enableJsonResponse: true,
        });
        res.on('close', () => {
          transport.close().catch(() => {});
          mcpServer.close().catch(() => {});
        });
        await mcpServer.connect(transport);
        await transport.handleRequest(req, res);
        return;
      }

      // SSE real-time updates stream
      if (req.method === 'GET' && pathname === '/api/events') {
        res.writeHead(200, {
          'Content-Type': 'text/event-stream; charset=utf-8',
          'Cache-Control': 'no-cache, no-transform',
          Connection: 'keep-alive',
          'X-Accel-Buffering': 'no',
        });
        res.write('retry: 3000\n\n');
        res.write(
          `event: connected\ndata: ${JSON.stringify({ ok: true, timestamp: new Date().toISOString() })}\n\n`
        );
        sseClients.add(res);
        const detach = () => {
          sseClients.delete(res);
        };
        req.on('close', detach);
        res.on('close', detach);
        res.on('error', detach);
        return;
      }

      // Entitlements / plan model (all features unlocked free, decoupled for future accounts/billing)
      if (req.method === 'GET' && pathname === '/api/entitlements') {
        sendJson(res, 200, getEntitlements());
        return;
      }

      // Cross-session budgeted verbatim recall & activity audit
      if (req.method === 'POST' && pathname === '/api/recall') {
        const body = await readJsonBody<{
          query?: unknown;
          alternatives?: unknown;
          processId?: unknown;
          callerId?: unknown;
          platforms?: unknown;
          from?: unknown;
          to?: unknown;
          includeThinking?: unknown;
          globalBudget?: unknown;
          regionSoftBudget?: unknown;
          regionHardBudget?: unknown;
        }>(req);

        const query = typeof body.query === 'string' ? body.query : '';
        const alternatives = Array.isArray(body.alternatives)
          ? body.alternatives.map((a) => String(a ?? '').trim()).filter(Boolean)
          : undefined;
        const platforms = Array.isArray(body.platforms)
          ? body.platforms
              .map((p) => String(p ?? '').trim())
              .filter((p): p is PlatformId => p in PLATFORM_META)
          : undefined;

        const callerId =
          typeof body.callerId === 'string' && body.callerId.trim()
            ? body.callerId.trim().slice(0, 64)
            : 'desktop';

        const result = await recall.execute(res, {
          query,
          alternatives,
          processId: typeof body.processId === 'string' ? body.processId : undefined,
          callerId,
          platforms: platforms && platforms.length > 0 ? platforms : undefined,
          from: typeof body.from === 'string' && body.from.trim() ? body.from.trim() : undefined,
          to: typeof body.to === 'string' && body.to.trim() ? body.to.trim() : undefined,
          includeThinking: typeof body.includeThinking === 'boolean' ? body.includeThinking : true,
          globalBudget: typeof body.globalBudget === 'number' ? body.globalBudget : undefined,
          regionSoftBudget: typeof body.regionSoftBudget === 'number' ? body.regionSoftBudget : undefined,
          regionHardBudget: typeof body.regionHardBudget === 'number' ? body.regionHardBudget : undefined,
        });
        sendJson(res, 200, result);
        return;
      }

      if (req.method === 'GET' && pathname === '/api/recall/activity') {
        const limitParam = urlObj.searchParams.get('limit');
        const limit = limitParam ? Number(limitParam) : 50;
        sendJson(res, 200, { items: store.listRecallActivity(limit) });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/platforms') {
        sendJson(res, 200, { platforms: Object.values(PLATFORM_META) });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/tags') {
        sendJson(res, 200, { tags: store.listTags() });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/stats') {
        sendJson(res, 200, { stats: store.getStats(), lastSync });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/diagnose') {
        sendJson(res, 200, store.diagnose());
        return;
      }

      if (req.method === 'POST' && pathname === '/api/cleanup-orphans') {
        const result = store.cleanupOrphanAttachments();
        sendJson(res, 200, { ok: true, ...result });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/agents/status') {
        sendJson(res, 200, { agents: detectLocalAgents(store, { roots: options?.roots }) });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/config') {
        sendJson(res, 200, { config: store.getConfig() });
        return;
      }

      if (req.method === 'PATCH' && pathname === '/api/config') {
        const body = await readJsonBody<Record<string, unknown>>(req);
        const validatedPatch = validateConfigPatch(body);
        const config = store.saveConfig(validatedPatch);
        resetAutoSyncTimer(true);
        sendJson(res, 200, { config });
        return;
      }

      // Conversations list / search
      if (req.method === 'GET' && (pathname === '/api/conversations' || pathname === '/api/search')) {
        const q = urlObj.searchParams.get('q') || undefined;
        const platform = (urlObj.searchParams.get('platform') || 'all') as PlatformId | 'all';
        const starred = urlObj.searchParams.get('starred') === 'true';
        const tag = urlObj.searchParams.get('tag') || undefined;
        const from = urlObj.searchParams.get('from') || undefined;
        const to = urlObj.searchParams.get('to') || undefined;
        const limit = Number(urlObj.searchParams.get('limit') || 50);
        const offset = Number(urlObj.searchParams.get('offset') || 0);

        const sourceArchive = urlObj.searchParams.get('sourceArchive') || 'all';
        if (sourceArchive !== 'archived' && sourceArchive !== 'active' && sourceArchive !== 'unknown' && sourceArchive !== 'all') {
          throw new HttpError(400, '来源归档状态无效 / sourceArchive must be all, archived, active or unknown');
        }
        const result = store.search({ q, platform, starred, tag, from, to, limit, offset, sourceArchive });
        sendJson(res, 200, result);
        return;
      }

      // Upsert conversation (Browser Extension real-time sync + SSRF-safe image backfill)
      if (req.method === 'POST' && pathname === '/api/conversations/upsert') {
        const payload = await readJsonBody<UpsertConversationInput>(req);
        await enrichPayloadRemoteImages(store, payload);
        const result = store.upsertConversation(payload);
        broadcastEvent({
          type: 'conversation_upserted',
          conversationId: result.id,
          platform: payload.platform,
        });
        sendJson(res, 200, { ok: true, ...result });
        return;
      }

      // Batch conversation operations (delete / star / unstar / addTag)
      if (req.method === 'POST' && pathname === '/api/conversations/batch') {
        const body = await readJsonBody<{
          action?: string;
          ids?: unknown;
          tag?: unknown;
        }>(req);
        const action = body.action as BatchAction | undefined;
        const ids = Array.isArray(body.ids)
          ? body.ids.map((x) => String(x || '').trim()).filter(Boolean)
          : null;
        if (!ids) {
          sendJson(res, 400, { error: 'ids must be an array of conversation IDs' });
          return;
        }
        let affected = 0;
        if (action === 'delete') {
          affected = store.batchDelete(ids);
          if (affected > 0) broadcastEvent({ type: 'conversation_deleted', ids });
        } else if (action === 'star') {
          affected = store.batchStar(ids, true);
          if (affected > 0) broadcastEvent({ type: 'conversation_upserted', ids });
        } else if (action === 'unstar') {
          affected = store.batchStar(ids, false);
          if (affected > 0) broadcastEvent({ type: 'conversation_upserted', ids });
        } else if (action === 'addTag') {
          const tag = typeof body.tag === 'string' ? body.tag.trim() : '';
          if (!tag) {
            sendJson(res, 400, { error: 'tag is required for addTag action' });
            return;
          }
          affected = store.batchAddTag(ids, tag);
          if (affected > 0) broadcastEvent({ type: 'conversation_upserted', ids });
        } else {
          sendJson(res, 400, { error: 'Invalid action; expected delete, star, unstar, or addTag' });
          return;
        }
        sendJson(res, 200, { ok: true, action, affected, ids });
        return;
      }

      // Single conversation detail / patch / delete / star / tags / matches / continue-prompt / export-md
      const convMatch = /^\/api\/conversations\/([^/]+)(\/([^/]+))?$/.exec(pathname);
      if (convMatch) {
        const id = safeDecodeURIComponent(convMatch[1]);
        const sub = convMatch[3] || '';

        if (req.method === 'GET' && !sub) {
          const conv = store.getConversation(id);
          if (!conv) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          sendJson(res, 200, { conversation: conv });
          return;
        }

        if (req.method === 'PATCH' && !sub) {
          const body = await readJsonBody<Record<string, unknown>>(req);
          const patch: UpdateConversationPatch = {};
          if (body.title !== undefined) {
            if (typeof body.title !== 'string' || !body.title.trim()) {
              sendJson(res, 400, { error: 'title must be a non-empty string' });
              return;
            }
            patch.title = body.title;
          }
          if (body.starred !== undefined) {
            if (typeof body.starred !== 'boolean') {
              sendJson(res, 400, { error: 'starred must be a boolean' });
              return;
            }
            patch.starred = body.starred;
          }
          if (body.tags !== undefined) {
            if (!Array.isArray(body.tags)) {
              sendJson(res, 400, { error: 'tags must be an array of strings' });
              return;
            }
            patch.tags = body.tags.map((t) => String(t ?? ''));
          }
          const updated = store.updateConversation(id, patch);
          if (!updated) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          broadcastEvent({
            type: 'conversation_upserted',
            conversationId: id,
            platform: updated.platform,
          });
          sendJson(res, 200, { ok: true, conversation: updated });
          return;
        }

        if (req.method === 'DELETE' && !sub) {
          const ok = store.deleteConversation(id);
          if (ok) {
            broadcastEvent({ type: 'conversation_deleted', conversationId: id });
          }
          sendJson(res, ok ? 200 : 404, { ok });
          return;
        }

        if (req.method === 'POST' && sub === 'star') {
          const starred = store.toggleStar(id);
          if (starred === null) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          broadcastEvent({ type: 'conversation_upserted', conversationId: id });
          sendJson(res, 200, { id, starred });
          return;
        }

        if (req.method === 'PATCH' && sub === 'tags') {
          const body = await readJsonBody<{ tags?: string[] }>(req);
          const tags = store.updateTags(id, Array.isArray(body.tags) ? body.tags : []);
          if (tags === null) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          broadcastEvent({ type: 'conversation_upserted', conversationId: id });
          sendJson(res, 200, { id, tags });
          return;
        }

        if (req.method === 'GET' && sub === 'matches') {
          const conv = store.getConversation(id);
          if (!conv) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          const q = urlObj.searchParams.get('q') || '';
          const seqs = store.findMatchingMessages(id, q);
          sendJson(res, 200, { id, q, seqs });
          return;
        }

        if (req.method === 'GET' && sub === 'continue-prompt') {
          const conv = store.getConversation(id);
          if (!conv) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          const userGoal = urlObj.searchParams.get('goal') || undefined;
          const maxMessagesParam = urlObj.searchParams.get('maxMessages');
          const maxMessages = maxMessagesParam
            ? Math.min(Math.max(Number(maxMessagesParam) || 12, 2), 100)
            : undefined;
          const seqsParam = urlObj.searchParams.get('seqs');
          const selectedSeqs = seqsParam
            ? seqsParam
                .split(',')
                .map((s) => Number(s.trim()))
                .filter((n) => Number.isInteger(n) && n >= 0)
            : undefined;
          const prompt = buildContinuationPrompt(conv, { userGoal, maxMessages, selectedSeqs });
          sendJson(res, 200, { prompt });
          return;
        }

        if (req.method === 'GET' && sub === 'markdown') {
          const conv = store.getConversation(id);
          if (!conv) {
            sendJson(res, 404, { error: 'Conversation not found' });
            return;
          }
          const md = exportConversationMarkdown(conv);
          res.writeHead(200, {
            'Content-Type': 'text/markdown; charset=utf-8',
            'Content-Disposition': `attachment; filename="${encodeURIComponent(conv.title)}.md"`,
          });
          res.end(md);
          return;
        }
      }

      // Attachments serve & paginated search
      if (req.method === 'GET' && pathname === '/api/attachments') {
        const q = urlObj.searchParams.get('q') || '';
        const rawKind = (urlObj.searchParams.get('kind') || 'all').toLowerCase();
        const kind: AttachmentKindFilter =
          rawKind === 'image' || rawKind === 'doc' ? rawKind : 'all';
        const limitParam = urlObj.searchParams.get('limit');
        const offsetParam = urlObj.searchParams.get('offset');
        const limit = limitParam ? Number(limitParam) : 60;
        const offset = offsetParam ? Number(offsetParam) : 0;
        const result = store.queryAttachments({ q, kind, limit, offset });
        sendJson(res, 200, result);
        return;
      }

      const attMatch = /^\/api\/attachments\/([^/]+)$/.exec(pathname);
      if (req.method === 'GET' && attMatch) {
        const attId = safeDecodeURIComponent(attMatch[1]);
        const att = store.getAttachment(attId);
        if (!att || !att.localPath || !fs.existsSync(att.localPath)) {
          sendJson(res, 404, { error: 'Attachment file not found' });
          return;
        }
        const resolvedAttDir = fs.realpathSync(store.attachmentsDir);
        const resolvedAttPath = fs.realpathSync(att.localPath);
        if (!resolvedAttPath.startsWith(`${resolvedAttDir}${path.sep}`)) {
          sendJson(res, 403, { error: 'Forbidden attachment path' });
          return;
        }
        const data = fs.readFileSync(resolvedAttPath);
        res.writeHead(200, {
          'Content-Type': att.mimeType || 'application/octet-stream',
          'Content-Length': data.length,
          'Cache-Control': 'public, max-age=31536000, immutable',
          'X-Content-Type-Options': 'nosniff',
          'Content-Security-Policy': "default-src 'none'; sandbox",
        });
        res.end(data);
        return;
      }

      // Local agent sync (full or single agent, non-blocking async)
      if (req.method === 'POST' && pathname === '/api/sync/agents') {
        const body = await readJsonBody<{ agent?: unknown; rescan?: unknown }>(req);
        let only: LocalAgentId[] | undefined;
        if (body.agent !== undefined && body.agent !== null && body.agent !== '') {
          const agentStr = String(body.agent).trim();
          if (!isLocalAgentId(agentStr)) {
            sendJson(res, 400, { error: `不支持的本地Agent标识：${agentStr}` });
            return;
          }
          only = [agentStr];
        }
        if ((body.rescan != null && typeof body.rescan !== 'boolean') || (body.rescan === true && !only)) {
          throw new HttpError(400, '重扫需指定单个来源和布尔值 / Specify one agent and a boolean rescan flag');
        }
        const summary = await triggerAgentSyncAsync(only, body.rescan === true);
        sendJson(res, 200, { summary });
        return;
      }

      // Import official export ZIP/JSON
      if (req.method === 'POST' && pathname === '/api/import') {
        const buf = await readBody(req);
        const rawFilename = String(req.headers['x-memodock-filename'] || 'upload.json');
        const filename = safeDecodeURIComponent(rawFilename, rawFilename);
        const rawFmt = String(req.headers['x-memodock-format'] || 'auto').toLowerCase();
        const validFormats = new Set<ImportFormatHint>([
          'auto',
          'chatgpt',
          'claude',
          'deepseek',
          'gemini',
          'alma',
          'alma-link',
          'memodock',
        ]);
        const format: ImportFormatHint = validFormats.has(rawFmt as ImportFormatHint)
          ? (rawFmt as ImportFormatHint)
          : 'auto';
        const summary = importBufferIntoStore(store, buf, filename, format);
        if (summary.imported > 0 || summary.updated > 0) {
          broadcastEvent({
            type: 'sync_completed',
            totalSynced: summary.imported + summary.updated,
          });
        }
        sendJson(res, 200, { summary });
        return;
      }

      // Export ZIP (selected ids or all, lossless with local attachments)
      if (req.method === 'POST' && pathname === '/api/export/zip') {
        const body = await readJsonBody<{ ids?: string[] }>(req);
        if (res.destroyed) return;
        const controller = new AbortController();
        const cancel = () => {
          if (!res.writableFinished) controller.abort();
        };
        res.once('close', cancel);
        try {
          const ids = Array.isArray(body.ids) ? body.ids : undefined;
          await withExportZip(store.dataDir, ids, controller.signal, async (filename, bytes) => {
            res.writeHead(200, {
              'Content-Type': 'application/zip',
              'Content-Disposition': `attachment; filename="memodock-export-${new Date().toISOString().slice(0, 10)}.zip"`,
              'Content-Length': bytes,
            });
            await pipeline(fs.createReadStream(filename), res, { signal: controller.signal });
          });
        } finally {
          res.off('close', cancel);
        }
        return;
      }

      // Snapshot DB backup, listing & safe restore
      if (req.method === 'POST' && pathname === '/api/backup') {
        const backup = store.createSnapshotBackup();
        sendJson(res, 200, { backup });
        return;
      }

      if (req.method === 'GET' && pathname === '/api/backups') {
        sendJson(res, 200, { backups: store.listBackups() });
        return;
      }

      if (req.method === 'POST' && pathname === '/api/backups/restore') {
        const body = await readJsonBody<{ filename?: unknown }>(req);
        const filename = typeof body.filename === 'string' ? body.filename.trim() : '';
        if (!filename) {
          sendJson(res, 400, { error: 'filename is required' });
          return;
        }
        try {
          const result = store.restoreBackup(filename);
          recall.reset();
          broadcastEvent({
            type: 'backup_restored',
            restoredFrom: result.restoredFrom,
          });
          sendJson(res, 200, result);
        } catch (restoreErr) {
          const msg = restoreErr instanceof Error ? restoreErr.message : String(restoreErr);
          const status = msg.startsWith('未找到备份文件') ? 404 : 400;
          sendJson(res, status, { error: msg });
        }
        return;
      }

      if (req.method === 'POST' && pathname === '/api/rebuild-index') {
        const count = store.rebuildSearchIndex();
        sendJson(res, 200, { indexedConversations: count });
        return;
      }

      // Interactive MCP test search (matches MCP search_conversations tool JSON)
      if (req.method === 'POST' && pathname === '/api/mcp/test-search') {
        const body = await readJsonBody<{
          query?: string;
          q?: string;
          platform?: string;
          limit?: number;
          syncFirst?: boolean;
        }>(req);
        if (body.syncFirst) {
          try {
            await triggerAgentSyncAsync();
          } catch {
            console.warn('同步未完成，继续检索已有归档');
          }
        }
        const payload = runMcpSearch(store, {
          query: typeof body.query === 'string' ? body.query : typeof body.q === 'string' ? body.q : '',
          platform: typeof body.platform === 'string' ? body.platform : undefined,
          limit: typeof body.limit === 'number' ? body.limit : undefined,
        });
        sendJson(res, 200, payload);
        return;
      }

      // MCP configuration snippet generator (supports Streamable HTTP & Stdio across 8 clients)
      if (req.method === 'GET' && pathname === '/api/mcp-config') {
        const entry = resolveDefaultMcpEntryPath(options?.mcpEntryPath);
        const rawTransport = (urlObj.searchParams.get('transport') || '').toLowerCase();
        const transport: McpTransportKind | undefined =
          rawTransport === 'http' || rawTransport === 'stdio' ? rawTransport : undefined;
        const mcpConfig = buildMcpConfig({
          mcpEntryPath: entry,
          dataDir: store.dataDir,
          port: activePort || DEFAULT_PORT_START,
          transport,
          homeDir: options?.homeDir,
        });
        sendJson(res, 200, mcpConfig);
        return;
      }

      // MCP one-click config + Skill install / dry-run preview
      if (req.method === 'POST' && pathname === '/api/mcp/install') {
        const body = await readJsonBody<{
          target?: unknown;
          transport?: unknown;
          installSkill?: unknown;
          dryRun?: unknown;
        }>(req);
        const target = typeof body.target === 'string' ? body.target.trim().toLowerCase() : '';
        if (!isValidMcpClient(target)) {
          sendJson(res, 400, {
            error: `不支持的target "${body.target ?? ''}"`,
          });
          return;
        }
        let transport: McpTransportKind | undefined;
        if (body.transport !== undefined && body.transport !== null && body.transport !== '') {
          const tStr = String(body.transport).trim().toLowerCase();
          if (tStr !== 'http' && tStr !== 'stdio') {
            sendJson(res, 400, { error: 'transport仅支持 http 或 stdio' });
            return;
          }
          transport = tStr;
        }
        const entry = resolveDefaultMcpEntryPath(options?.mcpEntryPath);
        const mcpConfig = buildMcpConfig({
          mcpEntryPath: entry,
          dataDir: store.dataDir,
          port: activePort || DEFAULT_PORT_START,
          transport,
          homeDir: options?.homeDir,
        });
        try {
          const result = installMcpConfig({
            target,
            mcpConfig,
            transport,
            installSkill: typeof body.installSkill === 'boolean' ? body.installSkill : true,
            dryRun: Boolean(body.dryRun),
          });
          sendJson(res, 200, result);
        } catch (installErr) {
          sendJson(res, 400, {
            error: installErr instanceof Error ? installErr.message : String(installErr),
          });
        }
        return;
      }

      // MCP one-click safe uninstall (removes only memodock entry + optional Skill cleanup)
      if (req.method === 'POST' && pathname === '/api/mcp/uninstall') {
        const body = await readJsonBody<{
          target?: unknown;
          removeSkill?: unknown;
          dryRun?: unknown;
        }>(req);
        const target = typeof body.target === 'string' ? body.target.trim().toLowerCase() : '';
        if (!isValidMcpClient(target)) {
          sendJson(res, 400, {
            error: `不支持的target "${body.target ?? ''}"`,
          });
          return;
        }
        const entry = resolveDefaultMcpEntryPath(options?.mcpEntryPath);
        const mcpConfig = buildMcpConfig({
          mcpEntryPath: entry,
          dataDir: store.dataDir,
          port: activePort || DEFAULT_PORT_START,
          homeDir: options?.homeDir,
        });
        try {
          const result = uninstallMcpConfig({
            target,
            mcpConfig,
            removeSkill: typeof body.removeSkill === 'boolean' ? body.removeSkill : true,
            dryRun: Boolean(body.dryRun),
          });
          sendJson(res, 200, result);
        } catch (uninstallErr) {
          sendJson(res, 400, {
            error: uninstallErr instanceof Error ? uninstallErr.message : String(uninstallErr),
          });
        }
        return;
      }

      sendJson(res, 404, { error: 'Not found' });
    } catch (err) {
      if (res.destroyed || res.writableEnded) return;
      if (err instanceof ImportConflictError) {
        sendJson(res, 409, { error: err.message });
        return;
      }
      if (err instanceof HttpError) {
        sendJson(res, err.status, { error: err.message });
        return;
      }
      sendJson(res, 500, {
        error: err instanceof Error ? err.message : 'Internal server error',
      });
    }
  });

  let settleReady!: (port: number) => void;
  let rejectReady!: (err: Error) => void;
  let readySettled = false;

  const ready = new Promise<number>((resolve, reject) => {
    settleReady = (p: number) => {
      if (readySettled) return;
      readySettled = true;
      resolve(p);
    };
    rejectReady = (e: Error) => {
      if (readySettled) return;
      readySettled = true;
      reject(e);
    };
  });
  ready.catch(() => {});

  server.on('error', (err: NodeJS.ErrnoException) => {
    if (!isListening && err.code === 'EADDRINUSE' && activePort > 0 && activePort < maxRetryPort) {
      activePort += 1;
      server.listen(activePort, '127.0.0.1');
      return;
    }
    rejectReady(err);
  });

  server.on('listening', () => {
    isListening = true;
    const addr = server.address() as AddressInfo | null;
    if (addr && typeof addr === 'object' && typeof addr.port === 'number') {
      activePort = addr.port;
    }
    writeRuntimeFile(activePort);
    settleReady(activePort);
  });

  server.on('close', () => {
    recall.reset();
    isListening = false;
    clearInterval(sseHeartbeat);
    cleanupRuntimeFile();
  });

  server.listen(activePort, '127.0.0.1');
  resetAutoSyncTimer(false);

  return {
    server,
    get port() {
      return activePort;
    },
    get runtimePath() {
      return runtimePath;
    },
    get authToken() {
      return authToken;
    },
    ready,
    triggerAgentSync,
    triggerAgentSyncAsync,
    resetAutoSyncTimer: () => resetAutoSyncTimer(true),
    getLastSync: () => lastSync,
    close: () =>
      closing ??= new Promise<void>((resolve) => {
        recall.reset();
        if (syncTimer) {
          clearInterval(syncTimer);
          syncTimer = null;
        }
        clearInterval(sseHeartbeat);
        for (const client of sseClients) {
          try {
            client.end();
          } catch {
            // ignore
          }
        }
        sseClients.clear();

        if (!server.listening) {
          cleanupRuntimeFile();
          resolve();
          return;
        }
        server.close(() => {
          cleanupRuntimeFile();
          resolve();
        });
      }).then(async () => {
        // 定时同步和已断开连接的单来源任务仍会在文件之间让出事件循环，必须等它们停用数据库。
        await Promise.allSettled(pendingSyncs.keys());
      }),
  };
}
