import crypto from 'node:crypto';

export function makeStableId(platform: string, externalId: string): string {
  return crypto.createHash('sha256').update(`${platform}::${externalId}`).digest('hex').slice(0, 24);
}

// 网页对齐、旧备份核对和原件保存按同一份解码内容计算摘要。
export function attachmentData(raw: string) {
  const match = /^data:([^;,]+)?(;base64)?,(.*)$/s.exec(raw);
  if (!match) return undefined;
  const bytes = match[2] ? Buffer.from(match[3], 'base64') : Buffer.from(decodeURIComponent(match[3]), 'utf-8');
  return { bytes, mimeType: match[1], sha256: crypto.createHash('sha256').update(bytes).digest('hex') };
}
