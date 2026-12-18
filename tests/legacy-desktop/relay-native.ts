import type { RelayBoard, RelayEntry } from '../../packages/core/src/relay';
import { composeRelay, privacyDefault, recentContext, scrub } from '../../packages/core/src/relay-format';
import { formatDigest, suggestRecent } from '../../packages/core/src/relay-digest';

// 原生接力页只回传指纹，避免每次编辑交接目标时重传整段原文与思考过程。
function presentation(board: RelayBoard) {
  const suggestions = suggestRecent(board.entries);
  const entries = board.entries.map((entry) => {
    const { thinking, files, ...row } = entry;
    return {
      ...row, suggestion: suggestions.get(entry),
      masked: row.summary ? scrub(row.summary, privacyDefault, board.project, files).value : '',
    };
  });
  return { entries, recent: recentContext(board.entries).map((entry) => entry.stamp) };
}

let current: { board: RelayBoard; display: ReturnType<typeof presentation> } | undefined;
export function decorateRelayBoard(board: RelayBoard) {
  // 关键词预览和最终排序来自同一组原文。思考过程与附件仅在本机编排时按选择加入交接稿。
  if (current?.board.entries !== board.entries) current = { board, display: presentation(board) };
  return { ...board, ...current.display };
}

type Request = {
  type: 'compose' | 'digest' | 'recent' | 'skill' | 'prepare' | 'leave';
  project: string;
  stamps: string[];
  goal?: string;
  draft?: string;
  privacy?: typeof privacyDefault;
  title?: string;
  changedAt?: string;
};

function skill(entry: RelayEntry) {
  const { value, counts } = scrub(entry.summary, privacyDefault, entry.source.project, entry.files);
  const text = [
    '---',
    'name: memodock-steps-' + entry.stamp.slice(0, 10),
    'description: ' + JSON.stringify('当用户明确要求复用以下项目步骤时使用。' + value.split('\n')[0].slice(0, 100)),
    '---',
    '',
    '# 项目操作步骤',
    '',
    '先核对当前项目和操作权限，再根据本次任务使用以下步骤。',
    '',
    value,
    '',
  ].join('\n');
  return { value: text, counts };
}

export function relayNative(value: unknown) {
  const request = value as Request;
  if (request.type === 'leave') {
    current = undefined;
    return true;
  }
  if (!current || current.board.project !== request.project || !request.project || !Array.isArray(request.stamps)) {
    throw new Error('项目已切换，请刷新后重试');
  }
  const { project, stamps, privacy = privacyDefault } = request;
  const byStamp = new Map(current.board.entries.map((entry) => [entry.stamp, entry]));
  const entries = stamps.map((stamp) => {
    const entry = byStamp.get(stamp);
    if (entry?.source.project !== project || (entry.retiredBy && !['digest', 'recent'].includes(request.type))) {
      throw new Error('原文已变化，请刷新后重新选择');
    }
    return entry;
  });
  const item = entries[0];
  switch (request.type) {
    case 'recent':
      return recentContext(entries).map((entry) => entry.stamp);
    case 'digest':
      return { value: formatDigest(project, entries, request.title || '项目复盘') };
    case 'prepare':
      return { value: scrub(item.content, privacyDefault, project, item.files).value.slice(0, 2000) };
    case 'skill':
      if (item.kind !== 'skill' || !item.summary || !item.changedAt || item.changedAt !== request.changedAt) {
        throw new Error('请重新核对已确认的操作步骤');
      }
      return skill(item);
    case 'compose': {
      const preview = composeRelay(project, request.goal || '', entries, privacy, request.draft);
      const origins = Object.fromEntries([...preview.origins].map(([index, entry]) => [index, entry.stamp]));
      const checks = Object.fromEntries(entries.map((entry) =>
        [entry.stamp, composeRelay(project, '', [entry], privacy).counts]));
      return { value: preview.value, counts: preview.counts, lines: request.draft === undefined ? preview.lines : [], origins, checks };
    }
    default:
      throw new Error('未知的项目接力请求');
  }
}
