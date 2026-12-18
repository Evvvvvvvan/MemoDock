import { clipTurn } from './continuation.js';
import { label, privacyDefault, scrub } from './relay-format.js';
import type { RelayEntry, RelayKind } from './relay.js';
import { PLATFORM_META } from './types.js';

const constraint = /必须|务必|禁止|不得|不允许|不要|请勿|不安装|不覆盖|不考虑|只读|只允许|只能|仅限|未经.{0,40}(?:确认|允许)|默认(?:使用|采用|关闭|开启)|优先(?:使用|复用)|(?:开启|启用|关闭|禁用).{1,20}(?:时|后)(?:也|要|应|需|保留|保护)|一律/;
const uncertain = /待(?:验证|核实|确认|复测|排查)|未(?:验证|核实|测试|实测|完成|解决|通过|运行)|尚未|仍(?:需|有|待)|还没有|没跑|无法确认|不确定|失败|报错|阻塞|卡在|未覆盖/;
const report = /已(?:经)?(?:完成|处理|实现|修复|接入|增加|添加|支持|验证|通过|解决|提交|发布|部署|同步|构建|决定)|(?:验证|测试|编译|检查|构建|回归|用例).{0,12}(?:成功|通过|正常)|全部通过|修复了|实现了|做完了|\b(?:tests? passed|verified|fixed)\b/i;
const todo = /下一步|待办|接下来|后续(?:要|需|计划)|还需要|剩余任务|计划(?:补|做|实现|验证)|需要(?:补|修复|验证|排查)|\btodo\b/i;
const fact = /(?:项目|仓库|桌面端|服务端|客户端|数据库|数据|本机|本地|配置|入口|端口|版本|框架|技术栈|架构|存储|协议|运行时).{0,18}(?:采用|使用|基于|依赖|运行|位于|存放|保存在|存储|支持|是|为|[:：])|(?:使用|采用|基于).{1,32}(?:数据库|存储|框架|实现|构建)/;

