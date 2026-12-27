import { createHash } from 'node:crypto';
import fs from 'node:fs';
import { execFileSync, fork, type ChildProcess } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { deserialize, serialize } from 'node:v8';
import zlib from 'node:zlib';
import { MemoDockStore } from './db.js';
import {
  archiveMetadata, copySourceDatabase, LogGapError, openSourceDatabase, readingSource, readLiveSource, readSourceIndex,
  type CollectedChat, type SourceRequest, type SourceScan,
} from './source-inventory.js';
import { makeStableId } from './stable-id.js';
import { workBuddyTitle, workBuddyWrapped } from './workbuddy.js';
import {
  AttachmentInput,
  AgentSyncItem,
  AgentSyncSummary,
  LocalAgentId,
  LocalAgentStatus,
  MessageInput,
  PLATFORM_META,
  PlatformId,
  SourceArchive,
  UpsertConversationInput,
} from './types.js';

export interface CollectorRoots {
  antigravityBrainDir?: string;
  codexSessionsDir?: string;
  claudeProjectsDir?: string;
  geminiCliDir?: string;
  cursorStorageDir?: string;
  opencodeStorageDir?: string;
  deepseekHarnessDir?: string;
  workbuddyDir?: string;
  zcodeDbPath?: string;
  hermesDbPath?: string;
  piSessionsDir?: string;
  ompSessionsDir?: string;
  traeCnDir?: string;
  qwenWorkDir?: string;
  qwenWorkDirs?: string[];
  grokBotDir?: string;
}

export const ALL_LOCAL_AGENTS: readonly LocalAgentId[] = [
  'antigravity',
  'codex',
  'claude_code',
  'gemini_cli',
  'cursor',
  'opencode',
  'deepseek_harness',
  'workbuddy',
  'zcode',
  'qwen_work',
  'hermes',
  'pi',
  'omp',
  'trae_cn',
  'grok_bot',
];

export function isLocalAgentId(value: string): value is LocalAgentId {
  return (ALL_LOCAL_AGENTS as readonly string[]).includes(value);
}

function defaultHermesDb(home: string): string {
  const explicit = process.env.HERMES_HOME?.trim();
  const suffix = process.env.HERMES_DATA_DIR_SUFFIX || '';
  if (!explicit && /[/\\]/.test(suffix)) return '';
  let root = explicit || path.join(home, '.hermes' + suffix);
  if (!explicit && process.platform === 'win32') {
    const native = path.join(process.env.LOCALAPPDATA || path.join(home, 'AppData', 'Local'), 'hermes' + suffix);
    if (fs.existsSync(native) || !fs.existsSync(path.join(root, 'state.db'))) root = native;
  }
  if (root.startsWith('~/')) root = path.join(home, root.slice(2));
  if (!path.isAbsolute(root) || (process.platform === 'win32' && path.parse(root).root.length !== 3)) return '';
  root = path.resolve(root);
  if (path.basename(path.dirname(root)) !== 'profiles') {
    const marker = path.join(root, 'active_profile');
    let name = '';
    try {
      name = fs.readFileSync(marker, 'utf8').trim().toLowerCase();
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== 'ENOENT') return '';
    }
    if (name && name !== 'default') {
      if (!/^[a-z0-9][a-z0-9_-]{0,63}$/.test(name)) return '';
      root = path.join(root, 'profiles', name);
    }
  }
  return path.join(root, 'state.db');
}

function appSupportDir(home: string): string {
  if (process.platform === 'darwin') return path.join(home, 'Library', 'Application Support');
  if (process.platform === 'win32') return process.env.APPDATA || path.join(home, 'AppData', 'Roaming');
  return process.env.XDG_CONFIG_HOME || path.join(home, '.config');
}

function traeInstalled(home: string): boolean {
  if (fs.existsSync(path.join(home, '.trae-cn'))) return true;
  if (process.platform === 'darwin' && (fs.existsSync('/Applications/Trae CN.app') ||
      fs.existsSync(path.join(home, 'Applications', 'Trae CN.app')))) return true;
  if (process.platform === 'win32' && process.env.LOCALAPPDATA &&
      fs.existsSync(path.join(process.env.LOCALAPPDATA, 'Programs', 'Trae CN', 'Trae CN.exe'))) return true;
  return ['Trae CN', 'TRAE SOLO CN'].some(name =>
    fs.existsSync(path.join(appSupportDir(home), name, 'ModularData', 'ai-agent', 'database.db')));
}

interface ResolvedCollectorRoots {
  antigravityBrainDirs: string[];
  codexSessionsDirs: string[];
  claudeProjectsDir: string;
  geminiCliDir: string;
  cursorStorageDir: string;
  opencodeStorageDir: string;
  deepseekHarnessDir: string;
  workbuddyDir: string;
  zcodeDbPath: string;
  hermesDbPath: string;
  piSessionsDir: string;
  ompSessionsDir: string;
  traeCnDir: string;
  qwenWorkDirs: string[];
  grokBotDir: string;
}

function piSessionsDir(home: string): string {
  const absolute = (p: string | undefined) => {
    if (p?.startsWith('~/') || p?.startsWith('~\\')) return path.join(home, p.slice(2));
    return p && path.isAbsolute(p) ? path.normalize(p) : '';
  };
  const dir = absolute(process.env.PI_CODING_AGENT_DIR) || path.join(home, '.pi', 'agent');
  const override = absolute(process.env.PI_CODING_AGENT_SESSION_DIR);
  if (override) return override;
  const settings = path.join(dir, 'settings.json');
  if (fs.existsSync(settings)) {
    try {
      const cfg = JSON.parse(fs.readFileSync(settings, 'utf-8'));
      const store = absolute(cfg.sessionDir);
      if (store) return store;
    } catch {
      // 无法解析配置时沿用Pi默认目录，不修改原文件。
    }
  }
  return path.join(dir, 'sessions');
}

type AgentEntry = Record<string, unknown>;

