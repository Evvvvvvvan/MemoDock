import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { strFromU8, unzipSync } from 'fflate';
import { MemoDockStore } from './db.js';
import { makeStableId } from './stable-id.js';
import {
  AttachmentInput,
  ConversationDetail,
  ImportFormatHint,
  ImportSummary,
  MessageInput,
  PlatformId,
  UpsertConversationInput,
} from './types.js';

const EXT_TO_MIME: Record<string, string> = {
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.gif': 'image/gif',
  '.svg': 'image/svg+xml',
  '.avif': 'image/avif',
  '.pdf': 'application/pdf',
  '.txt': 'text/plain',
  '.md': 'text/markdown',
};

const GEMINI_PROMPT_PREFIX_RE =
  /^(?:Prompted\s+|提示了[\s：:]+|向\s*Gemini\s*提问[\s：:]*|输入了提示[\s：:]*|已提示[\s：:]*)/i;

function unixToIso(ts: unknown): string | undefined {
  if (typeof ts === 'number' && Number.isFinite(ts) && ts > 0) {
    const ms = ts > 1e12 ? ts : ts * 1000;
    return new Date(ms).toISOString();
  }
  if (typeof ts === 'string' && ts.trim()) {
    const d = new Date(ts);
    if (!Number.isNaN(d.getTime())) return d.toISOString();
  }
  return undefined;
}

function sniffMimeType(bytes: Uint8Array, filename: string, fallback = 'application/octet-stream'): string {
  const ext = path.extname(filename).toLowerCase();
  if (ext && EXT_TO_MIME[ext]) return EXT_TO_MIME[ext];
  if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47) {
    return 'image/png';
  }
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'image/jpeg';
  }
  if (bytes.length >= 4 && bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x38) {
    return 'image/gif';
  }
  if (
    bytes.length >= 12 &&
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
  if (bytes.length >= 4 && bytes[0] === 0x25 && bytes[1] === 0x50 && bytes[2] === 0x44 && bytes[3] === 0x46) {
    return 'application/pdf';
  }
  return fallback;
}

function bytesToDataUrl(bytes: Uint8Array, mimeType: string): string {
  return `data:${mimeType};base64,${Buffer.from(bytes.buffer, bytes.byteOffset, bytes.byteLength).toString('base64')}`;
}

function decodeHtmlEntities(str: string): string {
  return str
    .replace(/&nbsp;/gi, ' ')
    .replace(/&lt;/gi, '<')
    .replace(/&gt;/gi, '>')
    .replace(/&quot;/gi, '"')
    .replace(/&#39;|&apos;/gi, "'")
    .replace(/&#x([0-9a-f]+);/gi, (_, hex: string) => {
      const cp = parseInt(hex, 16);
      return Number.isFinite(cp) ? String.fromCodePoint(cp) : '';
    })
    .replace(/&#(\d+);/g, (_, dec: string) => {
      const cp = parseInt(dec, 10);
      return Number.isFinite(cp) ? String.fromCodePoint(cp) : '';
    })
    .replace(/&amp;/gi, '&');
}

function convertHtmlTableToMarkdown(tableHtml: string): string {
  const rows: string[][] = [];
  const trRe = /<tr[^>]*>([\s\S]*?)<\/tr>/gi;
  let trMatch: RegExpExecArray | null;
  while ((trMatch = trRe.exec(tableHtml)) !== null) {
    const cells: string[] = [];
    const cellRe = /<(?:th|td)[^>]*>([\s\S]*?)<\/(?:th|td)>/gi;
    let cellMatch: RegExpExecArray | null;
    while ((cellMatch = cellRe.exec(trMatch[1])) !== null) {
      const cellText = decodeHtmlEntities(
        cellMatch[1]
          .replace(/<br\s*\/?>/gi, ' ')
          .replace(/<[^>]+>/g, '')
          .replace(/\s+/g, ' ')
          .trim()
      ).replace(/\|/g, '\\|');
      cells.push(cellText);
    }
    if (cells.length > 0) rows.push(cells);
  }
  if (rows.length === 0) return '';
  const colCount = Math.max(...rows.map((r) => r.length));
  const pad = (r: string[]) => {
    const out = [...r];
    while (out.length < colCount) out.push('');
    return `| ${out.join(' | ')} |`;
  };
  const sep = `| ${Array.from({ length: colCount }, () => '---').join(' | ')} |`;
  return `\n${pad(rows[0])}\n${sep}\n${rows.slice(1).map(pad).join('\n')}\n\n`;
}

