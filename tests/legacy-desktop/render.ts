import type { MemoDockStore } from '../../packages/core/src/db';
import { formatContinuation } from '../../packages/core/src/continuation';

interface ContinuationRequest {
  id: string;
  syncedAt: string;
  maxMessages: number;
  selected?: number[];
  userGoal: string;
  hideSource: boolean;
}

export async function readerAction(store: MemoDockStore, method: string, args: unknown[]) {
  if (method === 'readerMath') {
    const expressions = args[0];
    if (!Array.isArray(expressions) || expressions.length > 32) throw new Error('公式数量超出限制');
    const { default: katex } = await import('katex');
    return expressions.map((source) => {
      if (typeof source !== 'string' || source.length > 2048) return '';
      try {
        // 只取数学结构交给原生绘制，不执行来自对话的 HTML 或外部资源。
        return katex.renderToString(source, {
          output: 'mathml', trust: false, strict: false, throwOnError: true, maxSize: 20, maxExpand: 500,
        });
      } catch {
        // 不支持的公式由阅读器原样显示。
        return '';
      }
    });
  }
  if (method !== 'readerContinuation') throw new Error('未知阅读器操作');
  const request = args[0] as ContinuationRequest;
  if (!request?.id) throw new Error('请先选择对话');
  const conv = store.getConversation(request.id);
  // 仅在同一版原文上解释用户选择的序号，避免重同步后把未选消息带进交接稿。
  if (!conv || conv.syncedAt !== request.syncedAt) throw new Error('原文已变化，请刷新后重新选择');
  const selected = request.selected ? new Set(request.selected) : null;
  const selection = selected ? conv.messages.filter((m) => selected.has(m.seq)) : undefined;
  if (selected && (!selection?.length || selection.length !== selected.size)) throw new Error('请选择有效消息');
  return formatContinuation(request.hideSource ? { ...conv, url: '' } : conv, {
    maxMessages: request.maxMessages,
    selection,
    userGoal: request.userGoal,
    workspaceCwd: request.hideSource ? undefined : conv.workspaceCwd,
  });
}