function parseAgentFile(filePath: string, platform: 'pi' | 'omp' | 'trae_cn'): CollectedChat | null {
  const stat = fs.statSync(filePath);
  const raw = platform === 'omp' && filePath.endsWith('.jsonl.gz')
    ? zlib.gunzipSync(fs.readFileSync(filePath), { maxOutputLength: 256 << 20 }).toString()
    : fs.readFileSync(filePath, 'utf-8');
  const messages: MessageInput[] = [];
  let externalId = path.basename(filePath, '.jsonl');
  let sourceArchive: SourceArchive = 'unknown';
  let title = '';
  let model = '';
  let workspaceCwd = '';
  let createdAt: string | undefined;
  if (platform === 'trae_cn' && /\.md$/i.test(filePath)) {
    const text = raw.replace(/^\uFEFF/, '').replace(/\r\n/g, '\n').trim();
    if (!text || text.includes('\0')) throw new Error('请检查Trae CN导出文件');
    externalId = 'trae-md-' + createHash('sha256').update(text).digest('hex');
    const start = /^\s*(?:#{1,6}\s+|\*\*|\[)?(user|you|human|用户|我|提问|assistant|ai|trae(?: cn| ai)?|builder|solo|智能助手|助手|回答)(?:\*\*|\])?\s*(?:[:：]\s*(?:\*\*\s*)?(.*))?$/i;
    let role: 'user' | 'assistant' | undefined;
    let fence = '';
    let body: string[] = [];
    const flush = () => {
      const content = body.join('\n').trim();
      if (role && content) messages.push({ externalId: String(messages.length), role, content });
      body = [];
    };
    for (const line of text.split('\n')) {
      const marker = line.trim();
      if (fence) {
        body.push(line);
        if (marker.startsWith(fence) && marker.split(fence[0]).join('') === '') fence = '';
        continue;
      }
      fence = /^(?:`{3,}|~{3,})/.exec(marker)?.[0] || '';
      const match = start.exec(line);
      if (match) {
        flush();
        role = /^(user|you|human|用户|我|提问)$/i.test(match[1]) ? 'user' : 'assistant';
        if (match[2]) body.push(match[2]);
      } else {
        if (!role && !title && marker.startsWith('# ')) title = marker.slice(2).trim();
        body.push(line);
      }
    }
    flush();
    if (!messages.length) {
      title ||= path.basename(filePath);
      messages.push({ externalId: 'document', role: 'assistant', content: text });
    }
  } else {
    const entries: AgentEntry[] = [];
    for (const line of raw.split('\n')) {
      if (!line.trim()) continue;
      try {
        const entry = JSON.parse(line);
        if (!entry || typeof entry !== 'object') throw new Error('缺少消息对象');
        entries.push(entry);
      } catch (error) {
        throw new LogGapError('会话行不完整，保留上次归档', { cause: error });
      }
    }
    if (!entries.length) return null;
    let chain = entries;
    const piSession = platform === 'pi' || platform === 'omp';
    if (piSession) {
      if (platform === 'omp' && entries[0].type === 'title') title = String(entries.shift()!.title || '');
      const header = entries.shift();
      if (header?.type !== 'session' || !header.id || Number(header.version) > 3) throw new LogGapError('无法识别会话头');
      title ||= String(header.title || '');
      externalId = String(header.id);
      sourceArchive = archiveMetadata(header);
      workspaceCwd = String(header.cwd || '');
      createdAt = toIsoTime(header.timestamp);
      let leaf = '';
      const nodes = new Map<string, AgentEntry>();
      const firstChild = new Map<string, string>();
      for (const [i, row] of entries.entries()) {
        if (Number(header.version || 1) < 2) {
          row.id = String(i + 1);
          row.parentId = leaf;
        }
        const id = String(row.id || '');
        if (!id || nodes.has(id) || (row.parentId && !nodes.has(String(row.parentId)))) {
          throw new LogGapError('Pi会话分支不完整');
        }
        const parent = String(row.parentId || '');
        if (!firstChild.has(parent)) firstChild.set(parent, id);
        if (row.type === 'session_info') title = String(row.name || '');
        if (row.type === 'title_change') title = String(row.title || '');
        nodes.set(id, row);
        leaf = id;
      }
      chain = [];
      while (leaf) {
        const row = nodes.get(leaf)!;
        chain.push(row);
        leaf = String(row.parentId || '');
      }
      chain.reverse();
      for (const row of chain) {
        if (firstChild.get(String(row.parentId || '')) !== String(row.id)) {
          externalId = header.id + '/branch/' + row.id;
        }
      }
    }
    for (const [index, row] of chain.entries()) {
      if (piSession && row.type === 'model_change') model = String(row.modelId || row.model || model);
      if (piSession && row.type !== 'message') continue;
      const msg = (piSession ? row.message : row) as AgentEntry | undefined;
      if (msg?.role !== 'assistant' && msg?.role !== 'user') continue;
      const { texts, thinkings } = extractDshContentBlocks(msg.content);
      const attachments: AttachmentInput[] = [];
      if (piSession && Array.isArray(msg.content)) {
        for (const part of msg.content) {
          if (part?.type === 'image' && /^image\/(png|jpeg|webp|gif)$/.test(part.mimeType) &&
              typeof part.data === 'string' && part.data.length <= 14_000_000 && attachments.length < 32) {
            attachments.push({ filename: 'image-' + (attachments.length + 1) + '.' + part.mimeType.slice(6),
              dataUrl: 'data:' + part.mimeType + ';base64,' + part.data });
          }
        }
      }
      const content = platform === 'trae_cn' && typeof msg.content === 'string' ? msg.content : texts.join('\n');
      if (!content.trim() && !attachments.length) continue;
      workspaceCwd ||= String(row.cwd || '');
      if (msg.model && msg.provider !== 'memodock') model = String(msg.model);
      messages.push({ externalId: String(row.id || index), role: msg.role, content: content || '[Image]',
        thinking: thinkings.join('\n\n'), attachments, createdAt: toIsoTime(row.timestamp ?? msg.timestamp) });
    }
  }
  if (!messages.length) return null;
  return { platform, externalId, workspaceCwd, model, messages, sourceArchive,
    title: cleanTitle(title || messages.find(m => m.role === 'user')?.content || messages[0].content, PLATFORM_META[platform].name),
    createdAt: createdAt || messages[0].createdAt || stat.birthtime.toISOString(),
    updatedAt: messages[messages.length - 1].createdAt || stat.mtime.toISOString(),
    sourceKind: 'agent_collector', sourcePath: filePath, sourceMtimeMs: stat.mtimeMs };
}

function resolveRoots(override?: CollectorRoots): ResolvedCollectorRoots {
  const home = os.homedir();
  const qwenDirs = override?.qwenWorkDirs
    ? override.qwenWorkDirs
    : override?.qwenWorkDir
      ? [override.qwenWorkDir]
      : [path.join(home, '.qwenworkcn'), path.join(home, '.qwen')];

  return {
    antigravityBrainDirs: override?.antigravityBrainDir
      ? [override.antigravityBrainDir]
      : ['antigravity', 'antigravity-cli', 'antigravity-ide'].map(dir => path.join(home, '.gemini', dir, 'brain')),
    codexSessionsDirs: override?.codexSessionsDir
      ? [override.codexSessionsDir]
      : ['sessions', 'archived_sessions'].map(dir => path.join(home, '.codex', dir)),
    claudeProjectsDir: override?.claudeProjectsDir || path.join(home, '.claude', 'projects'),
    geminiCliDir: override?.geminiCliDir || path.join(home, '.gemini', 'tmp'),
    cursorStorageDir: override?.cursorStorageDir || path.join(appSupportDir(home), 'Cursor', 'User', 'workspaceStorage'),
    opencodeStorageDir: override?.opencodeStorageDir || path.join(home, '.local', 'share', 'opencode', 'storage'),
    deepseekHarnessDir: override?.deepseekHarnessDir || path.join(home, '.dsh', 'sessions'),
    workbuddyDir: override?.workbuddyDir || path.join(home, '.workbuddy', 'projects'),
    zcodeDbPath: override?.zcodeDbPath || path.join(home, '.zcode', 'cli', 'db', 'db.sqlite'),
    hermesDbPath: override?.hermesDbPath ?? defaultHermesDb(home),
    piSessionsDir: override?.piSessionsDir || piSessionsDir(home),
    ompSessionsDir: override?.ompSessionsDir || path.join(home, '.omp', 'agent', 'sessions'),
    traeCnDir: override?.traeCnDir || path.join(home, '.trae-cn', 'memodock'),
    qwenWorkDirs: qwenDirs,
    grokBotDir: override?.grokBotDir || path.join(home, '.grokbot', 'exports'),
  };
}

function walkFiles(dir: string, matcher: (fullPath: string) => boolean, maxDepth = 5): string[] {
  const out: string[] = [];
  if (!fs.existsSync(dir)) return out;

  function recurse(current: string, depth: number) {
    if (depth > maxDepth) return;
    let entries: fs.Dirent[];
    try {
      entries = fs.readdirSync(current, { withFileTypes: true });
    } catch {
      return;
    }
    for (const entry of entries) {
      const full = path.join(current, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === 'node_modules' || entry.name === '.git') continue;
        recurse(full, depth + 1);
      } else if (entry.isFile() && matcher(full)) {
        out.push(full);
      }
    }
  }

  recurse(dir, 0);
  return out;
}

function toIsoTime(val: unknown): string | undefined {
  if (typeof val === 'number' && Number.isFinite(val) && val > 0) {
    const ms = val > 1e12 ? val : val * 1000;
    const d = new Date(ms);
    if (!Number.isNaN(d.getTime())) return d.toISOString();
  }
  if (typeof val === 'string' && val.trim()) {
    const d = new Date(val);
    if (!Number.isNaN(d.getTime())) return d.toISOString();
  }
  return undefined;
}

function cleanTitle(raw: string, fallback: string): string {
  const stripped = raw
    .replace(/<ADDITIONAL_METADATA>[\s\S]*?<\/ADDITIONAL_METADATA>/gi, '')
    .replace(/<USER_SETTINGS_CHANGE>[\s\S]*?<\/USER_SETTINGS_CHANGE>/gi, '')
    .replace(/<SYSTEM_MESSAGE>[\s\S]*?<\/SYSTEM_MESSAGE>/gi, '')
    .replace(/<system-reminder>[\s\S]*?<\/system-reminder>/gi, '')
    .replace(/<USER_REQUEST>|<\/USER_REQUEST>/gi, '')
    .replace(/\uFFFC/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  if (!stripped) return fallback;
  return stripped.length > 90 ? `${stripped.slice(0, 90)}…` : stripped;
}

function cleanAntigravityUserText(raw: string): string {
  const cleaned = raw
    .replace(/<ADDITIONAL_METADATA>[\s\S]*?<\/ADDITIONAL_METADATA>/gi, '')
    .replace(/<USER_SETTINGS_CHANGE>[\s\S]*?<\/USER_SETTINGS_CHANGE>/gi, '')
    .replace(/<SYSTEM_MESSAGE>[\s\S]*?<\/SYSTEM_MESSAGE>/gi, '')
    .replace(/<EPHEMERAL_MESSAGE>[\s\S]*?<\/EPHEMERAL_MESSAGE>/gi, '')
    .replace(/<HOOK_OUTPUT>[\s\S]*?<\/HOOK_OUTPUT>/gi, '')
    .replace(/<USER_REQUEST>|<\/USER_REQUEST>/gi, '')
    .replace(/\uFFFC/g, '')
    .trim();
  return cleaned;
}

function extractTextFromUnknown(val: unknown): string {
  if (typeof val === 'string') return val;
  if (Array.isArray(val)) {
    const parts: string[] = [];
    for (const item of val) {
      if (typeof item === 'string') {
        if (item.trim()) parts.push(item);
      } else if (item && typeof item === 'object') {
        const obj = item as Record<string, unknown>;
        if (typeof obj.text === 'string' && obj.text.trim()) {
          parts.push(obj.text);
        } else if (typeof obj.content === 'string' && obj.content.trim()) {
          parts.push(obj.content);
        }
      }
    }
    return parts.join('\n');
  }
  return '';
}

function isCodexSystemInjection(text: string): boolean {
  const t = text.trim();
  if (!t) return true;
  return (
    t.startsWith('<environment_context>') ||
    t.startsWith('<permissions instructions>') ||
    t.startsWith('# AGENTS.md instructions') ||
    t.startsWith('<INSTRUCTIONS>') ||
    t.startsWith('<user_action>') ||
    t.startsWith('<external_codex_apps_open_page>') ||
    t.startsWith('<in-app-browser-context') ||
    t.startsWith('<turn_aborted>') ||
    t.startsWith('<subagent_notification>') ||
    t.startsWith('<collaboration_mode>') ||
    t.startsWith('<skills_instructions>') ||
    t.startsWith('<user_instructions>') ||
    t.startsWith('<system-reminder>') ||
    t.startsWith('<task-notification>') ||
    t.startsWith('# Files mentioned by the user:') ||
    t.startsWith('<image ') ||
    t === '</image>' ||
    t === '<image>'
  );
}

function codexUserRequest(text: string): string {
  const value = text.trim();
  if (!value.startsWith('# Files mentioned by the user:')) return value;
  // 带截图的请求和附件清单可能在同一个文本块里，只保留用户的请求部分。
  return /^## My request:[ \t]*\r?\n([\s\S]*)$/m.exec(value)?.[1].trim() || '';
}

function formatCodexQuestionReply(raw: string): string {
  const inner = raw
    .replace(/^<send_user_message_question_reply>/i, '')
    .replace(/<\/send_user_message_question_reply>$/i, '')
    .trim();
  if (!inner) return '';
  try {
    const parsed = JSON.parse(inner);
    if (Array.isArray(parsed)) {
      const lines: string[] = [];
      for (const item of parsed) {
        if (!item || typeof item !== 'object') continue;
        const q = typeof item.question === 'string' ? item.question.trim() : '';
        const ans = Array.isArray(item.answers)
          ? item.answers.map(String).join(', ')
          : typeof item.answer === 'string'
            ? item.answer
            : typeof item.response === 'string'
              ? item.response
              : '';
        if (q && ans) lines.push(`Q: ${q}\nA: ${ans}`);
        else if (ans) lines.push(ans);
      }
      return lines.join('\n\n').trim();
    }
  } catch {
    // ignore malformed reply JSON
  }
  return '';
}

function cleanClaudeUserText(raw: string): string {
  const stripped = raw
    .replace(/<system-reminder>[\s\S]*?<\/system-reminder>/gi, '')
    .replace(/<local-command-caveat>[\s\S]*?<\/local-command-caveat>/gi, '')
    .replace(/<task-notification>[\s\S]*?<\/task-notification>/gi, '')
    .trim();
  if (!stripped) return '';
  if (
    stripped.startsWith('<local-command') ||
    stripped.startsWith('<command-name>') ||
    stripped.startsWith('<command-message>') ||
    stripped.startsWith('<command-args>') ||
    stripped.startsWith('<command-stdout>')
  ) {
    return '';
  }
  return stripped;
}

function hasAntigravityTruncation(obj: Record<string, unknown>): boolean {
  if (Array.isArray(obj.truncated_fields) && obj.truncated_fields.length > 0) return true;
  if (typeof obj.content === 'string' && obj.content.includes('<truncated ')) return true;
  if (typeof obj.thinking === 'string' && obj.thinking.includes('<truncated ')) return true;
  return false;
}

export function parseAntigravityTranscript(filePath: string): UpsertConversationInput | null {
  const input = collectAntigravity(filePath);
  if (!input) return null;
  const { workspaceFolders, ...chat } = input;
  return chat;
}

function collectAntigravity(filePath: string): (UpsertConversationInput & { workspaceFolders?: string[] }) | null {
  const stat = fs.statSync(filePath);
  const compactRaw = fs.readFileSync(filePath, 'utf-8');
  const compactLines = compactRaw.split('\n');

  // Prefer sibling transcript_full.jsonl (or backfill truncated lines from it) so long messages are never truncated
  const fullPath = path.join(path.dirname(filePath), 'transcript_full.jsonl');
  let lines = compactLines;
  let fullByLineIdx: Map<number, Record<string, unknown>> | null = null;
  let fullByStepIdx: Map<string, Record<string, unknown>> | null = null;
  let effectiveMtimeMs = stat.mtimeMs;

  if (filePath !== fullPath && fs.existsSync(fullPath)) {
    try {
      const fullStat = fs.statSync(fullPath);
      if (fullStat.isFile() && fullStat.size > 0) {
        effectiveMtimeMs = Math.max(effectiveMtimeMs, fullStat.mtimeMs);
        const fullLines = fs.readFileSync(fullPath, 'utf-8').split('\n');
        const compactNonEmpty = compactLines.filter((l) => l.trim().length > 0).length;
        const fullNonEmpty = fullLines.filter((l) => l.trim().length > 0).length;
        if (fullNonEmpty >= compactNonEmpty) {
          lines = fullLines;
        } else {
          fullByLineIdx = new Map();
          fullByStepIdx = new Map();
          for (let idx = 0; idx < fullLines.length; idx++) {
            const fl = fullLines[idx];
            if (!fl.trim()) continue;
            try {
              const fObj = JSON.parse(fl) as Record<string, unknown>;
              fullByLineIdx.set(idx, fObj);
              if (fObj.step_index !== undefined && fObj.step_index !== null) {
                fullByStepIdx.set(String(fObj.step_index), fObj);
              }
            } catch {
              // skip corrupt line
            }
          }
        }
      }
    } catch {
      // fall back to transcript.jsonl cleanly
    }
  }

  let parseHadBadLines = false;
  const messages: MessageInput[] = [];
  let model = '';
  const folders = new Set<string>();
  let firstTime = '';
  let lastTime = '';

  // Extract conversation ID from .../<convId>/.system_generated/logs/transcript.jsonl
  const parts = filePath.split(path.sep);
  const sysIdx = parts.lastIndexOf('.system_generated');
  const convId = sysIdx > 0 ? parts[sysIdx - 1] : path.basename(path.dirname(filePath));

  for (let lineIdx = 0; lineIdx < lines.length; lineIdx++) {
    const line = lines[lineIdx];
    if (!line.trim()) continue;
    let obj: Record<string, unknown>;
    try {
      obj = JSON.parse(line) as Record<string, unknown>;
    } catch {
      parseHadBadLines = true;
      continue;
    }

    // Backfill truncated fields when partial transcript_full.jsonl is used
    if ((fullByStepIdx || fullByLineIdx) && hasAntigravityTruncation(obj)) {
      const fullMatch =
        (obj.step_index !== undefined && obj.step_index !== null
          ? fullByStepIdx?.get(String(obj.step_index))
          : undefined) || fullByLineIdx?.get(lineIdx);
      if (fullMatch) {
        if (fullMatch.content !== undefined) obj.content = fullMatch.content;
        if (fullMatch.thinking !== undefined) obj.thinking = fullMatch.thinking;
      }
    }

    const t = String(obj.type || '');
    const src = String(obj.source || '');
    const ts = typeof obj.created_at === 'string' ? obj.created_at : undefined;
    if (ts) {
      if (!firstTime) firstTime = ts;
      lastTime = ts;
    }

    // 仅识别系统提供的独立目录字段，避免把对话里引用的其他项目当作当前工作区。
    if (t === 'SYSTEM_MESSAGE') {
      const text = typeof obj.content === 'string' ? obj.content : '';
      if (src === 'SYSTEM_SDK') {
        if (Array.isArray(obj.workspacePaths)) {
          for (const folder of obj.workspacePaths) if (typeof folder === 'string' && folder) folders.add(folder);
        }
        for (const match of text.matchAll(/^项目根路径[：:][ \t]*`((?:\/|[A-Za-z]:[\\/])[^`\r\n]+)`[ \t]*$/gm)) {
          folders.add(match[1]);
        }
      }
      for (const match of text.matchAll(/^(?:active workspace|Workspace Path|workspace root)[ \t]*(?:is|:)[ \t]*(?:[`"]((?:\/|[A-Za-z]:[\\/])[^"`\r\n]+)[`"]|((?:\/|[A-Za-z]:[\\/])[^\s`"<>]+))[ \t]*$/gim)) {
        folders.add(match[1] || match[2]);
      }
    }

    if (t === 'USER_INPUT' && src === 'USER_EXPLICIT') {
      const rawText = extractTextFromUnknown(obj.content);
      const text = cleanAntigravityUserText(rawText);
      if (!text) continue;
      messages.push({
        externalId: `step-${obj.step_index ?? messages.length}`,
        role: 'user',
        content: text,
        createdAt: ts,
      });
    } else if (t === 'PLANNER_RESPONSE' && src === 'MODEL') {
      if (typeof obj.model === 'string' && obj.model) model = obj.model;
      const content = extractTextFromUnknown(obj.content).trim();
      const thinking = extractTextFromUnknown(obj.thinking).trim();
      if (!content) continue;
      messages.push({
        externalId: `step-${obj.step_index ?? messages.length}`,
        role: 'assistant',
        content,
        thinking,
        createdAt: ts,
      });
    }
  }

  // Filter out internal subagent / swarm transcripts that contain no explicit user prompts
  const firstUser = messages.find((m) => m.role === 'user')?.content;
  if (messages.length === 0 || !firstUser) return null;

  return {
    externalId: convId,
    platform: 'antigravity',
    title: cleanTitle(firstUser, `Antigravity会话 ${convId.slice(0, 8)}`),
    model,
    workspaceCwd: folders.size === 1 ? [...folders][0] : '',
    ...(folders.size ? { workspaceFolders: [...folders] } : {}),
    createdAt: firstTime || stat.birthtime.toISOString(),
    updatedAt: lastTime || stat.mtime.toISOString(),
    parseHadBadLines,
    sourcePath: filePath,
    sourceMtimeMs: effectiveMtimeMs,
    sourceKind: 'agent_collector',
    messages,
  };
}

function readCodexData(file: string): Buffer | string {
  if (!file.endsWith('.zst')) return file;
  return zlib.zstdDecompressSync(fs.readFileSync(file), { maxOutputLength: 512 << 20 });
}

const codexRollout = /^rollout-\d{4}-\d\d-\d\dT\d\d-\d\d-\d\d-([0-9a-f-]{36})(?:_([0-9a-f-]{36}))?\.jsonl(?:\.zst)?$/i;

// 先跨目录归组，读到实际的 history_base 之后再判断各卷是否相连。
function agentSources(agent: LocalAgentId, files: string[]): (string | string[])[] {
  if (agent !== 'codex') return files;
  const groups = new Map<string, string[]>();
  for (const file of files) {
    const id = codexRollout.exec(path.basename(file))?.[1] ?? file;
    const group = groups.get(id);
    if (group) group.push(file);
    else groups.set(id, [file]);
  }
  return Array.from(groups.values(), group => group.length === 1 ? group[0] : group);
}

interface CodexPart {
  file: string;
  bytes: Buffer | string;
  thread: string;
  header: { ordinal: number; type: string; payload: {
    session_id: string; cwd: string; model_provider?: string; source?: { subagent?: unknown };
    history_base?: { thread_id: string; end_ordinal_exclusive: number; end_byte_offset: number };
  } };
  parent?: CodexPart;
  linked?: boolean;
}

function syncCodexGroup(files: string[], store: MemoDockStore, item: AgentSyncItem, scan: SourceScan): void {
  const mtimes = files.map(file => fs.statSync(file).mtimeMs);
  if (files.every((file, i) => {
    const cache = store.getSourceScanRecord(file);
    return !scan.needsRead(file) && cache?.status === 'synced' && Math.abs(cache.mtimeMs - mtimes[i]) < 1;
  })) {
    item.skippedUnchanged += files.length;
    return;
  }
  const gap = new LogGapError('Codex 分卷不完整，已保留原归档');
  const parts = new Map<string, CodexPart>();
  for (const file of files) {
    const [, id, branch] = codexRollout.exec(path.basename(file))!;
    const bytes = readCodexData(file);
    const [first] = codexLines([bytes]);
    if (!first) throw gap;
    const header = JSON.parse(first) as CodexPart['header'];
    const thread = branch || id;
    if (parts.has(thread) || header.type !== 'session_meta' || header.payload?.session_id !== id ||
        header.payload.source?.subagent || !Number.isSafeInteger(header.ordinal) || header.ordinal < 0) throw gap;
    parts.set(thread, { file, bytes, thread, header });
  }
  for (const part of parts.values()) {
    const { payload, ordinal } = part.header;
    const base = payload.history_base;
    if (!base) continue;
    const prev = parts.get(base.thread_id);
    if (!prev || prev.linked || !payload.cwd || prev.header.payload.cwd !== payload.cwd ||
        ordinal !== base.end_ordinal_exclusive || ordinal <= prev.header.ordinal || !Number.isSafeInteger(base.end_byte_offset)) throw gap;
    if (typeof prev.bytes === 'string') prev.bytes = fs.readFileSync(prev.bytes);
    let cut = base.end_byte_offset;
    if (cut <= 0 || prev.bytes[cut - 1] !== 10) {
      // 服务商改名可能使第一行长度变化，只有设置回执与序号也对应时才接受修正。
      const from = prev.header.payload.model_provider, to = payload.model_provider;
      if (cut <= 0 || !from || !to) throw gap;
      cut += Buffer.byteLength(from) - Buffer.byteLength(to);
      if (cut <= 0 || prev.bytes[cut - 1] !== 10) throw gap;
      const last = JSON.parse(prev.bytes.subarray(prev.bytes.lastIndexOf(10, cut - 2) + 1, cut).toString());
      if (last.type !== 'event_msg' || last.payload?.type !== 'thread_settings_applied') throw gap;
    }
    prev.bytes = prev.bytes.subarray(0, cut);
    prev.linked = true;
    part.parent = prev;
  }
  const chats: UpsertConversationInput[] = [];
  for (const leaf of parts.values()) {
    if (leaf.linked) {
      scan.skip(leaf.file, 'volume');
      continue;
    }
    const chain = [leaf.bytes];
    let start = leaf;
    while (start.parent) {
      start = start.parent;
      chain.push(start.bytes);
    }
    const chat = parseCodexData(leaf.file, chain.reverse(), start.header.ordinal);
    if (!chat || chat.parseHadBadLines || new Set(chat.messages.map(m => m.externalId)).size !== chat.messages.length) throw gap;
    if (start.thread !== chat.externalId) chat.externalId += '/thread/' + start.thread;
    scan.record(leaf.file, [chat]);
    chats.push(chat);
  }
  if (files.some((file, i) => fs.statSync(file).mtimeMs !== mtimes[i])) throw gap;
  item.synced += syncSessionDb(chats, store, scan.rescan);
  files.forEach((file, i) => store.setSourceScanMtime(file, mtimes[i], 'synced'));
}

// 未压缩的长会话按块读取，跨块的 UTF-8 字符要等到整行凑齐后再解码。
function* codexLines(parts: (Buffer | string)[]): Generator<string> {
  for (const part of parts) {
    const fd = typeof part === 'string' ? fs.openSync(part, 'r') : undefined;
    const data = typeof part === 'string' ? Buffer.allocUnsafe(256 << 10) : part;
    const tail: Buffer[] = [];
    try {
      do {
        const length = fd === undefined ? data.length : fs.readSync(fd, data);
        if (!length) break;
        const block = data.subarray(0, length);
        let pos = 0;
        while (pos < length) {
          const end = block.indexOf(10, pos);
          if (end === -1) {
            tail.push(Buffer.from(block.subarray(pos)));
            break;
          }
          if (tail.length) {
            tail.push(block.subarray(pos, end));
            yield Buffer.concat(tail).toString();
            tail.length = 0;
          } else {
            yield block.toString('utf8', pos, end);
          }
          pos = end + 1;
        }
      } while (fd !== undefined);
      if (tail.length) yield Buffer.concat(tail).toString();
    } finally {
      if (fd !== undefined) fs.closeSync(fd);
    }
  }
}

export function parseCodexSession(filePath: string): UpsertConversationInput | null {
  return parseCodexData(filePath, [readCodexData(filePath)]);
}

function parseCodexData(filePath: string, parts: (Buffer | string)[], ordinal?: number, subagent?: () => void): UpsertConversationInput | null {
  const lines = codexLines(parts);
  let forked = false;
  let imported = false, remaining = 0, visible = 0;
  let parseHadBadLines = false;
  const messages: MessageInput[] = [];
  const fallbackEventMessages: MessageInput[] = [];
  let pendingReasoning: string[] = [];
  let sessionId = path.basename(filePath).replace(/\.jsonl(?:\.zst)?$/, '');
  let cwd = '';
  let model = '';
  let firstTime = '';
  let lastTime = '';

  for (const line of lines) {
    if (!line.trim()) continue;
    let obj: Record<string, unknown>;
    try {
      obj = JSON.parse(line) as Record<string, unknown>;
    } catch {
      parseHadBadLines = true;
      continue;
    }
    const ts = typeof obj.timestamp === 'string' ? obj.timestamp : undefined;
    if (ts) {
      if (!firstTime) firstTime = ts;
      lastTime = ts;
    }
    const t = String(obj.type || '');
    const payload = (obj.payload && typeof obj.payload === 'object'
      ? obj.payload
      : {}) as Record<string, unknown>;

    if (ordinal !== undefined && obj.ordinal !== ordinal++) throw new LogGapError('Codex 分卷序号不连续');
    // 继承的会话头属于父线程，不覆盖当前分支的ID、工作目录或来源类型。
    if (forked && t === 'session_meta') continue;
    if (t === 'session_meta' && payload.source && typeof payload.source === 'object' &&
        'subagent' in payload.source && payload.session_id && payload.id !== payload.session_id) {
      subagent?.();
      return null;
    }
    if (imported) {
      if (visible > 0 && t === 'event_msg' && (payload.type === 'user_message' || payload.type === 'agent_message')) {
        if (--visible === 0) remaining = 0;
        continue;
      }
      if (remaining > 0) {
        if (t === 'response_item' && payload.type === 'message' && (payload.role === 'user' || payload.role === 'assistant')) remaining--;
        continue;
      }
    }
    if (t === 'session_meta') {
      if (payload.forked_from_id || payload.memodock_import === true) {
        forked = true;
        const count = /^MemoDock-Import-[0-9a-f]+-(\d+)$/.exec(String(payload.originator || ''));
        remaining = visible = Number(count?.[1] || 0);
        imported = remaining > 0;
      }
      if (typeof payload.session_id === 'string' && payload.session_id) sessionId = payload.session_id;
      else if (typeof payload.id === 'string' && payload.id) sessionId = payload.id;
      if (typeof payload.cwd === 'string' && payload.cwd) cwd = payload.cwd;
      if (typeof payload.model === 'string' && payload.model && !model) model = payload.model;
    } else if (t === 'turn_context') {
      if (typeof payload.model === 'string' && payload.model) model = payload.model;
      if (typeof payload.cwd === 'string' && payload.cwd && !cwd) cwd = payload.cwd;
    } else if (t === 'response_item' && payload.type === 'reasoning') {
      const summaryArr = Array.isArray(payload.summary) ? (payload.summary as Record<string, unknown>[]) : [];
      for (const s of summaryArr) {
        if (typeof s.text === 'string' && s.text.trim()) {
          pendingReasoning.push(s.text.trim());
        }
      }
    } else if (t === 'response_item' && payload.type === 'message') {
      const role = String(payload.role || '');
      if (role !== 'user' && role !== 'assistant') continue;
      const contentArr = Array.isArray(payload.content)
        ? (payload.content as Record<string, unknown>[])
        : [];
      const texts: string[] = [];
      let hasImageInput = false;
      for (const item of contentArr) {
        const it = String(item.type || '');
        if (it === 'input_image' || it === 'image_url') {
          hasImageInput = true;
          continue;
        }
        if ((it === 'input_text' || it === 'output_text' || it === 'text') && typeof item.text === 'string') {
          const trimmed = role === 'user' ? codexUserRequest(item.text) : item.text.trim();
          if (!trimmed) continue;
          if (role === 'user') {
            if (trimmed.startsWith('<image ') || trimmed === '<image>') {
              hasImageInput = true;
              continue;
            }
            if (trimmed.startsWith('<send_user_message_question_reply>')) {
              const formatted = formatCodexQuestionReply(trimmed);
              if (formatted) texts.push(formatted);
              continue;
            }
            if (isCodexSystemInjection(trimmed)) continue;
            const cleaned = trimmed
              .replace(/<system-reminder>[\s\S]*?<\/system-reminder>/gi, '')
              .replace(/<in-app-browser-context[^>]*>[\s\S]*?<\/in-app-browser-context>/gi, '')
              .trim();
            if (cleaned) texts.push(cleaned);
          } else {
            texts.push(trimmed);
          }
        }
      }
      if (role === 'user' && texts.length === 0 && hasImageInput) {
        texts.push('[图片消息]');
      }
      const joined = texts.join('\n').trim();
      if (!joined) continue;

      if (role === 'user') {
        pendingReasoning = [];
        messages.push({
          externalId: String(payload.id || `ord-${obj.ordinal ?? messages.length}`),
          role: 'user',
          content: joined,
          createdAt: ts,
        });
      } else {
        const thinking = pendingReasoning.join('\n\n').trim();
        pendingReasoning = [];
        messages.push({
          externalId: String(payload.id || `ord-${obj.ordinal ?? messages.length}`),
          role: 'assistant',
          content: joined,
          thinking,
          createdAt: ts,
        });
      }
    } else if (t === 'event_msg') {
      const evType = String(payload.type || '');
      if (evType === 'user_message' && typeof payload.message === 'string') {
        const cleaned = codexUserRequest(payload.message);
        if (cleaned && !isCodexSystemInjection(cleaned)) {
          fallbackEventMessages.push({
            externalId: `ev-u-${fallbackEventMessages.length}`,
            role: 'user',
            content: cleaned,
            createdAt: ts,
          });
        }
      } else if (evType === 'agent_message' && typeof payload.message === 'string') {
        const cleaned = payload.message.trim();
        if (cleaned) {
          fallbackEventMessages.push({
            externalId: `ev-a-${fallbackEventMessages.length}`,
            role: 'assistant',
            content: cleaned,
            createdAt: ts,
          });
        }
      }
    }
  }

  const finalMessages = messages.length > 0 ? messages : fallbackEventMessages;
  if (finalMessages.length === 0) return null;
  const firstUser =
    finalMessages.find((m) => m.role === 'user' && !m.content.startsWith('Q: '))?.content ||
    finalMessages.find((m) => m.role === 'user')?.content ||
    finalMessages[0].content;
  const stat = fs.statSync(filePath);

  return {
    externalId: sessionId,
    platform: 'codex',
    title: cleanTitle(firstUser, `Codex会话 ${sessionId.slice(0, 8)}`),
    model,
    workspaceCwd: cwd,
    createdAt: firstTime || stat.birthtime.toISOString(),
    updatedAt: lastTime || stat.mtime.toISOString(),
    parseHadBadLines,
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    messages: finalMessages,
  };
}

export function parseClaudeCodeSession(filePath: string): UpsertConversationInput | null {
  const raw = fs.readFileSync(filePath, 'utf-8');
  const lines = raw.split('\n');
  let parseHadBadLines = false;
  const messages: MessageInput[] = [];
  const assistantIndexByMsgId = new Map<string, number>();
  const pendingThinkingByMsgId = new Map<string, string[]>();
  let sessionId = path.basename(filePath, '.jsonl');
  let customTitle = '';
  let summaryTitle = '';
  let cwd = '';
  let model = '';
  let firstTime = '';
  let lastTime = '';

  for (const line of lines) {
    if (!line.trim()) continue;
    let obj: Record<string, unknown>;
    try {
      obj = JSON.parse(line) as Record<string, unknown>;
    } catch {
      parseHadBadLines = true;
      continue;
    }
    if (typeof obj.sessionId === 'string' && obj.sessionId) sessionId = obj.sessionId;
    if (typeof obj.cwd === 'string' && obj.cwd && !cwd) cwd = obj.cwd;
    const ts = typeof obj.timestamp === 'string' ? obj.timestamp : undefined;
    if (ts) {
      if (!firstTime) firstTime = ts;
      lastTime = ts;
    }

    const t = String(obj.type || '');
    if (t === 'custom-title' && typeof obj.customTitle === 'string' && obj.customTitle.trim()) {
      customTitle = obj.customTitle.trim();
      continue;
    }
    if (t === 'summary' && typeof obj.summary === 'string' && obj.summary.trim() && !summaryTitle) {
      summaryTitle = obj.summary.trim();
      continue;
    }
    if (obj.isMeta === true || obj.isSidechain === true) continue;

    if (t === 'user' || t === 'assistant') {
      const msg = (obj.message && typeof obj.message === 'object'
        ? obj.message
        : {}) as Record<string, unknown>;
      if (typeof msg.model === 'string' && msg.model) model = msg.model;
      const msgId = typeof msg.id === 'string' ? msg.id : '';

      const rawContent = msg.content;
      const texts: string[] = [];
      const thinkings: string[] = [];

      if (typeof rawContent === 'string') {
        const cleaned = t === 'user' ? cleanClaudeUserText(rawContent) : rawContent.trim();
        if (cleaned) texts.push(cleaned);
      } else if (Array.isArray(rawContent)) {
        for (const block of rawContent as Record<string, unknown>[]) {
          if (block.type === 'text' && typeof block.text === 'string') {
            const cleaned = t === 'user' ? cleanClaudeUserText(block.text) : block.text.trim();
            if (cleaned) texts.push(cleaned);
          } else if (block.type === 'thinking' && typeof block.thinking === 'string' && block.thinking.trim()) {
            thinkings.push(block.thinking.trim());
          }
        }
      }

      const content = texts.join('\n').trim();
      const thinking = thinkings.join('\n').trim();

      if (t === 'assistant' && msgId) {
        if (!content) {
          if (thinking) {
            const prevIdx = assistantIndexByMsgId.get(msgId);
            if (prevIdx !== undefined) {
              const target = messages[prevIdx];
              target.thinking = target.thinking ? `${target.thinking}\n\n${thinking}` : thinking;
            } else {
              const buf = pendingThinkingByMsgId.get(msgId) || [];
              buf.push(thinking);
              pendingThinkingByMsgId.set(msgId, buf);
            }
          }
          continue;
        }

        const existingIdx = assistantIndexByMsgId.get(msgId);
        if (existingIdx !== undefined) {
          const target = messages[existingIdx];
          target.content = target.content ? `${target.content}\n\n${content}` : content;
          if (thinking) {
            target.thinking = target.thinking ? `${target.thinking}\n\n${thinking}` : thinking;
          }
          continue;
        }

        const pending = pendingThinkingByMsgId.get(msgId) || [];
        pendingThinkingByMsgId.delete(msgId);
        if (thinking) pending.push(thinking);

        assistantIndexByMsgId.set(msgId, messages.length);
        messages.push({
          externalId: String(obj.uuid || msgId || messages.length),
          role: 'assistant',
          content,
          thinking: pending.join('\n\n').trim(),
          createdAt: ts,
        });
        continue;
      }

      if (!content) continue;
      messages.push({
        externalId: String(obj.uuid || messages.length),
        role: t,
        content,
        thinking,
        createdAt: ts,
      });
    }
  }

  if (messages.length === 0) return null;
  const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
  const stat = fs.statSync(filePath);

  return {
    externalId: sessionId,
    platform: 'claude_code',
    title: cleanTitle(customTitle || summaryTitle || firstUser, `Claude Code ${sessionId.slice(0, 8)}`),
    model,
    workspaceCwd: cwd,
    createdAt: firstTime || stat.birthtime.toISOString(),
    updatedAt: lastTime || stat.mtime.toISOString(),
    parseHadBadLines,
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    messages,
  };
}

export function parseGeminiCliSession(filePath: string): CollectedChat | null {
  let obj: Record<string, unknown>;
  try {
    obj = JSON.parse(fs.readFileSync(filePath, 'utf-8')) as Record<string, unknown>;
  } catch {
    return null;
  }
  const rawMessages = Array.isArray(obj.messages) ? (obj.messages as Record<string, unknown>[]) : [];
  const messages: MessageInput[] = [];
  let model = typeof obj.model === 'string' ? obj.model : '';

  for (let i = 0; i < rawMessages.length; i++) {
    const m = rawMessages[i];
    const roleRaw = String(m.type || m.role || '').toLowerCase();
    const role =
      roleRaw === 'user'
        ? 'user'
        : roleRaw === 'gemini' || roleRaw === 'assistant' || roleRaw === 'model'
          ? 'assistant'
          : null;
    if (!role) continue;
    if (typeof m.model === 'string' && m.model) model = m.model;

    const content = extractTextFromUnknown(m.content)
      .replace(/<system-reminder>[\s\S]*?<\/system-reminder>/gi, '')
      .trim();
    if (!content) continue;

    let thinking = '';
    if (typeof m.thinking === 'string') {
      thinking = m.thinking.trim();
    } else if (Array.isArray(m.thoughts)) {
      thinking = (m.thoughts as unknown[])
        .map((th) => {
          if (typeof th === 'string') return th.trim();
          if (th && typeof th === 'object') {
            const to = th as Record<string, unknown>;
            const subj = typeof to.subject === 'string' ? `**${to.subject}**\n` : '';
            const desc = typeof to.description === 'string' ? to.description : typeof to.text === 'string' ? to.text : '';
            return `${subj}${desc}`.trim();
          }
          return '';
        })
        .filter(Boolean)
        .join('\n\n');
    }

    messages.push({
      externalId: String(m.id || i),
      role,
      content,
      thinking,
      createdAt: toIsoTime(m.timestamp),
    });
  }
  if (messages.length === 0) return null;
  const stat = fs.statSync(filePath);
  const extId = String(obj.sessionId || obj.id || path.basename(filePath, '.json'));
  const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
  const explicitTitle =
    typeof obj.title === 'string' && obj.title.trim()
      ? obj.title.trim()
      : typeof obj.summary === 'string' && obj.summary.trim()
        ? obj.summary.trim()
        : '';
  const cwd =
    typeof obj.cwd === 'string'
      ? obj.cwd
      : typeof obj.projectRoot === 'string'
        ? obj.projectRoot
        : typeof obj.workspace === 'string'
          ? obj.workspace
          : '';

  return {
    externalId: extId,
    platform: 'gemini_cli',
    sourceArchive: archiveMetadata(obj),
    title: cleanTitle(explicitTitle || firstUser, `Gemini CLI ${extId.slice(0, 8)}`),
    model: model || 'gemini-cli',
    workspaceCwd: cwd,
    createdAt: toIsoTime(obj.startTime) || stat.birthtime.toISOString(),
    updatedAt: toIsoTime(obj.lastUpdated) || stat.mtime.toISOString(),
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    messages,
  };
}

function readCursorWorkspaceCwd(dbFilePath: string): string {
  const wsJson = path.join(path.dirname(dbFilePath), 'workspace.json');
  if (!fs.existsSync(wsJson)) return '';
  try {
    const parsed = JSON.parse(fs.readFileSync(wsJson, 'utf-8')) as { folder?: string; workspace?: string };
    const uri = parsed.folder || parsed.workspace || '';
    if (uri.startsWith('file://')) {
      return decodeURIComponent(uri.replace(/^file:\/\//, ''));
    }
    return uri;
  } catch {
    return '';
  }
}

function extractCursorBubbleText(b: Record<string, unknown>): string {
  if (typeof b.text === 'string' && b.text.trim()) return b.text.trim();
  if (typeof b.rawText === 'string' && b.rawText.trim()) return b.rawText.trim();
  if (typeof b.content === 'string' && b.content.trim()) return b.content.trim();
  if (typeof b.richText === 'string' && b.richText.trim()) {
    try {
      const rt = JSON.parse(b.richText) as Record<string, unknown>;
      const collect = (node: unknown): string => {
        if (!node || typeof node !== 'object') return '';
        const n = node as Record<string, unknown>;
        if (typeof n.text === 'string') return n.text;
        if (Array.isArray(n.children)) return n.children.map(collect).join('');
        if (n.root) return collect(n.root);
        return '';
      };
      const extracted = collect(rt).trim();
      if (extracted) return extracted;
    } catch {
      return b.richText.trim();
    }
  }
  return '';
}

function extractCursorBubbleRole(b: Record<string, unknown>): 'user' | 'assistant' {
  if (b.type === 1 || b.type === 'user' || b.role === 'user') return 'user';
  return 'assistant';
}

function extractCursorBubbleThinking(b: Record<string, unknown>): string {
  if (typeof b.thinking === 'string') return b.thinking.trim();
  if (b.thinking && typeof b.thinking === 'object') {
    const t = (b.thinking as Record<string, unknown>).text;
    if (typeof t === 'string') return t.trim();
  }
  return '';
}

function parseCursorTabsList(
  tabs: Record<string, unknown>[],
  filePath: string,
  stat: fs.Stats,
  workspaceCwd: string
): CollectedChat[] {
  const out: CollectedChat[] = [];
  for (let idx = 0; idx < tabs.length; idx++) {
    const tab = tabs[idx];
    const bubbles = Array.isArray(tab.bubbles) ? (tab.bubbles as Record<string, unknown>[]) : [];
    const messages: MessageInput[] = [];
    let model = '';
    for (const b of bubbles) {
      const text = extractCursorBubbleText(b);
      if (!text) continue;
      if (typeof b.modelType === 'string' && b.modelType) model = b.modelType;
      messages.push({
        externalId: String(b.id || b.bubbleId || messages.length),
        role: extractCursorBubbleRole(b),
        content: text,
        thinking: extractCursorBubbleThinking(b),
        createdAt: toIsoTime(b.timestamp || b.createdAt),
      });
    }
    if (messages.length === 0) continue;
    const tabId = String(tab.tabId || tab.id || `${path.basename(path.dirname(filePath))}-tab-${idx}`);
    const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
    out.push({
      externalId: tabId,
      platform: 'cursor',
      sourceArchive: archiveMetadata(tab),
      title: cleanTitle(String(tab.chatTitle || tab.title || firstUser), 'Cursor对话'),
      model,
      workspaceCwd,
      sourcePath: filePath,
      sourceMtimeMs: stat.mtimeMs,
      createdAt: toIsoTime(tab.createdAt) || messages[0].createdAt || stat.birthtime.toISOString(),
      updatedAt: toIsoTime(tab.lastSendTime || tab.updatedAt) || stat.mtime.toISOString(),
      messages,
    });
  }
  return out;
}

function parseCursorComposerObj(
  comp: Record<string, unknown>,
  filePath: string,
  stat: fs.Stats,
  workspaceCwd: string,
  bubbleLookup?: (composerId: string, bubbleId: string) => Record<string, unknown> | null
): CollectedChat | null {
  const compId = String(comp.composerId || comp.id || '');
  if (!compId) return null;

  let rawBubbles: Record<string, unknown>[] = [];
  if (Array.isArray(comp.conversation) && comp.conversation.length > 0) {
    rawBubbles = comp.conversation as Record<string, unknown>[];
  } else if (Array.isArray(comp.bubbles) && comp.bubbles.length > 0) {
    rawBubbles = comp.bubbles as Record<string, unknown>[];
  } else if (bubbleLookup && Array.isArray(comp.fullConversationHeadersOnly)) {
    for (const header of comp.fullConversationHeadersOnly as Record<string, unknown>[]) {
      const bId = String(header.bubbleId || header.id || '');
      if (!bId) continue;
      const resolved = bubbleLookup(compId, bId);
      if (resolved) {
        rawBubbles.push({
          ...resolved,
          type: resolved.type ?? header.type,
          bubbleId: bId,
        });
      }
    }
  }

  const messages: MessageInput[] = [];
  let model = typeof comp.modelConfig === 'object' && comp.modelConfig
    ? String((comp.modelConfig as Record<string, unknown>).modelName || '')
    : '';

  for (const b of rawBubbles) {
    const text = extractCursorBubbleText(b);
    if (!text) continue;
    if (typeof b.modelType === 'string' && b.modelType) model = b.modelType;
    messages.push({
      externalId: String(b.bubbleId || b.id || messages.length),
      role: extractCursorBubbleRole(b),
      content: text,
      thinking: extractCursorBubbleThinking(b),
      createdAt: toIsoTime(b.createdAt || b.timestamp),
    });
  }

  // Fallback for single-prompt draft composer with text only
  if (messages.length === 0 && typeof comp.text === 'string' && comp.text.trim()) {
    messages.push({
      externalId: `${compId}-0`,
      role: 'user',
      content: comp.text.trim(),
      createdAt: toIsoTime(comp.createdAt),
    });
  }

  if (messages.length === 0) return null;
  const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
  return {
    externalId: `composer-${compId}`,
    platform: 'cursor',
    sourceArchive: archiveMetadata(comp),
    title: cleanTitle(String(comp.name || comp.title || firstUser), `Cursor Composer ${compId.slice(0, 8)}`),
    model,
    workspaceCwd,
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    createdAt: toIsoTime(comp.createdAt) || stat.birthtime.toISOString(),
    updatedAt: toIsoTime(comp.lastUpdatedAt || comp.updatedAt) || stat.mtime.toISOString(),
    messages,
  };
}

export function parseCursorDb(filePath: string): UpsertConversationInput[] {
  const isolated = readLiveSource<CollectedChat[]>({ kind: 'cursor', file: filePath });
  if (isolated) return isolated;
  const results: UpsertConversationInput[] = [];
  const seenIds = new Set<string>();
  const addResult = (conv: UpsertConversationInput | null) => {
    if (!conv || seenIds.has(conv.externalId)) return;
    seenIds.add(conv.externalId);
    results.push(conv);
  };

  const stat = fs.statSync(filePath);
  const workspaceCwd = readCursorWorkspaceCwd(filePath);
  const { db, close } = openSourceDatabase(filePath);
  try {
    db.exec('PRAGMA busy_timeout = 3000;');
    db.exec('PRAGMA query_only = ON;');
    db.exec('PRAGMA trusted_schema = OFF; BEGIN;');

    const tables = new Set(
      (
        db
          .prepare("SELECT name FROM sqlite_master WHERE type = 'table'")
          .all() as { name: string }[]
      ).map((r) => r.name)
    );

    // 1. ItemTable (workspaceStorage & legacy globalStorage)
    if (tables.has('ItemTable')) {
      const rows = db
        .prepare(
          `SELECT key, value FROM ItemTable
           WHERE key IN (
             'workbench.panel.aichat.view.aichat.chatdata',
             'composer.composerData',
             'composerData',
             'aiService.prompts',
             'aiService.generations'
           )`
        )
        .all() as Array<{ key: string; value?: string }>;

      const kv = new Map<string, string>();
      for (const r of rows) {
        if (typeof r.value === 'string' && r.value) kv.set(r.key, r.value);
      }

      // 1a. Classic chatdata
      const chatRaw = kv.get('workbench.panel.aichat.view.aichat.chatdata');
      if (chatRaw) {
        try {
          const parsed = JSON.parse(chatRaw) as Record<string, unknown>;
          if (Array.isArray(parsed.tabs)) {
            for (const c of parseCursorTabsList(
              parsed.tabs as Record<string, unknown>[],
              filePath,
              stat,
              workspaceCwd
            )) {
              addResult(c);
            }
          }
        } catch {
          // ignore invalid JSON
        }
      }

      // 1b. Workspace composer.composerData / composerData
      for (const key of ['composer.composerData', 'composerData']) {
        const compRaw = kv.get(key);
        if (!compRaw) continue;
        try {
          const parsed = JSON.parse(compRaw) as unknown;
          const composers: Record<string, unknown>[] = Array.isArray(parsed)
            ? (parsed as Record<string, unknown>[])
            : parsed && typeof parsed === 'object' && Array.isArray((parsed as Record<string, unknown>).allComposers)
              ? ((parsed as Record<string, unknown>).allComposers as Record<string, unknown>[])
              : parsed && typeof parsed === 'object' && (parsed as Record<string, unknown>).composerId
                ? [parsed as Record<string, unknown>]
                : [];
          for (const comp of composers) {
            addResult(parseCursorComposerObj(comp, filePath, stat, workspaceCwd));
          }
        } catch {
          // ignore invalid JSON
        }
      }

      // 1c. aiService.prompts (supports both { tabs: [...] } and prompt array [{ text }])
      const promptsRaw = kv.get('aiService.prompts');
      if (promptsRaw) {
        try {
          const parsed = JSON.parse(promptsRaw) as unknown;
          if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
            const po = parsed as Record<string, unknown>;
            if (Array.isArray(po.tabs)) {
              for (const c of parseCursorTabsList(
                po.tabs as Record<string, unknown>[],
                filePath,
                stat,
                workspaceCwd
              )) {
                addResult(c);
              }
            }
          } else if (Array.isArray(parsed) && results.length === 0) {
            const promptMessages: MessageInput[] = [];
            for (let i = 0; i < parsed.length; i++) {
              const p = parsed[i] as Record<string, unknown>;
              const text = typeof p?.text === 'string' ? p.text.trim() : '';
              if (!text) continue;
              promptMessages.push({
                externalId: `prompt-${i}`,
                role: 'user',
                content: text,
                createdAt: toIsoTime(p.unixMs || p.timestamp),
              });
            }
            if (promptMessages.length > 0) {
              const wsId = path.basename(path.dirname(filePath));
              addResult({
                externalId: `cursor-prompts-${wsId}`,
                platform: 'cursor',
                title: cleanTitle(promptMessages[0].content, `Cursor历史提示 ${wsId.slice(0, 8)}`),
                workspaceCwd,
                sourcePath: filePath,
                sourceMtimeMs: stat.mtimeMs,
                createdAt: promptMessages[0].createdAt || stat.birthtime.toISOString(),
                updatedAt: stat.mtime.toISOString(),
                messages: promptMessages,
              });
            }
          }
        } catch {
          // ignore invalid JSON
        }
      }
    }

    // 2. cursorDiskKV (Cursor 0.43+ globalStorage/state.vscdb)
    if (tables.has('cursorDiskKV')) {
      const composerRows = db
        .prepare("SELECT key, value FROM cursorDiskKV WHERE key LIKE 'composerData:%'")
        .all() as Array<{ key: string; value?: string }>;

      if (composerRows.length > 0) {
        const bubbleStmt = db.prepare('SELECT value FROM cursorDiskKV WHERE key = ? LIMIT 1');
        const lookupBubble = (composerId: string, bubbleId: string): Record<string, unknown> | null => {
          try {
            const row = bubbleStmt.get(`bubbleId:${composerId}:${bubbleId}`) as { value?: string } | undefined;
            if (!row?.value) return null;
            return JSON.parse(row.value) as Record<string, unknown>;
          } catch {
            return null;
          }
        };

        for (const row of composerRows) {
          if (!row.value) continue;
          try {
            const comp = JSON.parse(row.value) as Record<string, unknown>;
            if (!comp.composerId) {
              comp.composerId = row.key.replace(/^composerData:/, '');
            }
            addResult(parseCursorComposerObj(comp, filePath, stat, workspaceCwd, lookupBubble));
          } catch {
            // ignore corrupt row
          }
        }
      }
    }
  } finally {
    try {
      close();
    } catch {
      // ignore
    }
  }
  return results;
}

function collectOpenCodeSplitMessages(sessionFile: string, sessionId: string): MessageInput[] {
  // OpenCode split storage: .../storage/session/<projectId>/<sessionId>.json
  // messages in: .../storage/message/<sessionId>/*.json
  // parts in: .../storage/part/<messageId>/*.json
  const sessionDir = path.dirname(sessionFile);
  const storageRootCandidates = [
    path.resolve(sessionDir, '..', '..'),
    path.resolve(sessionDir, '..'),
  ];
  let messageDir = '';
  let storageRoot = '';
  for (const cand of storageRootCandidates) {
    const dir = path.join(cand, 'message', sessionId);
    if (fs.existsSync(dir)) {
      messageDir = dir;
      storageRoot = cand;
      break;
    }
  }
  if (!messageDir) return [];

  let msgFiles: string[] = [];
  try {
    msgFiles = fs
      .readdirSync(messageDir)
      .filter((f) => f.endsWith('.json'))
      .map((f) => path.join(messageDir, f));
  } catch {
    return [];
  }

  const loaded: Array<{ sortTs: number; msg: MessageInput }> = [];
  for (const mf of msgFiles) {
    try {
      const mObj = JSON.parse(fs.readFileSync(mf, 'utf-8')) as Record<string, unknown>;
      const role = String(mObj.role || '').toLowerCase();
      if (role !== 'user' && role !== 'assistant') continue;
      const mId = String(mObj.id || path.basename(mf, '.json'));
      const timeObj = (mObj.time && typeof mObj.time === 'object' ? mObj.time : {}) as Record<string, unknown>;
      const createdIso = toIsoTime(timeObj.created || mObj.createdAt);
      const sortTs = createdIso ? new Date(createdIso).getTime() : fs.statSync(mf).mtimeMs;

      const textParts: string[] = [];
      const thinkingParts: string[] = [];

      if (typeof mObj.content === 'string' && mObj.content.trim()) {
        textParts.push(mObj.content.trim());
      } else {
        const partDir = path.join(storageRoot, 'part', mId);
        if (fs.existsSync(partDir)) {
          const pFiles = fs
            .readdirSync(partDir)
            .filter((f) => f.endsWith('.json'))
            .sort();
          for (const pf of pFiles) {
            try {
              const pObj = JSON.parse(fs.readFileSync(path.join(partDir, pf), 'utf-8')) as Record<string, unknown>;
              const pt = String(pObj.type || '');
              if (pt === 'text' && typeof pObj.text === 'string' && pObj.text.trim()) {
                textParts.push(pObj.text.trim());
              } else if ((pt === 'reasoning' || pt === 'thinking') && typeof pObj.text === 'string' && pObj.text.trim()) {
                thinkingParts.push(pObj.text.trim());
              }
            } catch {
              // skip corrupt part
            }
          }
        }
      }

      const content = textParts.join('\n').trim();
      if (!content) continue;
      loaded.push({
        sortTs,
        msg: {
          externalId: mId,
          role,
          content,
          thinking: thinkingParts.join('\n\n').trim(),
          createdAt: createdIso,
        },
      });
    } catch {
      // skip corrupt message
    }
  }

  loaded.sort((a, b) => a.sortTs - b.sortTs);
  return loaded.map((x) => x.msg);
}

export function parseOpenCodeSession(filePath: string): CollectedChat | null {
  let obj: Record<string, unknown>;
  try {
    obj = JSON.parse(fs.readFileSync(filePath, 'utf-8')) as Record<string, unknown>;
  } catch {
    return null;
  }

  const sessionId = String(obj.id || path.basename(filePath, '.json'));
  let parsed: MessageInput[] = [];

  if (Array.isArray(obj.messages)) {
    for (let idx = 0; idx < obj.messages.length; idx++) {
      const m = obj.messages[idx] as Record<string, unknown>;
      const role = String(m.role || '').toLowerCase();
      if (role !== 'user' && role !== 'assistant') continue;
      const content = extractTextFromUnknown(m.content).trim();
      if (!content) continue;
      const thinking = typeof m.thinking === 'string' ? m.thinking.trim() : '';
      parsed.push({
        externalId: String(m.id || idx),
        role,
        content,
        thinking,
        createdAt: toIsoTime(m.createdAt || m.timestamp),
      });
    }
  }

  if (parsed.length === 0) {
    parsed = collectOpenCodeSplitMessages(filePath, sessionId);
  }

  if (parsed.length === 0) return null;
  const stat = fs.statSync(filePath);
  const timeObj = (obj.time && typeof obj.time === 'object' ? obj.time : {}) as Record<string, unknown>;
  const firstUser = parsed.find((m) => m.role === 'user')?.content || parsed[0].content;
  const cwd =
    typeof obj.directory === 'string'
      ? obj.directory
      : typeof obj.cwd === 'string'
        ? obj.cwd
        : '';

  return {
    externalId: sessionId,
    platform: 'opencode',
    sourceArchive: 'archived' in timeObj ? archiveMetadata({ time_archived: timeObj.archived }) : archiveMetadata(obj),
    title: cleanTitle(String(obj.title || firstUser), `OpenCode会话 ${sessionId.slice(0, 8)}`),
    model: typeof obj.model === 'string' ? obj.model : '',
    workspaceCwd: cwd,
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    createdAt: toIsoTime(timeObj.created || obj.createdAt) || stat.birthtime.toISOString(),
    updatedAt: toIsoTime(timeObj.updated || obj.updatedAt) || stat.mtime.toISOString(),
    messages: parsed,
  };
}

export function decompressZstdFrames(buf: Buffer): string {
  return readZstdFrames(buf).text;
}

// Electron 内置的 Node 22 可能把未写完的压缩帧解为部分明文。按帧头和块长定位边界，
// 连校验和也写完后才解压，避免把半条消息当作完整归档。
function zstdFrameEnd(buf: Buffer, start: number): number {
  const magic = buf.readUInt32LE(start);
  if ((magic >>> 4) === 0x184d2a5) return start + 8 + buf.readUInt32LE(start + 4);
  if (magic !== 0xfd2fb528) throw new LogGapError('无效的 Zstd 帧头');
  const descriptor = buf.readUInt8(start + 4);
  const singleSegment = Boolean(descriptor & 0x20);
  const dictionarySize = [0, 1, 2, 4][descriptor & 3];
  const contentSize = [singleSegment ? 1 : 0, 2, 4, 8][descriptor >>> 6];
  let cursor = start + 5 + (singleSegment ? 0 : 1) + dictionarySize + contentSize;
  while (cursor + 3 <= buf.length) {
    const block = buf.readUIntLE(cursor, 3);
    const type = (block >>> 1) & 3;
    if (type === 3) throw new LogGapError('无效的 Zstd 块类型');
    cursor += 3 + (type === 1 ? 1 : block >>> 3);
    if (block & 1) return cursor + (descriptor & 4 ? 4 : 0);
  }
  throw new LogGapError('压缩帧未完整写入');
}

function readZstdFrames(buf: Buffer): { text: string; partial: boolean } {
  if (buf.length === 0) return { text: '', partial: false };
  if (typeof zlib.zstdDecompressSync !== 'function') {
    throw new Error('当前Node运行环境不支持内置zlib.zstdDecompressSync（需Node >= 22.15）');
  }

  // Multi-frame concatenated Zstd (used by DeepSeek Harness append-only session.v4.jsonl.zstd)
  const parts: Buffer[] = [];
  let pos = 0;
  while (pos < buf.length) {
    try {
      const end = zstdFrameEnd(buf, pos);
      if (end > buf.length) throw new LogGapError('压缩帧未完整写入');
      const frame = zlib.zstdDecompressSync(buf.subarray(pos, end));
      pos = end;
      // Single-frame fast path
      if (!parts.length && pos === buf.length) return { text: frame.toString('utf-8'), partial: false };
      parts.push(frame);
    } catch (error) {
      if (!parts.length) throw new LogGapError('压缩帧不完整或已损坏', { cause: error });
      // If tail frame was half-written during an active session, salvage already-decompressed frames
      break;
    }
  }
  return { text: Buffer.concat(parts).toString('utf-8'), partial: pos < buf.length };
}

function extractDshContentBlocks(rawContent: unknown): { texts: string[]; thinkings: string[] } {
  const texts: string[] = [];
  const thinkings: string[] = [];

  if (typeof rawContent === 'string') {
    if (rawContent.trim()) texts.push(rawContent.trim());
    return { texts, thinkings };
  }
  if (!Array.isArray(rawContent)) return { texts, thinkings };

  for (const item of rawContent) {
    if (typeof item === 'string') {
      if (item.trim()) texts.push(item.trim());
      continue;
    }
    if (!item || typeof item !== 'object') continue;
    const b = item as Record<string, unknown>;
    const btype = String(b.type || '').toLowerCase();
    if (btype === 'reasoning' || btype === 'thinking') {
      const th =
        typeof b.text === 'string'
          ? b.text
          : typeof b.thinking === 'string'
            ? b.thinking
            : typeof b.content === 'string'
              ? b.content
              : '';
      if (th.trim()) thinkings.push(th.trim());
    } else if (btype === 'text' || btype === 'output_text' || btype === 'input_text' || !btype) {
      const txt = typeof b.text === 'string' ? b.text : typeof b.content === 'string' ? b.content : '';
      if (txt.trim()) texts.push(txt.trim());
    }
  }
  return { texts, thinkings };
}

const DSH_SESSION_FILE = /^session(?:\.v(\d+))?\.jsonl(?:\.zstd)?$/i;
const DSH_SURFACE_TYPES = new Set(['system/message', 'developer/message', 'user/message', 'assistant/message', 'tool/result']);
// 对照 DSH v4 的会话事件目录。反馈撤销、任务结算等日志事件不改变用户原文。
const DSH_V4_LOG_TYPES = new Set([
  'action-cards/decision', 'agent-preset/selected', 'agent/inbox/spliced', 'approval/asked', 'approval/decided',
  'approval/policy', 'assistant/attempt', 'command/done', 'command/run', 'compaction/end', 'compaction/prune',
  'compaction/start', 'compaction/summary', 'deliverables/presented', 'feedback/message-delete', 'feedback/message-put',
  'feedback/record', 'goal/change', 'hook/invoked', 'hook/result', 'image/offload', 'job/registered', 'job/settled',
  'llm/retry', 'llm/retry-started', 'model/selection', 'permission/preset', 'plan/mode', 'request/context',
  'request/header', 'sandbox/mode', 'schedule/change', 'session-log-deepseek/delivery-accepted', 'session/end-seed',
  'session/title', 'session/title-llm-request', 'step/end', 'step/start', 'subagent/catalog', 'subagent/descriptor',
  'subagent/model-selection-policy', 'team/member', 'team/message/delivered', 'team/message/queued', 'team/mode',
  'team/task', 'todo/write', 'tool-workflow/agent-end', 'tool-workflow/agent-start', 'tool-workflow/run-end',
  'tool-workflow/run-start', 'tool/call', 'tool/ptc-dispatch', 'tool/ptc-dispatch-start', 'turn/end', 'turn/start',
  'web/deepseek-search-llm-request', 'working-directory/change', 'workspace-root/change', 'workspace/changes',
]);

// DSH 的 surface 是模型上下文。压缩、提示词更新和工具裁剪都会替换其中的节点，
// 人看到的聊天记录只取原始追加事件，不能拿替换副本覆盖或重复收录原文。
function trackDshReplacement(
  event: Record<string, unknown>,
  version: number,
  surface: number[],
  lineCount: number
): void {
  const op = event.surfaceOp as Record<string, unknown> | null;
  if (!op || op.op !== 'replace' || Object.keys(op).length !== 3) {
    throw new LogGapError('无法识别 DSH 消息操作，已暂停该文件归档');
  }
  // v0 至 v2 的端点名为 start/end，v3 起改用 startSeq/endSeq。端点顺序由当前上下文决定。
  const first = surface.indexOf((version < 3 ? op.start : op.startSeq) as number);
  const last = surface.indexOf((version < 3 ? op.end : op.endSeq) as number);
  const seq = event.seq as number;
  if (first < 0 || last < first || !Number.isSafeInteger(seq) || !Array.isArray(event.sourceEventSeqs)) {
    throw new LogGapError('DSH 替换范围或来源缺失，已暂停该文件归档');
  }
  const sources = new Set<number>();
  for (const ref of event.sourceEventSeqs) {
    // 连续的来源序号可压缩为闭区间，最多展开到日志的实际行数。
    const [start, end] = Array.isArray(ref) ? ref : [ref, ref];
    if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || end < start ||
        end >= seq || end >= lineCount || (Array.isArray(ref) && ref.length !== 2)) {
      throw new LogGapError('DSH 替换来源序号异常，已暂停该文件归档');
    }
    for (let n = start; n <= end; n++) {
      if (sources.has(n)) throw new LogGapError('DSH 替换来源重复，已暂停该文件归档');
      sources.add(n);
    }
  }
  if (surface.slice(first, last + 1).some((n) => !sources.has(n))) {
    throw new LogGapError('DSH 替换来源不完整，已暂停该文件归档');
  }
  surface.splice(first, last - first + 1, seq);
}

export function parseDeepSeekHarnessSession(filePath: string): UpsertConversationInput | null {
  const stat = fs.statSync(filePath);
  if (stat.size === 0) return null;
  const match = DSH_SESSION_FILE.exec(path.basename(filePath));
  const fileVersion = match ? Number(match[1] || 0) : undefined;
  if (fileVersion !== undefined && fileVersion > 4) {
    throw new LogGapError('暂不支持此 DSH 文件版本，已暂停该文件归档');
  }

  const { text: rawText, partial } = filePath.endsWith('.zstd')
    ? readZstdFrames(fs.readFileSync(filePath))
    : { text: fs.readFileSync(filePath, 'utf-8'), partial: false };
  if (partial && !rawText.trim()) throw new LogGapError('压缩帧未完整写入');
  if (!rawText.trim()) return null;

  const lines = rawText.split('\n');
  const messages: MessageInput[] = [];
  let pendingReasoning: string[] = [];
  let sessionId = path.basename(path.dirname(filePath)) || path.basename(filePath).replace(/\.jsonl(?:\.zstd)?$/, '');
  let cwd = '';
  let model = '';
  let explicitTitle = '';
  let titleFromProvider = false;
  let firstTime = '';
  let lastTime = '';
  let parseHadBadLines = partial;
  let expectedSeq: number | undefined;
  let version4 = false;
  let version = fileVersion ?? 0;
  let hasHeader = false;
  const surface: number[] = [];

  for (const line of lines) {
    if (!line.trim()) continue;
    let obj: Record<string, unknown>;
    try {
      obj = JSON.parse(line) as Record<string, unknown>;
    } catch {
      parseHadBadLines = true;
      continue;
    }

    if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
      parseHadBadLines = true;
      continue;
    }
    const t = String(obj.type || '');
    const ts = toIsoTime(obj.time ?? obj.createdAt ?? obj.timestamp);
    if (ts) {
      if (!firstTime) firstTime = ts;
      lastTime = ts;
    }

    // Session header (DSH v4)
    if (t === 'session') {
      if (hasHeader) throw new LogGapError('DSH 会话头重复，已暂停该文件归档');
      hasHeader = true;
      if (obj.version !== undefined) {
        if (typeof obj.version !== 'number' || !Number.isInteger(obj.version) || obj.version < 0 || obj.version > 4) {
          throw new LogGapError('暂不支持此 DSH 会话版本，已暂停该文件归档');
        }
        if (fileVersion !== undefined && obj.version !== fileVersion) {
          throw new LogGapError('DSH 文件名与会话版本不符，已暂停该文件归档');
        }
        version = obj.version;
      }
      version4 = obj.version === 4;
      if (version4) expectedSeq = 0;
      const depth = Number(obj.delegationDepth || 0);
      // 撤回后的 rewind 子会话有自己的 id，parentSession 只标明来源。
      if (obj.origin === 'subagent' || depth > 0 || Boolean(obj.parentSessionId) || obj.isSubagent === true) {
        return null; // Skip delegated subagent sessions
      }
      if (typeof obj.id === 'string' && obj.id) sessionId = obj.id;
      if (typeof obj.cwd === 'string' && obj.cwd) cwd = obj.cwd;
      const created = toIsoTime(obj.createdAt);
      if (created && !firstTime) firstTime = created;
      continue;
    }

    if (!hasHeader && fileVersion) throw new LogGapError('DSH 会话头缺失，已暂停该文件归档');

    // 序号覆盖所有事件，必须在过滤工具消息和内部提示之前检查。
    if (typeof obj.seq === 'number' && Number.isSafeInteger(obj.seq)) {
      if (expectedSeq !== undefined && obj.seq !== expectedSeq) parseHadBadLines = true;
      expectedSeq = obj.seq + 1;
    } else if (version4) {
      parseHadBadLines = true;
    }

    if (DSH_SURFACE_TYPES.has(t)) {
      if (obj.surfaceOp !== undefined && obj.surfaceOp !== 'append') {
        trackDshReplacement(obj, version, surface, lines.length);
        continue;
      }
      if (typeof obj.seq === 'number') surface.push(obj.seq);
    } else if (obj.surfaceOp !== undefined || (version4 && !DSH_V4_LOG_TYPES.has(t))) {
      if (obj.ignorable === true) continue;
      throw new LogGapError('未识别的 DSH 必需事件，已暂停该文件归档');
    }

    if (t === 'session/title') {
      const data = (obj.data && typeof obj.data === 'object' ? obj.data : obj) as Record<string, unknown>;
      const titleStr = typeof data.title === 'string' ? data.title.trim() : '';
      const srcKind =
        data.source && typeof data.source === 'object'
          ? String((data.source as Record<string, unknown>).kind || '')
          : '';
      if (titleStr && (!titleFromProvider || srcKind === 'provider')) {
        explicitTitle = titleStr;
        if (srcKind === 'provider') titleFromProvider = true;
      }
      continue;
    }

    if (t === 'request/header') {
      const data = (obj.data && typeof obj.data === 'object' ? obj.data : {}) as Record<string, unknown>;
      const header = (data.header && typeof data.header === 'object' ? data.header : {}) as Record<string, unknown>;
      const cfg = (header.config && typeof header.config === 'object' ? header.config : {}) as Record<string, unknown>;
      if (typeof cfg.model === 'string' && cfg.model) model = cfg.model;
      continue;
    }

    if (t === 'user/message' || (t === 'message' && obj.role === 'user') || (!t && obj.role === 'user')) {
      const data = (obj.data && typeof obj.data === 'object' ? obj.data : obj) as Record<string, unknown>;
      const srcObj =
        data.source && typeof data.source === 'object' ? (data.source as Record<string, unknown>) : null;
      // Filter out DSH internal prompt injections (agent-instructions, runtime-context, skill-catalog, etc.)
      if (obj.surfaceOp === 'append' && typeof srcObj?.kind !== 'string') {
        throw new LogGapError('DSH 用户消息缺少来源，已暂停该文件归档');
      }
      if (srcObj && typeof srcObj.kind === 'string' && srcObj.kind !== 'user') {
        continue;
      }
      const { texts } = extractDshContentBlocks(data.content ?? data.text);
      const content = texts.join('\n').trim();
      if (!content) continue;
      pendingReasoning = [];
      messages.push({
        externalId: String(data.id || `dsh-u-${obj.seq ?? messages.length}`),
        role: 'user',
        content,
        createdAt: ts,
      });
      continue;
    }

    if (
      t === 'assistant/message' ||
      (t === 'message' && obj.role === 'assistant') ||
      (!t && obj.role === 'assistant')
    ) {
      const data = (obj.data && typeof obj.data === 'object' ? obj.data : obj) as Record<string, unknown>;
      const msg = (
        data.message && typeof data.message === 'object' ? data.message : data
      ) as Record<string, unknown>;
      const msgSrc =
        msg.source && typeof msg.source === 'object' ? (msg.source as Record<string, unknown>) : null;
      if (msgSrc && typeof msgSrc.model === 'string' && msgSrc.model) {
        model = msgSrc.model;
      }

      const { texts, thinkings } = extractDshContentBlocks(msg.content ?? msg.text);
      for (const extraKey of ['reasoning_content', 'reasoning', 'thinking']) {
        const extra = msg[extraKey] ?? data[extraKey];
        if (typeof extra === 'string' && extra.trim()) {
          thinkings.push(extra.trim());
        }
      }

      const content = texts.join('\n\n').trim();
      const stepThinking = thinkings.join('\n\n').trim();

      if (!content) {
        if (stepThinking) pendingReasoning.push(stepThinking);
        continue;
      }

      const combinedThinking = [...pendingReasoning, ...(stepThinking ? [stepThinking] : [])].join('\n\n').trim();
      pendingReasoning = [];

      messages.push({
        externalId: String(msg.id || `dsh-a-${obj.seq ?? messages.length}`),
        role: 'assistant',
        content,
        thinking: combinedThinking,
        createdAt: ts,
      });
    }
  }

  const firstUser = messages.find((m) => m.role === 'user')?.content;
  if (!firstUser && parseHadBadLines) throw new LogGapError('日志不完整，暂未读到用户消息');
  if (messages.length === 0 || !firstUser) return null;

  return {
    externalId: sessionId,
    platform: 'deepseek_harness',
    title: cleanTitle(explicitTitle || firstUser, `DeepSeek Harness ${sessionId.slice(0, 8)}`),
    model: model || 'deepseek',
    workspaceCwd: cwd,
    createdAt: firstTime || stat.birthtime.toISOString(),
    updatedAt: lastTime || stat.mtime.toISOString(),
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    sourceKind: 'agent_collector',
    parseHadBadLines,
    messages,
  };
}

export function parseWorkBuddySession(filePath: string): UpsertConversationInput | null {
  const parsedClaude = parseClaudeCodeSession(filePath);
  if (parsedClaude) {
    return {
      ...parsedClaude,
      platform: 'workbuddy',
      title: workBuddyWrapped(parsedClaude.title)
        ? workBuddyTitle(parsedClaude.messages, '', parsedClaude.externalId)
        : parsedClaude.title.replace(/^Claude Code\s+/, 'WorkBuddy '),
      sourceKind: 'agent_collector',
    };
  }

  // Fallback for flat { role, content, thinking } JSONL files
  const stat = fs.statSync(filePath);
  const lines = fs.readFileSync(filePath, 'utf-8').split('\n');
  const messages: MessageInput[] = [];
  let sessionId = path.basename(filePath, '.jsonl');
  let title = '';
  let cwd = '';
  let model = '';
  let firstTime = '';
  let lastTime = '';
  let parseHadBadLines = false;

  for (const line of lines) {
    if (!line.trim()) continue;
    let obj: Record<string, unknown>;
    try {
      obj = JSON.parse(line) as Record<string, unknown>;
    } catch {
      parseHadBadLines = true;
      continue;
    }
    if (typeof obj.sessionId === 'string' && obj.sessionId) sessionId = obj.sessionId;
    if (typeof obj.cwd === 'string' && obj.cwd && !cwd) cwd = obj.cwd;
    if (typeof obj.model === 'string' && obj.model) model = obj.model;
    if (typeof obj.title === 'string' && obj.title.trim() && !title) title = obj.title.trim();
    if (obj.type === 'custom-title' && typeof obj.customTitle === 'string') title = obj.customTitle.trim();

    const roleRaw = String(obj.role || '').toLowerCase();
    if (roleRaw !== 'user' && roleRaw !== 'assistant') continue;
    const ts = toIsoTime(obj.timestamp ?? obj.createdAt);
    if (ts) {
      if (!firstTime) firstTime = ts;
      lastTime = ts;
    }
    const content = extractTextFromUnknown(obj.content).trim();
    const thinking = String(obj.thinking || obj.reasoning_content || '').trim();
    if (!content) continue;
    messages.push({
      externalId: String(obj.id || messages.length),
      role: roleRaw,
      content,
      thinking,
      createdAt: ts,
    });
  }

  if (messages.length === 0) return null;
  return {
    externalId: sessionId,
    platform: 'workbuddy',
    title: workBuddyTitle(messages, title, sessionId),
    model,
    workspaceCwd: cwd,
    createdAt: firstTime || stat.birthtime.toISOString(),
    updatedAt: lastTime || stat.mtime.toISOString(),
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    sourceKind: 'agent_collector',
    parseHadBadLines,
    messages,
  };
}

function pickCol(cols: Set<string>, candidates: string[]): string | null {
  for (const c of candidates) {
    if (cols.has(c)) return c;
  }
  return null;
}

function parseMaybeJsonContent(raw: unknown): { content: string; thinking: string } {
  if (typeof raw !== 'string') {
    const { texts, thinkings } = extractDshContentBlocks(raw);
    return { content: texts.join('\n').trim(), thinking: thinkings.join('\n\n').trim() };
  }
  const trimmed = raw.trim();
  if (!trimmed) return { content: '', thinking: '' };
  if (trimmed.startsWith('[') || trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed) as unknown;
      if (Array.isArray(parsed)) {
        const { texts, thinkings } = extractDshContentBlocks(parsed);
        if (texts.length > 0 || thinkings.length > 0) {
          return { content: texts.join('\n').trim(), thinking: thinkings.join('\n\n').trim() };
        }
      } else if (parsed && typeof parsed === 'object') {
        const obj = parsed as Record<string, unknown>;
        const txt = extractTextFromUnknown(obj.content ?? obj.text ?? obj.parts).trim();
        const th = String(obj.thinking || obj.reasoning || obj.reasoning_content || '').trim();
        if (txt || th) return { content: txt, thinking: th };
      }
    } catch {
      // plain text starting with [ or {
    }
  }
  return { content: trimmed, thinking: '' };
}

