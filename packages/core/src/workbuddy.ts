// WorkBuddy的系统说明可能长于整个标题。保留消息正文，只从非空的用户问题生成标题。
export function workBuddyTitle(messages: { role: string; content: string }[], name: string, id: string): string {
  const clean = (raw: string) => {
    let text = raw.trim();
    while (/^<system-reminder(?:\s|>|$)/i.test(text)) {
      const end = /<\/system-reminder\s*>/i.exec(text);
      if (!end) return '';
      text = text.slice(end.index + end[0].length).trim();
    }
    return text.replace(/\s+/g, ' ');
  };
  let title = clean(name);
  for (const msg of messages) {
    if (title) break;
    if (msg.role === 'user') title = clean(msg.content);
  }
  if (!title) return id ? 'WorkBuddy ' + id.slice(0, 8) : '';
  const chars = Array.from(title);
  return chars.length > 90 ? chars.slice(0, 90).join('') + '…' : title;
}

export function workBuddyPreview(messages: { role: string; content: string }[]): string {
  const answer = messages.find(m => m.role === 'assistant' && m.content.trim() && !/^<system-reminder/i.test(m.content));
  const text = answer?.content || workBuddyTitle(messages, '', '');
  return text.replace(/\s+/g, ' ').trim().slice(0, 180);
}
