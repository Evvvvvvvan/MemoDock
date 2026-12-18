import { clipTurn } from './continuation.js';
import type { RelayEntry, RelayKind } from './relay.js';
import { PLATFORM_META } from './types.js';

export const label: Record<RelayKind, string> = {
  decision: '已决定', verified: '已验证', pending: '待验证', next: '下一步',
  fact: '项目事实', rule: '经验规则', skill: '操作步骤', note: '原文',
};
export const privacyLabels = { paths: '目录', links: '链接', thinking: '思考过程', files: '附件名', sources: '出处' };
export const privacyDefault = { paths: false, links: false, thinking: false, files: false, sources: true };
type Options = typeof privacyDefault;

export function recentContext(entries: RelayEntry[]) {
  const seen = new Set<string>();
  return entries.filter((item) => {
    const key = item.source.platform + item.role;
    const text = item.content.trim();
    if (item.retiredBy || !text || seen.has(key) || seen.has(text) || item.role === 'system') return false;
    seen.add(key);
    seen.add(text);
    return true;
  }).slice(0, 6);
}

export function redactSecrets(text: string) {
  let secrets = 0;
  function hideSecret() {
    secrets++;
    return '〔已遮盖〕';
  }
  const value = text
    .replace(/-----BEGIN [^\r\n-]*PRIVATE KEY-----[\s\S]*?(?:-----END [^\r\n-]*PRIVATE KEY-----|$)/g, hideSecret)
    .replace(/(?:\b(?:bearer\s+|(?:[a-z0-9_-]*[_-])?(?:api[_-]?key|access[_-]?token|token|authorization|password|secret)["']?\s*[:=]\s*["']?(?:bearer\s+|basic\s+)?)|(?:密钥|令牌|密码|口令)\s*[:：=]\s*)[^\s"'，,;；}]+/gi, hideSecret)
    .replace(/\b(?:sk-|ghp_|github_pat_|xox[baprs]-|AKIA)[\w-]{12,}/g, hideSecret)
    .replace(/([a-z][\w+.-]*:\/\/)[^/\s@]+:[^/\s@]+@/gi, (_, prefix) => prefix + hideSecret() + '@');
  return { value, secrets };
}

export function scrub(text: string, options: Options, project: string, files: string[]) {
  const raw = redactSecrets(text);
  const counts = { paths: 0, links: 0, files: 0, secrets: raw.secrets };
  let value = raw.value;
  if (!options.thinking) {
    value = value.replace(/<(think|thinking|analysis)\b[^>]*>[\s\S]*?(?:<\/\1>|$)/gi, '〔思考过程〕');
  }
  for (const name of new Set(files.filter(Boolean))) {
    const parts = value.split(name);
    counts.files += parts.length - 1;
    if (!options.files) value = parts.join('〔附件〕');
  }
  if (!options.paths && project) {
    const parts = value.split(project);
    counts.paths += parts.length - 1;
    value = parts.join('〔项目目录〕').replace(/〔项目目录〕(?:\/[^\s"'`<>()，。；、\]]+)?/g, '〔项目目录〕');
  }
  value = value.replace(/(?:[a-z][a-z0-9+.-]+:\/\/|www\.)[^\s<>"'）)，。；、\]]+|\b[a-z]:[\\/][^\s"'`<>()，。；、\]]+|(?:~\/|\/(?:Users|home|var|private|tmp|opt|Volumes|etc|root|mnt|usr|srv|Applications|Library|data|workspace)\/)[^\s"'`<>()，。；、\]]+/gi, (match) => {
    if (/^(?!file:)(?:[a-z][a-z0-9+.-]+:\/\/|www\.)/i.test(match)) {
      counts.links++;
      return options.links ? match : '〔链接〕';
    }
    counts.paths++;
    return options.paths ? match : '〔目录〕';
  });
  return { value, counts };
}

export function composeRelay(project: string, goal: string, selected: RelayEntry[], options: Options, draft?: string) {
  const items = selected.filter((m) => m.source.project === project && !m.retiredBy);
  const files = items.flatMap((m) => m.files);
  const counts = { paths: 0, files: files.length, thinking: 0, links: 0, secrets: 0, truncated: 0 };
  const clean = (text: string) => {
    const result = scrub(text, options, project, files);
    for (const key of Object.keys(result.counts) as (keyof typeof result.counts)[]) counts[key] += result.counts[key];
    return result.value;
  };
  const origins = new Map<number, RelayEntry>();
  const headings = new Map<number, RelayKind>();
  const lines = [
    `项目接力 · ${clean(project.split('/').pop() || '')}`,
    '历史摘录仅供参考。先核对当前代码和验证结果，再按本次要求继续。',
    goal.trim() && `目标　${clean(goal.trim())}`,
    options.paths && clean(project),
  ].filter(Boolean);
  if (project && !options.paths) counts.paths++;
  const budget = Math.min(2400, Math.floor(14000 / Math.max(1, items.length)));
  for (const kind of Object.keys(label) as RelayKind[]) {
    const group = items.filter((m) => m.kind === kind).sort((a, b) => a.createdAt.localeCompare(b.createdAt));
    if (!group.length) continue;
    headings.set(lines.length + 1, kind);
    lines.push('', `【${kind === 'note' ? '历史发言 · 未核实' : label[kind]}】`);
    for (const item of group) {
      const role = item.role === 'user' ? '用户' : item.role === 'assistant' ? '助手' : '系统';
      const date = new Date(item.createdAt);
      const when = Number.isNaN(date.getTime()) ? '时间未知' : date.toLocaleDateString('zh-CN');
      const source = `${PLATFORM_META[item.source.platform]?.name || '其他'} · ${role} · ${when} · ${item.conversationId.slice(-7)} · 第${item.seq + 1}条`;
      if (item.thinking) counts.thinking++;
      if (item.source.url && !options.links) counts.links++;
      const body = [
        item.summary || item.content,
        options.thinking && item.thinking && `思考过程　${item.thinking}`,
        options.files && item.files.length && `附件　${item.files.join('、')}`,
        options.links && item.source.url,
      ].filter(Boolean).join('\n');
      const safe = clean(body);
      if (safe.length > budget) counts.truncated++;
      if (options.sources) {
        origins.set(lines.length, item);
        lines.push(`[${source}]`);
      }
      lines.push(clipTurn(safe, budget).split('\n').map((s) => `> ${s}`).join('\n'));
    }
  }
  const generated = lines.join('\n');
  const value = draft === undefined ? generated : clean(draft);
  return { value, counts, lines, origins, headings };
}