function parseHermesDb(filePath: string, sourceMtimeMs: number): CollectedChat[] {
  const isolated = readLiveSource<CollectedChat[]>({ kind: 'hermes', file: filePath, sourceMtimeMs });
  if (isolated) return isolated;
  const { db, close } = openSourceDatabase(filePath);
  try {
    db.exec('PRAGMA busy_timeout=3000; PRAGMA query_only=ON; PRAGMA trusted_schema=OFF; BEGIN');
    const columns = (table: string) => new Set(db.prepare('SELECT name FROM pragma_table_info(?)').all(table).map(r => r.name));
    const sessions = columns('sessions');
    const messages = columns('messages');
    const fields = ['id', 'started_at', ...['title', 'cwd', 'model', 'ended_at', 'archived'].filter(k => sessions.has(k))];
    const rows = db.prepare('SELECT ' + fields.join(',') + ' FROM sessions' + (sessions.has('hidden') ? ' WHERE hidden=0' : '')).all();
    // 压缩历史与重写后的活动版本共享同一个显示位置，只收录可见问答。
    const where = ['session_id=?'];
    const visible = ["role IN ('user','assistant')"];
    if (messages.has('active')) where.push(messages.has('compacted') ? '(active=1 OR compacted=1)' : 'active=1');
    if (messages.has('display_kind')) visible.push("COALESCE(display_kind,'') NOT IN ('hidden','failed_turn')");
    if (messages.has('_compressed_summary')) visible.push('COALESCE(_compressed_summary,0)=0');
    if (messages.has('display_metadata')) {
      where.push("CASE WHEN json_valid(display_metadata) THEN COALESCE(json_extract(display_metadata,'$.model_only'),0)=0 ELSE 1 END");
    }
    const source = ' FROM messages WHERE ' + where.join(' AND ');
    const keep = visible.join(' AND ');
    const select = 'SELECT id,role,CAST(content AS BLOB) AS body,timestamp';
    const priority = messages.has('active') ? 'active DESC,id DESC' : 'id DESC';
    const history = db.prepare(messages.has('display_order')
      ? 'SELECT id,role,body,timestamp FROM (' + select + ',display_order,' + keep + ' AS visible,row_number() OVER (' +
        'PARTITION BY display_order,CASE WHEN display_order IS NULL THEN id END ORDER BY ' + priority + ') AS choice' +
        source + ') WHERE choice=1 AND visible ORDER BY COALESCE(display_order,id),id'
      : select + source + ' AND ' + keep + ' ORDER BY id');
    const prefix = 'hermes-' + createHash('sha256').update(path.dirname(filePath)).digest('hex').slice(0, 16) + '-';
    const result: CollectedChat[] = [];
    for (const row of rows) {
      if (typeof row.id !== 'string' || !row.id) continue;
      const lines: MessageInput[] = [];
      for (const msg of history.iterate(row.id)) {
        let content = msg.body instanceof Uint8Array ? Buffer.from(msg.body).toString() : '';
        const attachments: AttachmentInput[] = [];
        if (content.startsWith('\0json:')) {
          const parts = JSON.parse(content.slice(6));
          if (!Array.isArray(parts)) throw new LogGapError('Hermes消息内容不完整');
          content = extractDshContentBlocks(parts).texts.join('\n');
          for (const p of parts) {
            const data = p?.type === 'image' && p.source?.type === 'base64'
              ? 'data:' + p.source.media_type + ';base64,' + p.source.data
              : p?.image_url?.url ?? p?.image_url;
            if (typeof data === 'string' && /^data:image\/[\w.+-]+;base64,/.test(data) && attachments.length < 32) {
              attachments.push({ dataUrl: data, filename: 'hermes-' + msg.id + '-' + (attachments.length + 1) });
            }
          }
        }
        if (!content.trim() && !attachments.length) continue;
        lines.push({ externalId: String(msg.id), role: msg.role === 'user' ? 'user' : 'assistant',
          content: content.trim() ? content : '[图片消息]', attachments, createdAt: toIsoTime(msg.timestamp) });
      }
      if (!lines.length) continue;
      const first = lines.find(m => m.role === 'user') ?? lines[0];
      result.push({
        externalId: prefix + row.id, platform: 'hermes',
        sourceArchive: archiveMetadata(row),
        title: cleanTitle(String(row.title || first.content), 'Hermes ' + row.id.slice(0, 8)),
        model: String(row.model || ''), workspaceCwd: String(row.cwd || ''),
        createdAt: toIsoTime(row.started_at) ?? lines[0].createdAt,
        updatedAt: lines[lines.length - 1].createdAt ?? toIsoTime(row.ended_at),
        sourcePath: filePath, sourceMtimeMs, sourceKind: 'agent_collector', messages: lines,
      });
    }
    return result;
  } finally {
    close();
  }
}

