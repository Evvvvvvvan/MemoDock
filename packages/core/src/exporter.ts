import fs from 'node:fs';
import { strToU8, zipSync, type Zippable } from 'fflate';
import { ConversationDetail, PLATFORM_META } from './types.js';
import { formatContinuation } from './continuation.js';
import { attachmentZipPath, markdownZipPath } from './zip-layout.js';

export function exportConversationMarkdown(conv: ConversationDetail): string {
  const meta = PLATFORM_META[conv.platform] || PLATFORM_META.custom;
  const lines: string[] = [
    '---',
    `title: "${conv.title.replace(/"/g, '\\"')}"`,
    `platform: ${meta.name} (${conv.platform})`,
    `id: ${conv.id}`,
    `created_at: ${conv.createdAt}`,
    `updated_at: ${conv.updatedAt}`,
  ];
  if (conv.model) lines.push(`model: ${conv.model}`);
  if (conv.url) lines.push(`url: ${conv.url}`);
  if (conv.workspaceCwd) lines.push(`workspace: ${conv.workspaceCwd}`);
  if (conv.tags.length > 0) lines.push(`tags: [${conv.tags.join(', ')}]`);
  lines.push('---', '', `# ${conv.title}`, '');

  for (const msg of conv.messages) {
    const label = msg.role === 'user' ? 'User' : msg.role === 'assistant' ? meta.name : 'System';
    lines.push(`## ${label} (${msg.createdAt})`, '');
    if (msg.thinking) {
      lines.push('<details><summary>思考过程</summary>', '', msg.thinking, '', '</details>', '');
    }
    lines.push(msg.content, '');
    if (msg.attachments.length > 0) {
      lines.push('**附件**：');
      for (const att of msg.attachments) {
        lines.push(`- ${att.filename} (${att.mimeType})`);
      }
      lines.push('');
    }
    lines.push('---', '');
  }

  return lines.join('\n');
}

export function exportConversationsZip(conversations: ConversationDetail[]): Uint8Array {
  const files: Zippable = {};
  const packedAttachments = new Set<string>();

  const serializedConversations = conversations.map((conv) => ({
    ...conv,
    messages: conv.messages.map((msg) => ({
      ...msg,
      attachments: msg.attachments.map((att) => {
        let zipPath = '';
        if (att.localPath && fs.existsSync(att.localPath)) {
          zipPath = attachmentZipPath(att);
          if (!packedAttachments.has(zipPath)) {
            try {
              const bytes = fs.readFileSync(att.localPath);
              files[zipPath] = [new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength), { level: 0 }];
              packedAttachments.add(zipPath);
            } catch {
              zipPath = '';
            }
          }
        }
        return {
          ...att,
          ...(zipPath ? { zipPath } : {}),
        };
      }),
    })),
  }));

  const backupPayload = {
    format: 'memodock-backup',
    version: 2,
    exportedAt: new Date().toISOString(),
    count: serializedConversations.length,
    attachmentCount: packedAttachments.size,
    conversations: serializedConversations,
  };
  files['backup.json'] = strToU8(JSON.stringify(backupPayload, null, 2));

  for (let i = 0; i < conversations.length; i++) {
    const conv = conversations[i];
    const filename = markdownZipPath(conv);
    files[filename] = strToU8(exportConversationMarkdown(conv));
  }

  return zipSync(files, { level: 6 });
}

export function buildContinuationPrompt(
  conv: ConversationDetail,
  options?: { maxMessages?: number; maxChars?: number; userGoal?: string; selectedSeqs?: number[] }
): string {
  const wanted = options?.selectedSeqs?.length ? new Set(options.selectedSeqs) : null;
  return formatContinuation(conv, {
    ...options,
    workspaceCwd: conv.workspaceCwd,
    selection: wanted ? conv.messages.filter((m) => wanted.has(m.seq)) : undefined,
  }).prompt;
}
