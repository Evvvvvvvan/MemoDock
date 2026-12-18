import type { ConversationDetail, SearchResultItem } from '../types';
import { PLATFORM_MAP } from '../types';

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx += 1;
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatRelativeTime(iso: string): string {
  if (!iso) return '';
  const date = new Date(iso);
  const ts = date.getTime();
  if (Number.isNaN(ts)) return iso.slice(0, 10);
  const diffSec = Math.floor((Date.now() - ts) / 1000);
  if (diffSec < 60) return '刚刚';
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}小时前`;
  if (diffSec < 86400 * 7) return `${Math.floor(diffSec / 86400)}天前`;

  const now = new Date();
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  if (y === now.getFullYear()) return `${m}-${d}`;
  return `${y}-${m}-${d}`;
}

export function formatFullTime(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function computeDateRange(preset: 'all' | 'today' | '7d' | '30d'): {
  from?: string;
} {
  if (preset === 'all') return {};
  const now = new Date();
  if (preset === 'today') {
    const start = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    return { from: start.toISOString() };
  }
  const days = preset === '7d' ? 7 : 30;
  return { from: new Date(now.getTime() - days * 86400 * 1000).toISOString() };
}

export function conversationPreview(item: SearchResultItem, query: string): string {
  const text = item.matchedField === 'title' ? item.preview : item.snippet || item.preview;
  const preview = text?.replace(/\s+/g, ' ').trim() || '暂无文字预览';
  if (!query.trim()) return preview;
  // 单行摘要为命中词留出空间，避免只看见匹配位置前的长段落。
  const lower = preview.toLowerCase();
  let first = -1;
  for (const term of query.trim().toLowerCase().split(/\s+/)) {
    const index = lower.indexOf(term);
    if (index >= 0 && (first < 0 || index < first)) first = index;
  }
  return first > 10 ? `…${preview.slice(first - 7)}` : preview;
}

export function splitHighlightSegments(
  text: string,
  query: string
): Array<{ text: string; hit: boolean }> {
  const cleanQuery = query.trim();
  if (!cleanQuery || !text) return [{ text: text || '', hit: false }];
  const terms = Array.from(
    new Set(
      cleanQuery
        .split(/\s+/)
        .map((t) => t.trim())
        .filter((t) => t.length > 0)
    )
  ).sort((a, b) => b.length - a.length);
  if (terms.length === 0) return [{ text, hit: false }];

  const escaped = terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const re = new RegExp(`(${escaped.join('|')})`, 'gi');
  const parts = text.split(re);
  return parts
    .filter((p) => p.length > 0)
    .map((part) => ({
      text: part,
      hit: terms.some((t) => part.toLowerCase() === t.toLowerCase()),
    }));
}

export function buildConversationMarkdownFallback(conv: ConversationDetail): string {
  const meta = PLATFORM_MAP[conv.platform] || PLATFORM_MAP.custom;
  const lines: string[] = [
    `# ${conv.title}`,
    '',
    `- 平台：${meta.name}${conv.model ? ` (${conv.model})` : ''}`,
    `- 更新时间：${formatFullTime(conv.updatedAt)}`,
  ];
  if (conv.workspaceCwd) lines.push(`- 工作目录：\`${conv.workspaceCwd}\``);
  if (conv.url) lines.push(`- 原始链接：${conv.url}`);
  if (conv.tags.length > 0) lines.push(`- 标签：${conv.tags.map((t) => `#${t}`).join(' ')}`);
  lines.push('', '---', '');

  for (const msg of conv.messages) {
    const roleLabel = msg.role === 'user' ? '用户' : msg.role === 'system' ? '系统' : meta.name;
    lines.push(`## ${roleLabel}（${formatFullTime(msg.createdAt)}）`, '');
    if (msg.thinking) {
      lines.push('<details><summary>深度思考过程</summary>', '', msg.thinking, '', '</details>', '');
    }
    lines.push(msg.content, '');
  }
  return lines.join('\n');
}