function readZCodeParts(
  db: DatabaseSync,
  filePath: string,
  columns: (table: string) => Set<string>
): CollectedChat[] {
  const stat = fs.statSync(filePath);
  const sourceMtimeMs = getEffectiveFileMtime('zcode', filePath);
  const messages = columns('message');
  const parts = columns('part');
  const order = ['s.id', messages.has('sequence') && 'm.sequence', 'm.time_created', 'm.id',
    parts.has('sequence') && 'p.sequence', parts.has('time_created') && 'p.time_created', 'p.id'];
  const sessions = columns('session');
  const archived = sessions.has('time_archived') ? 's.time_archived,' : '';
  const where = sessions.has('time_deleted') ? 'AND (s.time_deleted IS NULL OR s.time_deleted=0)' : '';
  const rows = db.prepare(`SELECT ${archived}s.id AS sid,s.title,s.directory,s.time_created AS created,s.time_updated AS updated,
    m.id AS mid,m.time_created AS stamp,m.data AS message,p.data AS part
    FROM session s JOIN message m ON m.session_id=s.id
    JOIN part p ON p.session_id=s.id AND p.message_id=m.id
    WHERE CASE WHEN json_valid(p.data) THEN json_extract(p.data,'$.type') IN ('text','reasoning','thinking') ELSE 1 END
    ${where} ORDER BY ${order.filter(Boolean).join(',')}`).iterate();
  const results: CollectedChat[] = [];
  let current: CollectedChat | undefined;
  let previous = '';
  for (const row of rows) {
    const id = 'zcode-' + row.sid;
    if (current?.externalId !== id) {
      current = {
        sourceArchive: archiveMetadata(row),
        externalId: id, platform: 'zcode', title: String(row.title ?? ''), workspaceCwd: String(row.directory || ''),
        createdAt: toIsoTime(row.created) || stat.birthtime.toISOString(),
        updatedAt: toIsoTime(row.updated) || stat.mtime.toISOString(),
        sourcePath: filePath, sourceMtimeMs,
        sourceKind: 'agent_collector', messages: [],
      };
      previous = '';
      results.push(current);
    }
    let part: AgentEntry;
    let message: AgentEntry;
    try {
      part = JSON.parse(String(row.part));
      message = JSON.parse(String(row.message));
    } catch {
      current.parseHadBadLines = true;
      continue;
    }
    if (!part || !message || typeof part !== 'object' || typeof message !== 'object') {
      current.parseHadBadLines = true;
      continue;
    }
    if (part.synthetic || part.ignored || typeof part.text !== 'string' || !part.text.trim()) continue;
    const thought = part.type === 'reasoning' || part.type === 'thinking';
    if (!thought && part.type !== 'text') continue;
    if (message.role !== 'user' && message.role !== 'assistant') continue;
    const model = message.modelID || (message.model as AgentEntry)?.modelID;
    if (typeof model === 'string') current.model = model;
    if (!current.messages.length || previous !== String(row.mid)) {
      previous = String(row.mid);
      current.messages.push({ externalId: previous, role: message.role, content: '', createdAt: toIsoTime(row.stamp) });
    }
    const m = current.messages[current.messages.length - 1];
    if (thought) m.thinking = m.thinking ? m.thinking + '\n\n' + part.text : part.text;
    else m.content = m.content ? m.content + '\n' + part.text : part.text;
  }
  for (const conv of results) {
    if (!conv.messages.length) continue;
    for (const msg of conv.messages) msg.content ||= '(仅思考内容)';
    conv.title = cleanTitle(conv.title || conv.messages.find(m => m.role === 'user')?.content || conv.messages[0].content, 'ZCode');
  }
  return results.filter(conv => conv.messages.length || conv.parseHadBadLines);
}

