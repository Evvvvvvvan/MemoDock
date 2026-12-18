import type { ConversationDetail } from './types';

export interface EvidenceTarget {
  origin: 'mcp' | 'relay';
  conversationId: string;
  seqStart?: number;
  seqEnd?: number;
  messageId?: string;
  content?: string;
  updatedAt?: string;
  capturedAt?: string;
}

export function evidenceLabel(start: number, end: number): string {
  return start === end ? `第 ${start + 1} 条` : `第 ${start + 1}–${end + 1} 条`;
}

export function resolveEvidence(conversation: ConversationDetail, target: EvidenceTarget) {
  if (conversation.id !== target.conversationId) return null;
  const { messages } = conversation;
  if (target.origin === 'relay') {
    // 重同步后相同序号可能沿用消息 ID，必须同时核对接力时保存的正文。
    const message = messages.find((item) => item.id === target.messageId);
    if (!message || message.content !== target.content) return null;
    if (target.seqStart !== undefined && message.seq !== target.seqStart) return null;
    return { firstId: message.id, seqStart: message.seq, seqEnd: message.seq };
  }

  // 审计记录只保留序号。对话重新同步后无法确认原文版本，不能按旧序号指向新消息。
  const { seqStart, seqEnd, updatedAt, capturedAt } = target;
  if (!capturedAt || !(Date.parse(conversation.syncedAt) <= Date.parse(capturedAt))) return null;
  if (updatedAt !== undefined && updatedAt !== conversation.updatedAt) return null;
  if (seqStart === undefined || seqEnd === undefined || seqStart > seqEnd) return null;
  const firstIndex = messages.findIndex((item) => item.seq === seqStart);
  if (firstIndex < 0 || !Number.isSafeInteger(seqEnd) || seqEnd - seqStart >= messages.length - firstIndex) return null;
  for (let offset = 1; offset <= seqEnd - seqStart; offset++) {
    if (messages[firstIndex + offset].seq !== seqStart + offset) return null;
  }
  return { firstId: messages[firstIndex].id, seqStart, seqEnd };
}
