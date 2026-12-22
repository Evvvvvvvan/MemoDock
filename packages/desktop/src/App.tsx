import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2, Info, XCircle } from 'lucide-react';
import {
  batchOperateConversations,
  createSnapshotBackup,
  deleteConversation,
  exportZipBlob,
  fetchConfig,
  fetchConversation,
  fetchConversationMarkdown,
  fetchHealth,
  fetchStats,
  fetchTags,
  initApiBase,
  patchConversation,
  searchConversations,
  subscribeServerEvents,
  syncLocalAgentsNow,
  toggleConversationStar,
  triggerBrowserDownload,
  updateConfig,
  updateConversationTags,
} from './api';
import { AgentSyncCenter } from './components/AgentSyncCenter';
import { AttachmentsView } from './components/AttachmentsView';
import { CommandPalette } from './components/CommandPalette';
import { ContinuationModal } from './components/ContinuationModal';
import { ConversationList } from './components/ConversationList';
import { ConversationReader } from './components/ConversationReader';
import { ImportCenter } from './components/ImportCenter';
import { Lightbox } from './components/Lightbox';
import { McpHub } from './components/McpHub';
import type { EvidenceTarget } from './evidence';
import { ProjectRelay, type RelayFocus } from './components/ProjectRelay';
import { SettingsHealthView } from './components/SettingsHealthView';
import { Sidebar } from './components/Sidebar';
import {
  PLATFORM_MAP,
  type ActiveView,
  type AgentSyncSummary,
  type AttachmentRecord,
  type ConversationDetail,
  type LocalAgentId,
  type MemoDockConfig,
  type PlatformId,
  type SearchResultItem,
  type ServerUpdateEvent,
  type StatsSummary,
  type TagCount,
  type ThemeMode,
} from './types';
import { computeDateRange, formatBytes } from './utils/format';

const PAGE_SIZE = 60;
const MAX_PAGE_SIZE = 200;

const FALLBACK_CONFIG: MemoDockConfig = {
  port: 43127,
  autoSyncAgents: true,
  syncIntervalSec: 60,
  enabledAgents: {
    antigravity: true,
    codex: true,
    claude_code: true,
    gemini_cli: true,
    cursor: true,
    opencode: true,
    deepseek_harness: true,
    workbuddy: true,
    zcode: true,
    qwen_work: true,
    hermes: true,
    pi: true,
    omp: true,
    trae_cn: true,
    grok_bot: true,
  },
  theme: 'system',
  requirePairingToken: false,
};

interface ToastMessage {
  id: number;
  text: string;
  type: 'info' | 'success' | 'error';
}