export function parseZCodeDb(filePath: string): CollectedChat[] {
  const isolated = readLiveSource<CollectedChat[]>({ kind: 'zcode', file: filePath });
  if (isolated) return isolated;
  const results: CollectedChat[] = [];
  const stat = fs.statSync(filePath);
  const { db, close } = openSourceDatabase(filePath);

  try {
    db.exec('PRAGMA busy_timeout = 3000;');
    db.exec('PRAGMA query_only = ON;');
    db.exec('PRAGMA trusted_schema = OFF; BEGIN;');

    const tableRows = db
      .prepare("SELECT name FROM sqlite_master WHERE type = 'table'")
      .all() as { name: string }[];
    const tables = new Map<string, string>();
    for (const r of tableRows) {
      tables.set(r.name.toLowerCase(), r.name);
    }

    const msgTable =
      tables.get('messages') ||
      tables.get('chat_messages') ||
      tables.get('turns') ||
      tables.get('session_messages');
    const getTableCols = (tName: string): Set<string> => {
      const info = db!.prepare(`PRAGMA table_info("${tName.replace(/"/g, '""')}")`).all() as Array<{ name: string }>;
      return new Set(info.map((c) => c.name));
    };

    if (tables.has('session') && tables.has('message') && tables.has('part')) {
      return readZCodeParts(db, filePath, getTableCols);
    }
    if (!msgTable) throw new Error('无法识别ZCode会话表结构，请检查客户端版本');

    const sessionTable =
      tables.get('sessions') || tables.get('conversations') || tables.get('chats') || null;
    const sessionMetaById = new Map<
      string,
      { title: string; cwd: string; model: string; sourceArchive: SourceArchive; createdAt?: string; updatedAt?: string }
    >();

    if (sessionTable) {
      const sCols = getTableCols(sessionTable);
      const idCol = pickCol(sCols, ['id', 'session_id', 'conversation_id', 'uuid']);
      const titleCol = pickCol(sCols, ['title', 'name', 'summary']);
      const cwdCol = pickCol(sCols, ['cwd', 'workspace', 'workspace_cwd', 'project_path', 'directory']);
      const modelCol = pickCol(sCols, ['model', 'model_name']);
      const createdCol = pickCol(sCols, ['created_at', 'createdAt', 'timestamp']);
      const updatedCol = pickCol(sCols, ['updated_at', 'updatedAt', 'last_active_at']);
      if (idCol) {
        const sRows = db
          .prepare(`SELECT * FROM "${sessionTable.replace(/"/g, '""')}"`)
          .all() as Record<string, unknown>[];
        for (const row of sRows) {
          const sid = String(row[idCol] || '').trim();
          if (!sid) continue;
          sessionMetaById.set(sid, {
            sourceArchive: archiveMetadata(row),
            title: titleCol && typeof row[titleCol] === 'string' ? row[titleCol] : '',
            cwd: cwdCol && typeof row[cwdCol] === 'string' ? row[cwdCol] : '',
            model: modelCol && typeof row[modelCol] === 'string' ? row[modelCol] : '',
            createdAt: createdCol ? toIsoTime(row[createdCol]) : undefined,
            updatedAt: updatedCol ? toIsoTime(row[updatedCol]) : undefined,
          });
        }
      }
    }

    const mCols = getTableCols(msgTable);
    const mSessionCol = pickCol(mCols, ['session_id', 'conversation_id', 'chat_id', 'thread_id']);
    const mRoleCol = pickCol(mCols, ['role', 'sender', 'author', 'type']);
    const mContentCol = pickCol(mCols, ['content', 'text', 'body', 'message', 'parts']);
    const mThinkCol = pickCol(mCols, ['thinking', 'reasoning', 'reasoning_content']);
    const mIdCol = pickCol(mCols, ['id', 'message_id', 'uuid']);
    const mTimeCol = pickCol(mCols, ['created_at', 'createdAt', 'timestamp', 'updated_at']);
    const mSeqCol = pickCol(mCols, ['seq', 'sequence', 'ordinal', 'idx', 'id']);

    if (!mSessionCol || !mRoleCol || !mContentCol) throw new Error('无法识别ZCode会话表结构，请检查客户端版本');

    const orderClause = mSeqCol
      ? `ORDER BY "${mSeqCol.replace(/"/g, '""')}" ASC`
      : mTimeCol
        ? `ORDER BY "${mTimeCol.replace(/"/g, '""')}" ASC`
        : '';

    const msgRows = db
      .prepare(`SELECT * FROM "${msgTable.replace(/"/g, '""')}" ${orderClause}`)
      .all() as Record<string, unknown>[];

    const msgsBySession = new Map<string, MessageInput[]>();
    for (const row of msgRows) {
      const sid = String(row[mSessionCol] || '').trim();
      if (!sid) continue;
      const roleRaw = String(row[mRoleCol] || '').toLowerCase();
      const role: 'user' | 'assistant' | null =
        roleRaw === 'user' || roleRaw === 'human'
          ? 'user'
          : roleRaw === 'assistant' || roleRaw === 'model' || roleRaw === 'ai'
            ? 'assistant'
            : null;
      if (!role) continue;

      const parsedBody = parseMaybeJsonContent(row[mContentCol]);
      const explicitThink = mThinkCol && typeof row[mThinkCol] === 'string' ? row[mThinkCol].trim() : '';
      const thinking = [explicitThink, parsedBody.thinking].filter(Boolean).join('\n\n').trim();
      const content = parsedBody.content;
      if (!content && !thinking) continue;

      const list = msgsBySession.get(sid) || [];
      list.push({
        externalId: String((mIdCol ? row[mIdCol] : undefined) ?? list.length),
        role,
        content: content || '(仅思考内容)',
        thinking,
        createdAt: mTimeCol ? toIsoTime(row[mTimeCol]) : undefined,
      });
      msgsBySession.set(sid, list);
    }

    for (const [sid, messages] of msgsBySession.entries()) {
      if (messages.length === 0) continue;
      const meta = sessionMetaById.get(sid);
      const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
      results.push({
        externalId: `zcode-${sid}`,
        platform: 'zcode',
        sourceArchive: meta?.sourceArchive,
        title: cleanTitle(meta?.title || firstUser, `ZCode会话 ${sid.slice(0, 8)}`),
        model: meta?.model || '',
        workspaceCwd: meta?.cwd || '',
        createdAt: meta?.createdAt || messages[0].createdAt || stat.birthtime.toISOString(),
        updatedAt: meta?.updatedAt || messages[messages.length - 1].createdAt || stat.mtime.toISOString(),
        sourcePath: filePath,
        sourceMtimeMs: stat.mtimeMs,
        sourceKind: 'agent_collector',
        messages,
      });
    }
  } finally {
    try {
      close();
    } catch {
      // ignore
    }
  }

  return results;
}

