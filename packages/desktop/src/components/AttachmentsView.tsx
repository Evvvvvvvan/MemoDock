import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ArrowUpRight,
  FileText,
  Images,
  PanelLeftOpen,
  RefreshCw,
  Search,
  X,
} from 'lucide-react';
import { fetchAttachments } from '../api';
import { PLATFORM_MAP, type AttachmentRecord, type AttachmentSearchItem } from '../types';
import { formatBytes, formatRelativeTime } from '../utils/format';
import { AttachmentImage } from './AttachmentImage';
import { PlatformIcon } from './PlatformIcon';

const ATT_PAGE_SIZE = 60;

interface AttachmentsViewProps {
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  refreshTick: number;
  onOpenLightbox: (att: AttachmentRecord, convTitle: string, convId: string) => void;
  onJumpToConversation: (conversationId: string) => void;
}

export const AttachmentsView: React.FC<AttachmentsViewProps> = ({
  sidebarCollapsed,
  onExpandSidebar,
  refreshTick,
  onOpenLightbox,
  onJumpToConversation,
}) => {
  const [query, setQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [kindFilter, setKindFilter] = useState<'all' | 'image' | 'doc'>('all');
  const [items, setItems] = useState<AttachmentSearchItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);

  const reqSeqRef = useRef(0);
  const itemsLengthRef = useRef(0);
  itemsLengthRef.current = items.length;

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedQuery(query), 160);
    return () => clearTimeout(timer);
  }, [query]);

  const loadFirstPage = useCallback(
    async (preserveLoadedCount = false) => {
      const seq = ++reqSeqRef.current;
      const limit = preserveLoadedCount
        ? Math.min(Math.max(ATT_PAGE_SIZE, itemsLengthRef.current), 600)
        : ATT_PAGE_SIZE;
      if (!preserveLoadedCount) {
        setLoading(true);
      }
      try {
        const res = await fetchAttachments({
          q: debouncedQuery,
          kind: kindFilter,
          limit,
          offset: 0,
        });
        if (seq !== reqSeqRef.current) return;
        setItems(res.items);
        setTotal(res.total);
      } catch {
        if (seq !== reqSeqRef.current) return;
        if (!preserveLoadedCount) {
          setItems([]);
          setTotal(0);
        }
      } finally {
        if (seq === reqSeqRef.current) {
          setLoading(false);
        }
      }
    },
    [debouncedQuery, kindFilter]
  );

  useEffect(() => {
    void loadFirstPage(false);
  }, [loadFirstPage]);

  useEffect(() => {
    if (refreshTick > 0) {
      void loadFirstPage(true);
    }
  }, [refreshTick, loadFirstPage]);

  const hasMore = items.length < total;

  const handleLoadMore = useCallback(async () => {
    if (loading || loadingMore || !hasMore) return;
    const seq = reqSeqRef.current;
    setLoadingMore(true);
    try {
      const res = await fetchAttachments({
        q: debouncedQuery,
        kind: kindFilter,
        limit: ATT_PAGE_SIZE,
        offset: items.length,
      });
      if (seq !== reqSeqRef.current) return;
      setItems((prev) => {
        const seen = new Set(prev.map((x) => x.id));
        const merged = [...prev];
        for (const row of res.items) {
          if (!seen.has(row.id)) {
            seen.add(row.id);
            merged.push(row);
          }
        }
        return merged;
      });
      setTotal(res.total);
    } catch {
      // keep existing items on transient failure
    } finally {
      if (seq === reqSeqRef.current) {
        setLoadingMore(false);
      }
    }
  }, [debouncedQuery, kindFilter, hasMore, items.length, loading, loadingMore]);

  const handleScroll = (e: React.UIEvent<HTMLDivElement>) => {
    if (!hasMore || loadingMore || loading) return;
    const el = e.currentTarget;
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 180) {
      void handleLoadMore();
    }
  };

  return (
    <div className="center-pane">
      <header className={`center-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button type="button" className="icon-btn" title="展开侧栏" onClick={onExpandSidebar}>
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title">附件库</span>
          <span className="list-count">{total}</span>
        </div>

        <div className="tabs-bar">
          <button
            type="button"
            className={`tab-btn ${kindFilter === 'all' ? 'active' : ''}`}
            onClick={() => setKindFilter('all')}
          >
            全部
          </button>
          <button
            type="button"
            className={`tab-btn ${kindFilter === 'image' ? 'active' : ''}`}
            onClick={() => setKindFilter('image')}
          >
            图片
          </button>
          <button
            type="button"
            className={`tab-btn ${kindFilter === 'doc' ? 'active' : ''}`}
            onClick={() => setKindFilter('doc')}
          >
            文档与文件
          </button>
        </div>
      </header>

      <div className="center-scroll" onScroll={handleScroll}>
        <div className="center-container">
          <div className="hero-banner">
            <div>
              <h1 className="hero-title">全平台历史附件库</h1>
              <p className="hero-desc">
                自动按SHA-256内容去重落盘保存对话中的截图、生成图与文档，支持按类型与文件名分页检索。
              </p>
            </div>
            <div className="search-box" style={{ width: 280 }}>
              <Search size={13} className="search-box-icon" />
              <input
                type="text"
                className="search-input"
                placeholder="搜索附件文件名或MIME类型…"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              {query && (
                <button
                  type="button"
                  className="search-clear-btn"
                  onClick={() => setQuery('')}
                >
                  <X size={12} />
                </button>
              )}
            </div>
          </div>

          {loading && items.length === 0 ? (
            <div className="empty-state" style={{ padding: '60px 20px' }}>
              <div>正在加载本地附件…</div>
            </div>
          ) : items.length === 0 ? (
            <div className="card-panel">
              <div className="empty-state" style={{ padding: '44px 20px' }}>
                <div className="empty-icon-ring">
                  <Images size={22} />
                </div>
                <div className="empty-title">{query ? '未找到匹配附件' : '附件库暂时为空'}</div>
                <div className="empty-desc">
                  当通过浏览器扩展同步含图片对话或导入历史归档时，所有附件将自动归集到此处。
                </div>
              </div>
            </div>
          ) : (
            <>
              <div className="grid-4">
                {items.map((att) => {
                  const isImage = att.mimeType.startsWith('image/');
                  const meta = PLATFORM_MAP[att.platform] || PLATFORM_MAP.custom;
                  return (
                    <div key={att.id} className="att-thumb-card" style={{ display: 'flex', flexDirection: 'column' }}>
                      <div
                        className="att-thumb-img-wrap"
                        style={{ height: 146 }}
                        onClick={() => {
                          if (isImage) {
                            onOpenLightbox(att, att.conversationTitle, att.conversationId);
                          } else {
                            onJumpToConversation(att.conversationId);
                          }
                        }}
                      >
                        {isImage ? (
                          <AttachmentImage attachment={att} className="att-thumb-img" variant="thumb" />
                        ) : (
                          <div style={{ textAlign: 'center', color: 'var(--text-muted)' }}>
                            <FileText size={30} />
                            <div style={{ fontSize: 11, marginTop: 6 }}>{att.mimeType}</div>
                          </div>
                        )}
                      </div>
                      <div style={{ padding: '10px 11px', display: 'flex', flexDirection: 'column', gap: 6 }}>
                        <div
                          style={{
                            fontSize: 12.5,
                            fontWeight: 600,
                            color: 'var(--text-primary)',
                            whiteSpace: 'nowrap',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                          }}
                          title={att.filename}
                        >
                          {att.filename}
                        </div>
                        <div
                          style={{
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'space-between',
                            fontSize: 11,
                            color: 'var(--text-muted)',
                          }}
                        >
                          <span>{formatBytes(att.sizeBytes)}</span>
                          <span>{formatRelativeTime(att.createdAt)}</span>
                        </div>
                        <button
                          type="button"
                          className="btn btn-sm btn-ghost"
                          style={{ justifyContent: 'space-between', padding: '0 6px', marginTop: 2 }}
                          onClick={() => onJumpToConversation(att.conversationId)}
                          title={att.conversationTitle}
                        >
                          <span
                            style={{
                              display: 'inline-flex',
                              alignItems: 'center',
                              gap: 5,
                              minWidth: 0,
                              overflow: 'hidden',
                              textOverflow: 'ellipsis',
                              whiteSpace: 'nowrap',
                            }}
                          >
                            <PlatformIcon platform={meta.id} size={14} />
                            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                              {att.conversationTitle || '所属对话'}
                            </span>
                          </span>
                          <ArrowUpRight size={12} style={{ flexShrink: 0 }} />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>

              <div className="load-more-wrap">
                {hasMore ? (
                  <button
                    type="button"
                    className="btn"
                    disabled={loadingMore}
                    onClick={() => void handleLoadMore()}
                  >
                    {loadingMore && <RefreshCw size={13} className="spin" />}
                    <span>
                      {loadingMore
                        ? '正在加载更多附件…'
                        : `加载更多附件（已显示${items.length}/共${total}个）`}
                    </span>
                  </button>
                ) : (
                  total > ATT_PAGE_SIZE && (
                    <span className="load-more-end">已全部加载（共{total}个附件）</span>
                  )
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
