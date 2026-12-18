import React, { useEffect, useRef, useState } from 'react';
import {
  Archive,
  Check,
  CheckSquare,
  MessageSquare,
  PanelLeftOpen,
  Paperclip,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Star,
  StarOff,
  Tag,
  Trash2,
  X,
} from 'lucide-react';
import { PLATFORM_LIST, PLATFORM_MAP, type PlatformId, type SearchResultItem, type TagCount } from '../types';
import { conversationPreview, formatRelativeTime, splitHighlightSegments } from '../utils/format';
import { PlatformIcon } from './PlatformIcon';

interface ConversationListProps {
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  title: string;
  items: SearchResultItem[];
  total: number;
  loading: boolean;
  hasMore: boolean;
  loadingMore: boolean;
  onLoadMore: () => void;
  syncing: boolean;
  query: string;
  onQueryChange: (q: string) => void;
  timeRange: 'all' | 'today' | '7d' | '30d';
  onTimeRangeChange: (v: 'all' | 'today' | '7d' | '30d') => void;
  selectedPlatform: PlatformId | 'all';
  onPlatformChange: (p: PlatformId | 'all') => void;
  selectedTag: string;
  tags?: TagCount[];
  onTagChange?: (tag: string) => void;
  onResetFilters: () => void;
  error: boolean;
  onRetry: () => void;
  onNotify: (msg: string, type: 'error') => void;
  locatedId?: string;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onToggleStar: (id: string) => void;
  onQuickSync: () => void;
  onBatchStar: (ids: string[]) => Promise<void>;
  onBatchUnstar: (ids: string[]) => Promise<void>;
  onBatchAddTag: (ids: string[], tag: string) => Promise<void>;
  onBatchExportZip: (ids: string[]) => Promise<void>;
  onBatchDelete: (ids: string[]) => Promise<void>;
}

const HighlightText: React.FC<{ text: string; query: string }> = ({ text, query }) => {
  const segs = splitHighlightSegments(text, query);
  return (
    <>
      {segs.map((s, idx) =>
        s.hit ? <mark key={idx}>{s.text}</mark> : <React.Fragment key={idx}>{s.text}</React.Fragment>
      )}
    </>
  );
};