export const App: React.FC = () => {
  const embedded = Boolean(window.memodockDesktop);
  const [ready, setReady] = useState(false);
  const [serverOnline, setServerOnline] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [readerOnly, setReaderOnly] = useState(false);

  const [evidence, setEvidence] = useState<EvidenceTarget | null>(null);
  const [desktopTarget, setDesktopTarget] = useState<{ conversationId: string; messageId?: string } | null>(null);
  const [relayFocus, setRelayFocus] = useState<RelayFocus | null>(null);
  const [activeView, setActiveView] = useState<ActiveView>('conversations');
  const [selectedPlatform, setSelectedPlatform] = useState<PlatformId | 'all'>('all');
  const [selectedTag, setSelectedTag] = useState('');
  const [timeRange, setTimeRange] = useState<'all' | 'today' | '7d' | '30d'>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');

  const [config, setConfig] = useState<MemoDockConfig>(FALLBACK_CONFIG);
  const [stats, setStats] = useState<StatsSummary | null>(null);
  const [lastSync, setLastSync] = useState<AgentSyncSummary | null>(null);
  const [tags, setTags] = useState<TagCount[]>([]);

  const [conversations, setConversations] = useState<SearchResultItem[]>([]);
  const [totalCount, setTotalCount] = useState(0);
  const [listLoading, setListLoading] = useState(false);
  const [listError, setListError] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [refreshTick, setRefreshTick] = useState(0);

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [activeConversation, setActiveConversation] = useState<ConversationDetail | null>(null);
  const [detailError, setDetailError] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);

  const [syncing, setSyncing] = useState(false);
  const [syncingAgent, setSyncingAgent] = useState<LocalAgentId | null>(null);
  const [cmdOpen, setCmdOpen] = useState(false);
  const reportedView = useRef<ActiveView | null>('conversations');
  const [continuation, setContinuation] = useState<ConversationDetail | null>(null);
  const [lightboxItem, setLightboxItem] = useState<{
    attachment: AttachmentRecord;
    conversationTitle: string;
    conversationId: string;
  } | null>(null);

  const dialogOpen = !!continuation || cmdOpen || !!lightboxItem;
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const toastSeqRef = useRef(1);
  const listReqSeqRef = useRef(0);
  const listBusyRef = useRef(false);
  const detailReqSeqRef = useRef(0);
  const metaReqSeqRef = useRef(0);
  const conversationsLenRef = useRef(0);
  conversationsLenRef.current = conversations.length;
  const selectedIdRef = useRef<string | null>(null);
  selectedIdRef.current = selectedId;
  const showWorkbench = activeView === 'conversations' || activeView === 'starred';
  const showList = showWorkbench && !readerOnly;
  const unfiltered = activeView === 'conversations' && !debouncedQuery && !selectedTag &&
    selectedPlatform === 'all' && timeRange === 'all';
  const desktopId = desktopTarget?.conversationId;
  const desktopIdRef = useRef(desktopId);
  desktopIdRef.current = desktopId;
  const listScope = useMemo(() => ({
    unfiltered,
    q: debouncedQuery,
    platform: selectedPlatform,
    starred: activeView === 'starred',
    tag: selectedTag,
    timeRange,
    showList,
  }), [debouncedQuery, selectedPlatform, activeView, selectedTag, timeRange, showList, unfiltered]);
  const scopeRef = useRef(listScope);
  scopeRef.current = listScope;
  const sseConnectedRef = useRef(false);

  const notify = useCallback((text: string, type: 'info' | 'success' | 'error' = 'info') => {
    const id = toastSeqRef.current++;
    const message = text === 'Failed to fetch' ? '连接不到本地服务，请稍后重试' : text;
    setToasts((prev) => [...prev.filter((t) => t.text !== message).slice(-2), { id, text: message, type }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3000);
  }, []);

  // 初次装载等宿主选中页面。命令面板关闭后以实际落点恢复原生导航高亮。
  useEffect(() => {
    if (!ready || !window.memodockDesktop?.reportView) return;
    if (cmdOpen) {
      reportedView.current = null;
      return;
    }
    if (reportedView.current === activeView) return;
    reportedView.current = activeView;
    void window.memodockDesktop.reportView(activeView)
      .catch(() => notify('主窗口导航未能同步', 'error'));
  }, [ready, cmdOpen, activeView, notify]);

  // 工作台读取配置前跟随宿主外观，不能把兜底主题写回主窗口。
  const loadedTheme = config === FALLBACK_CONFIG ? undefined : config.theme;
  useEffect(() => {
    const urlTheme = new URLSearchParams(window.location.search).get('theme');
    const forcedTheme = urlTheme === 'light' || urlTheme === 'dark' ? urlTheme : null;
    const effectiveMode = forcedTheme || loadedTheme || 'system';

    const applyResolved = () => {
      const resolved =
        effectiveMode === 'system'
          ? window.matchMedia('(prefers-color-scheme: dark)').matches
            ? 'dark'
            : 'light'
          : effectiveMode;
      document.documentElement.dataset.theme = resolved;
    };

    applyResolved();
    if (forcedTheme || loadedTheme) void window.memodockDesktop?.setThemeSource(effectiveMode);

    if (effectiveMode === 'system') {
      const mql = window.matchMedia('(prefers-color-scheme: dark)');
      mql.addEventListener('change', applyResolved);
      return () => mql.removeEventListener('change', applyResolved);
    }
    return undefined;
  }, [loadedTheme]);

  // Debounce search input
  useEffect(() => {
    if (!searchQuery.trim()) {
      setDebouncedQuery('');
      return;
    }
    const timer = setTimeout(() => setDebouncedQuery(searchQuery.trim()), 160);
    return () => clearTimeout(timer);
  }, [searchQuery]);

  // Refresh stats + tags + health
  const refreshMeta = useCallback(async () => {
    const reqSeq = ++metaReqSeqRef.current;
    try {
      const [statsRes, tagsRes] = await Promise.all([fetchStats(), fetchTags(), fetchHealth()]);
      if (reqSeq !== metaReqSeqRef.current) return;
      setServerOnline(true);
      setStats(statsRes.stats);
      if (statsRes.lastSync) setLastSync(statsRes.lastSync);
      setTags(tagsRes);
    } catch {
      if (reqSeq === metaReqSeqRef.current) setServerOnline(false);
    }
  }, []);

  // 刷新与翻页使用相同筛选条件，异步回调只读取当前视图，避免旧请求覆盖新结果。
  const requestPage = useCallback((offset: number, limit: number) => {
    const { q, platform, starred, tag, timeRange } = scopeRef.current;
    return searchConversations({ q, platform, starred, tag, ...computeDateRange(timeRange), offset, limit });
  }, []);

  // Refresh conversation list (page 0; optionally preserves currently loaded count on silent/SSE refreshes)
  const refreshList = useCallback(
    async (options?: { silent?: boolean; preserveLoadedCount?: boolean }) => {
      const scope = scopeRef.current;
      const reqSeq = ++listReqSeqRef.current;
      if (!scope.showList) return;
      listBusyRef.current = true;
      if (!options?.silent) setListLoading(true);
      setLoadingMore(false);
      setListError(false);
      const limit = options?.preserveLoadedCount
        ? Math.max(PAGE_SIZE, conversationsLenRef.current)
        : PAGE_SIZE;

      try {
        // 本地服务限制单次最多200条，刷新时分段读取到原先浏览的位置。
        const items = new Map<string, SearchResultItem>();
        let offset = 0;
        let total = 0;
        do {
          const res = await requestPage(offset, Math.min(MAX_PAGE_SIZE, limit - offset));
          if (reqSeq !== listReqSeqRef.current || scope !== scopeRef.current) return;
          total = res.total;
          for (const item of res.items) items.set(item.id, item);
          if (!res.items.length) break;
          offset += res.items.length;
        } while (offset < Math.min(total, limit));

        const rows = Array.from(items.values());
        setConversations(rows);
        setTotalCount(total);
        setSelectedId((prev) => {
          if (prev && items.has(prev)) return prev;
          // 附件、命令面板和召回结果可以指向未加载的历史页，保留该对话且不占用分页偏移。
          if (prev && (scope.unfiltered || prev === desktopIdRef.current) && total > rows.length &&
            options?.preserveLoadedCount !== false) return prev;
          return rows[0]?.id ?? null;
        });
      } catch {
        if (reqSeq === listReqSeqRef.current) {
          setListError(true);
          if (!options?.silent) {
            setConversations([]);
            setTotalCount(0);
          }
        }
      } finally {
        if (reqSeq === listReqSeqRef.current) {
          listBusyRef.current = false;
          setListLoading(false);
        }
      }
    },
    [requestPage]
  );

  // Load next page of conversations
  const handleLoadMore = useCallback(async () => {
    if (!showList || listBusyRef.current || conversations.length >= totalCount) return;
    const reqSeq = listReqSeqRef.current;
    listBusyRef.current = true;
    setLoadingMore(true);
    try {
      const res = await requestPage(conversations.length, PAGE_SIZE);
      if (reqSeq !== listReqSeqRef.current) return;
      setConversations((prev) => {
        const seen = new Set(prev.map((c) => c.id));
        return [...prev, ...res.items.filter((item) => !seen.has(item.id))];
      });
      setTotalCount(res.total);
    } catch {
      if (reqSeq === listReqSeqRef.current) notify('加载更多对话失败，请稍后重试', 'error');
    } finally {
      if (reqSeq === listReqSeqRef.current) {
        listBusyRef.current = false;
        setLoadingMore(false);
      }
    }
  }, [showList, conversations.length, notify, requestPage, totalCount]);

  const loadDetail = useCallback(async (id: string, silent = false) => {
    if (selectedIdRef.current !== id) return;
    const reqSeq = ++detailReqSeqRef.current;
    if (!silent) {
      setDetailLoading(true);
      setDetailError(false);
    }
    try {
      const conv = await fetchConversation(id);
      if (reqSeq !== detailReqSeqRef.current || selectedIdRef.current !== id) return;
      setActiveConversation(conv);
      setDetailError(false);
    } catch {
      if (reqSeq === detailReqSeqRef.current && selectedIdRef.current === id) {
        if (!silent) setActiveConversation(null);
        setDetailError(true);
      }
    } finally {
      if (reqSeq === detailReqSeqRef.current) setDetailLoading(false);
    }
  }, []);

  const refreshAll = useCallback(
    async (options?: { silent?: boolean; preserveLoadedCount?: boolean }) => {
      setRefreshTick((t) => t + 1);
      await Promise.all([refreshMeta(), refreshList(options)]);
    },
    [refreshMeta, refreshList]
  );

  // Initial boot
  useEffect(() => {
    let mounted = true;
    void (async () => {
      await initApiBase();
      if (!mounted) return;
      const params = new URLSearchParams(window.location.search);
      const urlView = params.get('view') as ActiveView | null;
      if (
        urlView &&
        ['conversations', 'starred', 'attachments', 'relay', 'agents', 'import', 'mcp', 'settings'].includes(
          urlView
        )
      ) {
        setActiveView(urlView);
      }
      const urlQuery = params.get('q');
      if (urlQuery) {
        setSearchQuery(urlQuery);
        setDebouncedQuery(urlQuery);
      }
      try {
        const cfg = await fetchConfig();
        if (mounted) setConfig(cfg);
      } catch {
        // use fallback
      }
      if (mounted) {
        await refreshMeta();
        if (mounted) setReady(true);
      }
    })();
    return () => {
      mounted = false;
    };
  }, [refreshMeta]);

  // Reload list when filter/query changes after ready
  useEffect(() => {
    if (!ready) return;
    void refreshList();
  }, [ready, listScope, refreshList]);

  // Load selected conversation detail
  useEffect(() => {
    setContinuation(null);
    if (!selectedId) {
      setReaderOnly(false);
      detailReqSeqRef.current++;
      setActiveConversation(null);
      setDetailLoading(false);
      setDetailError(false);
      return;
    }
    void loadDetail(selectedId);
  }, [selectedId, loadDetail]);

  // Real-time SSE subscription with debounced batching + auto-reconnect
  useEffect(() => {
    if (!ready) return;

    let flushTimer: ReturnType<typeof setTimeout> | null = null;
    const pending = {
      needMeta: false,
      needList: false,
      needConfig: false,
      needAllDetail: false,
      backupRestored: false,
      upsertedIds: new Set<string>(),
      deletedIds: new Set<string>(),
    };

    const flush = () => {
      flushTimer = null;
      const snapshot = {
        needMeta: pending.needMeta,
        needList: pending.needList,
        needConfig: pending.needConfig,
        needAllDetail: pending.needAllDetail,
        backupRestored: pending.backupRestored,
        upsertedIds: new Set(pending.upsertedIds),
        deletedIds: new Set(pending.deletedIds),
      };
      pending.needMeta = false;
      pending.needList = false;
      pending.needConfig = false;
      pending.needAllDetail = false;
      pending.backupRestored = false;
      pending.upsertedIds.clear();
      pending.deletedIds.clear();

      if (snapshot.needMeta) {
        void refreshMeta();
      }
      if (snapshot.needConfig) {
        void fetchConfig()
          .then((cfg) => {
            setConfig(cfg);
            void window.memodockDesktop?.syncTrayMenu();
          })
          .catch(() => {
            // ignore
          });
      }
      if (snapshot.needList) {
        setRefreshTick((t) => t + 1);
        void refreshList({ silent: true, preserveLoadedCount: !snapshot.backupRestored });
      }

      const curId = selectedIdRef.current;
      if (curId) {
        if (snapshot.deletedIds.has(curId)) {
          setSelectedId(null);
          setActiveConversation(null);
        } else if (
          snapshot.backupRestored ||
          snapshot.needAllDetail ||
          snapshot.upsertedIds.has(curId)
        ) {
          void loadDetail(curId, true);
        }
      }
    };

    const enqueueEvent = (ev: ServerUpdateEvent) => {
      switch (ev.type) {
        case 'conversation_upserted': {
          pending.needMeta = true;
          pending.needList = true;
          const targetId = ev.conversationId || ev.id;
          if (targetId) {
            pending.upsertedIds.add(targetId);
          } else if (ev.ids?.length) {
            for (const id of ev.ids) pending.upsertedIds.add(id);
          } else {
            pending.needAllDetail = true;
          }
          break;
        }
        case 'conversation_deleted': {
          pending.needMeta = true;
          pending.needList = true;
          if (ev.conversationId) pending.deletedIds.add(ev.conversationId);
          if (ev.id) pending.deletedIds.add(ev.id);
          if (Array.isArray(ev.ids)) {
            for (const dId of ev.ids) pending.deletedIds.add(dId);
          }
          break;
        }
        case 'sync_completed': {
          pending.needMeta = true;
          if ((ev.totalSynced ?? ev.summary?.totalSynced) !== 0) {
            pending.needList = true;
            pending.needAllDetail = true;
          }
          if (ev.summary) {
            setLastSync(ev.summary);
          }
          break;
        }
        case 'config_changed': {
          pending.needConfig = true;
          break;
        }
        case 'backup_restored': {
          pending.needMeta = true;
          pending.needList = true;
          pending.needConfig = true;
          pending.backupRestored = true;
          break;
        }
        case 'recall_recorded': {
          setRefreshTick((t) => t + 1);
          break;
        }
      }

      if (flushTimer === null) flushTimer = setTimeout(flush, 260);
    };

    let reconnecting = false;
    const unsubscribe = subscribeServerEvents(enqueueEvent, (connected) => {
      sseConnectedRef.current = connected;
      if (connected) {
        setServerOnline(true);
        if (reconnecting) {
          pending.needConfig = true;
          pending.needList = true;
          pending.needMeta = true;
          pending.needAllDetail = true;
          if (flushTimer === null) flushTimer = setTimeout(flush, 0);
        }
      } else {
        void refreshMeta();
      }
      reconnecting = !connected;
    });

    // Lightweight fallback health poll only when SSE is disconnected
    const fallbackTimer = setInterval(() => {
      if (!sseConnectedRef.current && document.visibilityState === 'visible') {
        void refreshMeta();
      }
    }, 20000);

    return () => {
      if (flushTimer !== null) {
        clearTimeout(flushTimer);
      }
      clearInterval(fallbackTimer);
      sseConnectedRef.current = false;
      unsubscribe();
    };
  }, [ready, refreshMeta, refreshList, loadDetail]);

  const resetFilters = useCallback(() => {
    setDesktopTarget(null);
    setSelectedPlatform('all');
    setSelectedTag('');
    setTimeRange('all');
  }, []);

  const handleSelectView = useCallback((view: ActiveView, platform: PlatformId | 'all' = 'all') => {
    setEvidence(null);
    setDesktopTarget(null);
    setRelayFocus(null);
    setReaderOnly(false);
    setActiveView(view);
    if (view === 'conversations' || view === 'starred') {
      setSearchQuery('');
      setDebouncedQuery('');
      setSelectedPlatform(platform);
      setSelectedTag('');
      setTimeRange('all');
    }
  }, []);

  const handleJumpToConversation = useCallback((conversationId: string) => {
    handleSelectView('conversations');
    setSelectedId(conversationId);
    setReaderOnly(embedded);
  }, [handleSelectView, embedded]);

  const reportSync = useCallback((summary: AgentSyncSummary, name: string) => {
    const errors = summary.results.filter((r) => r.errors.length > 0);
    if (errors.length) {
      notify(`${name}更新了${summary.totalSynced}条对话，${errors.length}个来源有异常，请查看同步管理`, 'error');
    } else if (summary.totalSynced > 0) {
      notify(`${name}新增或更新了${summary.totalSynced}条对话`, 'success');
    } else if (!summary.results.length) {
      notify('没有可同步的来源，请检查同步管理中的开关', 'info');
    } else {
      notify(`${name}没有发现新对话`, 'info');
    }
  }, [notify]);

  const finishSync = useCallback(async (summary: AgentSyncSummary) => {
    setLastSync(summary);
    if (sseConnectedRef.current || !summary.totalSynced) return;
    await refreshAll({ silent: true, preserveLoadedCount: true });
    if (selectedIdRef.current) await loadDetail(selectedIdRef.current, true);
  }, [refreshAll, loadDetail]);

  const openCommands = useCallback(() => {
    if (document.querySelector('.modal-backdrop, .lightbox-backdrop')) return;
    document.querySelector<HTMLElement>(':popover-open')?.hidePopover();
    setCmdOpen(true);
  }, []);

  // 全局快捷键 (Cmd+K) 和宿主事件。等本机地址和授权信息就绪后再接收首次跳转。
  useEffect(() => {
    if (!ready) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (!e.isComposing && (e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        openCommands();
      }
    };
    window.addEventListener('keydown', onKeyDown);

    const offSync = window.memodockDesktop?.onSyncCompleted((summary) => {
      void finishSync(summary);
      if (summary.totalSynced || summary.results.some((item) => item.errors.length)) {
        reportSync(summary, '后台同步');
      }
    });
    const offConfig = window.memodockDesktop?.onConfigChanged((partialCfg) => {
      setConfig((prev) => ({ ...prev, ...partialCfg }));
    });
    const offCmd = window.memodockDesktop?.onOpenCommandPalette(openCommands);
    const offNav = window.memodockDesktop?.onNavigate((view, conversationId, context) => {
      setCmdOpen(false);
      setLightboxItem(null);
      setContinuation(null);
      if (view === 'conversations' || view === 'starred') {
        const platform = context?.platform;
        handleSelectView(view === 'starred' || context?.starred ? 'starred' : 'conversations',
          platform && Object.hasOwn(PLATFORM_MAP, platform) ? platform : 'all');
        const query = context?.query || '';
        setSearchQuery(query);
        setDebouncedQuery(query.trim());
        if (conversationId) {
          setReaderOnly(true);
          setDesktopTarget({ conversationId, messageId: context?.messageId });
          setSelectedId(conversationId);
          if (selectedIdRef.current === conversationId) void loadDetail(conversationId);
        }
        return;
      }
      if (
        ['conversations', 'starred', 'attachments', 'relay', 'agents', 'import', 'mcp', 'settings'].includes(
          view
        )
      ) {
        handleSelectView(view as ActiveView);
      }
    });

    return () => {
      window.removeEventListener('keydown', onKeyDown);
      offSync?.();
      offConfig?.();
      offCmd?.();
      offNav?.();
    };
  }, [ready, finishSync, handleSelectView, loadDetail, reportSync, openCommands]);

  const handleUpdateConfig = async (partial: Partial<MemoDockConfig>) => {
    try {
      const next = await updateConfig(partial);
      setConfig(next);
      void window.memodockDesktop?.syncTrayMenu();
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存设置失败', 'error');
    }
  };

  const handleChangeTheme = (theme: ThemeMode) => {
    setConfig((prev) => ({ ...prev, theme }));
    void updateConfig({ theme }).catch(() => {
      // ignore if offline
      notify('外观只在当前窗口生效，未能保存到本机', 'error');
    });
  };

  const handleSyncAgents = async (agent?: LocalAgentId) => {
    if (syncing || syncingAgent) return;
    if (agent) setSyncingAgent(agent);
    else setSyncing(true);
    try {
      const summary = await syncLocalAgentsNow(agent);
      await finishSync(summary);
      reportSync(summary, agent ? PLATFORM_MAP[agent].name : '本地同步');
    } catch (err) {
      notify(err instanceof Error ? err.message : '同步本地Agent失败', 'error');
    } finally {
      setSyncing(false);
      setSyncingAgent(null);
    }
  };

  const handleToggleStar = async (id: string) => {
    try {
      const res = await toggleConversationStar(id);
      setConversations((prev) =>
        prev.map((c) => (c.id === id ? { ...c, starred: res.starred } : c))
      );
      setActiveConversation((prev) =>
        prev && prev.id === id ? { ...prev, starred: res.starred } : prev
      );
      void refreshMeta();
      if (activeView === 'starred' && !res.starred) {
        if (desktopIdRef.current === id) setDesktopTarget(null);
        void refreshList({ silent: true, preserveLoadedCount: true });
      }
    } catch (err) {
      notify(err instanceof Error ? err.message : '操作失败', 'error');
    }
  };

  const handleRenameConversation = async (id: string, title: string) => {
    const clean = title.trim();
    if (!clean) return;
    try {
      const res = await patchConversation(id, { title: clean });
      const nextTitle = res.title || clean;
      setConversations((prev) =>
        prev.map((c) => (c.id === id ? { ...c, title: nextTitle } : c))
      );
      setActiveConversation((prev) =>
        prev && prev.id === id ? { ...prev, title: nextTitle } : prev
      );
      notify('对话标题已更新', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '重命名对话失败', 'error');
      throw err;
    }
  };

  const handleUpdateTags = async (id: string, nextTags: string[]) => {
    try {
      const res = await updateConversationTags(id, nextTags);
      setActiveConversation((prev) => (prev && prev.id === id ? { ...prev, tags: res.tags } : prev));
      setConversations((prev) => prev.map((c) => (c.id === id ? { ...c, tags: res.tags } : c)));
      void refreshMeta();
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新标签失败', 'error');
    }
  };

  const handleDeleteConversation = async (id: string) => {
    try {
      await deleteConversation(id);
      notify('对话已删除', 'success');
      if (selectedIdRef.current === id) {
        setSelectedId(null);
        setActiveConversation(null);
      }
      await refreshAll({ silent: true, preserveLoadedCount: true });
    } catch (err) {
      notify(err instanceof Error ? err.message : '删除失败', 'error');
    }
  };

  const handleExportMarkdown = async (conv: ConversationDetail) => {
    try {
      const md = await fetchConversationMarkdown(conv.id);
      const safeName = (conv.title || 'conversation').replace(/[\\/:*?"<>|]/g, '-').slice(0, 60);
      triggerBrowserDownload(new Blob([md], { type: 'text/markdown;charset=utf-8' }), `${safeName}.md`);
      notify('已导出Markdown文件', 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '导出Markdown失败', 'error');
    }
  };

  const handleBatchStar = async (ids: string[], starred: boolean) => {
    const { affected = ids.length } = await batchOperateConversations({
      ids,
      action: starred ? 'star' : 'unstar',
    });
    notify(starred ? `已为${affected}条对话添加星标` : `已取消${affected}条对话的星标`, 'success');
    setActiveConversation((prev) => (prev && ids.includes(prev.id) ? { ...prev, starred } : prev));
    await refreshAll({ silent: true, preserveLoadedCount: true });
  };

  const handleBatchAddTag = async (ids: string[], tag: string) => {
    const clean = tag.trim();
    if (!clean) return;
    const { affected = ids.length } = await batchOperateConversations({ ids, action: 'addTag', tag: clean });
    notify(`已为${affected}条对话添加标签#${clean}`, 'success');
    await refreshAll({ silent: true, preserveLoadedCount: true });
    if (selectedId && ids.includes(selectedId)) {
      void loadDetail(selectedId, true);
    }
  };

  const handleBatchExportZip = async (ids: string[]) => {
    const blob = await exportZipBlob(ids);
    triggerBrowserDownload(
      blob,
      `memodock-selected-${ids.length}-${new Date().toISOString().slice(0, 10)}.zip`
    );
    notify(`已打包导出${ids.length}条对话ZIP`, 'success');
  };

  const handleBatchDelete = async (ids: string[]) => {
    const { affected = ids.length } = await batchOperateConversations({ ids, action: 'delete' });
    if (selectedIdRef.current && ids.includes(selectedIdRef.current)) {
      setSelectedId(null);
      setActiveConversation(null);
    }
    notify(`已删除${affected}条对话`, 'success');
    await refreshAll({ silent: true, preserveLoadedCount: true });
  };

  const handleBackupNow = async () => {
    try {
      const b = await createSnapshotBackup();
      await refreshAll({ silent: true, preserveLoadedCount: true });
      notify(`热备份创建成功（${formatBytes(b.sizeBytes)}）`, 'success');
    } catch (err) {
      notify(err instanceof Error ? err.message : '备份失败', 'error');
    }
  };

  const handleSelectTag = (tag: string) => {
    handleSelectView('conversations');
    setSelectedTag(tag);
  };

  const jumpToEvidence = (target: EvidenceTarget) => {
    handleJumpToConversation(target.conversationId);
    // Stdio 或独立导入进程可能重写已打开的对话，定位前需重新读取原文。
    if (selectedIdRef.current === target.conversationId) void loadDetail(target.conversationId);
    setEvidence(target);
  };

  const listTitle = useMemo(() => {
    if (activeView === 'starred') return '已星标';
    if (selectedTag) return `#${selectedTag}`;
    if (selectedPlatform !== 'all') {
      return PLATFORM_MAP[selectedPlatform]?.name || selectedPlatform;
    }
    return '全部对话';
  }, [activeView, selectedPlatform, selectedTag]);

  const listItems = useMemo<SearchResultItem[]>(() => {
    if ((unfiltered || desktopId === selectedId) && !listError && activeConversation && activeConversation.id === selectedId &&
      !conversations.some((item) => item.id === selectedId)) {
      return [{ ...activeConversation, snippet: '', matchedField: 'none' }, ...conversations];
    }
    return conversations;
  }, [activeConversation, selectedId, conversations, unfiltered, desktopId, listError]);
  const hasMoreConversations = conversations.length < totalCount;

  return (
    <div className={embedded ? 'app-shell embedded' : 'app-shell'}>
      {!embedded && <Sidebar
        collapsed={sidebarCollapsed}
        inactive={dialogOpen}
        onToggleCollapse={() => setSidebarCollapsed((v) => !v)}
        activeView={activeView}
        selectedPlatform={selectedPlatform}
        selectedTag={selectedTag}
        stats={stats}
        tags={tags}
        serverOnline={serverOnline}
        theme={config.theme}
        onSelectView={handleSelectView}
        onSelectTag={handleSelectTag}
        onOpenCommandPalette={openCommands}
        onChangeTheme={handleChangeTheme}
      />}

      <div className="main-area" inert={dialogOpen}>
        {showWorkbench && (
          <>
            {showList && <ConversationList
              sidebarCollapsed={sidebarCollapsed}
              onExpandSidebar={() => setSidebarCollapsed(false)}
              title={listTitle}
              items={listItems}
              locatedId={listItems !== conversations ? selectedId ?? undefined : undefined}
              error={listError}
              onRetry={() => void refreshList()}
              onNotify={notify}
              total={totalCount}
              loading={!ready || listLoading || searchQuery.trim() !== debouncedQuery}
              hasMore={hasMoreConversations}
              loadingMore={loadingMore}
              onLoadMore={() => void handleLoadMore()}
              syncing={syncing || !!syncingAgent}
              query={searchQuery}
              onQueryChange={(value) => { setEvidence(null); setDesktopTarget(null); setSearchQuery(value); }}
              timeRange={timeRange}
              onTimeRangeChange={(value) => { setEvidence(null); setDesktopTarget(null); setTimeRange(value); }}
              selectedPlatform={selectedPlatform}
              onPlatformChange={(value) => { setEvidence(null); setDesktopTarget(null); setSelectedPlatform(value); }}
              selectedTag={selectedTag}
              tags={embedded ? tags : undefined}
              onTagChange={(tag) => { setEvidence(null); setDesktopTarget(null); setSelectedTag(tag); }}
              onResetFilters={resetFilters}
              selectedId={selectedId}
              onSelect={(id) => {
                setEvidence(null);
                if (id !== desktopId) setDesktopTarget(null);
                setSelectedId(id);
              }}
              onToggleStar={(id) => void handleToggleStar(id)}
              onQuickSync={() => void handleSyncAgents()}
              onBatchStar={(ids) => handleBatchStar(ids, true)}
              onBatchUnstar={(ids) => handleBatchStar(ids, false)}
              onBatchAddTag={handleBatchAddTag}
              onBatchExportZip={handleBatchExportZip}
              onBatchDelete={handleBatchDelete}
            />}

            <ConversationReader
              desktopReading={embedded ? { active: readerOnly, onChange: setReaderOnly } : undefined}
              evidence={evidence}
              desktopTarget={desktopId === selectedId ? desktopTarget : null}
              onBackToEvidence={() => handleSelectView(evidence?.origin === 'mcp' ? 'mcp' : 'relay')}
              onAddToRelay={(conv, msg) => {
                handleSelectView('relay');
                setRelayFocus({ conversationId: conv.id, messageId: msg.id, content: msg.content });
              }}
              conversation={activeConversation?.id === selectedId ? activeConversation : null}
              loading={!ready || detailLoading || (!selectedId && listLoading) ||
                (!!selectedId && activeConversation?.id !== selectedId && !detailError)}
              listError={showList && listError}
              error={detailError}
              onRetry={() => {
                if (listError) void refreshList();
                if (selectedId && detailError) void loadDetail(selectedId);
              }}
              onNavigate={handleSelectView}
              filtered={!unfiltered}
              onClearSearch={() => { setDesktopTarget(null); setSearchQuery(''); }}
              searchQuery={debouncedQuery}
              onToggleStar={(id) => void handleToggleStar(id)}
              onRenameConversation={handleRenameConversation}
              onUpdateTags={handleUpdateTags}
              onOpenContinuation={() => setContinuation(activeConversation)}
              onExportMarkdown={(c) => void handleExportMarkdown(c)}
              onDelete={handleDeleteConversation}
              onOpenLightbox={(att, convTitle, convId) =>
                setLightboxItem({ attachment: att, conversationTitle: convTitle, conversationId: convId })
              }
              onNotify={notify}
            />
          </>
        )}

        {activeView === 'attachments' && (
          <AttachmentsView
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            refreshTick={refreshTick}
            onOpenLightbox={(att, convTitle, convId) =>
              setLightboxItem({ attachment: att, conversationTitle: convTitle, conversationId: convId })
            }
            onJumpToConversation={handleJumpToConversation}
          />
        )}

        {activeView === 'agents' && (
          <AgentSyncCenter
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            config={config}
            stats={stats}
            lastSync={lastSync}
            syncing={syncing}
            syncingAgent={syncingAgent}
            refreshTick={refreshTick}
            onUpdateConfig={handleUpdateConfig}
            onSyncNow={() => handleSyncAgents()}
            onSyncSingleAgent={handleSyncAgents}
          />
        )}

        {activeView === 'import' && (
          <ImportCenter
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            onImportSuccess={() => refreshAll()}
            onGoToConversations={() => handleSelectView('conversations', 'all')}
            onNotify={notify}
          />
        )}

        {(activeView === 'relay' || evidence?.origin === 'relay') && (
          <ProjectRelay
            hidden={activeView !== 'relay'}
            focus={relayFocus}
            onRefresh={() => void refreshAll({ silent: true })}
            refreshTick={refreshTick}
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            onJump={jumpToEvidence}
            onNotify={notify}
          />
        )}

        {(activeView === 'mcp' || evidence?.origin === 'mcp') && (
          <McpHub
            hidden={activeView !== 'mcp'}
            pairingRequired={Boolean(config.requirePairingToken)}
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            refreshTick={refreshTick}
            onJumpToConversation={jumpToEvidence}
            onNotify={notify}
          />
        )}

        {activeView === 'settings' && (
          <SettingsHealthView
            sidebarCollapsed={sidebarCollapsed}
            onExpandSidebar={() => setSidebarCollapsed(false)}
            stats={stats}
            config={config}
            refreshTick={refreshTick}
            onUpdateConfig={handleUpdateConfig}
            onChangeTheme={handleChangeTheme}
            onRefreshAll={() => refreshAll()}
            onNotify={notify}
          />
        )}
      </div>

      {continuation && (
        <ContinuationModal
          conversation={continuation}
          onClose={() => setContinuation(null)}
          onNotify={notify}
        />
      )}

      <CommandPalette
        open={cmdOpen}
        onClose={() => setCmdOpen(false)}
        onSelectConversation={handleJumpToConversation}
        onNavigate={(v) => handleSelectView(v)}
        onSyncAgents={() => void handleSyncAgents()}
        onBackupNow={() => void handleBackupNow()}
        onChangeTheme={handleChangeTheme}
        currentTheme={config.theme}
      />

      <Lightbox
        item={lightboxItem}
        onClose={() => setLightboxItem(null)}
        onJumpToConversation={handleJumpToConversation}
      />

      <div className="toast-stack" aria-live="polite">
        {embedded && ready && !serverOnline && (
          <div className="toast-item error"><XCircle size={15} color="var(--danger)" />本地服务未连接</div>
        )}
        {toasts.map((t) => (
          <div key={t.id} className={`toast-item ${t.type}`}>
            {t.type === 'success' && <CheckCircle2 size={15} style={{ color: 'var(--success)' }} />}
            {t.type === 'error' && <XCircle size={15} style={{ color: 'var(--danger)' }} />}
            {t.type === 'info' && <Info size={15} style={{ color: 'var(--accent)' }} />}
            <span>{t.text}</span>
          </div>
        ))}
      </div>
    </div>
  );
};