function htmlToMarkdown(html: string): string {
  const codeBlockPlaceholders: string[] = [];
  let text = html;

  // 1. Preserve fenced code blocks with language class if present
  text = text.replace(
    /<pre([^>]*)>\s*<code([^>]*)>([\s\S]*?)<\/code>\s*<\/pre>/gi,
    (_m, preAttrs: string, codeAttrs: string, inner: string) => {
      const langMatch = /(?:language|lang)-([a-z0-9_+#.-]+)/i.exec(`${codeAttrs} ${preAttrs}`);
      const lang = langMatch?.[1] || '';
      const decoded = decodeHtmlEntities(inner.replace(/<[^>]+>/g, '')).replace(/\n$/, '');
      const idx = codeBlockPlaceholders.length;
      codeBlockPlaceholders.push(`\n\`\`\`${lang}\n${decoded}\n\`\`\`\n`);
      return `__MEMODOCK_CODE_BLOCK_${idx}__`;
    }
  );

  // 2. Preserve tables as Markdown pipe tables
  text = text.replace(/<table[^>]*>[\s\S]*?<\/table>/gi, (tableHtml) => convertHtmlTableToMarkdown(tableHtml));

  // 3. Preserve links
  text = text.replace(
    /<a[^>]*href=["']([^"']+)["'][^>]*>([\s\S]*?)<\/a>/gi,
    (_m, href: string, labelHtml: string) => {
      const cleanHref = decodeHtmlEntities(href.trim());
      const label = decodeHtmlEntities(labelHtml.replace(/<[^>]+>/g, '').replace(/\s+/g, ' ').trim());
      if (!/^https?:\/\//i.test(cleanHref)) {
        return label || cleanHref;
      }
      if (!label || label === cleanHref) return cleanHref;
      return `[${label}](${cleanHref})`;
    }
  );

  // 4. Headings, lists, inline formatting
  text = text
    .replace(/<h([1-6])[^>]*>([\s\S]*?)<\/h\1>/gi, (_m, lvl: string, inner: string) => {
      const hashes = '#'.repeat(Number(lvl));
      return `\n${hashes} ${inner.replace(/<[^>]+>/g, '').trim()}\n\n`;
    })
    .replace(/<li[^>]*>([\s\S]*?)<\/li>/gi, (_m, inner: string) => `- ${inner.trim()}\n`)
    .replace(/<(?:b|strong)[^>]*>([\s\S]*?)<\/(?:b|strong)>/gi, '**$1**')
    .replace(/<(?:i|em)[^>]*>([\s\S]*?)<\/(?:i|em)>/gi, '*$1*')
    .replace(/<code[^>]*>([\s\S]*?)<\/code>/gi, (_m, inner: string) => `\`${decodeHtmlEntities(inner.replace(/<[^>]+>/g, ''))}\``)
    .replace(/<br\s*\/?>/gi, '\n')
    .replace(/<\/p>/gi, '\n\n')
    .replace(/<\/div>/gi, '\n')
    .replace(/<[^>]+>/g, '');

  text = decodeHtmlEntities(text);

  // Restore code blocks
  text = text.replace(/__MEMODOCK_CODE_BLOCK_(\d+)__/g, (_m, idxStr: string) => {
    return codeBlockPlaceholders[Number(idxStr)] || '';
  });

  return text.replace(/\n{3,}/g, '\n\n').trim();
}

function buildZipAssetLookup(zipFiles?: Record<string, Uint8Array>): Array<{ key: string; base: string; lowerBase: string }> {
  if (!zipFiles) return [];
  const entries: Array<{ key: string; base: string; lowerBase: string }> = [];
  for (const key of Object.keys(zipFiles)) {
    if (key.startsWith('__MACOSX/') || key.endsWith('/')) continue;
    const base = path.posix.basename(key.replace(/\\/g, '/'));
    if (!base) continue;
    entries.push({ key, base, lowerBase: base.toLowerCase() });
  }
  return entries;
}

function findZipEntryByPath(
  zipFiles: Record<string, Uint8Array> | undefined,
  targetPath: string
): { key: string; bytes: Uint8Array } | null {
  if (!zipFiles || !targetPath) return null;
  const normalized = targetPath.replace(/\\/g, '/').replace(/^\/+/, '');
  if (zipFiles[normalized]) {
    return { key: normalized, bytes: zipFiles[normalized] };
  }
  const suffix = `/${normalized}`;
  for (const key of Object.keys(zipFiles)) {
    const cleanKey = key.replace(/\\/g, '/');
    if (cleanKey === normalized || cleanKey.endsWith(suffix)) {
      return { key, bytes: zipFiles[key] };
    }
  }
  return null;
}

function findChatGptAssetInZip(
  assetPointer: string,
  zipFiles: Record<string, Uint8Array> | undefined,
  zipIndex: Array<{ key: string; base: string; lowerBase: string }>
): { key: string; filename: string; bytes: Uint8Array } | null {
  if (!zipFiles || zipIndex.length === 0 || !assetPointer) return null;
  const rawId = assetPointer
    .replace(/^(?:file-service|sediment|attachment):\/\//i, '')
    .split(/[?#]/)[0]
    .trim();
  if (!rawId) return null;

  const lowerId = rawId.toLowerCase();
  const altId = lowerId.startsWith('file_')
    ? `file-${lowerId.slice(5)}`
    : lowerId.startsWith('file-')
      ? `file_${lowerId.slice(5)}`
      : lowerId;

  // Prefer exact / prefix matches on non-json files
  const nonJson = zipIndex.filter((e) => !e.lowerBase.endsWith('.json') || /^file[-_]/.test(e.lowerBase));
  const hit =
    nonJson.find(
      (e) =>
        e.lowerBase === lowerId ||
        e.lowerBase.startsWith(`${lowerId}.`) ||
        e.lowerBase.startsWith(`${lowerId}-`) ||
        e.lowerBase.startsWith(`${lowerId}_`)
    ) ||
    nonJson.find(
      (e) =>
        e.lowerBase === altId ||
        e.lowerBase.startsWith(`${altId}.`) ||
        e.lowerBase.startsWith(`${altId}-`) ||
        e.lowerBase.startsWith(`${altId}_`)
    ) ||
    nonJson.find((e) => [lowerId, altId].some((id) => {
      const index = e.lowerBase.indexOf(id);
      return index > 0 && /[._-]/.test(e.lowerBase[index - 1]) &&
        /[._-]/.test(e.lowerBase[index + id.length] ?? '.');
    }));

  if (!hit) return null;
  return { key: hit.key, filename: hit.base, bytes: zipFiles[hit.key] };
}

// 仅缺少来源编号时需要按原记录去重。对象键与Go的jsonText按UTF-8排序，数组保留原顺序。
function orderedImportJson(value: unknown): string {
  if (Array.isArray(value)) return '[' + value.map(orderedImportJson).join(',') + ']';
  if (value && typeof value === 'object') {
    const entries = Object.entries(value).sort(([a], [b]) => Buffer.compare(Buffer.from(a), Buffer.from(b)));
    return '{' + entries.map(([k, v]) => JSON.stringify(k) + ':' + orderedImportJson(v)).join(',') + '}';
  }
  return JSON.stringify(value);
}

function importIdentity(kind: string, base: string, row: Record<string, unknown>, ...values: unknown[]) {
  for (const value of values) {
    if (typeof value !== 'string' && typeof value !== 'number') continue;
    const externalId = String(value).trim();
    if (externalId) return { externalId, url: base ? base + externalId : '' };
  }
  const data = orderedImportJson(row).replace(/\u2028/g, '\\u2028').replace(/\u2029/g, '\\u2029');
  return { externalId: kind + '-' + makeStableId(kind, data), url: '', legacyKind: kind };
}

function legacyBodyKey(messages: MessageInput[]): string {
  const hash = createHash('sha256');
  for (const msg of messages) hash.update(msg.role).update(msg.content).update(msg.thinking || '');
  return hash.digest('hex');
}

// 0.0.23缺少来源编号时用导入顺序编号。只在本批次内索引旧键，重排后仍须逐条核对原文。
function legacyImportMatcher(store: MemoDockStore) {
  const groups = new Map<string, Map<string, string[]>>();
  const claimed = new Map<string, string>();
  return (input: UpsertConversationInput, kind: string): boolean => {
    const prefix = kind === 'custom' ? 'deepseek' : kind;
    const group = input.platform + ':' + prefix;
    let index = groups.get(group);
    if (!index) {
      index = new Map();
      const source = new DatabaseSync(store.dbPath, { readOnly: true });
      try {
        const rows = source.prepare(`SELECT id,external_id,message_count,substr(preview,1,32) AS start
          FROM conversations WHERE platform=? AND source_path='' AND external_id GLOB ?`);
        for (const row of rows.iterate(input.platform, prefix + '-[0-9]*')) {
          const tail = String(row.external_id).slice(prefix.length + 1);
          if (!(prefix === 'gemini-takeout' ? /^\d+-/ : /^\d+$/).test(tail)) continue;
          const key = row.message_count + ':' + row.start;
          const list = index.get(key) ?? [];
          list.push(String(row.id));
          index.set(key, list);
        }
      } finally {
        source.close();
      }
      groups.set(group, index);
    }
    if (!index.size) return false;
    const preview = input.messages[0]?.content.replace(/\s+/g, ' ').trim() ?? '';
    const key = input.messages.length + ':' + [...preview.slice(0, 64)].slice(0, 32).join('');
    let ids = index.get(key);
    if (!ids || store.getConversation(makeStableId(input.platform, input.externalId))) return false;
    // 同一预览对应多条旧记录时，按正文分组一次，避免每次导入都读取整组详情。
    if (ids.length !== 1) {
      for (const id of ids) {
        const old = store.getConversation(id);
        if (!old) continue;
        const bucket = key + '\n' + legacyBodyKey(old.messages);
        const matches = index.get(bucket) ?? [];
        matches.push(id);
        index.set(bucket, matches);
      }
      ids.length = 0;
      ids = index.get(key + '\n' + legacyBodyKey(input.messages));
      if (!ids) return false;
    }
    let match: ConversationDetail | undefined;
    for (const id of ids) {
      const old = store.getConversation(id);
      if (!old || old.messages.length !== input.messages.length ||
          (kind === 'backup' && ((input.url || '') !== old.url || (input.model || '') !== old.model)) ||
          (input.createdAt && input.createdAt !== old.createdAt) ||
          (input.workspaceCwd && input.workspaceCwd !== old.workspaceCwd)) continue;
      const same = input.messages.every((msg, i) => {
        const prev = old.messages[i];
        if (prev.role !== msg.role || prev.content !== msg.content || prev.thinking !== (msg.thinking || '') ||
            (msg.createdAt && prev.createdAt !== msg.createdAt) ||
            (kind !== 'gemini-takeout' && msg.externalId && prev.externalId !== msg.externalId)) return false;
        if (kind === 'gemini-takeout') {
          const number = old.externalId.slice(kind.length + 1).split('-', 1)[0];
          if (prev.externalId !== msg.role[0] + '-' + number) return false;
        }
        const files = msg.attachments ?? [];
        if (files.length !== prev.attachments.length) return false;
        return files.every((file, j) => {
          const prior = prev.attachments[j];
          let digest = 'backupDigest' in file ? file.backupDigest : '';
          if (file.dataUrl) {
            const data = /^data:[^;,]*(;base64)?,(.*)$/s.exec(file.dataUrl);
            if (!data) return false;
            const bytes = data[1] ? Buffer.from(data[2], 'base64') : Buffer.from(decodeURIComponent(data[2]));
            digest = createHash('sha256').update(bytes).digest('hex');
          }
          return !!digest && digest === prior.sha256 && file.filename === prior.filename;
        });
      });
      if (!same) continue;
      if (match) return false;
      match = old;
    }
    if (!match || (claimed.has(match.id) && claimed.get(match.id) !== input.externalId)) return false;
    claimed.set(match.id, input.externalId);
    // 归档仍有附件记录但磁盘原件已丢失，需要走原来的入库流程恢复原件。
    if (match.messages.some(msg => msg.attachments.some(file => !file.localPath || !fs.existsSync(file.localPath)))) {
      input.externalId = match.externalId;
      input.title = match.title;
      input.starred = undefined;
      input.tags = undefined;
      return false;
    }
    return true;
  };
}

function parseChatGptExport(
  data: unknown[],
  zipFiles?: Record<string, Uint8Array>
): UpsertConversationInput[] {
  const results: UpsertConversationInput[] = [];
  const zipIndex = buildZipAssetLookup(zipFiles);

  for (const item of data) {
    if (!item || typeof item !== 'object') continue;
    const conv = item as Record<string, unknown>;
    const mapping = conv.mapping as Record<string, Record<string, unknown>> | undefined;
    if (!mapping || typeof mapping !== 'object') continue;

    // Walk from current_node back to root so we preserve the active branch order
    const orderedNodes: Record<string, unknown>[] = [];
    const currentId = typeof conv.current_node === 'string' ? conv.current_node : '';
    if (currentId && mapping[currentId]) {
      const visited = new Set<string>();
      let cursor: string | null = currentId;
      while (cursor && mapping[cursor] && !visited.has(cursor)) {
        visited.add(cursor);
        orderedNodes.push(mapping[cursor]);
        const parent: unknown = mapping[cursor].parent;
        cursor = typeof parent === 'string' ? parent : null;
      }
      orderedNodes.reverse();
    } else {
      orderedNodes.push(...Object.values(mapping));
    }

    const messages: MessageInput[] = [];
    let model = '';
    let missingImportFiles = false;

    for (const node of orderedNodes) {
      const msg = node.message as Record<string, unknown> | undefined;
      if (!msg) continue;
      const author = msg.author as Record<string, unknown> | undefined;
      const role = String(author?.role || '');
      if (role !== 'user' && role !== 'assistant') continue;

      const meta = msg.metadata as Record<string, unknown> | undefined;
      if (meta?.model_slug && typeof meta.model_slug === 'string') {
        model = meta.model_slug;
      }

      const contentObj = msg.content as Record<string, unknown> | undefined;
      const parts = Array.isArray(contentObj?.parts) ? contentObj.parts : [];
      const textChunks: string[] = [];
      const attachments: AttachmentInput[] = [];
      const attached = new Set<string>();

      for (const p of parts) {
        if (typeof p === 'string') {
          if (p.trim()) textChunks.push(p);
        } else if (p && typeof p === 'object') {
          const po = p as Record<string, unknown>;
          if (typeof po.text === 'string' && po.text.trim()) {
            textChunks.push(po.text);
          } else if (po.content_type === 'image_asset_pointer' || typeof po.asset_pointer === 'string') {
            const pointer = typeof po.asset_pointer === 'string' ? po.asset_pointer : '';
            const matchedAsset = findChatGptAssetInZip(pointer, zipFiles, zipIndex);
            if (matchedAsset) {
              if (attached.has(matchedAsset.key)) continue;
              attached.add(matchedAsset.key);
              const mimeType = sniffMimeType(matchedAsset.bytes, matchedAsset.filename, 'image/png');
              attachments.push({
                filename: matchedAsset.filename,
                mimeType,
                dataUrl: bytesToDataUrl(matchedAsset.bytes, mimeType),
              });
            } else {
              missingImportFiles = true;
              textChunks.push('[图片附件]');
            }
          }
        }
      }

      for (const item of Array.isArray(meta?.attachments) ? meta.attachments : []) {
        const pointer = item?.id || item?.file_id || item?.asset_pointer;
        if (typeof pointer !== 'string') continue;
        const file = findChatGptAssetInZip(pointer, zipFiles, zipIndex);
        if (!file) {
          missingImportFiles = true;
          continue;
        }
        if (attached.has(file.key)) continue;
        const filename = path.posix.basename(String(item.name || item.filename || file.filename).replace(/\\/g, '/'));
        const mimeType = item.mime_type || sniffMimeType(file.bytes, filename, 'application/octet-stream');
        attachments.push({ filename, mimeType, dataUrl: bytesToDataUrl(file.bytes, mimeType) });
        attached.add(file.key);
      }
      if (textChunks.length === 0 && typeof contentObj?.text === 'string') {
        textChunks.push(contentObj.text);
      }

      const content = textChunks.join('\n').trim();
      if (!content && attachments.length === 0) continue;

      messages.push({
        externalId: String(msg.id || node.id || messages.length),
        role,
        content,
        createdAt: unixToIso(msg.create_time),
        ...(attachments.length > 0 ? { attachments } : {}),
      });
    }

    if (messages.length === 0) continue;

    const fallbackTitle = messages.find((m) => m.content)?.content.slice(0, 60) || 'ChatGPT对话';
    results.push({
      ...importIdentity('chatgpt', 'https://chatgpt.com/c/', conv, conv.id, conv.conversation_id),
      platform: 'chatgpt',
      ...(missingImportFiles ? { missingImportFiles } : {}),
      title: String(conv.title || fallbackTitle),
      model,
      createdAt: unixToIso(conv.create_time),
      updatedAt: unixToIso(conv.update_time),
      messages,
    });
  }

  return results;
}

function getDeepSeekNodeTime(node: Record<string, unknown>): number {
  const msg = node.message as Record<string, unknown> | undefined;
  const raw = msg?.inserted_at || msg?.created_at || node.inserted_at || node.created_at;
  if (typeof raw === 'number' && Number.isFinite(raw)) {
    return raw > 1e12 ? raw : raw * 1000;
  }
  if (typeof raw === 'string' && raw.trim()) {
    const t = new Date(raw).getTime();
    if (!Number.isNaN(t)) return t;
  }
  return 0;
}

function selectActiveDeepSeekNodes(
  conv: Record<string, unknown>,
  mapping: Record<string, Record<string, unknown>>
): Record<string, unknown>[] {
  const walkBackFrom = (leafId: string): Record<string, unknown>[] => {
    const chain: Record<string, unknown>[] = [];
    const visited = new Set<string>();
    let cursor: string | null = leafId;
    while (cursor && mapping[cursor] && !visited.has(cursor)) {
      visited.add(cursor);
      const curNode: Record<string, unknown> = mapping[cursor];
      chain.push(curNode);
      const parentVal: unknown = curNode.parent;
      cursor = typeof parentVal === 'string' && parentVal && mapping[parentVal] ? parentVal : null;
    }
    chain.reverse();
    return chain;
  };

  // 1. Explicit current_node pointer
  const currentId = typeof conv.current_node === 'string' ? conv.current_node : '';
  if (currentId && mapping[currentId]) {
    return walkBackFrom(currentId);
  }

  const entries = Object.entries(mapping);
  const hasParentLinks = entries.some(([, n]) => typeof n.parent === 'string' && Boolean(mapping[n.parent]));

  // 2. Tree with parent pointers: pick the latest active leaf and backtrack its parent chain
  if (hasParentLinks) {
    const parentIds = new Set<string>();
    for (const [, node] of entries) {
      if (typeof node.parent === 'string' && mapping[node.parent]) {
        parentIds.add(node.parent);
      }
    }

    // Track rightmost child order for tie-breaking when timestamps are identical/absent
    const orderRank = new Map<string, number>();
    entries.forEach(([key], idx) => orderRank.set(key, idx));

    let bestLeafId = '';
    let bestTime = -1;
    let bestRank = -1;

    const considerLeaf = (key: string, node: Record<string, unknown>) => {
      const ts = getDeepSeekNodeTime(node);
      const rank = orderRank.get(key) ?? 0;
      if (ts > bestTime || (ts === bestTime && rank > bestRank)) {
        bestLeafId = key;
        bestTime = ts;
        bestRank = rank;
      }
    };

    for (const [key, node] of entries) {
      const validChildren = Array.isArray(node.children)
        ? (node.children as unknown[]).filter((c) => typeof c === 'string' && Boolean(mapping[c]))
        : [];
      const isLeaf = !parentIds.has(key) && validChildren.length === 0;
      if (isLeaf && node.message) {
        considerLeaf(key, node);
      }
    }

    // Fallback if leaves had null message
    if (!bestLeafId) {
      for (const [key, node] of entries) {
        if (!parentIds.has(key)) {
          considerLeaf(key, node);
        }
      }
    }

    if (bestLeafId) {
      return walkBackFrom(bestLeafId);
    }
  }

  // 3. Tree with children arrays only (no parent pointers): follow last child from root
  const hasChildren = entries.some(
    ([, n]) => Array.isArray(n.children) && (n.children as unknown[]).length > 0
  );
  if (hasChildren) {
    const allChildren = new Set<string>();
    for (const [, node] of entries) {
      if (Array.isArray(node.children)) {
        for (const c of node.children) {
          if (typeof c === 'string') allChildren.add(c);
        }
      }
    }
    const rootKey = mapping.root
      ? 'root'
      : entries.find(([key]) => !allChildren.has(key))?.[0] || entries[0]?.[0];
    if (rootKey) {
      const chain: Record<string, unknown>[] = [];
      const visited = new Set<string>();
      let cursor: string | null = rootKey;
      while (cursor && mapping[cursor] && !visited.has(cursor)) {
        visited.add(cursor);
        const node: Record<string, unknown> = mapping[cursor];
        chain.push(node);
        const kids: string[] = Array.isArray(node.children)
          ? (node.children as unknown[]).filter((c): c is string => typeof c === 'string' && Boolean(mapping[c]))
          : [];
        cursor = kids.length > 0 ? kids[kids.length - 1] : null;
      }
      return chain;
    }
  }

  // 4. Flat mapping fallback
  return Object.values(mapping).sort((a, b) => getDeepSeekNodeTime(a) - getDeepSeekNodeTime(b));
}

function parseDeepSeekExport(data: unknown[], generic = false): UpsertConversationInput[] {
  const results: UpsertConversationInput[] = [];

  for (const item of data) {
    if (!item || typeof item !== 'object') continue;
    const conv = item as Record<string, unknown>;
    const messages: MessageInput[] = [];

    if (conv.mapping && typeof conv.mapping === 'object') {
      const mapping = conv.mapping as Record<string, Record<string, unknown>>;
      const nodes = selectActiveDeepSeekNodes(conv, mapping);

      for (const node of nodes) {
        const msg = node.message as Record<string, unknown> | undefined;
        if (!msg) continue;
        const fragments = Array.isArray(msg.fragments) ? (msg.fragments as Record<string, unknown>[]) : [];
        let userText = '';
        let assistantText = '';
        let thinking = '';

        for (const frag of fragments) {
          const ftype = String(frag.type || '').toUpperCase();
          const fcontent = String(frag.content || '');
          if (ftype === 'REQUEST') userText += fcontent;
          else if (ftype === 'THINK') thinking += fcontent;
          else if (ftype === 'RESPONSE') assistantText += fcontent;
        }

        if (userText.trim()) {
          messages.push({
            externalId: `${node.id}-req`,
            role: 'user',
            content: userText.trim(),
            createdAt: unixToIso(msg.inserted_at),
          });
        }
        if (assistantText.trim() || thinking.trim()) {
          messages.push({
            externalId: `${node.id}-res`,
            role: 'assistant',
            content: assistantText.trim() || '(仅思考内容)',
            thinking: thinking.trim(),
            createdAt: unixToIso(msg.inserted_at),
          });
        }
      }
    } else if (Array.isArray(conv.messages)) {
      for (const m of conv.messages as Record<string, unknown>[]) {
        const role = String(m.role || '').toLowerCase();
        if (role !== 'user' && role !== 'assistant') continue;
        const content = String(m.content || '').trim();
        if (!content) continue;
        messages.push({
          externalId: String(m.id || messages.length),
          role,
          content,
          thinking: String(m.reasoning_content || m.thinking || '').trim(),
          createdAt: unixToIso(m.created_at || m.inserted_at),
        });
      }
    }

    if (messages.length === 0) continue;
    const platform = generic ? 'custom' : 'deepseek';
    results.push({
      ...importIdentity(platform, generic ? '' : 'https://chat.deepseek.com/a/chat/s/', conv, conv.id, conv.chat_session_id),
      platform,
      title: String(conv.title || messages[0].content.slice(0, 60)),
      model: String(conv.model || (generic ? '' : 'deepseek')),
      createdAt: unixToIso(conv.inserted_at || conv.created_at),
      updatedAt: unixToIso(conv.updated_at || conv.inserted_at),
      messages,
    });
  }

  return results;
}

function parseClaudeExport(
  data: unknown[],
  zipFiles?: Record<string, Uint8Array>
): UpsertConversationInput[] {
  const results: UpsertConversationInput[] = [];
  const zipIndex = buildZipAssetLookup(zipFiles);

  for (const item of data) {
    if (!item || typeof item !== 'object') continue;
    const conv = item as Record<string, unknown>;
    const rawMsgs = Array.isArray(conv.chat_messages) ? (conv.chat_messages as Record<string, unknown>[]) : [];
    if (rawMsgs.length === 0) continue;

    const messages: MessageInput[] = [];
    let missingImportFiles = false;
    for (let idx = 0; idx < rawMsgs.length; idx++) {
      const m = rawMsgs[idx];
      const sender = String(m.sender || m.role || '').toLowerCase();
      const role =
        sender === 'human' || sender === 'user'
          ? 'user'
          : sender === 'assistant'
            ? 'assistant'
            : null;
      if (!role) continue;

      const textParts: string[] = [];
      const thinkingParts: string[] = [];
      const attachments: AttachmentInput[] = [];

      if (Array.isArray(m.content)) {
        for (const block of m.content as Record<string, unknown>[]) {
          if (!block || typeof block !== 'object') continue;
          const btype = String(block.type || '').toLowerCase();
          if (btype === 'thinking') {
            const th =
              typeof block.thinking === 'string'
                ? block.thinking
                : typeof block.text === 'string'
                  ? block.text
                  : '';
            if (th.trim()) thinkingParts.push(th.trim());
          } else if (btype === 'text' && typeof block.text === 'string' && block.text.trim()) {
            textParts.push(block.text.trim());
          }
        }
      }

      if (textParts.length === 0 && typeof m.text === 'string' && m.text.trim()) {
        textParts.push(m.text.trim());
      }

      // Optional Claude attachments / files
      const rawAtts = [
        ...(Array.isArray(m.attachments) ? (m.attachments as Record<string, unknown>[]) : []),
        ...(Array.isArray(m.files) ? (m.files as Record<string, unknown>[]) : []),
      ];
      for (const att of rawAtts) {
        if (!att || typeof att !== 'object') continue;
        const fname = String(att.file_name || att.filename || att.name || '').trim();
        if (!fname) continue;
        const extracted = typeof att.extracted_content === 'string' ? att.extracted_content : '';
        const matchedZip = zipFiles
          ? zipIndex.find((e) => e.lowerBase === fname.toLowerCase())
          : undefined;
        if (matchedZip && zipFiles) {
          const bytes = zipFiles[matchedZip.key];
          const mimeType = sniffMimeType(bytes, fname, String(att.file_type || 'application/octet-stream'));
          attachments.push({
            filename: fname,
            mimeType,
            dataUrl: bytesToDataUrl(bytes, mimeType),
          });
        } else {
          // 文本摘录可供首次导入阅读，不能替代已保存的原件。
          missingImportFiles = true;
          if (!extracted) continue;
          const mimeType = String(att.file_type || 'text/plain');
          const bytes = Buffer.from(extracted, 'utf-8');
          attachments.push({
            filename: fname,
            mimeType,
            dataUrl: `data:${mimeType};base64,${bytes.toString('base64')}`,
          });
        }
      }

      const content = textParts.join('\n\n').trim();
      const thinking = thinkingParts.join('\n\n').trim();
      if (!content && !thinking && attachments.length === 0) continue;

      messages.push({
        externalId: String(m.uuid || m.id || idx),
        role,
        content: content || (thinking ? '(仅思考内容)' : ''),
        thinking,
        createdAt: unixToIso(m.created_at || m.updated_at),
        ...(attachments.length > 0 ? { attachments } : {}),
      });
    }

    if (messages.length === 0) continue;
    const fallbackTitle = messages.find((m) => m.content)?.content.slice(0, 60) || 'Claude对话';
    results.push({
      ...importIdentity('claude', 'https://claude.ai/chat/', conv, conv.uuid, conv.id),
      platform: 'claude',
      ...(missingImportFiles ? { missingImportFiles } : {}),
      title: String(conv.name || conv.title || conv.summary || fallbackTitle),
      model: typeof conv.model === 'string' ? conv.model : '',
      createdAt: unixToIso(conv.created_at),
      updatedAt: unixToIso(conv.updated_at || conv.created_at),
      messages,
    });
  }

  return results;
}

function parseGeminiTakeout(data: unknown[]): UpsertConversationInput[] {
  const results: UpsertConversationInput[] = [];

  for (let i = 0; i < data.length; i++) {
    const item = data[i];
    if (!item || typeof item !== 'object') continue;
    const entry = item as Record<string, unknown>;

    // Google Takeout Gemini Apps Activity format (English & Chinese locales)
    const header = String(entry.header || '');
    const title = String(entry.title || '');
    const hasSafeHtml = Array.isArray(entry.safeHtmlItem) && entry.safeHtmlItem.length > 0;
    if (header.toLowerCase().includes('gemini') || GEMINI_PROMPT_PREFIX_RE.test(title) || hasSafeHtml) {
      const prompt = title.replace(GEMINI_PROMPT_PREFIX_RE, '').trim();
      const safeItems = Array.isArray(entry.safeHtmlItem)
        ? (entry.safeHtmlItem as Record<string, unknown>[])
        : [];
      const responseHtml = safeItems.map((s) => String(s.html || '')).join('\n');
      const response = htmlToMarkdown(responseHtml);
      const time = unixToIso(entry.time);

      const messages: MessageInput[] = [];
      if (prompt) messages.push({ externalId: 'u-0', role: 'user', content: prompt, createdAt: time });
      if (response) messages.push({ externalId: 'a-0', role: 'assistant', content: response, createdAt: time });
      if (messages.length === 0) continue;

      results.push({
        ...importIdentity('gemini-takeout', '', time && prompt ? { time, prompt } : entry),
        platform: 'gemini',
        title: prompt.slice(0, 80).replace(/[\uD800-\uDBFF]$/, '') || 'Gemini对话',
        url: 'https://gemini.google.com/app',
        model: 'gemini',
        createdAt: time,
        updatedAt: time,
        messages,
      });
    }
  }

  return results;
}

// 旧活动键可能只包含问题前缀。核对原文后才能沿用本库会话和原消息编号。
function matchGeminiTakeout(store: MemoDockStore, input: UpsertConversationInput): void {
  const first = input.messages[0];
  const prompt = first.role === 'user' ? first.content : '';
  const time = input.createdAt;
  const fallback = input.externalId;
  let candidates = [fallback];
  if (time) {
    const raw = prompt.slice(0, 24);
    const prefix = raw.replace(/[\uD800-\uDBFF]$/, '');
    const base = `gemini-takeout-${time}-${prefix}`;
    candidates = [base.trim()];
    if (prompt && prompt === prefix) input.externalId = base;
    if (raw !== prefix) candidates.push(base + '\uFFFD');
  }
  for (const candidate of candidates) {
    const previous = store.getConversation(makeStableId('gemini', candidate))?.messages;
    if (!previous?.length) continue;
    if (previous[0].role !== first.role || previous[0].content !== first.content) {
      if (input.externalId === candidate) input.externalId = fallback;
      continue;
    }
    input.externalId = candidate;
    for (const [index, message] of input.messages.entries()) {
      if (previous[index]?.role === message.role) message.externalId = previous[index].externalId;
    }
    break;
  }
}

function parseMemoDockBackup(
  obj: Record<string, unknown>,
  summary: ImportSummary,
  zipFiles?: Record<string, Uint8Array>
): UpsertConversationInput[] {
  const list = Array.isArray(obj.conversations) ? (obj.conversations as Record<string, unknown>[]) : [];
  const results: UpsertConversationInput[] = [];
  const zipKeys = zipFiles ? Object.keys(zipFiles) : [];

  conversation: for (const c of list) {
    if (!c || typeof c !== 'object') continue;
    const rawMsgs = Array.isArray(c.messages) ? (c.messages as Record<string, unknown>[]) : [];
    const messages: MessageInput[] = [];

    for (let idx = 0; idx < rawMsgs.length; idx++) {
      const m = rawMsgs[idx];
      if (!m || typeof m !== 'object') continue;
      const content = typeof m.content === 'string' ? m.content : '';
      const rawAtts = Array.isArray(m.attachments) ? (m.attachments as Record<string, unknown>[]) : [];
      const attachments: AttachmentInput[] = [];

      for (const a of rawAtts) {
        if (!a || typeof a !== 'object') continue;
        const filename = typeof a.filename === 'string' && a.filename ? a.filename : 'attachment';
        const sourceUrl = typeof a.sourceUrl === 'string' ? a.sourceUrl : '';
        let mimeType = typeof a.mimeType === 'string' && a.mimeType ? a.mimeType : '';
        let dataUrl = typeof a.dataUrl === 'string' && a.dataUrl.startsWith('data:') ? a.dataUrl : undefined;

        if (!dataUrl && zipFiles) {
          let matched: { key: string; bytes: Uint8Array } | null = null;
          if (typeof a.zipPath === 'string' && a.zipPath) {
            matched = findZipEntryByPath(zipFiles, a.zipPath);
          }
          if (!matched && typeof a.sha256 === 'string' && a.sha256) {
            const shaPrefix = `attachments/${a.sha256}.`;
            const hitKey = zipKeys.find(
              (k) => k === shaPrefix || k.startsWith(shaPrefix) || k.includes(`/${shaPrefix}`)
            );
            if (hitKey) {
              matched = { key: hitKey, bytes: zipFiles[hitKey] };
            }
          }
          const expected = typeof a.sha256 === 'string' && /^[a-f0-9]{64}$/i.test(a.sha256) ? a.sha256.toLowerCase() : '';
          if (matched && expected && createHash('sha256').update(matched.bytes).digest('hex') !== expected) {
            summary.skipped++;
            summary.errors.push(`${c.title || '导入对话'}：附件内容与归档摘要不一致：${filename}`);
            continue conversation;
          }
          if (!matched && a.zipPath) {
            summary.skipped++;
            summary.errors.push(`${c.title || '导入对话'}：归档缺少附件 ${filename}`);
            continue conversation;
          }
          if (matched) {
            mimeType = mimeType || sniffMimeType(matched.bytes, filename);
            dataUrl = bytesToDataUrl(matched.bytes, mimeType);
          }
        }

        attachments.push({
          filename,
          mimeType: mimeType || 'application/octet-stream',
          ...(dataUrl ? { dataUrl } : {}),
          ...(sourceUrl ? { sourceUrl } : {}),
          // JSON只携带归档摘要，不把导出时的本机路径当作导入来源。
          ...(!dataUrl && (a.zipPath || a.localPath) ? { backupDigest: String(a.sha256 || '').toLowerCase() } : {}),
        });
      }

      if (!content.trim() && attachments.length === 0) continue;

      messages.push({
        externalId: String(m.externalId || idx),
        role: m.role === 'user' || m.role === 'assistant' || m.role === 'system' ? m.role : 'user',
        content,
        thinking: typeof m.thinking === 'string' ? m.thinking : '',
        createdAt: typeof m.createdAt === 'string' ? m.createdAt : undefined,
        ...(attachments.length > 0 ? { attachments } : {}),
      });
    }

    if (messages.length === 0) {
      summary.skipped++;
      summary.errors.push(`${c.title || '导入对话'}: 对话没有有效正文或附件，已跳过。`);
      continue;
    }
    results.push({
      ...importIdentity('backup', '', c, c.externalId, c.id),
      platform: (typeof c.platform === 'string' ? c.platform : 'custom') as PlatformId,
      title: String(c.title || '导入对话'),
      url: typeof c.url === 'string' ? c.url : '',
      model: typeof c.model === 'string' ? c.model : '',
      workspaceCwd: typeof c.workspaceCwd === 'string' ? c.workspaceCwd : '',
      tags: Array.isArray(c.tags) ? c.tags.map(String) : undefined,
      starred: typeof c.starred === 'boolean' ? c.starred : undefined,
      createdAt: typeof c.createdAt === 'string' ? c.createdAt : undefined,
      updatedAt: typeof c.updatedAt === 'string' ? c.updatedAt : undefined,
      sourceKind: 'import',
      forceReplace: true,
      messages,
    });
  }
  return results;
}

export function importBufferIntoStore(
  store: MemoDockStore,
  buffer: Buffer,
  filename: string,
  hintFormat: ImportFormatHint = 'auto'
): ImportSummary {
  const summary: ImportSummary = {
    detectedFormat: hintFormat,
    imported: 0,
    updated: 0,
    skipped: 0,
    errors: [],
  };

  let parsed: unknown;
  let zipFiles: Record<string, Uint8Array> | undefined;
  // Check ZIP magic bytes PK\x03\x04
  const isZip = filename.toLowerCase().endsWith('.zip') ||
    (buffer.length >= 4 && buffer[0] === 0x50 && buffer[1] === 0x4b && buffer[2] === 0x03 && buffer[3] === 0x04);
  const readJson = (text: string) => JSON.parse(text.replace(/^\uFEFF/, ''));
  try {
    if (isZip) {
      // 缓冲区导入仍有内存上限。大包由桌面原生文件入口逐条读取。
      let total = 0;
      const files = unzipSync(new Uint8Array(buffer.buffer, buffer.byteOffset, buffer.byteLength), {
        filter(entry) {
          if (entry.name.split(/[\\/]/).includes('__MACOSX') || entry.name.endsWith('/')) return false;
          total += entry.originalSize;
          if (entry.originalSize > 200 * 1024 * 1024 || total > 512 * 1024 * 1024) {
            throw new Error('解压内容过大，请在桌面端直接选择原始ZIP');
          }
          return true;
        },
      });
      zipFiles = files;
      const names = Object.keys(files);
      const base = (n: string) => path.posix.basename(n.replace(/\\/g, '/')).toLowerCase();
      const shards = names.filter((n) => /^conversations(?:-\d+)?\.json$/.test(base(n)));
      const backup = shards.some(n => base(n) !== 'conversations.json') ? undefined :
        names.find(n => base(n).endsWith('backup.json'));
      const order = (n: string) => Number(base(n).match(/-(\d+)\.json$/)?.[1] ?? -1);
      shards.sort((a, b) => order(a) - order(b));
      if (!backup && shards.length > 1) {
        // 先校验全部分片，在写库前一次性拦住尾片损坏的归档。
        parsed = shards.flatMap((name) => {
          const items = readJson(strFromU8(files[name]));
          if (!Array.isArray(items)) throw new Error(`${base(name)} 不是对话数组`);
          return items;
        });
      } else {
        const target = backup || shards[0] || names.find((n) => base(n).endsWith('conversations.json')) ||
          names.find((n) => /myactivity/i.test(n) && base(n).endsWith('.json')) ||
          names.find((n) => base(n).endsWith('.json'));
        if (!target) throw new Error('ZIP压缩包内未找到可识别的JSON数据文件');
        parsed = readJson(strFromU8(files[target]));
      }
    } else {
      parsed = readJson(buffer.toString('utf-8'));
    }
  } catch (err) {
    summary.errors.push(`${isZip ? 'ZIP解压失败' : 'JSON解析失败'}：${err instanceof Error ? err.message : String(err)}`);
    return summary;
  }

  let conversations: (UpsertConversationInput & { legacyKind?: string })[] = [];

  if (
    hintFormat === 'memodock' ||
    (parsed &&
      typeof parsed === 'object' &&
      !Array.isArray(parsed) &&
      (parsed as Record<string, unknown>).format === 'memodock-backup')
  ) {
    summary.detectedFormat = 'memodock';
    conversations = parseMemoDockBackup(parsed as Record<string, unknown>, summary, zipFiles);
  } else if (Array.isArray(parsed)) {
    const samples = parsed
      .slice(0, 5)
      .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object' && !Array.isArray(x)));
    const isClaudeSample = samples.some((s) => Array.isArray(s.chat_messages));
    const isGeminiSample = samples.some(
      (s) =>
        String(s.header || '').toLowerCase().includes('gemini') ||
        GEMINI_PROMPT_PREFIX_RE.test(String(s.title || '')) ||
        Array.isArray(s.safeHtmlItem)
    );
    const isDeepSeekSample = samples.some(
      (s) =>
        s.chat_session_id !== undefined ||
        (s.mapping && typeof s.mapping === 'object' && JSON.stringify(s.mapping).includes('"fragments"'))
    );
    const isChatGptSample = samples.some((s) => s.mapping && typeof s.mapping === 'object');

    if (hintFormat === 'claude' || (hintFormat === 'auto' && isClaudeSample)) {
      summary.detectedFormat = 'claude';
      conversations = parseClaudeExport(parsed, zipFiles);
    } else if (hintFormat === 'gemini' || (hintFormat === 'auto' && isGeminiSample)) {
      summary.detectedFormat = 'gemini';
      conversations = parseGeminiTakeout(parsed);
    } else if (hintFormat === 'deepseek' || (hintFormat === 'auto' && isDeepSeekSample)) {
      summary.detectedFormat = 'deepseek';
      conversations = parseDeepSeekExport(parsed);
    } else if (hintFormat === 'chatgpt' || isChatGptSample) {
      summary.detectedFormat = 'chatgpt';
      conversations = parseChatGptExport(parsed, zipFiles);
    } else {
      summary.detectedFormat = 'generic';
      conversations = parseDeepSeekExport(parsed, true);
    }
  } else if (parsed && typeof parsed === 'object') {
    const obj = parsed as Record<string, unknown>;
    if (Array.isArray(obj.conversations)) {
      summary.detectedFormat = 'memodock';
      conversations = parseMemoDockBackup(obj, summary, zipFiles);
    } else {
      summary.errors.push('不支持的JSON根结构，请确认导出文件来源');
      return summary;
    }
  }

  const matchesLegacy = legacyImportMatcher(store);
  for (const { legacyKind, ...conv } of conversations) {
    try {
      if (summary.detectedFormat === 'gemini') matchGeminiTakeout(store, conv);
      if (legacyKind && !(legacyKind === 'gemini-takeout' && conv.createdAt) && matchesLegacy(conv, legacyKind)) {
        // 已有完全相同的旧记录，保留本机改名、收藏、附件与项目引用。
        summary.updated++;
        continue;
      }
      const res = store.upsertConversation({
        ...conv,
        sourceKind: 'import',
        forceReplace: true,
      });
      if (res.created) summary.imported += 1;
      else summary.updated += 1;
    } catch (err) {
      summary.skipped += 1;
      summary.errors.push(`${conv.title}: ${err instanceof Error ? err.message : String(err)}`);
    }
  }

  return summary;
}
