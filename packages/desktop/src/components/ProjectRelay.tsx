import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowUpRight, ChartNoAxesColumn, Check, ChevronDown, Copy, FolderClosed, History,
  Link2, PanelLeftOpen, PencilLine, RefreshCw, Search, ShieldCheck, X,
} from 'lucide-react';
import type { RelayBoard, RelayEntry, RelayKind, RelayRequest } from '../../../core/src/relay';
import { composeRelay, label, privacyDefault, privacyLabels, recentContext, scrub } from '../../../core/src/relay-format';
import { formatDigest, suggestRecent } from '../../../core/src/relay-digest';
import { copyToClipboard } from '../api';
import type { EvidenceTarget } from '../evidence';
import { PLATFORM_MAP } from '../types';
import { PlatformIcon } from './PlatformIcon';
import { MemoryOverview } from './MemoryOverview';
import '../styles/relay.css';

export interface RelayFocus {
  conversationId: string; messageId: string; content: string;
}
interface Props {
  hidden: boolean;
  focus: RelayFocus | null;
  refreshTick: number;
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  onRefresh: () => void;
  onJump: (target: EvidenceTarget) => void;
  onNotify: (text: string, type?: 'info' | 'success' | 'error') => void;
}
const tabs = ['全部', '上次之后', '今天', '项目记忆', '含历史'] as const;
type Tab = typeof tabs[number];
type Panel = 'links' | 'history' | 'review' | 'overview' | 'edit' | 'digest' | 'privacy' | '';
const time = (value: string) => new Date(value).toLocaleString('zh-CN', {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
});
const refOf = ({ id, stamp }: RelayEntry) => ({ id, stamp });
const short = (text: string) => text.replace(/\s+/g, ' ').trim().slice(0, 55);
const nameOf = (key: string) => key.split('/').pop();
const sourceName = (item: RelayEntry) => PLATFORM_MAP[item.source.platform]?.name || '其他';
const changed = (m: RelayEntry, since?: string) => !!since && (!!m.fresh || m.changedAt > since);
const kinds = Object.entries(label).map(([key, title]) => <option key={key} value={key}>{title}</option>);