export function parseQwenWorkSession(filePath: string): UpsertConversationInput | null {
  const stat = fs.statSync(filePath);
  if (stat.size === 0) return null;

  const base = path.basename(filePath).toLowerCase();
  if (
    base === 'settings.json' ||
    base === 'config.json' ||
    base === 'auth.json' ||
    base === 'credentials.json' ||
    base === 'package.json' ||
    base.startsWith('mcp')
  ) {
    return null;
  }

  if (filePath.endsWith('.jsonl')) {
    // Try Claude/WorkBuddy style first, then generic role JSONL
    const claudeStyle = parseWorkBuddySession(filePath);
    if (claudeStyle) {
      return {
        ...claudeStyle,
        platform: 'qwen_work',
        title: claudeStyle.title.replace(/^WorkBuddy(?:会话)?\s+/, '千问办公 '),
        sourceKind: 'agent_collector',
      };
    }
    return null;
  }

  return parseLocalChatJson(filePath, 'qwen_work', stat);
}

function parseLocalChatJson(
  filePath: string,
  platform: 'qwen_work' | 'grok_bot',
  stat = fs.statSync(filePath)
): CollectedChat | null {
  const isGrok = platform === 'grok_bot';
  let parsed: unknown;
  try {
    parsed = JSON.parse(fs.readFileSync(filePath, 'utf-8'));
  } catch {
    if (isGrok) throw new Error('Grok Bot导出文件不是完整JSON');
    return null;
  }

  const obj =
    parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : null;
  const rawList = Array.isArray(parsed)
    ? (parsed as Record<string, unknown>[])
    : obj && Array.isArray(obj.messages)
      ? (obj.messages as Record<string, unknown>[])
      : obj && Array.isArray(obj.history)
        ? (obj.history as Record<string, unknown>[])
        : obj && Array.isArray(obj.turns)
          ? (obj.turns as Record<string, unknown>[])
          : isGrok && Array.isArray(obj?.responses)
            ? (obj.responses as Record<string, unknown>[])
            : [];

  if (rawList.length === 0) return null;

  const messages: MessageInput[] = [];
  let model = obj && typeof obj.model === 'string' ? obj.model : '';

  for (let i = 0; i < rawList.length; i++) {
    const m = rawList[i];
    if (!m || typeof m !== 'object') continue;
    const entry = isGrok && m.response && typeof m.response === 'object'
      ? m.response as Record<string, unknown>
      : m;
    const roleRaw = String(entry.role || entry.sender || entry.type || '').toLowerCase();
    const role: 'user' | 'assistant' | null =
      roleRaw === 'user' || roleRaw === 'human'
        ? 'user'
        : roleRaw === 'assistant' || roleRaw === 'model' || roleRaw === (isGrok ? 'grok' : 'qwen')
          ? 'assistant'
          : null;
    if (!role) continue;
    if (typeof entry.model === 'string' && entry.model) model = entry.model;

    const { texts, thinkings } = extractDshContentBlocks(
      entry.content ?? entry.parts ?? entry.text ?? (isGrok ? entry.message : undefined)
    );
    const extraThink = String(entry.thinking || entry.reasoning_content || entry.reasoning || '').trim();
    if (extraThink) thinkings.push(extraThink);
    const content = texts.join('\n').trim();
    const thinking = thinkings.join('\n\n').trim();
    if (!content) continue;

    messages.push({
      externalId: String(entry.id ?? entry.responseId ?? i),
      role,
      content,
      thinking,
      createdAt: toIsoTime(entry.timestamp ?? entry.createdAt ?? entry.created_at ?? entry.createTime),
    });
  }

  if (messages.length === 0) return null;
  const sessionId = String(obj?.sessionId || obj?.id || (isGrok && obj?.conversationId) ||
    (isGrok ? filePath : path.basename(filePath, path.extname(filePath))));
  const firstUser = messages.find((m) => m.role === 'user')?.content || messages[0].content;
  const titleStr = obj && typeof obj.title === 'string' ? obj.title : obj && typeof obj.name === 'string' ? obj.name : '';
  const cwd =
    obj && typeof obj.cwd === 'string'
      ? obj.cwd
      : obj && typeof obj.workspace === 'string'
        ? obj.workspace
        : '';

  return {
    externalId: sessionId,
    platform,
    sourceArchive: archiveMetadata(obj),
    title: cleanTitle(titleStr || firstUser, `${PLATFORM_META[platform].name} ${sessionId.slice(0, 8)}`),
    model: model || (isGrok ? 'grok' : 'qwen'),
    workspaceCwd: cwd,
    createdAt: toIsoTime(obj?.createdAt ?? obj?.startTime) || stat.birthtime.toISOString(),
    updatedAt: toIsoTime(obj?.updatedAt ?? obj?.lastUpdated) || stat.mtime.toISOString(),
    sourcePath: filePath,
    sourceMtimeMs: stat.mtimeMs,
    sourceKind: 'agent_collector',
    messages,
  };
}

