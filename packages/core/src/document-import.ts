import type { MessageInput } from './types.js';

export const MAX_DOCUMENT_BYTES = 2 * 1024 * 1024;

export interface DocumentPreview {
  name: string;
  size: number;
  format: 'Markdown' | '纯文本';
  externalId: string;
  text: string;
}

export function isTextDocument(name: string): boolean {
  return /\.(md|txt)$/i.test(name);
}

export async function readTextDocument(file: File): Promise<DocumentPreview> {
  if (!isTextDocument(file.name)) throw new Error('请选择 .md 或 .txt 文档');
  if (file.size > MAX_DOCUMENT_BYTES) throw new Error('文档超过 2 MiB，请拆分后导入');
  const bytes = await file.arrayBuffer();
  let text: string;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(bytes).replace(/\r\n?/g, '\n');
  } catch {
    throw new Error('文档无法按 UTF-8 读取，请转换编码后重试');
  }
  if (text.includes('\0')) throw new Error('文档包含二进制内容，请选择 UTF-8 文本');
  if (!text.trim()) throw new Error('文档没有可导入的正文');

  // 以标准化换行后的正文判重，改名或切换平台不会重复收录同一份资料。
  const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text));
  const digest = Array.from(new Uint8Array(hash), (b) => b.toString(16).padStart(2, '0')).join('');
  return {
    name: file.name,
    size: file.size,
    format: /\.md$/i.test(file.name) ? 'Markdown' : '纯文本',
    externalId: `document-sha256-${digest}`,
    text,
  };
}

export function documentArchive(doc: DocumentPreview): File {
  const messages: MessageInput[] = [];
  let start = 0;
  while (start < doc.text.length) {
    let end = Math.min(start + 4096, doc.text.length);
    if (end < doc.text.length) {
      const newline = doc.text.lastIndexOf('\n', end - 1);
      if (newline > start + 2048) end = newline + 1;
      if (/[\uD800-\uDBFF]/.test(doc.text[end - 1])) end--;
    }
    const part = doc.text.slice(start, end);
    // 阅读器按 Markdown 处理消息。外层围栏长于文档内的任何围栏，图片、HTML 和代码只作为原文展示。
    let length = 3;
    for (const run of part.matchAll(/~{3,}/g)) length = Math.max(length, run[0].length + 1);
    const fence = '~'.repeat(length);
    messages.push({
      externalId: `part-${messages.length + 1}`,
      role: 'assistant',
      content: `本地文档 · 第 ${messages.length + 1} 段\n\n${fence}text\n${part}\n${fence}`,
    });
    start = end;
  }
  const data = {
    format: 'memodock-backup',
    conversations: [{
      externalId: doc.externalId,
      platform: 'custom',
      title: doc.name,
      tags: ['本地文档'],
      messages,
    }],
  };
  return new File([JSON.stringify(data)], 'document.json', { type: 'application/json' });
}
