import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowLeft,
  BookOpen,
  Brain,
  Check,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Copy,
  Download,
  ExternalLink,
  Ellipsis,
  ListTree,
  MessagesSquare,
  FileText,
  Folder,
  FolderOpen,
  Pencil,
  Plus,
  Search,
  SlidersHorizontal,
  Sparkles,
  Star,
  Trash2,
  X,
} from 'lucide-react';
import {
  copyToClipboard,
  fetchConversationMarkdown,
  fetchConversationMatches,
  openSafeExternal,
} from '../api';
import { PLATFORM_MAP, type AttachmentRecord, type ConversationDetail, type MessageRecord } from '../types';
import { evidenceLabel, resolveEvidence, type EvidenceTarget } from '../evidence';
import '../styles/evidence.css';
import {
  buildConversationMarkdownFallback,
  formatBytes,
  formatFullTime,
} from '../utils/format';
import { highlightSafeHtml, renderMarkdownSafe } from '../utils/markdown';
import { AttachmentImage } from './AttachmentImage';
import { PlatformIcon } from './PlatformIcon';

interface ConversationReaderProps {
  conversation: ConversationDetail | null;
  evidence?: EvidenceTarget | null;
  desktopTarget?: { messageId?: string } | null;
  desktopReading?: { active: boolean; onChange: (active: boolean) => void };
  onBackToEvidence?: () => void;
  onAddToRelay?: (conversation: ConversationDetail, message: MessageRecord) => void;
  loading: boolean;
  filtered: boolean;
  error: boolean;
  listError: boolean;
  onRetry: () => void;
  onNavigate: (view: 'conversations' | 'agents' | 'import') => void;
  onClearSearch: () => void;
  searchQuery: string;
  onToggleStar: (id: string) => void;
  onRenameConversation: (id: string, title: string) => Promise<void>;
  onUpdateTags: (id: string, tags: string[]) => Promise<void>;
  onOpenContinuation: () => void;
  onExportMarkdown: (conv: ConversationDetail) => void;
  onDelete: (id: string) => Promise<void>;
  onOpenLightbox: (att: AttachmentRecord, convTitle: string, convId: string) => void;
  onNotify: (msg: string, type?: 'info' | 'success' | 'error') => void;
}

