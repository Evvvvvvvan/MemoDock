import { ui } from './language';
import {
  ConversationDetail,
  LocalSnapshotRecord,
  PLATFORM_META,
  UpsertConversationInput,
} from './types';
import { formatContinuation } from '../../../core/src/continuation';

/**
 * Deterministic 64-bit FNV-1a hex digest (two 32-bit halves) for deduplication and fallback IDs.
 */
export function hashString(input: string): string {
  let h1 = 0x811c9dc5;
  let h2 = 0x01000193;
  for (let i = 0; i < input.length; i++) {
    const ch = input.charCodeAt(i);
    h1 ^= ch;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= (ch ^ (i & 0xff));
    h2 = Math.imul(h2, 0x01000193);
  }
  const p1 = (h1 >>> 0).toString(16).padStart(8, '0');
  const p2 = (h2 >>> 0).toString(16).padStart(8, '0');
  return `${p1}${p2}`;
}

export function sanitizeFilename(title: string): string {
  const cleaned = (title || 'memodock-conversation')
    .replace(/[\\/:*?"<>|\u0000-\u001f]/g, '-')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, 64);
  return cleaned || 'memodock-conversation';
}

export function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function sanitizeHttpUrl(raw: string | undefined | null): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return '';
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === 'https:' || parsed.protocol === 'http:') {
      return parsed.toString();
    }
  } catch {
    // invalid URL
  }
  return '';
}

export function sanitizeImageDataUrl(raw: string | undefined | null): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return '';
  if (/^data:image\/(?!svg\+xml)[a-z0-9.+-]+;base64,[a-z0-9+/=\s]+$/i.test(trimmed)) {
    return trimmed;
  }
  return '';
}

function sanitizeHref(raw: string): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return '';
  if (/^mailto:/i.test(trimmed)) {
    return trimmed;
  }
  return sanitizeHttpUrl(trimmed);
}

function renderInlineMarkdownSafe(raw: string): string {
  if (!raw) return '';

  // 1. Extract inline code spans first so markdown symbols inside code stay untouched
  const codeTokens: string[] = [];
  const withCodePlaceholders = raw.replace(/(`+)([^`]+?)\1/g, (_m, _ticks, inner: string) => {
    const idx = codeTokens.length;
    codeTokens.push(`<code class="md-inline-code">${escapeHtml(inner)}</code>`);
    return `\u0000CODE${idx}\u0000`;
  });

  // 2. Escape all remaining raw HTML
  let out = escapeHtml(withCodePlaceholders);

  // 3. Images ![alt](url) — strictly allow http/https only
  out = out.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_m, alt: string, url: string) => {
    const safeUrl = sanitizeHttpUrl(url.replace(/&amp;/g, '&'));
    if (!safeUrl) return alt;
    return `<img class="md-md-img" src="${escapeHtml(safeUrl)}" alt="${alt}" loading="lazy" />`;
  });

  // 4. Links [label](url)
  out = out.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_m, label: string, url: string) => {
    const safeUrl = sanitizeHref(url.replace(/&amp;/g, '&'));
    if (!safeUrl) return label;
    return `<a href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${label}</a>`;
  });

  // 5. Bold, strikethrough, italic
  out = out.replace(/\*\*([^*\n]+?)\*\*/g, '<strong>$1</strong>');
  out = out.replace(/~~([^~\n]+?)~~/g, '<del>$1</del>');
  out = out.replace(/(^|[\s(（【])\*([^*\n]+?)\*(?=[\s).,。，；：！？）】]|$)/g, '$1<em>$2</em>');

  // 6. Restore inline code tokens
  out = out.replace(/\u0000CODE(\d+)\u0000/g, (_m, idxStr: string) => {
    return codeTokens[Number(idxStr)] ?? '';
  });

  return out;
}

function isTableSeparatorLine(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed.includes('|')) return false;
  const cells = trimmed
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim());
  return cells.length > 0 && cells.every((c) => /^:?-{3,}:?$/.test(c));
}

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '');
  const cells: string[] = [];
  let cur = '';
  for (let i = 0; i < trimmed.length; i++) {
    if (trimmed[i] === '\\' && trimmed[i + 1] === '|') {
      cur += '|';
      i++;
    } else if (trimmed[i] === '|') {
      cells.push(cur.trim());
      cur = '';
    } else {
      cur += trimmed[i];
    }
  }
  cells.push(cur.trim());
  return cells;
}

/**
 * Lightweight, strictly XSS-safe Markdown-to-HTML renderer for the Side Panel conversation reader.
 * Supports fenced code blocks (3+ backticks/tildes), tables, headings, lists, blockquotes, and inline styles.
 */
