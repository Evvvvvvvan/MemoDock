import type { AttachmentInput, AttachmentRecord, MessageInput } from './types.js';

export interface InternalAttachmentInput extends AttachmentInput {
  _preserved?: AttachmentRecord;
}

export interface InternalMessageInput extends Omit<MessageInput, 'attachments'> {
  attachments?: InternalAttachmentInput[];
}

function normalizeMessageText(text: string): string {
  return (text || '').replace(/\s+/g, ' ').trim();
}

export function cleanMessages(messages: MessageInput[]): MessageInput[] {
  return (messages || []).filter((m) => m.content?.trim() || m.attachments?.length);
}

function mergeAttachments(
  existingAtts: InternalAttachmentInput[] = [],
  incomingAtts?: AttachmentInput[]
): InternalAttachmentInput[] | undefined {
  if (!existingAtts.length) return incomingAtts;
  // 网页可能分批加载或重排附件。只复用同一来源的原件，没有来源时才核对文件名。
  const remaining = new Set(existingAtts);
  const merged: InternalAttachmentInput[] = (incomingAtts || []).map((att) => {
    const matched = existingAtts.find((old) => {
      if (!remaining.has(old)) return false;
      if (att.sourceUrl) return old.sourceUrl === att.sourceUrl;
      // 无链接且有两份文件内容时由入库摘要判重，不能仅凭同名淘汰另一份。
      if (old.sourceUrl || old.filename !== att.filename) return false;
      return !att.dataUrl || (!old._preserved?.localPath && (!old.dataUrl || old.dataUrl === att.dataUrl));
    });
    if (!matched) return att;
    remaining.delete(matched);
    // 离线原件还没有本机路径，网页再次只提供名称时仍需保留待送达的文件内容。
    if (matched.dataUrl && !att.dataUrl) {
      return { ...att, dataUrl: matched.dataUrl, mimeType: att.mimeType || matched.mimeType };
    }
    return matched._preserved ? { ...att, _preserved: matched._preserved } : att;
  });
  for (const old of remaining) merged.push(old);
  return merged;
}

// 桌面归档和扩展待发送队列使用相同的消息对齐规则，只拼接能够定位的网页片段。
export function mergeWebDomMessages(
  existingMessages: InternalMessageInput[],
  incomingMessages: MessageInput[]
): InternalMessageInput[] {
  const M = existingMessages.length;
  const K = incomingMessages.length;
  if (M === 0 || K === 0) return incomingMessages;
  const previous = existingMessages.map((m) => normalizeMessageText(m.content));
  const next = incomingMessages.map((m) => normalizeMessageText(m.content));
  const msgMatches = (i: number, j: number, allowStreamingGrowth: boolean): boolean => {
    const e = existingMessages[i];
    const n = incomingMessages[j];
    if (e.role !== n.role) return false;
    const ec = previous[i];
    const nc = next[j];
    if (ec && nc) return ec === nc || (allowStreamingGrowth && ec.length >= 16 && nc.startsWith(ec));
    return !ec && !nc && Boolean(e.attachments?.length && n.attachments?.length);
  };

  let bestAnchor = -1;
  let bestOverlap = 0;
  // If incoming starts from message 0
  if (msgMatches(0, 0, M === 1)) {
    bestAnchor = 0;
    // Check if incoming is a strict prefix of existing (page loaded only top half)
    while (bestOverlap < Math.min(M, K)) {
      const allowGrowth = bestOverlap === M - 1 || (K < M && bestOverlap === K - 1);
      if (!msgMatches(bestOverlap, bestOverlap, allowGrowth)) break;
      bestOverlap++;
    }
  } else {
    // Search for a tail/middle overlap anchor > 0 inside existingMessages
    // (virtual scroll dropped earlier messages from the top of the DOM)
    for (let anchor = 1; anchor < M; anchor++) {
      const maxOverlap = Math.min(M - anchor, K);
      if (maxOverlap <= bestOverlap) break;
      let j = 0;
      while (j < maxOverlap && msgMatches(anchor + j, j, anchor + j === M - 1)) j++;
      if (j !== maxOverlap) continue;
      const anchorTextLen = previous[anchor].length;
      if (j >= 2 || (K < M && (anchor === M - 1 || K === 1 || anchorTextLen >= 8)) || anchorTextLen >= 24) {
        bestAnchor = anchor;
        bestOverlap = j;
      }
    }
  }

  if (bestAnchor < 0) return incomingMessages;
  // Growth or same-length update from message 0: preserve persisted attachments & thinking on matching prefix
  const merged = existingMessages.slice(0, bestAnchor);
  for (let j = 0; j < K; j++) {
    const n = incomingMessages[j];
    if (j >= bestOverlap) {
      merged.push(n);
      continue;
    }
    const e = existingMessages[bestAnchor + j];
    merged.push({
      ...n,
      thinking: n.thinking || e.thinking,
      createdAt: n.createdAt || e.createdAt,
      attachments: mergeAttachments(e.attachments, n.attachments),
    });
  }
  if (bestOverlap === K && bestAnchor + K < M) return merged.concat(existingMessages.slice(bestAnchor + K));
  return merged;
}
