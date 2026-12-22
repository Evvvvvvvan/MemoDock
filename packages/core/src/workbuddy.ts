type WorkBuddyLine = { role: string; content: string };
const reminder = /^<system-reminder(?:\s|>|$)/i;
const query = /^<(?:user_query|query)(?:\s+[^>]*)?>/i;

function workBuddyText(raw: string): string {
  let text = raw.trim();
  while (reminder.test(text)) {
    const end = /<\/system-reminder\s*>/i.exec(text);
    if (!end) return '';
    text = text.slice(end.index + end[0].length).trim();
  }
  return text.replace(/\s+/g, ' ');
}

function clipTitle(title: string): string {
  const chars = Array.from(title);
  return chars.length > 90 ? chars.slice(0, 90).join('') + '…' : title;
}

export function workBuddyWrapped(text: string): boolean {
  return reminder.test(text) || query.test(text);
}

// 对照首问生成旧标题，避免把手动改名或正文中的标签示例一起清理掉。
export function workBuddyStaleTitle(title: string, messages: WorkBuddyLine[]): boolean {
  if (reminder.test(title)) return true;
  if (query.test(title)) {
    for (const msg of messages) {
      if (msg.role !== 'user') continue;
      const raw = workBuddyText(msg.content);
      if (raw) return title === clipTitle(raw);
    }
  }
  return false;
}

// WorkBuddy的系统说明可能长于整个标题。保留消息正文，只从非空的用户问题生成标题。
export function workBuddyTitle(messages: WorkBuddyLine[], name: string, id: string): string {
  const clean = (raw: string) => {
    const text = workBuddyText(raw);
    if (!query.test(text)) return text;
    return text.replace(query, '').split(/<\/(?:user_query|query)\s*>/i, 1)[0].trim();
  };
  let title = clean(name);
  for (const msg of messages) {
    if (title) break;
    if (msg.role === 'user') title = clean(msg.content);
  }
  if (!title) return id ? 'WorkBuddy ' + id.slice(0, 8) : '';
  return clipTitle(title);
}

export function workBuddyPreview(messages: WorkBuddyLine[]): string {
  const answer = messages.find(m => m.role === 'assistant' && m.content.trim() && !workBuddyWrapped(m.content));
  const text = answer?.content || workBuddyTitle(messages, '', '');
  return text.replace(/\s+/g, ' ').trim().slice(0, 180);
}