export function renderSafeMarkdownHtml(markdown: string): string {
  const raw = (markdown || '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  if (!raw.trim()) return '';

  const lines = raw.split('\n');
  const htmlParts: string[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // Fenced code block (``` or ```` or ~~~)
    const fenceOpen = /^(`{3,}|~{3,})([^\n]*)$/.exec(trimmed);
    if (fenceOpen) {
      const fenceChar = fenceOpen[1][0];
      const fenceLen = fenceOpen[1].length;
      const lang = fenceOpen[2].trim().split(/\s+/)[0] || '';
      const codeLines: string[] = [];
      i++;
      while (i < lines.length) {
        const curTrim = lines[i].trim();
        const closeRe = new RegExp(`^${fenceChar === '~' ? '~' : '`'}{${fenceLen},}\\s*$`);
        if (closeRe.test(curTrim)) {
          i++;
          break;
        }
        codeLines.push(lines[i]);
        i++;
      }
      const codeText = codeLines.join('\n');
      const langLabel = lang ? escapeHtml(lang) : 'code';
      htmlParts.push(
        `<div class="md-code-wrap"><div class="md-code-head"><span class="md-code-lang">${langLabel}</span><button type="button" class="md-code-copy" data-copy-code="1">${ui('copyCode')}</button></div><pre class="md-code-pre"><code>${escapeHtml(codeText)}</code></pre></div>`
      );
      continue;
    }

    // Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      htmlParts.push('<hr class="md-md-hr" />');
      i++;
      continue;
    }

    // Heading
    const headingMatch = /^(#{1,6})\s+(.+)$/.exec(trimmed);
    if (headingMatch) {
      const level = headingMatch[1].length;
      htmlParts.push(
        `<h${level} class="md-md-h md-md-h${level}">${renderInlineMarkdownSafe(headingMatch[2])}</h${level}>`
      );
      i++;
      continue;
    }

    // GFM Table
    if (line.includes('|') && i + 1 < lines.length && isTableSeparatorLine(lines[i + 1])) {
      const headers = splitTableRow(line);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim() && lines[i].includes('|')) {
        rows.push(splitTableRow(lines[i]));
        i++;
      }
      const headHtml = headers.map((h) => `<th>${renderInlineMarkdownSafe(h)}</th>`).join('');
      const bodyHtml = rows
        .map(
          (r) =>
            `<tr>${headers.map((_, colIdx) => `<td>${renderInlineMarkdownSafe(r[colIdx] || '')}</td>`).join('')}</tr>`
        )
        .join('');
      htmlParts.push(
        `<div class="md-md-table-wrap"><table><thead><tr>${headHtml}</tr></thead><tbody>${bodyHtml}</tbody></table></div>`
      );
      continue;
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ''));
        i++;
      }
      htmlParts.push(
        `<blockquote class="md-md-quote">${quoteLines.map((l) => renderInlineMarkdownSafe(l)).join('<br>')}</blockquote>`
      );
      continue;
    }

    // Unordered list
    if (/^[-*+]\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
        const itemText = lines[i].replace(/^\s*[-*+]\s+/, '');
        items.push(`<li>${renderInlineMarkdownSafe(itemText)}</li>`);
        i++;
      }
      htmlParts.push(`<ul class="md-md-list">${items.join('')}</ul>`);
      continue;
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        const itemText = lines[i].replace(/^\s*\d+\.\s+/, '');
        items.push(`<li>${renderInlineMarkdownSafe(itemText)}</li>`);
        i++;
      }
      htmlParts.push(`<ol class="md-md-list">${items.join('')}</ol>`);
      continue;
    }

    // Paragraph (collect consecutive non-special lines)
    const paraLines: string[] = [];
    while (i < lines.length) {
      const cur = lines[i];
      const curTrim = cur.trim();
      if (
        !curTrim ||
        /^(`{3,}|~{3,})/.test(curTrim) ||
        /^#{1,6}\s+/.test(curTrim) ||
        /^(-{3,}|\*{3,}|_{3,})$/.test(curTrim) ||
        curTrim.startsWith('>') ||
        /^\s*[-*+]\s+/.test(cur) ||
        /^\s*\d+\.\s+/.test(cur) ||
        (cur.includes('|') && i + 1 < lines.length && isTableSeparatorLine(lines[i + 1]))
      ) {
        break;
      }
      paraLines.push(cur);
      i++;
    }
    htmlParts.push(`<p>${paraLines.map((l) => renderInlineMarkdownSafe(l)).join('<br>')}</p>`);
  }

  return htmlParts.join('');
}

/**
 * Safely renders a snippet with <mark> keyword highlights.
 * Preserves server-side <mark>...</mark> tags while escaping all other HTML,
 * or highlights matched query terms client-side when no <mark> tags exist.
 */