function findAntigravityTranscripts(brainDir: string): string[] {
  const out: string[] = [];
  if (!fs.existsSync(brainDir)) return out;

  const addTranscript = (dir: string) => {
    const logs = path.join(dir, '.system_generated', 'logs');
    for (const name of ['transcript.jsonl', 'transcript_full.jsonl']) {
      const candidate = path.join(logs, name);
      if (fs.existsSync(candidate)) {
        out.push(candidate);
        return;
      }
    }
  };
  addTranscript(brainDir);

  let entries: fs.Dirent[];
  try {
    entries = fs.readdirSync(brainDir, { withFileTypes: true });
  } catch {
    return out;
  }
  for (const entry of entries) {
    if (!entry.isDirectory() || entry.name.startsWith('.')) continue;
    addTranscript(path.join(brainDir, entry.name));
  }
  return out;
}

function findCursorDbFiles(cursorStorageDir: string): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const add = (p: string) => {
    const resolved = path.resolve(p);
    if (!seen.has(resolved) && fs.existsSync(p)) {
      seen.add(resolved);
      out.push(p);
    }
  };

  if (fs.existsSync(cursorStorageDir)) {
    add(path.join(cursorStorageDir, 'state.vscdb'));
    try {
      const entries = fs.readdirSync(cursorStorageDir, { withFileTypes: true });
      for (const entry of entries) {
        if (!entry.isDirectory()) continue;
        add(path.join(cursorStorageDir, entry.name, 'state.vscdb'));
      }
    } catch {
      // ignore unreadable directory
    }
  }

  const globalDb = path.join(path.dirname(cursorStorageDir), 'globalStorage', 'state.vscdb');
  add(globalDb);
  return out;
}

function findQwenWorkFiles(dirs: string[]): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const skipNames = new Set([
    'settings.json',
    'config.json',
    'auth.json',
    'credentials.json',
    'package.json',
    'mcp.json',
  ]);

  for (const dir of dirs) {
    if (!fs.existsSync(dir)) continue;
    const files = walkFiles(
      dir,
      (p) => {
        const base = path.basename(p).toLowerCase();
        if (skipNames.has(base) || base.startsWith('agent-')) return false;
        return base.endsWith('.jsonl') || base.endsWith('.json');
      },
      4
    );
    for (const f of files) {
      const res = path.resolve(f);
      if (!seen.has(res)) {
        seen.add(res);
        out.push(f);
      }
    }
  }
  return out;
}

function isPiSession(file: string): boolean {
  return file.endsWith('.jsonl') && path.basename(file) !== 'changes.jsonl';
}

function findFilesByAgent(roots: ResolvedCollectorRoots): Record<LocalAgentId, () => string[]> {
  return {
    antigravity: () => roots.antigravityBrainDirs.flatMap(findAntigravityTranscripts),
    codex: () => roots.codexSessionsDirs.flatMap(dir => walkFiles(dir, p => /\.jsonl(?:\.zst)?$/.test(p), 5)),
    claude_code: () => walkFiles(
      roots.claudeProjectsDir,
      (p) => p.endsWith('.jsonl') && !path.basename(p).startsWith('agent-'),
      3
    ),
    gemini_cli: () => walkFiles(
      roots.geminiCliDir,
      (p) => path.basename(p).startsWith('session-') && p.endsWith('.json'),
      4
    ),
    cursor: () => findCursorDbFiles(roots.cursorStorageDir),
    opencode: () => walkFiles(
      roots.opencodeStorageDir,
      (p) => p.includes(`${path.sep}session${path.sep}`) && p.endsWith('.json'),
      4
    ),
    deepseek_harness: () => walkFiles(
      roots.deepseekHarnessDir,
      (p) => DSH_SESSION_FILE.test(path.basename(p)),
      4
    ),
    workbuddy: () => walkFiles(
      roots.workbuddyDir,
      (p) => p.endsWith('.jsonl') && !path.basename(p).startsWith('agent-'),
      4
    ),
    hermes: () => fs.existsSync(roots.hermesDbPath) ? [roots.hermesDbPath] : [],
    pi: () => walkFiles(roots.piSessionsDir, isPiSession, 4),
    omp: () => walkFiles(roots.ompSessionsDir, file => isPiSession(file) ||
      (file.endsWith('.jsonl.gz') && isPiSession(file.slice(0, -3)) && !fs.existsSync(file.slice(0, -3))), 4),
    trae_cn: () => walkFiles(roots.traeCnDir, (p) => !path.basename(p).startsWith('.') && /\.(md|jsonl)$/i.test(p), 0),
    zcode: () => fs.existsSync(roots.zcodeDbPath) ? [roots.zcodeDbPath] : [],
    qwen_work: () => findQwenWorkFiles(roots.qwenWorkDirs),
    grok_bot: () => walkFiles(roots.grokBotDir, (p) => p.endsWith('.json'), 3),
  };
}

function getEffectiveFileMtime(agent: LocalAgentId, filePath: string, info = fs.statSync(filePath)): number {
  let mtimeMs = info.mtimeMs;
  if (agent === 'hermes' || agent === 'zcode' || agent === 'cursor') {
    const wal = fs.statSync(fs.realpathSync(filePath) + '-wal', { throwIfNoEntry: false });
    if (wal?.isFile()) mtimeMs = Math.max(mtimeMs, wal.mtimeMs);
  }
  if (agent === 'antigravity') {
    const fullPath = path.join(path.dirname(filePath), 'transcript_full.jsonl');
    if (fs.existsSync(fullPath)) {
      try {
        const fullStat = fs.statSync(fullPath);
        if (fullStat.isFile()) {
          mtimeMs = Math.max(mtimeMs, fullStat.mtimeMs);
        }
      } catch {
        // ignore
      }
    }
  }
  return mtimeMs;
}

function hasAntigravityUserExplicitHeader(filePath: string, buf: Buffer): boolean {
  let fd: number | null = null;
  try {
    fd = fs.openSync(filePath, 'r');
    const n = fs.readSync(fd, buf, 0, buf.length, 0);
    return n > 0 && buf.subarray(0, n).includes('USER_EXPLICIT');
  } catch {
    return false;
  } finally {
    if (fd !== null) {
      try {
        fs.closeSync(fd);
      } catch {
        // ignore
      }
    }
  }
}

export function detectLocalAgents(
  store?: MemoDockStore,
  options?: { roots?: CollectorRoots }
): LocalAgentStatus[] {
  const roots = resolveRoots(options?.roots);
  const filesByAgent = findFilesByAgent(roots);
  const config = store ? store.getConfig() : null;
  const byPlatform = store ? store.getStats().byPlatform : {};

  const existingQwenRoot = roots.qwenWorkDirs.find((d) => fs.existsSync(d)) || roots.qwenWorkDirs[0];
  const rootByAgent: Record<LocalAgentId, string> = {
    antigravity: roots.antigravityBrainDirs.find(dir => fs.existsSync(dir)) || roots.antigravityBrainDirs[0],
    codex: roots.codexSessionsDirs.find(dir => fs.existsSync(dir)) || roots.codexSessionsDirs[0],
    claude_code: roots.claudeProjectsDir,
    gemini_cli: roots.geminiCliDir,
    cursor: roots.cursorStorageDir,
    opencode: roots.opencodeStorageDir,
    deepseek_harness: roots.deepseekHarnessDir,
    workbuddy: roots.workbuddyDir,
    zcode: roots.zcodeDbPath,
    pi: roots.piSessionsDir,
    omp: roots.ompSessionsDir,
    trae_cn: roots.traeCnDir,
    hermes: roots.hermesDbPath,
    qwen_work: existingQwenRoot,
    grok_bot: roots.grokBotDir,
  };

  const agHeaderBuf = Buffer.alloc(65536);

  return ALL_LOCAL_AGENTS.map((agent) => {
    const rootPath = rootByAgent[agent];
    const files = filesByAgent[agent]();
    const exists =
      fs.existsSync(rootPath) ||
      (agent === 'trae_cn' && !options?.roots?.traeCnDir && traeInstalled(os.homedir())) ||
      ((agent === 'cursor' || agent === 'qwen_work') && files.length > 0);
    const detectedFiles = files.length;
    const syncedConversations = Number(byPlatform[agent] || 0);
    let estimatedSessions = 0;

    if (agent === 'cursor' || agent === 'zcode' || agent === 'hermes') {
      // Fast O(files) stat + scan-cache estimate: NEVER open SQLite DBs during status check!
      let uncachedNonEmpty = 0;
      for (const dbFile of files) {
        try {
          const stat = fs.statSync(dbFile);
          if (stat.size <= 0) continue;
          const cached = store?.getSourceScanRecord(dbFile);
          const modified = getEffectiveFileMtime(agent, dbFile, stat);
          if (cached && Math.abs(cached.mtimeMs - modified) < 1) {
            continue;
          }
          uncachedNonEmpty += 1;
        } catch {
          // ignore unreadable file
        }
      }
      estimatedSessions =
        syncedConversations > 0 ? syncedConversations + uncachedNonEmpty : uncachedNonEmpty;
    } else if (agent === 'antigravity') {
      for (const f of files) {
        try {
          const mtimeMs = getEffectiveFileMtime('antigravity', f);
          const cached = store?.getSourceScanRecord(f);
          if (cached && Math.abs(cached.mtimeMs - mtimeMs) < 1) {
            if (cached.status !== 'empty') estimatedSessions += 1;
            continue;
          }
          if (hasAntigravityUserExplicitHeader(f, agHeaderBuf)) {
            estimatedSessions += 1;
          }
        } catch {
          // ignore
        }
      }
    } else {
      for (const f of files) {
        try {
          const stat = fs.statSync(f);
          if (stat.size <= 0) continue;
          const cached = store?.getSourceScanRecord(f);
          if (cached && Math.abs(cached.mtimeMs - stat.mtimeMs) < 1) {
            if (cached.status !== 'empty') estimatedSessions += 1;
            continue;
          }
          estimatedSessions += 1;
        } catch {
          // ignore
        }
      }
    }

    return {
      agent,
      name: PLATFORM_META[agent].name,
      enabled: config ? Boolean(config.enabledAgents[agent]) : true,
      rootPath,
      exists,
      detectedFiles,
      estimatedSessions,
      syncedConversations,
      ...store?.sourceReport(agent, detectedFiles),
    };
  });
}

