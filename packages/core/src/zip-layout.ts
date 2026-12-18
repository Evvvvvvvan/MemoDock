import path from 'node:path';
import type { AttachmentRecord, ConversationDetail } from './types.js';

const MIME_TO_EXT: Record<string, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/jpg': 'jpg',
  'image/webp': 'webp',
  'image/gif': 'gif',
  'image/svg+xml': 'svg',
  'image/avif': 'avif',
  'application/pdf': 'pdf',
  'text/plain': 'txt',
  'text/markdown': 'md',
};

function sanitizeExtension(rawExt: string): string {
  const cleaned = (rawExt || '').replace(/^\.+/, '').toLowerCase();
  return /^[a-z0-9]{1,10}$/.test(cleaned) ? cleaned : 'bin';
}

function safeSlug(title: string): string {
  return (title || 'untitled')
    .replace(/[\\/:*?"<>|]/g, '-')
    .replace(/\s+/g, '-')
    .slice(0, 60);
}

export function attachmentZipPath(att: AttachmentRecord): string {
  const rawExt =
    path.extname(att.localPath).replace(/^\./, '') ||
    path.extname(att.filename).replace(/^\./, '') ||
    MIME_TO_EXT[att.mimeType] ||
    'bin';
  const ext = sanitizeExtension(rawExt);
  return `attachments/${att.sha256}.${ext}`;
}

export function markdownZipPath(conv: ConversationDetail): string {
  const datePrefix = (conv.updatedAt || '').slice(0, 10) || 'unknown';
  return `markdown/${conv.platform}/${datePrefix}-${safeSlug(conv.title)}-${conv.id.slice(0, 6)}.md`;
}