export function renderSafeHighlightedHtml(rawText: string, query?: string): string {
  const text = rawText || '';
  if (!text) return '';

  const hasMarkTags = /<mark>[\s\S]*?<\/mark>/i.test(text);
  if (hasMarkTags) {
    const parts: string[] = [];
    const regex = /<mark>([\s\S]*?)<\/mark>/gi;
    let lastIndex = 0;
    let match: RegExpExecArray | null;
    while ((match = regex.exec(text)) !== null) {
      if (match.index > lastIndex) {
        parts.push(escapeHtml(text.slice(lastIndex, match.index)));
      }
      parts.push(`<mark>${escapeHtml(match[1])}</mark>`);
      lastIndex = regex.lastIndex;
    }
    if (lastIndex < text.length) {
      parts.push(escapeHtml(text.slice(lastIndex)));
    }
    return parts.join('');
  }

  const trimmedQuery = (query || '').trim();
  if (!trimmedQuery) {
    return escapeHtml(text);
  }

  const terms = trimmedQuery
    .split(/\s+/)
    .map((t) => t.trim())
    .filter((t) => t.length > 0)
    .slice(0, 8);
  if (terms.length === 0) {
    return escapeHtml(text);
  }

  // Match directly against raw unescaped text, then escape each slice individually
  // so HTML entities (&lt;, &amp;, &quot;) are never broken or skipped.
  const escapedTerms = terms
    .slice()
    .sort((a, b) => b.length - a.length)
    .map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const re = new RegExp(`(${escapedTerms.join('|')})`, 'gi');
  const parts: string[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = re.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push(escapeHtml(text.slice(lastIndex, match.index)));
    }
    parts.push(`<mark>${escapeHtml(match[0])}</mark>`);
    lastIndex = re.lastIndex;
    if (match[0].length === 0) {
      re.lastIndex++;
    }
  }
  if (lastIndex < text.length) {
    parts.push(escapeHtml(text.slice(lastIndex)));
  }
  return parts.join('');
}

export function formatRelativeTime(isoDate?: string): string {
  if (!isoDate) return '';
  const ts = Date.parse(isoDate);
  if (Number.isNaN(ts)) return '';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 45) return ui('now');
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return ui('minutesAgo', diffMin);
  const diffHour = Math.floor(diffMin / 60);
  if (diffHour < 24) return ui('hoursAgo', diffHour);
  const diffDay = Math.floor(diffHour / 24);
  if (diffDay === 1) return ui('yesterday');
  if (diffDay < 7) return ui('daysAgo', diffDay);
  const date = new Date(ts);
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  const nowYear = new Date().getFullYear();
  return y === nowYear ? `${m}-${d}` : `${y}-${m}-${d}`;
}

export function buildContinuationPromptFromConversation(
  conv: Pick<
    UpsertConversationInput | LocalSnapshotRecord | ConversationDetail,
    'platform' | 'title' | 'url' | 'model' | 'updatedAt' | 'messages'
  >,
  options?: { maxMessages?: number; maxChars?: number; userGoal?: string }
): string {
  return formatContinuation(conv, options).prompt;
}

export function buildMarkdownFromConversation(
  conv: Pick<
    UpsertConversationInput | LocalSnapshotRecord | ConversationDetail,
    'externalId' | 'platform' | 'title' | 'url' | 'model' | 'createdAt' | 'updatedAt' | 'messages'
  >
): string {
  const meta = PLATFORM_META[conv.platform] || PLATFORM_META.custom;
  const now = new Date().toISOString();
  const title = conv.title || '未命名对话';
  const lines: string[] = [
    '---',
    `title: "${title.replace(/"/g, '\\"')}"`,
    `platform: ${meta.name} (${conv.platform})`,
    `id: ${conv.externalId}`,
    `created_at: ${conv.createdAt || now}`,
    `updated_at: ${conv.updatedAt || now}`,
  ];
  if (conv.model) lines.push(`model: ${conv.model}`);
  if (conv.url) lines.push(`url: ${conv.url}`);
  lines.push('---', '', `# ${title}`, '');

  for (const msg of conv.messages || []) {
    const label = msg.role === 'user' ? 'User' : msg.role === 'assistant' ? meta.name : 'System';
    lines.push(`## ${label}${msg.createdAt ? ` (${msg.createdAt})` : ''}`, '');
    if (msg.thinking) {
      lines.push('<details><summary>思考过程</summary>', '', msg.thinking, '', '</details>', '');
    }
    lines.push(msg.content || '', '');
    if (msg.attachments && msg.attachments.length > 0) {
      lines.push('**附件**：');
      for (const att of msg.attachments) {
        lines.push(`- ${att.filename || 'image'} (${att.mimeType || 'image/*'})`);
      }
      lines.push('');
    }
    lines.push('---', '');
  }

  return lines.join('\n');
}

export function buildSnippetAroundQuery(text: string, query: string, maxLen = 180): string {
  const normalized = (text || '').replace(/\s+/g, ' ').trim();
  if (!normalized) return '';
  const q = (query || '').trim();
  if (!q) return normalized.slice(0, maxLen);

  const terms = q.split(/\s+/).filter(Boolean);
  const lower = normalized.toLowerCase();
  let hitIdx = -1;
  for (const term of terms) {
    const idx = lower.indexOf(term.toLowerCase());
    if (idx >= 0 && (hitIdx < 0 || idx < hitIdx)) {
      hitIdx = idx;
    }
  }
  if (hitIdx < 0) return normalized.slice(0, maxLen);

  const start = Math.max(0, hitIdx - 48);
  const end = Math.min(normalized.length, start + maxLen);
  const prefix = start > 0 ? '…' : '';
  const suffix = end < normalized.length ? '…' : '';
  return `${prefix}${normalized.slice(start, end)}${suffix}`;
}