export function ProjectRelay({ hidden, focus, refreshTick, sidebarCollapsed, onExpandSidebar, onRefresh, onJump, onNotify }: Props) {
  const [board, setBoard] = useState<RelayBoard>();
  const [selected, setSelected] = useState<string[]>([]);
  const [goal, setGoal] = useState('');
  const [tab, setTab] = useState<Tab>('全部');
  const [panel, setPanel] = useState<Panel>('');
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [limit, setLimit] = useState(80);
  const [privacy, setPrivacy] = useState(privacyDefault);
  const [draft, setDraft] = useState<string>();
  const [manual, setManual] = useState(false);
  const [digest, setDigest] = useState('');
  const [busy, setBusy] = useState(false);
  const [refining, setRefining] = useState(false);
  const [searchRevision, setSearchRevision] = useState(0);
  const [error, setError] = useState('');
  const [looseId, setLooseId] = useState('');
  const [directory, setDirectory] = useState('');
  const [otherDirectory, setOtherDirectory] = useState(false);
  const [edit, setEdit] = useState<{ stamp: string; kind: RelayKind; summary: string; proposal?: string }>();
  const [includedStamps, setIncludedStamps] = useState<string[]>([]);
  const [checked, setChecked] = useState<string[]>([]);
  const version = useRef(0);
  const writing = useRef(false);
  const refreshAfterWrite = useRef(false);
  const timeline = useRef<HTMLDivElement>(null);
  const searchTimer = useRef<number | undefined>(undefined);
  const lastFocus = useRef<RelayFocus | null>(null);
  const lastSelected = useRef(selected);
  lastSelected.current = selected;
  const project = board?.project || '';
  const entries = board?.entries || [];
  const latest = board?.snapshots[0];
  const chosen = entries.filter((m) => selected.includes(m.stamp) && !m.retiredBy);
  const preview = composeRelay(project, goal, chosen, privacy, manual ? draft : undefined);
  const editing = entries.find((e) => e.stamp === edit?.stamp);
  const suggestions = useMemo(() => suggestRecent(entries), [board]);
  const ranked = useMemo(() => board?.search?.query === query.trim()
    ? new Map(board.search.order.map((stamp, i) => [stamp, i])) : undefined, [board, query]);
  const items = entries.filter((m) => {
    if (filter && m.conversationId !== filter) return false;
    const q = query.trim().toLowerCase();
    if (ranked && !ranked.has(m.stamp)) return false;
    if (!ranked && q && ![m.content, m.summary, m.source.tags, m.source.title, sourceName(m)].some((s) => s.toLowerCase().includes(q))) return false;
    if (tab === '含历史') return true;
    if (tab === '上次之后') return changed(m, latest?.createdAt);
    if (m.retiredBy) return false;
    if (tab === '项目记忆') return !!m.summary || !!suggestions.get(m);
    if (tab === '今天') return [m.createdAt, m.changedAt].some((t) => new Date(t).toDateString() === new Date().toDateString());
    return true;
  }).sort((a, b) => ranked ? ranked.get(a.stamp)! - ranked.get(b.stamp)! : (b.changedAt || b.createdAt).localeCompare(a.changedAt || a.createdAt) || b.seq - a.seq);

  function pick(rows: RelayEntry[]) {
    const active = rows.filter((m) => !m.retiredBy);
    if (active.length > 40) onNotify('接力最多选取40条，已保留前40条');
    setSelected(active.slice(0, 40).map((m) => m.stamp));
    setManual(false);
    setDraft(undefined);
  }

  function cancelSearch() {
    if (writing.current) return;
    version.current++;
    clearTimeout(searchTimer.current);
    window.memodockDesktop?.cancelRelaySearch?.();
  }

  async function load(request: RelayRequest, restore = false, target?: RelayFocus | null) {
    if (writing.current) {
      if (request.type === 'read') refreshAfterWrite.current = true;
      return;
    }
    writing.current = request.type !== 'read';
    clearTimeout(searchTimer.current);
    const seq = ++version.current;
    setBusy(true);
    setRefining(false);
    try {
      if (!window.memodockDesktop?.relay) throw new Error('请从新版MemoDock桌面应用打开项目接力');
      const params = {
        project, limit, query, includeRecent: true, conversationIdFilter: filter, include: chosen.map((m) => m.id), ...request,
      };
      const showPreview = params.type === 'read' && params.query?.trim() && !restore && !target;
      const next = await window.memodockDesktop.relay(params, showPreview ? (result) => {
        if (seq !== version.current || result.project !== project) return;
        setError('');
        setBoard(result);
        setBusy(false);
        setRefining(true);
      } : undefined);
      if (seq !== version.current) return;
      const switched = project !== next.project;
      setError('');
      setBoard(next);
      if (switched || restore) {
        setGoal((next.snapshots.find((s) => s.id === request.snapshot) || next.snapshots[0])?.goal || '');
        const saved = next.entries.filter((m) => !m.retiredBy && next.saved.some((s) => s.stamp === m.stamp));
        pick(next.snapshots.length ? saved : recentContext(next.entries));
        if (saved.length < next.saved.length) onNotify('已排除被替代、已解绑或原文发生变化的记录');
        setDraft(undefined);
        setPrivacy(privacyDefault);
        setChecked([]);
        setEdit(undefined);
        setLooseId('');
        setDirectory('');
        setOtherDirectory(false);
        setPanel('');
        setTab('全部');
        setFilter('');
        setQuery('');
        setLimit(80);
        if (timeline.current) timeline.current.scrollTop = 0;
      } else {
        const current = lastSelected.current;
        const valid = next.entries.filter((m) => current.includes(m.stamp) && !m.retiredBy);
        if (request.type === 'mark' || request.type === 'retire' || request.type === 'review' || request.type === 'confirmRules') {
          setManual(false);
          setDraft(undefined);
        }
        if (valid.length !== current.length) {
          pick(valid);
          setDraft(undefined);
          onNotify('部分已选原文失效，已更新预览');
        }
      }
      if (target) {
        lastFocus.current = target;
        const item = next.entries.find((m) => m.id === target.messageId && m.content === target.content);
        if (next.loose.some((c) => c.id === target.conversationId)) {
          setLooseId(target.conversationId);
          setPanel('links');
        } else if (item && !item.retiredBy) {
          const base = switched || restore ? next.entries.filter((m) => next.saved.some((s) => s.stamp === m.stamp)) : chosen;
          pick([item, ...base.filter((m) => m.id !== item.id)]);
          setPanel('');
          setTab('全部');
          setQuery('');
          setFilter('');
          requestAnimationFrame(() => document.getElementById(`relay-${item.stamp}`)?.scrollIntoView({ block: 'center' }));
        } else onNotify('原文已变化或已被替代，请重新选择', 'error');
      }
      // 写入已提交后再按最新授权与选中项读取，保存操作不等待模型。
      if (request.type !== 'read' && next.embedding && query.trim() && !switched && !restore) {
        setSearchRevision((revision) => revision + 1);
      }
      if (request.type !== 'read' && request.type !== 'embedding') {
        setPanel('');
        setChecked([]);
        setEdit(undefined);
        setLooseId('');
        if (request.type === 'confirmRules') onNotify(`已记住${request.rules.length}条用户要求`, 'success');
        if (request.type === 'save') {
          setTab('全部');
          onNotify('进度已保存在本机，可从进度记录恢复选项与目标', 'success');
        }
      }
    } catch (e) {
      if (seq === version.current) setError(String(e).split('Error: ').pop() || '读取失败');
    } finally {
      if (request.type !== 'read') {
        writing.current = false;
        if (refreshAfterWrite.current) {
          refreshAfterWrite.current = false;
          onRefresh();
        }
      }
      if (seq === version.current) {
        setBusy(false);
        setRefining(false);
      }
    }
  }

  useEffect(() => {
    if (hidden) return;
    const target = focus !== lastFocus.current ? focus : null;
    void load({ type: 'read', focusId: target?.messageId }, !board, target);
    return () => {
      cancelSearch();
    };
  }, [focus, hidden, refreshTick]);

  useEffect(() => {
    if (!board || hidden) return;
    searchTimer.current = window.setTimeout(() => void load({ type: 'read', limit: 80 }), 240);
    setLimit(80);
    if (timeline.current) timeline.current.scrollTop = 0;
    return () => clearTimeout(searchTimer.current);
  }, [query, filter, searchRevision]);

  const jump = (m: RelayEntry) => onJump({
    origin: 'relay', conversationId: m.conversationId, seqStart: m.seq, seqEnd: m.seq,
    messageId: m.id, content: m.content,
  });
  function mark(item: RelayEntry, kind: RelayKind, summary = item.summary) {
    void load({ type: 'mark', ref: refOf(item), kind, summary });
  }
  function switchProject(key: string) {
    if (draft && !window.confirm('切换项目会丢弃手写稿，继续切换？')) return;
    void load({ type: 'read', project: key, query: '', conversationIdFilter: '', limit: 80 }, true);
  }
  function review(ids: string[], approve: boolean, summary?: string) {
    void load({ type: 'review', ids, approve, summary });
  }
  const close = () => {
    setPanel('');
    setChecked([]);
    setEdit(undefined);
    setOtherDirectory(false);
    setDirectory('');
  };
  const openMemory = (item: RelayEntry, proposal?: RelayBoard['proposals'][number]) => {
    const suggestion = suggestions.get(item);
    setEdit({
      stamp: item.stamp, proposal: proposal?.id,
      kind: proposal?.kind || suggestion?.kind || (item.kind === 'note' ? 'fact' : item.kind),
      summary: proposal?.summary || item.summary || suggestion?.summary || scrub(item.content, privacyDefault, project, item.files).value.slice(0, 2000),
    });
    setPanel('edit');
  };
  const toggle = (row: RelayEntry) => {
    setManual(false);
    setDraft(undefined);
    setSelected((prev) => prev.includes(row.stamp) ? prev.filter((s) => s !== row.stamp) : [...prev, row.stamp]);
  };
  const proposals = board?.proposals || [];
  const rules = items.filter((m) => m.role === 'user' && suggestions.get(m)?.kind === 'rule' &&
    !proposals.some((p) => p.stamp === m.stamp)).slice(0, 40);
  const included = rules.filter((m) => includedStamps.includes(m.stamp));
  const reviewable = proposals.filter((p) => entries.some((m) => m.stamp === p.stamp && !m.changedAt) &&
    !proposals.some((other) => other !== p && other.stamp === p.stamp));

  return (
    <section className={`relay${sidebarCollapsed ? ' wide' : ''}`} style={hidden ? { display: 'none' } : undefined}>
      <header className="relay-header">
        {sidebarCollapsed && <button onClick={onExpandSidebar} aria-label="展开侧栏"><PanelLeftOpen size={16} /></button>}
        <FolderClosed size={19} color="var(--accent)" />
        <div className="relay-project">
          <strong>{nameOf(project) || '选择项目'} <ChevronDown size={13} /></strong>
          <small title={project}>{project || '对话按完整工作目录归类'}</small>
          <select aria-label="切换项目" value={project} disabled={busy} onChange={(e) => switchProject(e.target.value)}>
            {board?.projects.map((p) => <option key={p.key} value={p.key}>{p.key} · {p.count}个对话</option>)}
          </select>
        </div>
        <button className="relay-tool" onClick={() => setPanel('links')}><Link2 size={14} />关联对话</button>
        <button className="relay-tool" onClick={() => setPanel('overview')} disabled={!project}><ChartNoAxesColumn size={15} />记忆概览</button>
        <button className="relay-tool" onClick={() => setPanel('history')} disabled={!latest}><History size={15} />进度记录</button>
        <button aria-label="刷新项目" title="刷新项目" disabled={busy} onClick={onRefresh}><RefreshCw size={15} /></button>
      </header>
      {error && <div className="relay-warning" role="alert">{error}<button onClick={() => setError('')}><X size={14} /></button></div>}
      {!project ? (
        <div className="relay-empty">
          <FolderClosed size={34} />
          <h3>{busy ? '正在读取项目' : '从一次对话开始'}</h3>
          <p>同步带工作目录的对话，或手动关联一段网页对话。</p>
          <button className="relay-primary" onClick={() => setPanel('links')}>关联对话</button>
        </div>
      ) : (
        <div className="relay-columns">
          <div className="relay-feed">
            <div className="relay-tools">
              <div className="relay-heading"><h2>项目动态</h2><small>{board?.conversations.length}个对话</small>
                <button className="relay-link" onClick={() => { setIncludedStamps(rules.map((m) => m.stamp)); setPanel('review'); void load({ type: 'read' }); }}>待审核 {proposals.length + rules.length}</button>
              </div>
              <div className="relay-tabs">
                {tabs.map((t) => <button key={t} aria-pressed={tab === t} disabled={t === '上次之后' && !latest}
                  onClick={() => setTab(t)}>{t}</button>)}
              </div>
              <div className="relay-search">
                <Search size={14} />
                <input type="search" placeholder="搜索原文、标签和记忆" value={query} onChange={(e) => { cancelSearch(); setQuery(e.target.value); }} />
                <select aria-label="筛选对话" value={filter} onChange={(e) => { cancelSearch(); setFilter(e.target.value); }}>
                  <option value="">全部来源</option>
                  {board?.conversations.map((c) => <option value={c.id} key={c.id}>{PLATFORM_MAP[c.platform]?.name} · {c.title}</option>)}
                </select>
              </div>
            </div>
            {ranked && board?.embedding && <small className="relay-tip" role="status">{refining
              ? '已完成关键词检索，正在补充本机语义结果…' : board.search?.fallback
              ? '本机模型不可用，已使用关键词检索' : '按相关度排序 · 最多160条候选参与本机语义检索'}</small>}
            {!!board?.invalid && <small className="relay-tip">{board.invalid}条标记的原文已变化或解绑，未用于接力</small>}
            {tab === '上次之后' && latest && <small className="relay-tip">自{time(latest.createdAt)}起新收录或重新标记的内容</small>}
            <div className="relay-list" ref={timeline}>
              {tab === '项目记忆' && <small className="relay-tip">自动建议只在本机显示。确认后才可通过项目记忆工具读取。</small>}
              {items.map((m) => (
                <article id={`relay-${m.stamp}`} key={m.stamp} className={selected.includes(m.stamp) ? 'selected' : ''}>
                  <input type="checkbox" aria-label={`选择${sourceName(m)}第${m.seq + 1}条`} checked={selected.includes(m.stamp)}
                    disabled={!!m.retiredBy || busy || (chosen.length >= 40 && !selected.includes(m.stamp))}
                    onChange={() => toggle(m)} />
                  <div className="relay-row">
                    <div className="relay-source">
                      <PlatformIcon platform={m.source.platform} size={15} /><b>{sourceName(m)}</b>
                      <small>{m.role === 'user' ? '用户' : '助手'}</small>
                      <time>{time(m.createdAt)}</time>
                    </div>
                    <button className="relay-quote" onClick={() => jump(m)} title={m.source.title}>
                      {m.summary || (tab === '项目记忆' && suggestions.get(m)?.summary) || m.content || '查看原文'}
                    </button>
                    <div className="relay-actions">
                      {m.retiredBy ? (
                        <button className="relay-tag retired" title="恢复这条决定" onClick={() => void load({ type: 'retire', ref: refOf(m) })}>
                          已替代 · 恢复
                        </button>
                      ) : (
                        <>
                          <select className={`relay-tag ${m.kind}`} aria-label="标记进度" value={m.kind} disabled={busy}
                            onChange={(e) => mark(m, e.target.value as RelayKind)}>{kinds}</select>
                          <button className="relay-link" onClick={() => openMemory(m)}>{m.summary ? '编辑记忆' : suggestions.get(m) ? `建议 · ${label[suggestions.get(m)!.kind]}` : '记住'}</button>
                        </>
                      )}
                      <button className="relay-origin" onClick={() => jump(m)}>第{m.seq + 1}条 <ArrowUpRight size={12} /></button>
                    </div>
                    {m.kind === 'decision' && !m.retiredBy && entries.some((other) => other !== m && other.kind === 'decision' && !other.retiredBy) && (
                      <select className="relay-replace" aria-label="替代旧决定" value="" onChange={(event) => {
                        const old = entries.find((item) => item.stamp === event.target.value);
                        if (old) void load({ type: 'retire', ref: refOf(old), replacement: refOf(m) });
                      }}>
                        <option value="">用此决定替代…</option>
                        {entries.filter((other) => other !== m && other.kind === 'decision' && !other.retiredBy).map((old) =>
                          <option value={old.stamp} key={old.stamp}>{sourceName(old)} · {short(old.summary || old.content)}</option>)}
                      </select>
                    )}
                    {m.retiredBy && <small>替代项　{short(entries.find((e) => e.stamp === m.retiredBy)?.content || '原文不可用')}</small>}
                  </div>
                </article>
              ))}
              {!items.length && <div className="relay-empty"><p>{refining || (busy && query.trim()) ? '正在检索…' : tab === '项目记忆' ? '点击原文旁的“记住”，保存可供Agent读取的摘要。' : '暂无匹配的记录'}</p></div>}
              {board?.hasMore && limit < 1000 && <button className="relay-more" disabled={busy} onClick={() => {
                setLimit(limit + 80);
                void load({ type: 'read', limit: limit + 80 });
              }}>加载更早的记录</button>}
              {board?.hasMore && limit >= 1000 && <small className="relay-tip">请搜索或按对话筛选更早的消息</small>}
            </div>
            <footer className="relay-pick">
              <span>已选 {chosen.length} 条</span>
              <button onClick={() => pick(recentContext(items))}>最近问答</button>
              <button disabled={!items.length} onClick={() => {
                setDigest(formatDigest(project, items, tab === '全部' ? '项目复盘' : `${tab} · 复盘`));
                setPanel('digest');
              }}>复盘</button>
              <button onClick={() => pick(items)}>选中当前列表</button>
              <button onClick={() => pick([])}>清空</button>
            </footer>
          </div>
          <div className="relay-compose">
            <div className="relay-heading">
              <h2>交接稿</h2>
              <small>{manual ? '手写版' : '根据已选原文生成'}</small>
              <button className="relay-link" disabled={!chosen.length} onClick={() => {
                if (draft === undefined) setDraft(preview.value);
                setManual(!manual);
              }}>
                <PencilLine size={13} />{manual ? '自动版' : draft === undefined ? '编辑' : '手写版'}
              </button>
            </div>
            <input className="relay-goal" aria-label="交接目标" placeholder="希望接手的AI继续做什么？" maxLength={1000}
              disabled={manual} value={goal} onChange={(e) => setGoal(e.target.value)} />
            {manual ? (
              <div className="relay-manual">
                <textarea aria-label="手写稿" value={draft} onChange={(e) => setDraft(e.target.value)} />
                <small>下方为实际复制的文本。更换原文、标记或隐私选项会清空手写稿。</small>
              </div>
            ) : null}
            <div className="relay-preview" tabIndex={0} aria-label="复制预览">
              {!chosen.length ? '从左侧选取进展，或在对话中点击“加入接力”。' : manual ? preview.value :
                preview.lines.map((line, index) => {
                  const origin = preview.origins.get(index);
                  const heading = preview.headings.get(index);
                  const type = heading ? `heading ${heading}` : index === 0 ? 'title' : index === 1 ? 'hint' : '';
                  return (
                    <React.Fragment key={index}>
                      {index > 0 && '\n'}
                      {origin ? (
                        <button className="relay-cite" onClick={() => jump(origin)} title="定位到这条原文">{line}</button>
                      ) : <span className={type}>{line}</span>}
                    </React.Fragment>
                  );
                })}
            </div>
            <div className="relay-privacy">
              <div><ShieldCheck size={15} /><b>复制时包含</b>
                <button className="relay-link" onClick={() => setPanel('privacy')}>逐条检查</button>
                <small>{preview.counts.secrets ? `已遮盖${preview.counts.secrets}处疑似凭据` : '请复核敏感信息'}</small>
              </div>
              <div>
                {(Object.keys(privacy) as (keyof typeof privacy)[]).map((k) => (
                  <label key={k}>
                    <input type="checkbox" checked={privacy[k]} disabled={manual}
                      onChange={() => { setDraft(undefined); setPrivacy({ ...privacy, [k]: !privacy[k] }); }} />
                    {privacyLabels[k]}{k !== 'sources' && !!preview.counts[k] && <small>{preview.counts[k]}</small>}
                  </label>
                ))}
              </div>
            </div>
            <footer className="relay-footer">
              <small>{chosen.length ? preview.value.length : 0}字{preview.counts.truncated > 0 && ` · ${preview.counts.truncated}条节选`}</small>
              <button className="relay-tool" disabled={busy || !chosen.length || manual}
                title="保存选中原文和目标，作为下次查看变化的起点"
                onClick={() => void load({ type: 'save', goal, refs: chosen.map(refOf) })}>
                <Check size={15} />记录进度
              </button>
              <button className="relay-primary" disabled={busy || !chosen.length || !preview.value.trim()} onClick={async () => {
                const ok = await copyToClipboard(preview.value);
                onNotify(ok ? '交接稿已复制，可粘贴到接手的AI中' : '复制失败，请从预览中选择文本', ok ? 'success' : 'error');
              }}><Copy size={15} />复制交接稿</button>
            </footer>
          </div>
        </div>
      )}

      {panel === 'overview' && board && <MemoryOverview board={board} onJump={jump} onClose={close} busy={busy} error={error}
        onEmbedding={(enabled) => void load({ type: 'embedding', enabled })} />}
      {panel && panel !== 'overview' && board && (
        <div className="relay-shade" onMouseDown={(e) => { if (e.target === e.currentTarget) close(); }}>
          <section className="relay-panel" role="dialog" aria-modal="true" onKeyDown={(e) => { if (e.key === 'Escape') close(); }}>
            <div className="relay-heading">
              <h2>{{ digest: '项目复盘', privacy: '交接前检查', links: '关联项目对话', history: '进度记录', edit: '项目记忆', review: '待审核记忆' }[panel]}</h2>
              <button aria-label="关闭" onClick={close}><X size={16} /></button>
            </div>
            {error && <p className="relay-warning">{error}</p>}
            {panel === 'digest' && (
              <>
                <small>按当前筛选的{items.length}条记录整理，省略无明确线索的发言{board.hasMore && '。还有原文未加载'}。</small>
                <div className="relay-preview">{digest}</div>
                <button className="relay-primary" onClick={async () => {
                  const copied = await copyToClipboard(digest);
                  onNotify(copied ? '复盘已复制' : '复制失败', copied ? 'success' : 'error');
                }}>复制复盘</button>
              </>
            )}
            {panel === 'privacy' && (
              <>
                <small>逐条检查原文。默认隐藏识别出的目录、链接、附件名和单独存储的思考过程。规则可能遗漏，请复核最终文本。</small>
                {chosen.map((m) => {
                  const { counts } = composeRelay(project, '', [m], privacy);
                  const types = [
                    counts.paths > (privacy.paths ? 0 : 1) && '目录', counts.links && '链接',
                    counts.files && '附件名', counts.thinking && '思考过程', counts.secrets && '疑似凭据已遮盖',
                    counts.truncated && '正文节选',
                  ].filter(Boolean);
                  return (
                    <div className="relay-line" key={m.stamp}>
                      <span>{sourceName(m)} · 第{m.seq + 1}条　{types.join('、') || '未识别到敏感信息'}</span>
                      <button onClick={() => jump(m)}>查看原文</button>
                      <button onClick={() => toggle(m)}>移除</button>
                    </div>
                  );
                })}
                <small>交接目标和手写稿也会检查常见凭据、目录与外链。复制不会自动发送给任何Agent。</small>
              </>
            )}
            {panel === 'links' && (
              <>
                <p>仅可关联没有工作目录的对话。解绑后原文仍保留在全部对话中。</p>
                {project && (
                  <div className="relay-line">
                    <span>{project}</span>
                    <button onClick={() => setOtherDirectory(!otherDirectory)}>{otherDirectory ? '使用当前项目' : '其他目录'}</button>
                  </div>
                )}
                {(!project || otherDirectory) && (
                  <input placeholder="输入绝对项目目录，如 /Users/me/work/project" value={directory} onChange={(e) => setDirectory(e.target.value)} />
                )}
                <select aria-label="选择未关联的对话" value={looseId} onChange={(e) => setLooseId(e.target.value)}>
                  <option value="">{board.loose.length ? '选择未关联的对话' : '没有未关联的对话'}</option>
                  {board.loose.map((c) => <option key={c.id} value={c.id}>{PLATFORM_MAP[c.platform]?.name} · {c.title}</option>)}
                </select>
                <button className="relay-primary" disabled={!looseId || busy || !((otherDirectory || !project) ? directory : project)} onClick={() =>
                  void load({ type: 'attach', conversationId: looseId, project: otherDirectory || !project ? directory : project },
                    false, focus?.conversationId === looseId ? focus : undefined)}>关联到此项目</button>
                {!otherDirectory && board.conversations.filter((c) => c.manual).map((c) => (
                  <div className="relay-line" key={c.id}>
                    <span>{PLATFORM_MAP[c.platform]?.name} · {c.title}</span>
                    <button disabled={busy} onClick={() => void load({ type: 'detach', conversationId: c.id })}>解绑</button>
                  </div>
                ))}
              </>
            )}
            {panel === 'history' && (
              <>
                <p>恢复原文选择和目标，保留当前标记，跳过已失效内容。手写稿不会存入进度记录。</p>
                {board.snapshots.map((s) => (
                  <div className="relay-line" key={s.id}>
                    <span>{time(s.createdAt)} · {s.count}条　{s.goal || '未填写目标'}</span>
                    <button disabled={busy} onClick={() => void load({ type: 'read', snapshot: s.id, query: '', conversationIdFilter: '' }, true)}>恢复</button>
                  </div>
                ))}
              </>
            )}
            {panel === 'review' && (
              <>
                <p>只有确认的摘要才会供其他Agent读取。请先核对原文，去除敏感信息。</p>
                {!!rules.length && (
                  <>
                    <div className="relay-heading">
                      <h3>当前列表中的用户要求</h3>
                      <button className="relay-link" disabled={busy} onClick={() =>
                        setIncludedStamps(included.length ? [] : rules.map((m) => m.stamp))}>{included.length ? '取消全选' : '全选'}</button>
                    </div>
                    {rules.map((m) => (
                      <label className="relay-line" key={m.stamp}>
                        <input type="checkbox" aria-label="记住用户要求" disabled={busy} checked={includedStamps.includes(m.stamp)}
                          onChange={(e) => setIncludedStamps(e.target.checked ? [...includedStamps, m.stamp] : includedStamps.filter((s) => s !== m.stamp))} />
                        <span>{suggestions.get(m)!.summary}
                          <button type="button" onClick={() => jump(m)}>{sourceName(m)} · 第{m.seq + 1}条 ↗</button>
                        </span>
                        <button type="button" onClick={() => openMemory(m)}>编辑</button>
                      </label>
                    ))}
                    <button className="relay-primary" disabled={busy || !included.length} onClick={() =>
                      void load({ type: 'confirmRules', rules: included.map((m) => ({
                        ...refOf(m), summary: suggestions.get(m)!.summary,
                      })) })}>记住这{included.length}条要求</button>
                  </>
                )}
                {!!proposals.length && (
                  <div className="relay-heading">
                    <h3>Agent提交的候选</h3>
                    <button className="relay-link" disabled={busy || !reviewable.length}
                      onClick={() => setChecked(reviewable.map((p) => p.id))}>选中无冲突项</button>
                  </div>
                )}
                {!proposals.length && !rules.length && <small>目前没有待审核建议</small>}
                {!!checked.length && (
                  <div className="relay-line">
                    <span>已选{checked.length}条</span>
                    <button disabled={busy} onClick={() => review(checked, false)}>忽略所选</button>
                    <button disabled={busy} onClick={() => review(checked, true)}>确认所选</button>
                  </div>
                )}
                {proposals.map((p) => {
                  const m = entries.find((e) => e.stamp === p.stamp);
                  return (
                    <div key={p.id} className="relay-line">
                      <input type="checkbox" aria-label="选择候选" checked={checked.includes(p.id)}
                        onChange={() => setChecked(checked.includes(p.id) ? checked.filter((id) => id !== p.id) : [...checked, p.id])} />
                      <span>{label[p.kind]} · {p.summary}
                        {m ? <button onClick={() => jump(m)}>{sourceName(m)} · 第{m.seq + 1}条 ↗</button> : <small>原文已变化</small>}
                      </span>
                      <button disabled={busy} onClick={() => review([p.id], false)}>忽略</button>
                      <button disabled={!m || !!m.changedAt || busy} onClick={() => m && openMemory(m, p)}>核对</button>
                    </div>
                  );
                })}
              </>
            )}
            {panel === 'edit' && edit && editing && (
              <>
                <button className="relay-link" onClick={() => jump(editing)}>{sourceName(editing)} · 第{editing.seq + 1}条 <ArrowUpRight size={14} /></button>
                <div className="relay-original">{editing.content}</div>
                <select aria-label="记忆类型" disabled={!!edit.proposal} value={edit.kind}
                  onChange={(e) => setEdit({ ...edit, kind: e.target.value as RelayKind })}>{kinds}</select>
                <textarea aria-label="记忆摘要" value={edit.summary} maxLength={2000} onChange={(e) => setEdit({ ...edit, summary: e.target.value })} />
                <small>确认后，已接入的Agent可读取这段摘要和出处。请先移除敏感信息。</small>
                <div className="relay-line">
                  {editing.summary && <button onClick={() => mark(editing, editing.kind, '')}>忘记摘要</button>}
                  <button className="relay-primary" disabled={busy || !edit.summary.trim()} onClick={() =>
                    edit.proposal ? review([edit.proposal], true, edit.summary) : mark(editing, edit.kind, edit.summary)}>
                    确认记忆
                  </button>
                </div>
              </>
            )}
          </section>
        </div>
      )}
    </section>
  );
}
