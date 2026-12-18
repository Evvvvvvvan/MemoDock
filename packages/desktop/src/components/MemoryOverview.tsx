import React, { useState } from 'react';
import { ArrowUpRight, ChevronLeft, Download, FileText, ShieldCheck } from 'lucide-react';
import type { RelayBoard, RelayEntry } from '../../../core/src/relay';
import { label, privacyDefault, scrub } from '../../../core/src/relay-format';
import { triggerBrowserDownload } from '../api';
import { PLATFORM_MAP } from '../types';
import { formatFullTime } from '../utils/format';
import { PlatformIcon } from './PlatformIcon';
import '../styles/memory-overview.css';

type Props = {
  board: RelayBoard;
  onJump: (entry: RelayEntry) => void;
  onClose: () => void;
  busy: boolean;
  error: string;
  onEmbedding: (enabled: boolean) => void;
};

const kinds = ['fact', 'rule', 'skill', 'decision', 'verified', 'pending', 'next', 'note'] as const;
type Filter = typeof kinds[number] | 'all';

function Activity({ stats, conversations }: Pick<RelayBoard, 'stats' | 'conversations'>) {
  const peak = Math.max(1, ...stats.days.map((day) => day.messages));
  const total = stats.days.reduce((sum, day) => sum + day.messages, 0);
  return (
    <div className="memory-stats">
      <section>
        <h3>项目来源 <span>{conversations.length} 段对话</span></h3>
        <div className="memory-sources">
          {stats.sources.map((source) => (
            <div className="memory-source" key={source.platform}>
              <PlatformIcon platform={source.platform} size={15} />
              <span>{PLATFORM_MAP[source.platform].name}</span>
              <meter min={0} max={conversations.length} value={source.conversations} aria-label="对话占比" />
              <span>{source.conversations}</span>
            </div>
          ))}
          {!stats.sources.length && <p>当前项目还没有关联对话。</p>}
        </div>
      </section>
      <section>
        <h3 title="按本机日期统计已归档的用户和助手消息">近 7 日活动 <span>已记录 {total} 条消息</span></h3>
        <div className="memory-days">
          {stats.days.map(({ day, messages }) => (
            <div key={day} title={`${day} · 已记录 ${messages} 条消息`}>
              <span>{messages}</span>
              <i style={{ height: messages ? Math.max(3, 54 * messages / peak) : 1 }} />
              <time dateTime={day}>{day.slice(5).replace('-', '/')}</time>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

// 只把已确认的操作摘要写入文件。预览和下载共用同一份文本，不附带聊天正文或思考过程。
function SkillPreview({ entry, onBack }: { entry: RelayEntry; onBack: () => void }) {
  const { value, counts } = scrub(entry.summary, privacyDefault, entry.source.project, entry.files);
  const text = [
    '---',
    `name: memodock-steps-${entry.stamp.slice(0, 10)}`,
    `description: ${JSON.stringify('当用户明确要求复用以下项目步骤时使用。' + value.split('\n')[0].slice(0, 100))}`,
    '---',
    '',
    '# 项目操作步骤',
    '',
    '先核对当前项目和操作权限，再根据本次任务使用以下步骤。',
    '',
    value,
    '',
  ].join('\n');
  return (
    <section className="memory-preview">
      <h3><FileText size={16} /> SKILL.md 预览</h3>
      <p role="status">
        <ShieldCheck size={15} /> 已遮盖 {counts.secrets} 处疑似凭据、{counts.paths} 处路径、
        {counts.links} 个链接和 {counts.files} 处附件名。请核对下方内容。
      </p>
      <pre>{text}</pre>
      <footer>
        <span>仅下载本地文件，不会安装或执行。</span>
        <button type="button" className="relay-tool" onClick={onBack}>取消</button>
        <button
          type="button"
          className="relay-primary"
          onClick={() => triggerBrowserDownload(new Blob([text], { type: 'text/markdown;charset=utf-8' }), 'SKILL.md')}
        >
          <Download size={14} /> 下载 SKILL.md
        </button>
      </footer>
    </section>
  );
}

export function MemoryOverview(props: Props) {
  return <OverviewPanel key={props.board.project} {...props} />;
}

function OverviewPanel({ board, onJump, onClose, busy, error, onEmbedding }: Props) {
  const [filter, setFilter] = useState<Filter>('all');
  const [preview, setPreview] = useState<Pick<RelayEntry, 'stamp' | 'changedAt'> | null>(null);
  const entries = board.entries.filter((entry) =>
    entry.source.project === board.project && entry.changedAt && !entry.retiredBy && entry.summary
  ).sort((a, b) => b.changedAt.localeCompare(a.changedAt));
  const current = entries.find((entry) =>
    entry.kind === 'skill' && entry.summary && entry.stamp === preview?.stamp &&
    entry.changedAt === preview.changedAt
  );
  const visible = entries.filter((entry) => filter === 'all' || entry.kind === filter);
  const back = current ? () => setPreview(null) : onClose;
  return (
    <section className="memory-overview" aria-label="项目记忆概览" onKeyDown={(e) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        back();
      }
    }}>
      <header className="drag-region">
        <button key={current ? 'preview' : 'overview'} type="button" autoFocus className="relay-tool" onClick={back}>
          <ChevronLeft size={15} /> {current ? '返回概览' : '返回项目接力'}
        </button>
        <h2>记忆概览</h2>
        <span title={board.project}>{board.project.split('/').pop()}</span>
      </header>
      {current ? <SkillPreview entry={current} onBack={back} /> : (
        <div className="memory-scroll">
          <Activity stats={board.stats} conversations={board.conversations} />
          <section className="memory-model">
            <div>
              <h3>本机语义检索 · {board.embedding ? '已开启' : '未开启'}</h3>
              <p>仅本项目使用。请先在127.0.0.1:43651运行可信的local-embed模型（1024维）。</p>
              <p>桌面检索会传入查询与脱敏片段，MCP仅传查询和已确认摘要。离线时自动用关键词。</p>
              {error && <p role="alert">{error}</p>}
            </div>
            <button type="button" className="relay-tool" disabled={busy}
              onClick={() => onEmbedding(!board.embedding)}>{board.embedding ? '关闭语义检索' : '连接本机模型'}</button>
          </section>
          <div className="memory-filters" role="group" aria-label="按记忆类型筛选">
            {(['all', ...kinds] as const).filter((kind) =>
              kind === 'all' || kind === filter || entries.some((entry) => entry.kind === kind)
            ).map((kind) => (
              <button key={kind} type="button" aria-pressed={filter === kind} onClick={() => setFilter(kind)}>
                {kind === 'all' ? '全部记忆' : label[kind]}{' '}
                {kind === 'all' ? entries.length : entries.filter((entry) => entry.kind === kind).length}
              </button>
            ))}
          </div>
          {!visible.length && (
            <p className="memory-empty">
              在项目接力中点击“记住”或建议标签，核对并确认{filter === 'all' ? '记忆' : label[filter]}摘要后会显示在这里。
            </p>
          )}
          {visible.map((entry) => (
            <article className="memory-item" key={entry.stamp}>
              <button type="button" className="memory-jump" onClick={() => onJump(entry)} title="查看原文">
                <span>
                  <PlatformIcon platform={entry.source.platform} size={14} />
                  {PLATFORM_MAP[entry.source.platform].name} · {label[entry.kind]} · {formatFullTime(entry.changedAt)}
                  <ArrowUpRight size={13} />
                </span>
                {scrub(entry.summary || entry.content, privacyDefault, board.project, entry.files).value}
              </button>
              {entry.kind === 'skill' && (
                <button
                  type="button"
                  className="relay-tool"
                  disabled={!entry.summary}
                  title={entry.summary ? '预览脱敏后的 SKILL.md' : '请先在项目接力中为此步骤补充摘要'}
                  onClick={() => setPreview({ stamp: entry.stamp, changedAt: entry.changedAt })}
                >
                  <Download size={13} /> 导出技能
                </button>
              )}
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
