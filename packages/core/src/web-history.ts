import type { AttachmentInput, AttachmentRecord, MessageInput } from './types.js';

export interface InternalAttachmentInput extends AttachmentInput {
  _preserved?: AttachmentRecord;
  _imageKey?: string;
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

function isWebImage(file: InternalAttachmentInput): boolean {
  return !!(file._imageKey || file.mimeType?.startsWith('image/') || file.dataUrl?.startsWith('data:image/') ||
    (file.sourceUrl && /\.(?:png|jpe?g|gif|webp|avif|svg)$/i.test(file.filename || '')));
}

function mergeAttachments(
  existingAtts: InternalAttachmentInput[] = [],
  incomingAtts?: InternalAttachmentInput[],
  imageDigest?: (raw: string) => string | undefined
): InternalAttachmentInput[] | undefined {
  if (!existingAtts.length) return incomingAtts;
  // 网页可能分批加载或重排附件。只复用同一来源的原件，没有来源时才核对文件名。
  const remaining = new Set(existingAtts);
  const merged: InternalAttachmentInput[] = (incomingAtts || []).map((att) => {
    const digest = att.dataUrl?.startsWith('data:image/') && imageDigest?.(att.dataUrl);
    const matched = existingAtts.find((old) => {
      if (!remaining.has(old)) return false;
      if (att._imageKey && old._imageKey) return att._imageKey === old._imageKey;
      if (digest && old._preserved?.localPath) return digest === old._preserved.sha256;
      if (att.dataUrl?.startsWith('data:image/') && old.dataUrl) return att.dataUrl === old.dataUrl;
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

// 旧扩展用控件名补过消息编号。这些值会随可见位置变化，不能作为对话分支的依据。
const webControl = /^(?:conversation-turn-[0-9]+|response-(?:assistant|user)|(?:assistant|user|bot|human|ds)-message|chat-message-(?:assistant|user|bot)|(?:send|receive)_message|(?:thread|user)-query|ai-mode-(?:query|response)|model-response)$/i;

function webIds(messages: MessageInput[], stored: boolean) {
  return messages.map(({ externalId: id }, i) =>
    id && !(stored && id === String(i)) && !webControl.test(id) ? id : undefined);
}

// 桌面归档和扩展待发送队列使用相同的消息对齐规则，只拼接能够定位的网页片段。
export function mergeWebDomMessages(
  existingMessages: InternalMessageInput[],
  incomingMessages: InternalMessageInput[],
  imageDigest?: (raw: string) => string | undefined
): { messages: InternalMessageInput[]; prepended: number; replacedFrom: number; replacedTo: number } {
  const M = existingMessages.length;
  const K = incomingMessages.length;
  const replacement = { messages: incomingMessages, prepended: 0, replacedFrom: 0, replacedTo: K };
  if (M === 0 || K === 0) return replacement;
  const oldIds = webIds(existingMessages, true);
  const newIds = webIds(incomingMessages, false);
  const previous = existingMessages.map((m) => normalizeMessageText(m.content));
  const next = incomingMessages.map((m) => normalizeMessageText(m.content));
  // 同一张图可能需要与多条重复提问比对，单次合并只解码一次。
  const digests = new Map<string, string | undefined>();
  const digest = imageDigest && ((raw: string) => {
    if (!digests.has(raw)) digests.set(raw, imageDigest(raw));
    return digests.get(raw);
  });
  // 库里用序号补齐的空编号和网页重复使用的控件名都不能单独定位一条原话。
  const sameId = (i: number, j: number): boolean => {
    const id = oldIds[i];
    return !!id && id === newIds[j] && oldIds.indexOf(id) === oldIds.lastIndexOf(id)
      && newIds.indexOf(id) === newIds.lastIndexOf(id);
  };
  const uniqueText = (i: number, j: number): boolean => previous.indexOf(previous[i]) === previous.lastIndexOf(previous[i])
    && next.indexOf(next[j]) === next.lastIndexOf(next[j]);
  const singleAnchor = (i: number, j: number): boolean => {
    if (sameId(i, j)) return true;
    // 已经核对过正文或流式增长前缀，唯一性要按两次抓取各自的原文判断。
    return /^.{24}/u.test(previous[i]) && uniqueText(i, j);
  };
  const msgMatches = (i: number, j: number, allowStreamingGrowth: boolean): boolean => {
    const e = existingMessages[i];
    const n = incomingMessages[j];
    if (e.role !== n.role) return false;
    if (oldIds[i] && newIds[j] && oldIds[i] !== newIds[j]) return false;
    const ec = previous[i];
    const nc = next[j];
    // 只发图片时占位文字相同。核对消息编号、图片来源或原件，避免回答沿用另一张图的标记。
    const imageOnly = !ec || ec === '[图片附件]';
    if (ec === nc && (imageOnly || e.role === 'user') && (e.attachments?.length || n.attachments?.length)) {
      const before = imageOnly ? e.attachments : e.attachments?.filter(isWebImage);
      const after = imageOnly ? n.attachments : n.attachments?.filter(isWebImage);
      if (!before?.length || !after?.length) return !imageOnly || sameId(i, j);
      // 重排和分批加载时，较少的一组能逐张匹配。两边各有不同图片时不能沿用旧回答。
      return mergeAttachments(before, after, digest)?.length === Math.max(before.length, after.length);
    }
    return !!ec && (ec === nc || (allowStreamingGrowth && /^.{16}/u.test(ec) && nc.startsWith(ec)));
  };

  // 同一提问换图会打断连续匹配。仅在编号或相邻原话能确定窗口位置时替换这一轮。
  const edits: { anchor: number; start: number; length: number; from: number; to: number }[] = [];
  const checkImageEdit = (anchor: number, start: number, from: number, length: number) => {
    if (from >= length) return;
    const i = anchor + from;
    const j = start + from;
    if (existingMessages[i].role !== 'user' || incomingMessages[j].role !== 'user' || previous[i] !== next[j] ||
        !existingMessages[i].attachments?.some(isWebImage) || !incomingMessages[j].attachments?.some(isWebImage)) return;
    let to = from + 1;
    while (to < length && existingMessages[anchor + to].role === 'assistant' && incomingMessages[start + to].role === 'assistant') to++;
    // 网页还没显示新回答时，不把屏幕外的旧回答接回已换图的问题。
    if (to === length && existingMessages[anchor + to]?.role === 'assistant') return;
    let located = sameId(i, j);
    for (let n = 0; n < length; n++) {
      if (n >= from && n < to) continue;
      const a = anchor + n;
      const b = start + n;
      if (n >= to && !msgMatches(a, b, a === M - 1)) return;
      if (!located && existingMessages[a].role === 'user') {
        located = singleAnchor(a, b) || (n + 1 < length && existingMessages[a + 1].role === 'assistant'
          && uniqueText(a, b) && uniqueText(a + 1, b + 1));
      }
    }
    if (located) edits.push({ anchor, start, length, from, to });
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
  }
  // 重复提问可能只在开头碰巧匹配一条，完整的连续片段优先。
  if (bestOverlap < Math.min(M, K)) {
    checkImageEdit(0, 0, bestOverlap, Math.min(M, K));
    // Search for a tail/middle overlap anchor > 0 inside existingMessages
    // (virtual scroll dropped earlier messages from the top of the DOM)
    for (let anchor = 1; anchor < M; anchor++) {
      const maxOverlap = Math.min(M - anchor, K);
      if (maxOverlap <= bestOverlap) break;
      let j = 0;
      while (j < maxOverlap && msgMatches(anchor + j, j, anchor + j === M - 1)) j++;
      if (j !== maxOverlap) {
        checkImageEdit(anchor, 0, j, maxOverlap);
        continue;
      }
      if (j >= 2 || singleAnchor(anchor, 0) || (K < M && (anchor === M - 1 || K === 1 || /^.{8}/u.test(previous[anchor])))) {
        bestAnchor = anchor;
        bestOverlap = j;
      }
    }
  }

  // 首次打开长会话可能只看到中段。上翻时用新窗口的尾部定位旧开头，不凭单条短句拼接。
  let prepended = 0;
  for (let start = 1; start < K; start++) {
    const n = Math.min(M, K - start);
    if (n <= bestOverlap) break;
    let i = 0;
    while (i < n && msgMatches(i, start + i, i === M - 1)) i++;
    if (i < n) checkImageEdit(0, start, i, n);
    if (i === n && (n >= 2 || singleAnchor(0, start))) {
      bestAnchor = 0;
      bestOverlap = n;
      prepended = start;
      break;
    }
  }

  // 等长窗口只改写中间一条时，末尾连续未变的原话仍有自己的附件和标记。
  let suffix = K;
  if (M === K && bestAnchor <= 0 && !prepended) {
    while (suffix > bestOverlap && msgMatches(suffix - 1, suffix - 1, false)) suffix--;
    // 相同尾段前的问题已经变化，只有稳定编号能证明紧跟着的回答仍是同一条。
    while (suffix < K && incomingMessages[suffix].role === 'assistant' && !sameId(suffix, suffix)) suffix++;
    if (suffix === K - 1 && !singleAnchor(suffix, suffix)) suffix = K;
    if (suffix < K) bestAnchor = 0;
  }
  let replaceFrom = bestOverlap;
  if (edits.length === 1 && edits[0].length > bestOverlap) {
    const edit = edits[0];
    bestAnchor = edit.anchor;
    prepended = edit.start;
    bestOverlap = edit.length;
    replaceFrom = edit.from;
    suffix = edit.to;
  }
  if (bestAnchor < 0) return replacement;
  // Growth or same-length update from message 0: preserve persisted attachments & thinking on matching prefix
  const merged = prepended ? incomingMessages.slice(0, prepended) : existingMessages.slice(0, bestAnchor);
  for (let j = 0; j < K - prepended; j++) {
    const n = incomingMessages[prepended + j];
    if (bestAnchor + j >= M || (j >= replaceFrom && j < suffix)) {
      merged.push(n);
      continue;
    }
    const e = existingMessages[bestAnchor + j];
    merged.push({
      ...n,
      externalId: newIds[prepended + j] || oldIds[bestAnchor + j],
      thinking: n.thinking || e.thinking,
      createdAt: n.createdAt || e.createdAt,
      attachments: mergeAttachments(e.attachments, n.attachments, digest),
    });
  }
  const messages = prepended + bestOverlap === K && bestAnchor + bestOverlap < M
    ? merged.concat(existingMessages.slice(bestAnchor + bestOverlap)) : merged;
  const offset = bestAnchor + prepended;
  return { messages, prepended, replacedFrom: offset + replaceFrom, replacedTo: offset + Math.min(suffix, K - prepended) };
}