// 先检查整条原文，避免分句或截取后丢失凭据前缀。超长日志和大段编码数据不进入自动摘要。
function safeText(raw: string, project: string, files: string[]) {
  if (!raw || raw.length > 120000 || /[\w.+-]{1024,}/.test(raw)) return '';
  const { value, counts } = scrub(raw, privacyDefault, project, files);
  if (counts.secrets || /(?:密钥|令牌|密码|口令|api[_-]?key|access[_-]?token|password)\s*[:：=]/i.test(value)) return '';
  return value
    .replace(/<(think|thinking|analysis|details)\b[^>]*>[\s\S]*?(?:<\/\1>|$)/gi, ' ')
    .replace(/(```|~~~)[\s\S]*?(?:\1|$)/g, ' ')
    .replace(/(?<![\w.])(?:\.{0,2}\/|\\\\|[a-z_.-][\w.-]+\/)[^\s"'\x60<>，。；、）)]+/g, '〔目录〕')
    .replace(/^[ \t]*(?:>+|#{1,6}|[-*•])\s*/gm, '')
    .replace(/\*\*/g, '')
    .trim();
}

function compact(text: string, limit: number) {
  return clipTurn(text.replace(/\s+/g, ' ').trim(), limit).replace(/\n/g, ' ');
}

export function suggestMemory(entry: RelayEntry): { kind: RelayKind; summary: string } | null {
  if (entry.role === 'system' || entry.retiredBy || entry.kind !== 'note' || entry.summary) return null;
  const text = safeText(entry.content, entry.source.project, entry.files);
  if (!text || /^(?:[\[{]|<|AGENTS\.md|项目接力 ·|环境上下文|系统提示|请问)/i.test(text)) return null;
  // 选择题会同时保存问题和答案，问题中的建议不能当成用户要求。
  const answer = entry.role === 'user' && /^Q: /.test(text) ? text.match(/\nA: ([^\n]+)$/)?.[1] : undefined;
  const lines = (answer || text).split(/\n+|(?<=[。！？；])/).map((s) => s.trim()).filter((s) =>
    s && !/[?？]$/.test(s) && !/^(?:好的?|收到|谢谢|继续|没问题|明白了|可以|ok|yes)[！!。.，, ]*$/i.test(s)
  );
  const body = lines.join(' ');
  const user = entry.role === 'user';
  const rule = user && constraint.test(body);
  if (body.replace(/〔[^〕]*〕|[\s\p{P}]/gu, '').length < (rule || answer ? 3 : 5)) return null;
  if (!user && /^(?:我会|我将|我先|正在|接下来(?:将|会))/.test(body) && !uncertain.test(body)) return null;
  const steps = lines.filter((s) => /^(?:\d{1,2}[.、)]|第[一二三四五六七八九十\d]+步)/.test(s)).length >= 2
    || /(?:先|首先).{2,100}(?:再|然后|最后|接着).{2,}|操作步骤|操作流程/.test(body);
  let kind: RelayKind;
  if (rule) kind = 'rule';
  else if (answer && /偏好|更喜欢|风格|布局/.test(text.split('\n')[0])) kind = 'fact';
  else if (uncertain.test(body) || report.test(body)) kind = 'pending';
  else if (steps) kind = 'skill';
  else if (todo.test(body) || (user && /^(?:请(?:继续|帮我)?|继续|帮我|把|补齐|修复|优化|实现|完成|新增)/.test(body))) kind = 'next';
  else if (fact.test(body)) kind = 'fact';
  else return null;

  // 选择有依据的原句，不把助手自述升级为已验证结果或已决定事项。
  const clue = kind === 'rule' ? constraint : kind === 'pending' ? uncertain : kind === 'fact' ? fact : todo;
  const focus = lines.filter((s) => clue.test(s) || (kind === 'pending' && report.test(s)));
  return { kind, summary: compact(kind !== 'skill' && focus.length ? focus.join(' ') : body, 320) };
}

const headings = {
  verified: label.verified, decision: label.decision, retired: '已撤销或被替代',
  pending: '待核实', next: label.next, rule: label.rule, fact: label.fact, skill: label.skill,
};
type Section = keyof typeof headings;
const time = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
});

function source(entry: RelayEntry) {
  const date = new Date(entry.createdAt);
  const when = Number.isNaN(date.getTime()) ? '时间未知' : time.format(date);
  const changed = new Date(entry.changedAt);
  const marked = !Number.isNaN(changed.getTime()) && time.format(changed) !== when ? ` · 标记于 ${time.format(changed)}` : '';
  const role = entry.role === 'user' ? '用户' : '助手';
  const id = /^[a-f0-9]{24}$/.test(entry.conversationId) ? ` · ${entry.conversationId.slice(0, 8)}` : '';
  return `${PLATFORM_META[entry.source.platform]?.name || '其他'} · ${role} · ${when}${id} · 第${entry.seq + 1}条${marked}`;
}

// 同一轮工具执行中会穿插多条进度播报，只推荐连续助手消息的最后一条。显式标记始终保留。
export function suggestRecent(entries: RelayEntry[], files?: string[]) {
  const assistant = new Set(entries.filter((m) => m.role === 'assistant').map((m) => `${m.conversationId}:${m.seq}`));
  const suggestions = new Map<RelayEntry, NonNullable<ReturnType<typeof suggestMemory>>>();
  const seen = new Set(entries.filter((m) => m.summary).map((m) => m.summary.trim()));
  for (const item of entries) {
    if (item.role === 'assistant' && assistant.has(`${item.conversationId}:${item.seq + 1}`)) continue;
    const suggestion = suggestMemory(files ? { ...item, files } : item);
    if (!suggestion || seen.has(suggestion.summary)) continue;
    seen.add(suggestion.summary);
    suggestions.set(item, suggestion);
  }
  return suggestions;
}

export function formatDigest(project: string, entries: RelayEntry[], title: string): string {
  const groups = new Map<Section, string[]>();
  const seen = new Set<string>();
  const scoped = entries.filter((item) => project && item.role !== 'system' && item.source.project === project);
  const files = [...new Set(scoped.flatMap((item) => item.files))];
  const suggestions = suggestRecent(scoped, files);
  const caption = compact(safeText(title, project, files), 80) || '项目复盘';
  const name = compact(safeText(project.split(/[\\/]/).pop() || '', project, files), 64);
  const lines = [name ? `${caption} · ${name}` : caption];
  let omitted = false;
  scoped.sort((a, b) => (b.changedAt || b.createdAt).localeCompare(a.changedAt || a.createdAt));
  for (const item of scoped) {
    const explicit = item.kind !== 'note' || item.retiredBy || item.summary;
    const suggestion = suggestions.get(item);
    if (!explicit && !suggestion) continue;
    const section: Section = item.retiredBy ? 'retired' : item.kind !== 'note' ? item.kind
      : suggestion?.kind === 'next' ? 'next' : 'pending';
    const value = suggestion?.summary || safeText(item.summary || item.content, project, files);
    if (!value) {
      omitted = true;
      continue;
    }
    const summary = compact(value, 180);
    const key = section + summary.replace(/\s+/g, '');
    if (seen.has(key)) continue;
    seen.add(key);
    const rows = groups.get(section) || [];
    if (rows.length < 20) rows.push(`- ${summary}  [${source(item)}]`);
    else omitted = true;
    groups.set(section, rows);
  }
  // 给每个有内容的分组留出空间，避免多条历史报告挤掉下一步或撤销事项。
  let remaining = 20;
  let sections = groups.size;
  for (const section of Object.keys(headings) as Section[]) {
    const rows = groups.get(section);
    if (!rows) continue;
    sections--;
    const count = Math.min(rows.length, remaining - sections);
    if (count < rows.length) omitted = true;
    lines.push('', `【${headings[section]}】`, ...rows.slice(0, count));
    remaining -= count;
  }
  if (!groups.size) lines.push('当前范围内没有可复盘的条目。');
  if (omitted) lines.push('', '部分内容已省略，请在项目接力中查看原文。');
  return lines.join('\n');
}
