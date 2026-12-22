import crypto from 'node:crypto';

export function makeStableId(platform: string, externalId: string): string {
  return crypto.createHash('sha256').update(`${platform}::${externalId}`).digest('hex').slice(0, 24);
}