const MarkdownContent: React.FC<{
  content: string;
  highlightTerms?: string[];
  onNotify: ConversationReaderProps['onNotify'];
}> = React.memo(({ content, highlightTerms = [], onNotify }) => {
  const baseHtml = useMemo(() => renderMarkdownSafe(content), [content]);
  const html = useMemo(
    () => (highlightTerms.length > 0 ? highlightSafeHtml(baseHtml, highlightTerms) : baseHtml),
    [baseHtml, highlightTerms]
  );

  const handleClick = async (e: React.MouseEvent<HTMLDivElement>) => {
    const target = e.target as HTMLElement | null;
    if (!target) return;

    const copyBtn = target.closest('[data-copy-code="1"]') as HTMLButtonElement | null;
    if (copyBtn) {
      e.preventDefault();
      const block = copyBtn.closest('.md-code-block');
      const codeEl = block?.querySelector('pre code');
      const text = codeEl?.textContent || '';
      if (text) {
        if (!(await copyToClipboard(text))) {
          onNotify('复制代码失败', 'error');
          return;
        }
        copyBtn.classList.add('copied');
        copyBtn.textContent = '✓ 已复制';
        onNotify('代码已复制到剪贴板', 'success');
        setTimeout(() => {
          copyBtn.classList.remove('copied');
          copyBtn.textContent = '复制代码';
        }, 1600);
      }
      return;
    }

    const link = target.closest('a[href]') as HTMLAnchorElement | null;
    if (link) {
      const href = link.getAttribute('href') || '';
      if (/^https?:\/\//i.test(href)) {
        e.preventDefault();
        await openSafeExternal(href);
      }
    }
  };

  return (
    <div
      className="md-body"
      onClick={(e) => void handleClick(e)}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
});

export const ConversationReader: React.FC<ConversationReaderProps> = ({
  conversation,
  evidence,
  desktopTarget,
  desktopReading,
  onBackToEvidence,
  onAddToRelay,
  loading,
  filtered,
  error,
  listError,
  onRetry,
  onNavigate,
  onClearSearch,
  searchQuery: listQuery,
  onToggleStar,
  onRenameConversation,
  onUpdateTags,
  onOpenContinuation,
  onExportMarkdown,
  onDelete,
  onOpenLightbox,
  onNotify,
}) => {
  const [localReading, setLocalReading] = useState(false);
  const reading = desktopReading?.active ?? localReading;
  const setReading = desktopReading?.onChange ?? setLocalReading;
  const embedded = Boolean(desktopReading);
  const [findQuery, setFindQuery] = useState<string | null>(null);
  const findRef = useRef<HTMLInputElement>(null);
  const inheritedQuery = evidence ? '' : listQuery;
  const searchQuery = findQuery ?? inheritedQuery;
  const [showTitle, setShowTitle] = useState(false);
  const [addingTag, setAddingTag] = useState(false);
  const [newTag, setNewTag] = useState('');
  const [editingTitle, setEditingTitle] = useState(false);
  const [titleDraft, setTitleDraft] = useState('');
  const [savingTitle, setSavingTitle] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [copiedMsgId, setCopiedMsgId] = useState<string | null>(null);
  const [copiedFullMd, setCopiedFullMd] = useState(false);
  const [openThinkingIds, setOpenThinkingIds] = useState<Set<string>>(new Set());
  const [matches, setMatches] = useState<{ id: string; query: string; seqs: Set<number> } | null>(null);
  const [activeHitIndex, setActiveHitIndex] = useState(0);
  const [dismissedTarget, setDismissedTarget] = useState<typeof desktopTarget>(null);
  const desktopMessageId = desktopTarget !== dismissedTarget ? desktopTarget?.messageId : undefined;

  const readerScrollRef = useRef<HTMLDivElement | null>(null);
  const msgRefs = useRef<Map<string, HTMLElement>>(new Map());
  const [rendered, setRendered] = useState<Set<string>>(() => new Set());
  const deferMessages = (conversation?.messages.length || 0) > 48 && typeof IntersectionObserver !== 'undefined';

  // 屏幕外的长对话先保留原文和锚点，接近阅读区再加载富文本、附件和操作栏。
  useEffect(() => {
    if (!deferMessages || loading || !conversation) return;
    const observer = new IntersectionObserver((entries) => {
      const incoming = entries.filter((entry) => entry.isIntersecting);
      if (!incoming.length) return;
      for (const { target } of incoming) observer.unobserve(target);
      setRendered((prev) => {
        const next = new Set(prev);
        for (const { target } of incoming) next.add((target as HTMLElement).dataset.messageId!);
        return next;
      });
    }, { root: readerScrollRef.current, rootMargin: '900px 0px' });
    for (const el of msgRefs.current.values()) observer.observe(el);
    return () => observer.disconnect();
  }, [conversation, loading, deferMessages]);

  useEffect(() => {
    setRendered(new Set());
  }, [conversation?.id]);
  const lastScrolledKeyRef = useRef<string>('');

  useEffect(() => {
    readerScrollRef.current?.scrollTo(0, 0);
    setShowTitle(false);
    setFindQuery(null);
    setAddingTag(false);
    setNewTag('');
    setCopiedFullMd(false);
    setCopiedMsgId(null);
    setEditingTitle(false);
    setTitleDraft(conversation?.title || '');
    setConfirmDelete(false);
    setOpenThinkingIds(new Set(desktopTarget?.messageId ? [desktopTarget.messageId] : []));
    setActiveHitIndex(0);
    lastScrolledKeyRef.current = '';
  }, [conversation?.id, evidence, desktopTarget]);

  const openFind = useCallback(() => {
    setDismissedTarget(desktopTarget);
    setFindQuery((current) => current ?? inheritedQuery);
    requestAnimationFrame(() => findRef.current?.select());
  }, [inheritedQuery, desktopTarget]);

  useEffect(() => {
    if (!reading) return;
    const handleReadingKey = (e: KeyboardEvent) => {
      if (e.isComposing || e.defaultPrevented) return;
      if (document.querySelector(':popover-open, .modal-backdrop, .cmd-backdrop, .lightbox-backdrop')) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        openFind();
      } else if (e.key === 'Escape') {
        if (findQuery !== null) setFindQuery(null);
        else if (!embedded && !(e.target instanceof HTMLInputElement)) setReading(false);
      }
    };
    window.addEventListener('keydown', handleReadingKey);
    return () => window.removeEventListener('keydown', handleReadingKey);
  }, [reading, openFind, findQuery, embedded, setReading]);

  useEffect(() => {
    if (!editingTitle && conversation?.title) {
      setTitleDraft(conversation.title);
    }
  }, [conversation?.title, editingTitle]);

  useEffect(() => {
    if (!conversation?.id || !searchQuery.trim()) {
      setMatches(null);
      setActiveHitIndex(0);
      lastScrolledKeyRef.current = '';
      return;
    }
    let active = true;
    setActiveHitIndex(0);
    lastScrolledKeyRef.current = '';
    if (findQuery !== null) {
      setMatches(null);
      return;
    }
    void fetchConversationMatches(conversation.id, searchQuery).then((seqs) => {
      if (active) setMatches({ id: conversation.id, query: searchQuery, seqs: new Set(seqs) });
    });
    return () => {
      active = false;
    };
  }, [conversation?.id, searchQuery, findQuery]);

  const trimmedQuery = searchQuery.trim();
  const normalizedTerms = useMemo(
    () =>
      trimmedQuery
        .toLowerCase()
        .split(/\s+/)
        .filter((t) => t.length > 0),
    [trimmedQuery]
  );

  const hitMessages = useMemo(() => {
    if (!conversation || normalizedTerms.length === 0) return [];
    const matchedSeqs = matches?.id === conversation.id && matches.query === searchQuery ? matches.seqs : null;
    return conversation.messages.filter((msg) => {
      if (matchedSeqs?.has(msg.seq)) return true;
      const lowerContent = msg.content.toLowerCase();
      const lowerThinking = (msg.thinking || '').toLowerCase();
      return normalizedTerms.some(
        (term) => lowerContent.includes(term) || lowerThinking.includes(term) ||
          msg.attachments.some((att) => att.filename.toLowerCase().includes(term))
      );
    });
  }, [conversation, matches, searchQuery, normalizedTerms]);

  const hitMessageIdSet = useMemo(() => new Set(hitMessages.map((m) => m.id)), [hitMessages]);
  const focusedIndex = desktopMessageId ? hitMessages.findIndex((msg) => msg.id === desktopMessageId) : -1;
  const clampedHitIndex = focusedIndex >= 0 ? focusedIndex : Math.max(0, Math.min(activeHitIndex, hitMessages.length - 1));
  const activeHitMessageId = hitMessages[clampedHitIndex]?.id ?? null;

  const scrollToMessage = useCallback((msgId: string, fromEvidence = false) => {
    const el = msgRefs.current.get(msgId);
    if (!el) return;
    if (fromEvidence) {
      el.scrollIntoView({ behavior: 'instant', block: 'start' });
      return;
    }
    const firstMark = el.querySelector('mark.md-search-hit');
    if (firstMark && typeof firstMark.scrollIntoView === 'function') {
      firstMark.scrollIntoView({ behavior: 'smooth', block: 'center' });
    } else {
      el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  }, []);

  const range = useMemo(
    () => evidence && conversation && !loading && !error ? resolveEvidence(conversation, evidence) : null,
    [evidence, conversation, loading, error]
  );
  const firstId = range?.firstId || (conversation && !loading && !error ? desktopMessageId : undefined);

  useEffect(() => {
    if (!firstId) return;
    if (!msgRefs.current.has(firstId)) {
      onNotify('目标消息已变更，请重新选择', 'error');
      return;
    }
    const frame = requestAnimationFrame(() => scrollToMessage(firstId, true));
    return () => cancelAnimationFrame(frame);
  }, [evidence, desktopTarget, firstId, scrollToMessage, onNotify]);

  // Auto-scroll to first search hit when searchQuery or conversation changes
  useEffect(() => {
    const target = hitMessages[clampedHitIndex];
    // 主窗口指定的附件或思考优先于搜索首条命中，主动切换命中后恢复自动定位。
    if (!conversation || desktopMessageId || !trimmedQuery || !target) return;
    const scrollKey = `${conversation.id}::${trimmedQuery}::${target.id}`;
    if (lastScrolledKeyRef.current === scrollKey) return;
    // If match only exists inside thinking, auto-expand it so the user sees it immediately
    const content = target.content.toLowerCase();
    const thinking = target.thinking?.toLowerCase();
    if (thinking && !normalizedTerms.some((term) => content.includes(term)) &&
      normalizedTerms.some((term) => thinking.includes(term))) {
      setOpenThinkingIds((prev) => new Set(prev).add(target.id));
    }
    const raf = requestAnimationFrame(() => {
      lastScrolledKeyRef.current = scrollKey;
      scrollToMessage(target.id);
    });
    return () => cancelAnimationFrame(raf);
  }, [conversation, desktopMessageId, trimmedQuery, hitMessages, clampedHitIndex, normalizedTerms, scrollToMessage]);

  const handleJumpHit = (delta: -1 | 1) => {
    if (hitMessages.length === 0) return;
    setDismissedTarget(desktopTarget);
    setActiveHitIndex((clampedHitIndex + delta + hitMessages.length) % hitMessages.length);
  };

  const questions = useMemo(
    () => conversation?.messages.filter((message) => message.role === 'user') || [],
    [conversation?.messages]
  );

  const listButton = embedded && reading && (
    <button
      type="button"
      className="btn reader-list-trigger"
      title="显示对话列表、筛选和批量操作"
      onClick={() => { setFindQuery(null); setReading(false); }}
    >
      <SlidersHorizontal size={15} />
      列表与筛选
    </button>
  );

  const evidenceBar = evidence && (
    <div className="search-hit-bar evidence-bar" role="region" aria-label="原文定位">
      <button type="button" className="btn btn-sm btn-ghost" onClick={onBackToEvidence}>
        <ArrowLeft size={13} />
        {evidence.origin === 'relay' ? '返回项目接力' : '返回 MCP'}
      </button>
      {range ? (
        <button
          type="button"
          className="btn btn-sm btn-ghost"
          onClick={() => scrollToMessage(range.firstId, true)}
        >
          {evidenceLabel(range.seqStart, range.seqEnd)} · 重新定位
        </button>
      ) : !loading && (
        <span role="status">{error ? '原文暂时无法加载' : '原文已更新或缺少定位信息，未自动定位'}</span>
      )}
    </div>
  );

  if (!conversation && !loading) {
    return (
      <main className="reader-pane">
        <div className="reader-topbar drag-region">{listButton}</div>
        {evidenceBar}
        <div className="empty-state">
          <div className="empty-icon-ring"><MessagesSquare size={26} /></div>
          {error || listError ? (
            <>
              <h2 className="empty-title">{listError ? '未能读取对话列表' : '无法载入这段对话'}</h2>
              <button type="button" className="btn" onClick={onRetry}>重新加载</button>
            </>
          ) : filtered ? (
            <>
              <h2 className="empty-title">当前范围内没有对话</h2>
              <p className="empty-desc">可以调整左侧筛选条件，或回到完整列表。</p>
              <button type="button" className="btn" onClick={() => onNavigate('conversations')}>查看全部对话</button>
            </>
          ) : (
            <>
              <h2 className="empty-title">把对话收进MemoDock</h2>
              <p className="empty-desc">同步本机的AI工具，或导入已有的聊天记录。<br />对话保存在这台Mac上。</p>
              <div className="empty-actions">
                <button type="button" className="btn btn-primary" onClick={() => onNavigate('agents')}>设置同步</button>
                <button type="button" className="btn" onClick={() => onNavigate('import')}>导入对话</button>
              </div>
            </>
          )}
        </div>
      </main>
    );
  }

  if (loading || !conversation) {
    return (
      <main className="reader-pane">
        <div className="reader-topbar drag-region">{listButton}</div>
        {evidenceBar}
        <div className="empty-state">
          <div style={{ fontSize: 13 }}>正在载入对话详情…</div>
        </div>
      </main>
    );
  }

  const meta = PLATFORM_MAP[conversation.platform] || PLATFORM_MAP.custom;
  const updatedAt = formatFullTime(conversation.updatedAt);
  const hasWebUrl = /^https?:\/\//i.test(conversation.url || '');

  const startEditTitle = () => {
    readerScrollRef.current?.scrollTo(0, 0);
    setTitleDraft(conversation.title);
    setEditingTitle(true);
  };

  const handleSaveTitle = async () => {
    if (savingTitle) return;
    const clean = titleDraft.trim();
    if (!clean || clean === conversation.title) {
      setEditingTitle(false);
      setTitleDraft(conversation.title);
      return;
    }
    setSavingTitle(true);
    try {
      await onRenameConversation(conversation.id, clean);
      setEditingTitle(false);
    } catch {
      // keep editing open on error
    } finally {
      setSavingTitle(false);
    }
  };

  const handleCopyFullMarkdown = async () => {
    let md: string;
    try {
      md = await fetchConversationMarkdown(conversation.id);
    } catch {
      md = buildConversationMarkdownFallback(conversation);
    }
    if (!(await copyToClipboard(md))) {
      onNotify('复制全文失败', 'error');
      return;
    }
    setCopiedFullMd(true);
    onNotify('已复制全文Markdown到剪贴板', 'success');
    setTimeout(() => setCopiedFullMd(false), 1600);
  };

  const handleAddTag = async () => {
    const clean = newTag.trim();
    if (!clean) {
      setAddingTag(false);
      return;
    }
    if (!conversation.tags.includes(clean)) {
      await onUpdateTags(conversation.id, [...conversation.tags, clean]);
    }
    setNewTag('');
    setAddingTag(false);
  };

  const handleRemoveTag = async (tagToRemove: string) => {
    await onUpdateTags(
      conversation.id,
      conversation.tags.filter((t) => t !== tagToRemove)
    );
  };

  const handleCopyMessage = async (msgId: string, content: string) => {
    if (!(await copyToClipboard(content))) {
      onNotify('复制消息失败', 'error');
      return;
    }
    setCopiedMsgId(msgId);
    onNotify('已复制本条消息内容', 'success');
    setTimeout(() => {
      setCopiedMsgId((prev) => (prev === msgId ? null : prev));
    }, 1500);
  };

  const toggleThinking = (msgId: string) => {
    setOpenThinkingIds((prev) => {
      const next = new Set(prev);
      if (next.has(msgId)) next.delete(msgId);
      else next.add(msgId);
      return next;
    });
  };

  return (
    <main className={`reader-pane${reading ? ' reading' : ''}`} aria-label="对话阅读区">
      <div className="reader-topbar drag-region">
        <div className="reader-topbar-left">
          {listButton}
          {questions.length > 0 && (
            <>
              <button type="button" className="btn btn-ghost outline-trigger" popoverTarget="question-outline" title="按提问跳转">
                <ListTree size={16} />
                <span>对话目录</span>
                <ChevronDown size={12} />
              </button>
              <div id="question-outline" popover="auto" className="popover-panel question-outline" key={conversation.id}>
                <div className="menu-caption">提问 · {questions.length}</div>
                {questions.map((question, index) => (
                  <button
                    type="button"
                    key={question.id}
                    popoverTarget="question-outline"
                    popoverTargetAction="hide"
                    onClick={() => msgRefs.current.get(question.id)?.scrollIntoView({ block: 'start' })}
                  >
                    <span>{index + 1}</span>
                    <span>{question.content.trim().slice(0, 140) || question.attachments[0]?.filename || '未命名提问'}</span>
                  </button>
                ))}
              </div>
            </>
          )}
          {showTitle ? (
            <button
              type="button"
              className="reader-title-inline"
              title="回到对话开头"
              onClick={() => readerScrollRef.current?.scrollTo(0, 0)}
            >
              {conversation.title}
            </button>
          ) : (
            <span className="reader-title-inline">{conversation.messages.length}条消息</span>
          )}
        </div>

        <div className="reader-topbar-actions">
          {reading && (
            <button type="button" className="icon-btn" title="查找当前对话 (⌘F)" onClick={openFind}>
              <Search size={16} />
            </button>
          )}
          {!listButton && <button
            type="button"
            className={`icon-btn${reading ? ' active' : ''}`}
            title={reading ? '退出专注阅读 (Esc)' : '专注阅读'}
            aria-pressed={reading}
            onClick={() => {
              setFindQuery(null);
              setReading(!reading);
            }}
          >
            <BookOpen size={17} />
          </button>}
          <button
            type="button"
            className="icon-btn"
            title={conversation.starred ? '取消星标' : '添加星标'}
            style={conversation.starred ? { color: 'var(--star)' } : undefined}
            onClick={() => onToggleStar(conversation.id)}
          >
            <Star size={17} fill={conversation.starred ? 'currentColor' : 'none'} />
          </button>
          <button
            type="button"
            className={`icon-btn ${copiedFullMd ? 'btn-copied' : ''}`}
            title="复制全文Markdown"
            onClick={() => void handleCopyFullMarkdown()}
          >
            {copiedFullMd ? <Check size={17} /> : <Copy size={16} />}
          </button>
          <button type="button" className="icon-btn" title="更多操作" popoverTarget="reader-more">
            <Ellipsis size={19} />
          </button>
          <div
            key={conversation.id}
            id="reader-more"
            popover="auto"
            className="popover-panel reader-more"
            onToggle={(e) => {
              if (e.currentTarget.matches(':not(:popover-open)')) setConfirmDelete(false);
            }}
          >
            <button type="button" popoverTarget="reader-more" popoverTargetAction="hide" onClick={startEditTitle}>
              <Pencil size={14} /> 重命名
            </button>
            <button type="button" popoverTarget="reader-more" popoverTargetAction="hide" onClick={() => onExportMarkdown(conversation)}>
              <Download size={14} /> 导出Markdown
            </button>
            {hasWebUrl && (
              <button type="button" popoverTarget="reader-more" popoverTargetAction="hide" onClick={() => void openSafeExternal(conversation.url)}>
                <ExternalLink size={14} /> 打开原网页对话
              </button>
            )}
            {conversation.workspaceCwd && (
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                <button
                  type="button"
                  className="chip chip-clickable"
                  title="点击复制工作目录路径"
                  onClick={async () => {
                    if (!(await copyToClipboard(conversation.workspaceCwd))) {
                      onNotify('复制工作目录失败', 'error');
                      return;
                    }
                    onNotify('已复制工作目录路径', 'success');
                  }}
                >
                  <Folder size={12} />
                  <span className="chip-mono">{conversation.workspaceCwd}</span>
                </button>
                {window.memodockDesktop && (
                  <button
                    type="button"
                    className="icon-btn"
                    style={{ width: 23, height: 23 }}
                    title="在访达中打开工作目录"
                    onClick={() => void window.memodockDesktop?.openPath(conversation.workspaceCwd)}
                  >
                    <FolderOpen size={12} />
                  </button>
                )}
              </span>
            )}
            <hr />
            {confirmDelete ? (
              <div className="confirm-delete">
                <button type="button" className="btn btn-sm btn-danger" onClick={() => void onDelete(conversation.id)}>
                  确认删除
                </button>
                <button type="button" className="btn btn-sm btn-ghost" onClick={() => setConfirmDelete(false)}>取消</button>
              </div>
            ) : (
              <button type="button" className="delete-action" onClick={() => setConfirmDelete(true)}>
                <Trash2 size={14} /> 删除此对话
              </button>
            )}
          </div>
          <button type="button" className="btn btn-primary continue-btn" onClick={onOpenContinuation}>
            <Sparkles size={14} />
            <span>跨AI续聊</span>
          </button>
        </div>
      </div>

      {evidenceBar}

      {(error || listError) && (
        <button type="button" className="btn btn-ghost" onClick={onRetry}>
          {listError ? '列表未更新，已保留上次打开的对话。点击重试' : '更新失败，点击重新加载这段对话'}
        </button>
      )}

      {(trimmedQuery || findQuery !== null) && (
        <div className="search-hit-bar" role="region" aria-label="搜索命中导航">
          <div className="search-hit-bar-left">
            <Search size={13} style={{ color: 'var(--accent)' }} />
            {findQuery !== null ? (
              <input
                ref={findRef}
                className="reader-find-input"
                autoFocus
                placeholder="查找当前对话"
                value={findQuery}
                onChange={(e) => setFindQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing) handleJumpHit(e.shiftKey ? -1 : 1);
                }}
              />
            ) : (
              <span className="search-hit-query">“{trimmedQuery}”</span>
            )}
            {trimmedQuery && (
              <span className="search-hit-counter">
                {hitMessages.length > 0
                  ? `命中 ${clampedHitIndex + 1} / ${hitMessages.length}`
                  : normalizedTerms.some((t) => conversation.title.toLowerCase().includes(t)) ? '标题匹配' : '正文无匹配'}
              </span>
            )}
          </div>
          <div className="search-hit-bar-actions">
            <button
              type="button"
              className="icon-btn"
              title="上一个匹配"
              disabled={hitMessages.length <= 1}
              onClick={() => handleJumpHit(-1)}
            >
              <ChevronUp size={16} />
            </button>
            <button
              type="button"
              className="icon-btn"
              title="下一个匹配"
              disabled={hitMessages.length <= 1}
              onClick={() => handleJumpHit(1)}
            >
              <ChevronDown size={16} />
            </button>
            <button
              type="button"
              className="icon-btn"
              title="结束搜索"
              onClick={() => findQuery !== null ? setFindQuery(null) : onClearSearch()}
            >
              <X size={14} />
            </button>
          </div>
        </div>
      )}

      <div
        className="reader-scroll"
        ref={readerScrollRef}
        onScroll={(e) => setShowTitle(e.currentTarget.scrollTop > 64)}
      >
        <div className="reader-meta-strip">
          {editingTitle ? (
            <div className="reader-title-edit-row">
              <input
                type="text"
                className="field-input reader-title-input"
                autoFocus
                value={titleDraft}
                disabled={savingTitle}
                onChange={(e) => setTitleDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing) return;
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void handleSaveTitle();
                  } else if (e.key === 'Escape') {
                    setEditingTitle(false);
                    setTitleDraft(conversation.title);
                  }
                }}
              />
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={savingTitle || !titleDraft.trim()}
                onClick={() => void handleSaveTitle()}
              >
                <Check size={13} />
                <span>保存</span>
              </button>
              <button
                type="button"
                className="btn btn-sm"
                disabled={savingTitle}
                onClick={() => {
                  setEditingTitle(false);
                  setTitleDraft(conversation.title);
                }}
              >
                取消
              </button>
            </div>
          ) : (
            <div className="reader-heading-row">
              <h1
                className="reader-heading"
                title={`${conversation.title} · 双击重命名`}
                onDoubleClick={startEditTitle}
              >
                {conversation.title}
              </h1>
              <button
                type="button"
                className="icon-btn reader-rename-btn"
                title="重命名对话标题"
                onClick={startEditTitle}
              >
                <Pencil size={13} />
              </button>
            </div>
          )}

          <div className="reader-chips-row">
            <span className="reader-source">
              <PlatformIcon platform={meta.id} />
              {meta.name}
            </span>
            {conversation.model && conversation.model !== meta.name && (
              <span className="reader-model" title={conversation.model}>{conversation.model}</span>
            )}
            <time title={updatedAt}>{updatedAt}</time>

            {conversation.tags.map((tag) => (
              <span key={tag} className="tag-chip">
                <span>#{tag}</span>
                <button
                  type="button"
                  className="tag-remove-btn"
                  title={`移除标签${tag}`}
                  onClick={() => void handleRemoveTag(tag)}
                >
                  <X size={11} />
                </button>
              </span>
            ))}

            {addingTag ? (
              <input
                type="text"
                className="tag-add-input"
                autoFocus
                placeholder="输入标签后回车"
                value={newTag}
                onChange={(e) => setNewTag(e.target.value)}
                onBlur={() => void handleAddTag()}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing) return;
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void handleAddTag();
                  } else if (e.key === 'Escape') {
                    setAddingTag(false);
                    setNewTag('');
                  }
                }}
              />
            ) : (
              <button type="button" className="tag-add-btn" title="添加标签" onClick={() => setAddingTag(true)}>
                <Plus size={11} />
                <span>添加标签</span>
              </button>
            )}
          </div>
        </div>

        <div className="reader-stream">
          {conversation.messages.map((msg) => {
            const createdAt = formatFullTime(msg.createdAt);
            const isUser = msg.role === 'user';
            const isSystem = msg.role === 'system';
            const roleLabel = isUser ? '我' : isSystem ? '系统' : meta.name;
            const thinkingExpanded = openThinkingIds.has(msg.id);
            const isSearchHit = hitMessageIdSet.has(msg.id);
            const isCurrentHit = activeHitMessageId === msg.id;
            const isEvidence = msg.id === desktopMessageId || (range && msg.seq >= range.seqStart && msg.seq <= range.seqEnd);

            return (
              <article
                key={msg.id}
                data-seq={msg.seq}
                data-message-id={msg.id}
                ref={(el) => {
                  if (el) msgRefs.current.set(msg.id, el);
                  else msgRefs.current.delete(msg.id);
                }}
                className={`msg-block role-${msg.role} ${isSearchHit ? 'matched-hit' : ''} ${
                  isCurrentHit ? 'matched-hit-current' : ''
                } ${isEvidence ? 'evidence-highlight' : ''}`}
              >
                {deferMessages && !rendered.has(msg.id) && !isCurrentHit && !isEvidence ? (
                  <div className="md-body" style={{ whiteSpace: 'pre-wrap', marginTop: 32 }}>{msg.content}</div>
                ) : (
                  <>
                    <div className="msg-header">
                      <div className="msg-role-group">
                        {!isUser && !isSystem && <PlatformIcon platform={meta.id} size={19} />}
                        <span className="msg-role-name">{roleLabel}</span>
                        <time className="msg-time" title={createdAt}>
                          {createdAt.slice(0, 10) === updatedAt.slice(0, 10) ? createdAt.slice(11) : createdAt}
                        </time>
                        {isCurrentHit && <span className="badge badge-accent">当前命中</span>}
                      </div>

                      {onAddToRelay && msg.content.trim() && (
                        <button
                          type="button"
                          className="msg-copy-btn"
                          title="将这条消息加入项目接力"
                          onClick={() => onAddToRelay(conversation, msg)}
                        >
                          <Plus size={12} />
                          <span>加入接力</span>
                        </button>
                      )}
                      <button
                        type="button"
                        className={`msg-copy-btn ${copiedMsgId === msg.id ? 'copied' : ''}`}
                        onClick={() => void handleCopyMessage(msg.id, msg.content)}
                      >
                        {copiedMsgId === msg.id ? <Check size={12} /> : <Copy size={12} />}
                        <span>{copiedMsgId === msg.id ? '已复制' : '复制本条'}</span>
                      </button>
                    </div>

                    {msg.thinking && (
                      <div className="thinking-box">
                        <button
                          type="button"
                          className="thinking-toggle"
                          onClick={() => toggleThinking(msg.id)}
                        >
                          {thinkingExpanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                          <Brain size={13} />
                          <span>深度思考过程</span>
                          <span className="thinking-meta">
                            {msg.thinking.length}字 · {thinkingExpanded ? '点击收起' : '点击展开'}
                          </span>
                        </button>
                        {thinkingExpanded && (
                          <div className="thinking-body">
                            <MarkdownContent
                              content={msg.thinking}
                              highlightTerms={normalizedTerms}
                              onNotify={onNotify}
                            />
                          </div>
                        )}
                      </div>
                    )}

                    <MarkdownContent
                      content={msg.content}
                      highlightTerms={normalizedTerms}
                      onNotify={onNotify}
                    />

                    {msg.attachments && msg.attachments.length > 0 && (
                      <div className="msg-attachments">
                        {msg.attachments.map((att) => {
                          const isImage = att.mimeType.startsWith('image/');
                          return (
                            <div
                              key={att.id}
                              className="att-thumb-card"
                              role="button"
                              tabIndex={0}
                              onClick={() => {
                                if (isImage) {
                                  onOpenLightbox(att, conversation.title, conversation.id);
                                } else if (att.localPath && window.memodockDesktop) {
                                  void window.memodockDesktop.openPath(att.localPath);
                                }
                              }}
                              onKeyDown={(e) => {
                                if (e.nativeEvent.isComposing) return;
                    if (e.key === 'Enter') {
                                  if (isImage) onOpenLightbox(att, conversation.title, conversation.id);
                                }
                              }}
                            >
                              <div className="att-thumb-img-wrap">
                                {isImage ? (
                                  <AttachmentImage
                                    attachment={att}
                                    className="att-thumb-img"
                                    variant="thumb"
                                  />
                                ) : (
                                  <div style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                                    <FileText size={26} />
                                    <div style={{ fontSize: 10.5, marginTop: 4 }}>
                                      {formatBytes(att.sizeBytes)}
                                    </div>
                                  </div>
                                )}
                              </div>
                              <div className="att-thumb-caption" title={att.filename}>
                                {att.filename}
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </>
                )}
              </article>
            );
          })}
        </div>
      </div>
    </main>
  );
};
