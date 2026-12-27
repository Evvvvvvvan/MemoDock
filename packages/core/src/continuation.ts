import { PLATFORM_META, type MessageInput, type UpsertConversationInput } from './types.js';

type Turn = Pick<MessageInput, 'role' | 'content'>;
type Conversation = Pick<UpsertConversationInput, 'platform' | 'title' | 'url' | 'model' | 'updatedAt' | 'messages'>;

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

export function clipTurn(text: string, limit: number): string {
  if (text.length <= limit) return text;
  const marker = '\n…（中间已截断）…\n';
  if (limit <= marker.length) return '…';
  // 长回复的末尾常包含最终结论，截取两端时避免拆开表情的代理对。
  const head = Math.ceil((limit - marker.length) / 2);
  const tail = limit - marker.length - head;
  return text.slice(0, head).replace(/[\uD800-\uDBFF]$/, '') + marker
    + text.slice(text.length - tail).replace(/^[\uDC00-\uDFFF]/, '');
}

export function formatContinuation(
  conv: Conversation,
  options: { maxMessages?: number; maxChars?: number; userGoal?: string; selection?: Turn[]; workspaceCwd?: string } = {}
) {
  const meta = PLATFORM_META[conv.platform] || PLATFORM_META.custom;
  const selected = options.selection ?? conv.messages.slice(-(options.maxMessages ?? 12));
  const budget = options.maxChars ?? 16000;
  const labels = { user: '【用户】', assistant: '【助手】', system: '【系统】' };
  const overhead = labels.user.length + 3;
  // 先为每条保留可读的摘录，极小预算或超长自选范围优先保留最近的消息。
  let reserved = 0;
  let start = selected.length;
  while (start > 0) {
    const cost = overhead + Math.min(80, selected[start - 1].content.length);
    if (reserved + cost > budget) break;
    reserved += cost;
    start--;
  }
  if (start === selected.length && start > 0 && budget > overhead) start--;
  // 先遮盖完整字段再分配截断预算，避免截去凭据前缀后留下末尾片段。
  const protect = (text: string) => redactSecrets(text).value;
  const turns = selected.slice(start).map((m) => ({ role: m.role, content: protect(m.content) }));

  // 短消息原样保留，剩余字符平分给长消息。页眉和用户填写的目标不占摘录预算。
  let available = budget - turns.length * overhead;
  let cap = 3500;
  const lengths = turns.map((m) => m.content.length).sort((a, b) => a - b);
  for (let i = 0; i < lengths.length; i++) {
    const share = Math.floor(available / (lengths.length - i));
    if (lengths[i] > share) {
      cap = Math.min(cap, share);
      break;
    }
    available -= lengths[i];
  }

  const blocks = turns.map((m) => `${labels[m.role]}\n${clipTurn(m.content, cap)}`);
  const truncated = lengths.filter((length) => length > cap).length;
  const range = [
    `${options.selection ? '自选' : '最近'}${turns.length}条`,
    start ? `${start}条较早消息因长度限制省略` : '',
    truncated ? `${truncated}条已截断` : '',
  ].filter(Boolean).join('，');
  const goal = protect(options.userGoal?.trim() || '');
  const header = [
    '下面是我此前在另一个AI平台上的历史对话上下文（由MemoDock记忆坞整理）。请先完整理解背景、已确认结论与约束，再接着继续协助我：',
    `- **来源平台**：${meta.name}${conv.model ? ` (${protect(conv.model)})` : ''}`,
    `- **对话标题**：${protect(conv.title || '未命名对话')}`,
    `- **更新时间**：${protect(conv.updatedAt || new Date().toISOString())}`,
    options.workspaceCwd ? `- **工作目录**：\`${protect(options.workspaceCwd)}\`` : '',
    conv.url ? `- **原始链接**：${protect(conv.url)}` : '',
    `- **历史轮次**：共${conv.messages.length}条消息（以下附${range}）`,
  ].filter(Boolean).join('\n');
  const footer = goal
    ? `### 接下来的目标\n${goal}`
    : '### 接下来请继续\n请基于以上上下文回答我接下来的问题或继续推进任务（如果已明白背景，先简短确认要点即可）。';

  return {
    prompt: [header, '### 历史对话摘录', ...blocks, footer].join('\n\n') + '\n',
    included: turns.length,
    omitted: start,
    truncated,
  };
}