const SINGLE_FILE_PARSERS: Record<
  Exclude<LocalAgentId, 'cursor' | 'zcode' | 'hermes' | 'codex'>,
  (filePath: string) => UpsertConversationInput | null
> = {
  antigravity: collectAntigravity,
  claude_code: parseClaudeCodeSession,
  gemini_cli: parseGeminiCliSession,
  opencode: parseOpenCodeSession,
  deepseek_harness: parseDeepSeekHarnessSession,
  workbuddy: parseWorkBuddySession,
  pi: (file) => parseAgentFile(file, 'pi'),
  omp: (file) => parseAgentFile(file, 'omp'),
  trae_cn: (file) => parseAgentFile(file, 'trae_cn'),
  qwen_work: parseQwenWorkSession,
  grok_bot: (file) => parseLocalChatJson(file, 'grok_bot'),
};

function syncSessionDb(convs: UpsertConversationInput[], store: MemoDockStore, compare: boolean, verifyCached = false): number {
  let count = 0;
  for (const conv of convs) {
    if (compare || verifyCached) {
      const prior = store.getConversation(makeStableId(conv.platform, conv.externalId));
      if (verifyCached && !prior) continue;
      if (prior && prior.sourcePath === conv.sourcePath && prior.title === conv.title &&
          prior.workspaceCwd === (conv.workspaceCwd || '') && prior.model === (conv.model || '') &&
          prior.messages.length === conv.messages.length && prior.messages.every((old, i) => {
            const row = conv.messages[i];
            if (old.externalId !== row.externalId || old.role !== row.role || old.content !== row.content ||
                (old.thinking || '') !== (row.thinking || '') || (row.createdAt && old.createdAt !== row.createdAt)) return false;
            const attachments = row.attachments ?? [];
            return old.attachments.length === attachments.length && old.attachments.every((saved, index) => {
              const file = attachments[index];
              if (saved.filename !== file.filename) return false;
              if (!file.dataUrl) return true;
              const bytes = file.dataUrl.split(';base64,')[1];
              return !!bytes && !!saved.localPath && fs.existsSync(saved.localPath) &&
                saved.sha256 === createHash('sha256').update(bytes, 'base64').digest('hex');
            });
          })) continue;
    }
    store.upsertConversation({ ...conv, sourceKind: 'agent_collector' });
    count++;
  }
  return count;
}

// Electron主进程连续解压大量独立Zstd帧可能触发原生进程退出，JS异常捕获无法恢复。
// 异步扫描按批次复用子进程。同步MCP调用单独读取，均只在缓存未命中时启动。
const dshReaderPath = typeof __dirname !== 'undefined' ? path.join(__dirname, 'dsh-reader.cjs') : undefined;

type DshResponse = { data: UpsertConversationInput | null } | { error: string; gap: boolean };

function dshResult(result: DshResponse) {
  if ('error' in result) {
    if (result.gap) throw new LogGapError(result.error);
    throw new Error(result.error);
  }
  return result.data;
}

class DshReader {
  private child?: ChildProcess;
  private files = 0;
  private bytes = 0;

  close() {
    this.child?.kill();
    this.child = undefined;
    this.files = 0;
    this.bytes = 0;
  }

  async read(file: string) {
    // 解压器的原生资源不会随JS对象立即释放。限制每个进程累计处理的压缩数据量。
    const size = fs.statSync(file).size;
    if (this.files >= 12 || this.bytes + size > 8 * 1024 * 1024 || this.child?.connected === false) this.close();
    this.files++;
    this.bytes += size;
    const child = this.child ??= fork(dshReaderPath!, [], {
      execArgv: [], windowsHide: true,
      stdio: ['ignore', 'ignore', 'ignore', 'ipc'],
    });
    const reply = await new Promise<DshResponse>((resolve, reject) => {
      let settled = false;
      const fail = () => {
        if (settled) return;
        cleanup();
        if (this.child === child) this.close();
        reject(new Error('DSH解析进程中断，已保留原归档'));
      };
      const receive = (value: DshResponse) => {
        cleanup();
        resolve(value);
      };
      const timer = setTimeout(fail, 30000);
      const cleanup = () => {
        settled = true;
        clearTimeout(timer);
        child.off('message', receive);
        child.off('error', fail);
        child.off('exit', fail);
      };
      child.once('message', receive);
      child.once('exit', fail);
      child.once('error', fail);
      try {
        child.send(file, (error) => {
          if (error) fail();
        });
      } catch {
        fail();
      }
    });
    return dshResult(reply);
  }
}

function processOneAgentFile(
  store: MemoDockStore,
  agent: LocalAgentId,
  source: string | string[],
  item: AgentSyncItem,
  scan: SourceScan,
  retryPartial: boolean,
  reader?: DshReader
): boolean | Promise<boolean> {
  const file = Array.isArray(source) ? source[0] : source;
  const fail = (err: unknown) => {
    for (const path of Array.isArray(source) ? source : [file]) scan.skip(path, 'unreadable');
    // Do NOT cache as 'empty' on read/lock/decompress errors so next sync retries cleanly
    item.errors.push(`${path.basename(file)}: ${err instanceof Error ? err.message : String(err)}`);
    return err instanceof LogGapError;
  };
  try {
    if (Array.isArray(source)) {
      syncCodexGroup(source, store, item, scan);
      return false;
    }
    const info = fs.statSync(file);
    const mtimeMs = getEffectiveFileMtime(agent, file, info);
    const cached = store.getSourceScanRecord(file);
    const prevMtime = cached?.mtimeMs ?? store.getSourceMtime(file);
    const database = agent === 'zcode' || agent === 'hermes' || agent === 'cursor';
    const sameTime = prevMtime !== null && (database ? prevMtime === mtimeMs : Math.abs(prevMtime - mtimeMs) < 1);
    const verifyCached = sameTime && scan.needsRead(file) && !scan.rescan &&
      (cached?.status === 'synced' || cached?.status === 'synced-media-v1');
    // 另一个硬链接名下的WAL提交不会改变当前路径的修改时间。
    const unchanged = !scan.needsRead(file) && sameTime && !(database && info.nlink > 1);
    const partial = cached?.status === 'partial';
    const recheck = unchanged && cached?.status === 'recheck';
    const retryZCode = agent === 'zcode' && cached?.status === 'empty';
    if (unchanged && !recheck && !retryZCode && !(partial && retryPartial)) {
      item.skippedUnchanged += 1;
      if (partial) item.errors.push(`${path.basename(file)}: 日志仍有疑似缺口，可单独重试`);
      return partial;
    }

    if (agent === 'zcode' || agent === 'hermes' || agent === 'cursor') {
      const sessions = agent === 'hermes' ? parseHermesDb(file, mtimeMs) : agent === 'cursor' ? parseCursorDb(file) : parseZCodeDb(file);
      const complete = agent === 'zcode' ? sessions.filter(conv => !conv.parseHadBadLines) : sessions;
      scan.record(file, complete);
      const count = syncSessionDb(complete, store, true, verifyCached);
      item.synced += count;
      if (complete.length !== sessions.length) {
        store.setSourceScanMtime(file, mtimeMs, 'partial');
        item.errors.push(path.basename(file) + ': ZCode会话内容不完整，已保留该会话的原归档');
        return true;
      }
      store.setSourceScanMtime(file, mtimeMs, complete.length ? 'synced' : agent === 'zcode' ? 'empty-zcode-v2' : 'empty');
      return false;
    }

    let reason = 'empty';
    const archive = (parsed: UpsertConversationInput | null) => {
      if (agent === 'deepseek_harness' && (getEffectiveFileMtime(agent, file) !== mtimeMs ||
          (parsed && parsed.sourceMtimeMs !== mtimeMs))) {
        throw new Error('DSH日志在读取时发生变化，将在下次同步时重试');
      }
      if (!parsed) {
        if (reason !== 'subagent' && prevMtime !== null && cached?.status !== 'empty' && store.getSourceMtime(file) !== null) {
          throw new LogGapError('文件暂时无法还原会话，已保留原归档');
        }
        scan.skip(file, reason);
        store.setSourceScanMtime(file, mtimeMs, 'empty');
        return false;
      }
      scan.record(file, [parsed]);
      // 旧缓存回查只补项目字段，避免覆盖归档后手动编辑的标题及内容。
      if (recheck) {
        if (parsed.workspaceCwd) item.synced += store.fillSourceWorkspace(agent, file, parsed.workspaceCwd);
      } else if (!(unchanged && partial && parsed.parseHadBadLines)) {
        item.synced += syncSessionDb([parsed], store, scan.rescan, verifyCached);
      }
      store.setSourceScanMtime(file, mtimeMs, parsed.parseHadBadLines ? 'partial' : 'synced');
      if (parsed.parseHadBadLines) {
        item.errors.push(`${path.basename(file)}: 日志疑似缺行、序号不连续或尾帧未写完，已保留可读取内容`);
      }
      return Boolean(parsed.parseHadBadLines);
    };
    if (dshReaderPath && agent === 'deepseek_harness' && file.endsWith('.zstd')) {
      if (reader) return reader.read(file).then(archive).catch(fail);
      let reply: DshResponse;
      try {
        const output = execFileSync(process.execPath, [dshReaderPath, file], {
          encoding: 'utf8', windowsHide: true, timeout: 30000, maxBuffer: 64 * 1024 * 1024,
        });
        reply = JSON.parse(output);
      } catch {
        throw new Error('DSH解析进程中断，已保留原归档');
      }
      return archive(dshResult(reply));
    }
    if (agent === 'codex') {
      return archive(parseCodexData(file, [readCodexData(file)], undefined, () => { reason = 'subagent'; }));
    }
    return archive(SINGLE_FILE_PARSERS[agent](file));
  } catch (err) {
    return fail(err);
  }
}

function startSourceScan(store: MemoDockStore, item: AgentSyncItem, files: string[], roots: ResolvedCollectorRoots, rescan: boolean) {
  const scan = store.startSourceScan(item.agent, files, rescan);
  if (item.agent === 'antigravity' && files.length) {
    try {
      scan.antigravityIndex(roots.antigravityBrainDirs);
    } catch (err) {
      item.errors.push('Antigravity index: ' + (err instanceof Error ? err.message : String(err)));
    }
  }
  if (item.agent === 'codex') {
    try {
      scan.codexIndex(roots.codexSessionsDirs, files);
    } catch (err) {
      item.errors.push('Codex index: ' + (err instanceof Error ? err.message : String(err)));
    }
  }
  return scan;
}

export function syncLocalAgents(
  store: MemoDockStore,
  options?: {
    roots?: CollectorRoots;
    only?: LocalAgentId[];
    rescan?: boolean;
  }
): AgentSyncSummary {
  const startedAt = new Date().toISOString();
  const roots = resolveRoots(options?.roots);
  const config = store.getConfig();
  const requested = new Set<LocalAgentId>(options?.only || ALL_LOCAL_AGENTS);
  const filesByAgent = findFilesByAgent(roots);
  const results: AgentSyncItem[] = [];

  for (const agent of ALL_LOCAL_AGENTS) {
    const item: AgentSyncItem = {
      agent,
      scannedFiles: 0,
      synced: 0,
      skippedUnchanged: 0,
      errors: [],
    };
    const enabled = options?.only ? true : Boolean(config.enabledAgents[agent]);
    if (!enabled || !requested.has(agent)) {
      results.push(item);
      continue;
    }
    const files = filesByAgent[agent]();
    item.scannedFiles = files.length;
    store.prepareSourceCheck(agent);
    const scan = startSourceScan(store, item, files, roots, options?.rescan === true && options.only?.length === 1);
    let suspectedGaps = 0;
    for (const file of agentSources(agent, files)) {
      if (processOneAgentFile(store, agent, file, item, scan, Boolean(options?.only))) suspectedGaps += 1;
    }
    store.finishSourceScan(scan, item, suspectedGaps);
    results.push(item);
  }

  const finishedAt = new Date().toISOString();
  return {
    startedAt,
    finishedAt,
    results,
    totalSynced: results.reduce((sum, r) => sum + r.synced, 0),
  };
}

function yieldEventLoop(): Promise<void> {
  return new Promise((resolve) => setImmediate(resolve));
}

export async function syncLocalAgentsAsync(
  store: MemoDockStore,
  options?: {
    roots?: CollectorRoots;
    only?: LocalAgentId[];
    rescan?: boolean;
  }
): Promise<AgentSyncSummary> {
  const startedAt = new Date().toISOString();
  const roots = resolveRoots(options?.roots);
  const config = store.getConfig();
  const requested = new Set<LocalAgentId>(options?.only || ALL_LOCAL_AGENTS);
  const filesByAgent = findFilesByAgent(roots);
  const results: AgentSyncItem[] = [];

  for (const agent of ALL_LOCAL_AGENTS) {
    const item: AgentSyncItem = {
      agent,
      scannedFiles: 0,
      synced: 0,
      skippedUnchanged: 0,
      errors: [],
    };
    const enabled = options?.only ? true : Boolean(config.enabledAgents[agent]);
    if (!enabled || !requested.has(agent)) {
      results.push(item);
      continue;
    }
    const files = filesByAgent[agent]();
    item.scannedFiles = files.length;
    store.prepareSourceCheck(agent);
    const scan = startSourceScan(store, item, files, roots, options?.rescan === true && options.only?.length === 1);
    let suspectedGaps = 0;
    const reader = agent === 'deepseek_harness' && dshReaderPath ? new DshReader() : undefined;
    try {
      for (const file of agentSources(agent, files)) {
        if (await processOneAgentFile(store, agent, file, item, scan, Boolean(options?.only), reader)) suspectedGaps += 1;
        await yieldEventLoop();
      }
    } finally {
      reader?.close();
    }
    store.finishSourceScan(scan, item, suspectedGaps);
    results.push(item);
  }

  const finishedAt = new Date().toISOString();
  return {
    startedAt,
    finishedAt,
    results,
    totalSynced: results.reduce((sum, r) => sum + r.synced, 0),
  };
}

// 仅在独立读取进程中执行固定的收录任务。路径经管道传入，不把来源数据拼入命令行。
if (readingSource) {
  try {
    const task: SourceRequest = deserialize(fs.readFileSync(0));
    let value;
    switch (task.kind) {
      case 'codex':
      case 'antigravity':
        value = [...readSourceIndex(task)];
        break;
      case 'cursor':
        value = parseCursorDb(task.file);
        break;
      case 'hermes':
        value = parseHermesDb(task.file, task.sourceMtimeMs);
        break;
      case 'zcode':
        value = parseZCodeDb(task.file);
        break;
      case 'snapshot':
        value = copySourceDatabase(task.file, task.target);
        break;
    }
    fs.writeFileSync(1, serialize({ value }));
  } catch (err) {
    fs.writeFileSync(1, serialize({ error: err instanceof Error ? err.message : String(err), gap: err instanceof LogGapError }));
  }
}