export const ConversationList: React.FC<ConversationListProps> = ({
  sidebarCollapsed,
  onExpandSidebar,
  title,
  items,
  total,
  loading,
  hasMore,
  loadingMore,
  onLoadMore,
  syncing,
  query,
  onQueryChange,
  timeRange,
  onTimeRangeChange,
  selectedPlatform,
  onPlatformChange,
  selectedTag,
  tags,
  onTagChange,
  onResetFilters,
  error,
  onRetry,
  onNotify,
  locatedId,
  selectedId,
  onSelect,
  onToggleStar,
  onQuickSync,
  onBatchStar,
  onBatchUnstar,
  onBatchAddTag,
  onBatchExportZip,
  onBatchDelete,
}) => {
  const [batchMode, setBatchMode] = useState(false);
  const [checkedIds, setCheckedIds] = useState<Set<string>>(new Set());
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [batchTagOpen, setBatchTagOpen] = useState(false);
  const [batchTagInput, setBatchTagInput] = useState('');
  const [batchBusy, setBatchBusy] = useState(false);

  const listRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const filtered = timeRange !== 'all' || selectedPlatform !== 'all' || Boolean(selectedTag);
  const hasSearch = Boolean(query.trim()) || filtered;
  const activeFilters = [
    tags && selectedTag && title !== `#${selectedTag}` && `#${selectedTag}`,
    selectedPlatform !== 'all' && title !== PLATFORM_MAP[selectedPlatform].name && PLATFORM_MAP[selectedPlatform].name,
    timeRange !== 'all' && { today: '今天', '7d': '近7天', '30d': '近30天' }[timeRange],
  ].filter(Boolean).join(' · ');

  useEffect(() => {
    setBatchMode(false);
    listRef.current?.scrollTo(0, 0);
  }, [title, query, timeRange, selectedPlatform, selectedTag]);

  useEffect(() => {
    if (!loading) {
      listRef.current?.querySelector('.conv-card.selected')?.scrollIntoView({ block: 'nearest' });
    }
  }, [selectedId, loading, locatedId]);

  // Clear selections when batch mode turns off
  useEffect(() => {
    if (!batchMode) {
      setCheckedIds(new Set());
      setConfirmDelete(false);
      setBatchTagOpen(false);
      setBatchTagInput('');
    }
  }, [batchMode]);

  // ArrowUp / ArrowDown keyboard navigation across conversation list
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || document.querySelector(
        '.modal-backdrop, .cmd-backdrop, .lightbox-backdrop, :popover-open, .reader-pane.reading'
      )) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
        e.preventDefault();
        searchRef.current?.select();
        return;
      }
      if (e.key === 'Escape' && batchMode && !(e.target instanceof HTMLInputElement)) {
        if (confirmDelete) setConfirmDelete(false);
        else setBatchMode(false);
        return;
      }
      if (batchMode || loading || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
      const target = e.target as HTMLElement | null;
      if (
        target && target !== searchRef.current &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return;
      }
      if (items.length === 0) return;

      e.preventDefault();
      const idx = items.findIndex((i) => i.id === selectedId);
      let nextIdx: number;
      if (e.key === 'ArrowDown') {
        nextIdx = idx < 0 ? 0 : Math.min(idx + 1, items.length - 1);
      } else {
        nextIdx = idx <= 0 ? 0 : idx - 1;
      }
      const next = items[nextIdx];
      if (next && next.id !== selectedId) {
        onSelect(next.id);
        if (target?.closest('.conv-card')) {
          listRef.current?.querySelectorAll<HTMLElement>('.conv-card')[nextIdx]?.focus();
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [items, selectedId, onSelect, batchMode, confirmDelete, loading]);

  const toggleCheck = (id: string) => {
    setConfirmDelete(false);
    setCheckedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const selectedList = items.filter((item) => checkedIds.has(item.id)).map((item) => item.id);

  const toggleSelectAll = () => {
    setConfirmDelete(false);
    if (selectedList.length === items.length && items.length > 0) {
      setCheckedIds(new Set());
    } else {
      setCheckedIds(new Set(items.map((i) => i.id)));
    }
  };

  const runBatch = async (fn: (ids: string[]) => Promise<void>, clearAfter = true) => {
    if (selectedList.length === 0 || batchBusy) return;
    setBatchBusy(true);
    try {
      await fn(selectedList);
      if (clearAfter) {
        setCheckedIds(new Set());
        setConfirmDelete(false);
        setBatchTagOpen(false);
        setBatchTagInput('');
      }
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '批量操作失败，请重试', 'error');
    } finally {
      setBatchBusy(false);
    }
  };

  const submitBatchTag = async () => {
    const clean = batchTagInput.trim();
    if (!clean || selectedList.length === 0 || batchBusy) return;
    await runBatch((ids) => onBatchAddTag(ids, clean), true);
  };

  const handleListScroll = (e: React.UIEvent<HTMLDivElement>) => {
    if (!hasMore || loadingMore || loading) return;
    const el = e.currentTarget;
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 140) {
      onLoadMore();
    }
  };

  return (
    <section className="list-pane" aria-label="对话列表">
      <div className={`list-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button
              type="button"
              className="icon-btn"
              title="展开侧栏"
              onClick={onExpandSidebar}
            >
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title" title={title}>{title}</span>
          {!error && <span className="list-count">{total}</span>}
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <button
            type="button"
            className={`icon-btn ${batchMode ? 'active' : ''}`}
            title={batchMode ? '退出批量选择' : '多选批量操作'}
            aria-pressed={batchMode}
            onClick={() => setBatchMode((v) => !v)}
          >
            <CheckSquare size={16} />
          </button>
          <button
            type="button"
            className="icon-btn"
            title="立即同步本地Agent"
            onClick={onQuickSync}
            disabled={syncing}
          >
            <RefreshCw size={16} className={syncing ? 'spin' : ''} />
          </button>
        </div>
      </div>

      <div className="list-controls">
        <div className="search-box">
          <Search size={15} className="search-box-icon" />
          <input
            type="text"
            className="search-input"
            ref={searchRef}
            aria-label="搜索标题、正文或附件"
            placeholder="搜索对话"
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return;
              if (e.key === 'Escape') {
                if (query) onQueryChange('');
                else e.currentTarget.blur();
              }
            }}
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
          />
          {!query && <span className="search-shortcut">⌘F</span>}
          {query && (
            <button
              type="button"
              className="search-clear-btn"
              title="清空搜索"
              onClick={() => onQueryChange('')}
            >
              <X size={12} />
            </button>
          )}
        </div>

        <button
          type="button"
          className={`icon-btn filter-toggle ${filtered ? 'active' : ''}`}
          title="筛选对话"
          popoverTarget="list-filter"
        >
          <SlidersHorizontal size={16} />
        </button>

        <div id="list-filter" popover="auto" className="popover-panel filter-row">
          <strong>筛选对话</strong>
          <select
            className="filter-select"
            value={timeRange}
            aria-label="时间筛选"
            onChange={(e) => onTimeRangeChange(e.target.value as 'all' | 'today' | '7d' | '30d')}
          >
            <option value="all">全部时间</option>
            <option value="today">今天</option>
            <option value="7d">近7天</option>
            <option value="30d">近30天</option>
          </select>

          <select
            className="filter-select"
            value={selectedPlatform}
            aria-label="平台筛选"
            onChange={(e) => onPlatformChange(e.target.value as PlatformId | 'all')}
          >
            <option value="all">全部平台</option>
            {PLATFORM_LIST.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
          {tags && onTagChange && (
            <select
              className="filter-select"
              value={selectedTag}
              aria-label="标签筛选"
              onChange={(e) => onTagChange(e.target.value)}
            >
              <option value="">全部标签</option>
              {tags.map(({ tag, count }) => (
                <option key={tag} value={tag}>#{tag} · {count}</option>
              ))}
            </select>
          )}
          <button type="button" className="btn btn-sm btn-ghost" onClick={onResetFilters} popoverTarget="list-filter" popoverTargetAction="hide">
            清除所有筛选
          </button>
        </div>
      </div>

      {activeFilters && (
        <div className="active-tag-banner">
          <span>{activeFilters}</span>
          <button type="button" className="tag-remove-btn" title="清除所有筛选" onClick={onResetFilters}>
            <X size={14} />
          </button>
        </div>
      )}

      <div className="list-scroll" ref={listRef} onScroll={handleListScroll} aria-busy={loading}>
        {error && (
          <button type="button" className="btn btn-sm list-retry" onClick={onRetry}>
            <RefreshCw size={13} /> 对话加载失败，点击重试
          </button>
        )}
        {loading && items.length === 0 ? (
          <div className="empty-state" style={{ padding: '48px 16px' }}>
            <RefreshCw size={20} className="spin" style={{ marginBottom: 10 }} />
            <div style={{ fontSize: 12.5 }}>正在检索记忆库…</div>
          </div>
        ) : items.length === 0 ? (
          !error && (
            <div className="empty-state">
              <MessageSquare size={22} />
              <div className="empty-title">{hasSearch ? '没有匹配的对话' : `暂无${title === '已星标' ? '星标' : ''}对话`}</div>
              {hasSearch && (
                <button type="button" className="btn btn-sm" onClick={() => {
                  onQueryChange('');
                  onResetFilters();
                }}>
                  清空搜索和筛选
                </button>
              )}
            </div>
          )
        ) : (
          <>
            {items.map((item) => {
              const meta = PLATFORM_MAP[item.platform] || PLATFORM_MAP.custom;
              const isSelected = item.id === selectedId;
              const isChecked = checkedIds.has(item.id);

              return (
                <div
                  key={item.id}
                  role="button"
                  tabIndex={isSelected ? 0 : -1}
                  aria-current={isSelected}
                  title={item.title}
                  className={`conv-card ${isSelected ? 'selected' : ''} ${isChecked ? 'checked' : ''}`}
                  onClick={() => {
                    if (batchMode) {
                      toggleCheck(item.id);
                    } else {
                      onSelect(item.id);
                    }
                  }}
                  onKeyDown={(e) => {
                    if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) {
                      e.preventDefault();
                      if (batchMode) toggleCheck(item.id);
                      else onSelect(item.id);
                    }
                  }}
                >
                  {batchMode && (
                    <input
                      type="checkbox"
                      aria-label={`选择${item.title}`}
                      className="conv-checkbox"
                      checked={isChecked}
                      onClick={(e) => e.stopPropagation()}
                      onChange={() => toggleCheck(item.id)}
                    />
                  )}
                  <div className="conv-card-body">
                    <div className="conv-card-top">
                      <span className="conv-card-title">
                        <HighlightText text={item.title} query={query} />
                      </span>
                      <span className="conv-card-time">{formatRelativeTime(item.updatedAt)}</span>
                    </div>

                    <div className="conv-card-snippet">
                      <HighlightText text={conversationPreview(item, query)} query={query} />
                    </div>

                    <div className="conv-card-meta">
                      <PlatformIcon platform={meta.id} size={14} />
                      <span className="conv-source">{meta.name}</span>
                      <span className="meta-mini">{item.messageCount}条</span>
                      {item.attachmentCount > 0 && (
                        <span className="meta-mini"><Paperclip size={11} />{item.attachmentCount}</span>
                      )}
                      {(item.id === locatedId || item.tags.length > 0) && (
                        <span className="meta-tag-mini">{item.id === locatedId ? '已定位' : `#${item.tags[0]}`}</span>
                      )}
                      <button
                        type="button"
                        className={`star-btn ${item.starred ? 'starred' : ''}`}
                        title={item.starred ? '取消星标' : '添加星标'}
                        onClick={(e) => {
                          e.stopPropagation();
                          onToggleStar(item.id);
                        }}
                      >
                        <Star size={13} fill={item.starred ? 'currentColor' : 'none'} />
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}

            <div className="list-pagination-footer">
              {hasMore ? (
                <button
                  type="button"
                  className="btn btn-sm list-load-more-btn"
                  disabled={loadingMore}
                  onClick={onLoadMore}
                >
                  {loadingMore && <RefreshCw size={12} className="spin" />}
                  <span>
                    {loadingMore
                      ? '正在加载更多…'
                      : `加载更多（已显示${items.length - (locatedId ? 1 : 0)}/共${total}条）`}
                  </span>
                </button>
              ) : (
                total > 60 && (
                  <div className="list-load-more-end">已全部加载（共{total}条）</div>
                )
              )}
            </div>
          </>
        )}
      </div>

      {batchMode && (
        <div className="batch-bar-wrap">
          {batchTagOpen && (
            <div className="batch-tag-bar">
              <Tag size={12} style={{ color: 'var(--accent)', flexShrink: 0 }} />
              <input
                type="text"
                className="batch-tag-input"
                autoFocus
                placeholder="输入批量标签后回车…"
                value={batchTagInput}
                onChange={(e) => setBatchTagInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing) return;
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void submitBatchTag();
                  } else if (e.key === 'Escape') {
                    setBatchTagOpen(false);
                    setBatchTagInput('');
                  }
                }}
              />
              <button
                type="button"
                className="icon-btn active"
                style={{ width: 24, height: 24 }}
                title="应用标签"
                disabled={!batchTagInput.trim() || selectedList.length === 0 || batchBusy}
                onClick={() => void submitBatchTag()}
              >
                <Check size={13} />
              </button>
              <button
                type="button"
                className="icon-btn"
                style={{ width: 24, height: 24 }}
                title="取消"
                onClick={() => {
                  setBatchTagOpen(false);
                  setBatchTagInput('');
                }}
              >
                <X size={13} />
              </button>
            </div>
          )}

          <div className="batch-bar">
            <div style={{ display: 'flex', alignItems: 'center', gap: 5 }}>
              <button type="button" className="btn btn-sm btn-ghost" title="仅选择已加载的对话" onClick={toggleSelectAll}>
                {selectedList.length === items.length && items.length > 0 ? '取消全选' : '全选'}
              </button>
              <span className="batch-bar-count">已选{selectedList.length}</span>
            </div>
            <div className="batch-bar-actions">
              <button
                type="button"
                className="icon-btn"
                style={{ width: 26, height: 26 }}
                title="批量星标"
                disabled={selectedList.length === 0 || batchBusy}
                onClick={() => void runBatch(onBatchStar)}
              >
                <Star size={14} />
              </button>
              <button
                type="button"
                className="icon-btn"
                style={{ width: 26, height: 26 }}
                title="批量取消星标"
                disabled={selectedList.length === 0 || batchBusy}
                onClick={() => void runBatch(onBatchUnstar)}
              >
                <StarOff size={14} />
              </button>
              <button
                type="button"
                className={`icon-btn ${batchTagOpen ? 'active' : ''}`}
                style={{ width: 26, height: 26 }}
                title="批量打标签"
                disabled={selectedList.length === 0 || batchBusy}
                onClick={() => {
                  setConfirmDelete(false);
                  setBatchTagOpen((v) => !v);
                }}
              >
                <Tag size={14} />
              </button>
              <button
                type="button"
                className="icon-btn"
                style={{ width: 26, height: 26 }}
                title="批量导出ZIP"
                disabled={selectedList.length === 0 || batchBusy}
                onClick={() => void runBatch(onBatchExportZip, false)}
              >
                <Archive size={14} />
              </button>
              {confirmDelete ? (
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={batchBusy}
                  onClick={() => void runBatch(onBatchDelete)}
                >
                  确认删除
                </button>
              ) : (
                <button
                  type="button"
                  className="icon-btn danger"
                  style={{ width: 26, height: 26 }}
                  title="批量删除"
                  disabled={selectedList.length === 0 || batchBusy}
                  onClick={() => {
                    setBatchTagOpen(false);
                    setConfirmDelete(true);
                  }}
                >
                  <Trash2 size={14} />
                </button>
              )}
            </div>
          </div>
        </div>
      )}
    </section>
  );
};
