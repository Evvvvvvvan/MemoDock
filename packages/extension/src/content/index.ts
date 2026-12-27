import { ui, platformLabel } from '../shared/language';
import {
  buildContinuationPromptFromConversation,
  buildMarkdownFromConversation,
  hashString,
  sanitizeFilename,
} from '../shared/formatters';
import {
  BackgroundRequest,
  ContentRequest,
  CurrentTabStatus,
  DEFAULT_EXTENSION_SETTINGS,
  ExtensionSettings,
  InsertTextResponse,
  MessageInput,
  PlatformId,
  SyncResponse,
  SyncVisualState,
  UpsertConversationInput,
} from '../shared/types';
import { findAdapterForPage, PlatformAdapter } from './adapters';
import { fillNewChat, insertTextIntoAiComposer } from './composer';
import { FloatingStatusPill } from './floating-pill';

const DEBOUNCE_QUIET_MS = 1600;
const STREAMING_RECHECK_MS = 1200;
const URL_WATCH_INTERVAL_MS = 700;
const ROUTE_STABILITY_MAX_MS = 3500;
const ROUTE_STABILITY_POLL_MS = 350;
const FALLBACK_MIGRATION_WINDOW_MS = 15 * 60 * 1000;

interface FallbackSyncTracker {
  platform: PlatformId;
  externalId: string;
  firstUserFingerprint: string;
  syncedAtMs: number;
}

function computeFirstUserFingerprint(messages: MessageInput[]): string {
  const firstUser =
    messages.find((m) => m.role === 'user' && m.content.trim().length > 0) ||
    messages.find((m) => m.content.trim().length > 0);
  if (!firstUser) return '';
  const normalized = firstUser.content.replace(/\s+/g, ' ').trim().slice(0, 200);
  return hashString(normalized);
}

class MemoDockContentSync {
  private adapter: PlatformAdapter | null = null;
  private pill: FloatingStatusPill | null = null;
  private observer: MutationObserver | null = null;
  private debounceTimer: number | null = null;
  private urlWatchTimer: number | null = null;

  private settings: ExtensionSettings = { ...DEFAULT_EXTENSION_SETTINGS };
  private lastUrl = '';
  private lastConvId = '';
  private lastContentHash = '';
  private lastSyncState: SyncVisualState = 'idle';
  private lastSyncedAt: string | undefined;
  private lastMessageCount = 0;
  private lastTitle = '';
  private lastPendingCount = 0;
  private isSyncingNow = false;
  private lastFallbackSync: FallbackSyncTracker | null = null;

  public async start(): Promise<void> {
    this.settings = await this.loadSettings();
    this.setupChromeListeners();
    this.setupNavigationHooks();
    this.evaluateCurrentUrl(window.location.href, true);
  }

  private async loadSettings(): Promise<ExtensionSettings> {
    try {
      const res = (await chrome.runtime.sendMessage({
        type: 'GET_SETTINGS',
      } as BackgroundRequest)) as ExtensionSettings | undefined;
      if (res && typeof res.port === 'number') {
        return {
          ...DEFAULT_EXTENSION_SETTINGS,
          ...res,
          pausedPlatforms: res.pausedPlatforms || {},
        };
      }
    } catch {
      // use defaults
    }
    return { ...DEFAULT_EXTENSION_SETTINGS, pausedPlatforms: {} };
  }

  private isCurrentPlatformPaused(): boolean {
    if (!this.adapter) return false;
    return Boolean(this.settings.pausedPlatforms?.[this.adapter.platform]);
  }

  private isAutoSyncActive(): boolean {
    return this.settings.autoSync && !this.isCurrentPlatformPaused();
  }

  private evaluateCurrentUrl(rawUrl: string, forceInit = false): void {
    const matched = findAdapterForPage(rawUrl, document);
    const adapterStateChanged = (this.adapter?.platform ?? null) !== (matched?.platform ?? null);
    if (!forceInit && rawUrl === this.lastUrl && !adapterStateChanged) return;
    this.lastUrl = rawUrl;

    if (!matched) {
      this.teardownActivePage();
      return;
    }

    const adapterChanged = this.adapter?.platform !== matched.platform;
    this.adapter = matched;
    if (adapterChanged) {
      this.lastFallbackSync = null;
    }

    if (!this.pill) {
      this.pill = new FloatingStatusPill({
        onSyncNow: () => this.syncCurrentConversation(true),
        onOpenSidePanel: () => this.openSidePanel(),
        onInsertContinuePrompt: () => this.insertContinuePrompt(),
        onCopyContinuePrompt: () => this.copyContinuePrompt(),
        onExportMarkdown: () => this.exportCurrentMarkdown(),
        onTogglePlatformPause: () => this.toggleCurrentPlatformPause(),
        onHidePill: () => this.hidePill(),
      });
      this.pill.mount();
      this.pill.setVisible(this.settings.showFloatingPill);
    }

    if (adapterChanged || forceInit) {
      this.startDomObserver();
    }

    // Check if explicit/current conversation ID changed on SPA route switch
    const nextConvId = this.safeGetConversationId();
    if (adapterChanged || nextConvId !== this.lastConvId) {
      this.lastConvId = nextConvId;
      this.lastContentHash = '';
      this.lastTitle = '';
      this.lastSyncState = this.isCurrentPlatformPaused() ? 'paused' : 'idle';
      this.lastMessageCount = 0;
      this.lastSyncedAt = undefined;
      this.refreshPillStatus();
    } else if (forceInit) {
      this.refreshPillStatus();
    }

    if (this.isAutoSyncActive()) {
      this.scheduleSync(1200);
    }
  }

  private teardownActivePage(): void {
    this.adapter = null;
    this.lastFallbackSync = null;
    this.observer?.disconnect();
    this.observer = null;
    if (this.debounceTimer !== null) {
      window.clearTimeout(this.debounceTimer);
      this.debounceTimer = null;
    }
    this.pill?.destroy();
    this.pill = null;
  }

  private startDomObserver(): void {
    this.observer?.disconnect();
    const target = document.body || document.documentElement;
    if (!target) return;

    this.observer = new MutationObserver((mutations) => {
      if (!this.adapter) return;
      // Ignore mutations inside our own floating pill host
      const relevant = mutations.some((m) => {
        const node = m.target as Node;
        if (node instanceof Element && node.id === 'memodock-floating-pill-host') return false;
        return true;
      });
      if (!relevant) return;

      // Also detect SPA route transitions immediately on DOM changes
      if (window.location.href !== this.lastUrl) {
        this.evaluateCurrentUrl(window.location.href);
        return;
      }

      if (!this.isAutoSyncActive()) return;
      this.scheduleSync(DEBOUNCE_QUIET_MS);
    });

    this.observer.observe(target, {
      childList: true,
      subtree: true,
      characterData: true,
    });
  }

  private setupNavigationHooks(): void {
    window.addEventListener('popstate', () => this.evaluateCurrentUrl(window.location.href));
    window.addEventListener('hashchange', () => this.evaluateCurrentUrl(window.location.href));

    this.urlWatchTimer = window.setInterval(() => {
      const currentHref = window.location.href;
      if (currentHref !== this.lastUrl) {
        this.evaluateCurrentUrl(currentHref);
        return;
      }
      // On shared-route hosts like google.com/search, re-check DOM-gated AI Mode activation/teardown
      if (/^https:\/\/(www\.)?google\.com\/search/i.test(currentHref)) {
        const matched = findAdapterForPage(currentHref, document);
        if ((matched?.platform ?? null) !== (this.adapter?.platform ?? null)) {
          this.evaluateCurrentUrl(currentHref, true);
        }
      }
    }, URL_WATCH_INTERVAL_MS);
  }

  private setupChromeListeners(): void {
    chrome.runtime.onMessage.addListener(
      (
        msg: ContentRequest,
        _sender: chrome.runtime.MessageSender,
        sendResponse: (resp: unknown) => void
      ) => {
        const handle = async (): Promise<unknown> => {
          switch (msg.type) {
            case 'GET_TAB_STATUS':
              return this.getTabStatus();
            case 'SYNC_NOW':
              await this.syncCurrentConversation(true);
              return this.getTabStatus();
            case 'COPY_CONTINUE_PROMPT':
              return { ok: await this.copyContinuePrompt() };
            case 'INSERT_CONTINUE_PROMPT':
              return { ok: await this.insertContinuePrompt() };
            case 'WEB_HANDOFF': {
              if (_sender.id !== chrome.runtime.id || window !== window.top) return 'wrongPage';
              const status = await fillNewChat(this.adapter, msg.target, msg.origin, msg.text);
              if (status === 'filled') this.pill?.showToast(ui('insertedDraft'));
              return status;
            }
            case 'INSERT_TEXT_TO_INPUT':
              return this.handleInsertTextToInput(msg.text);
            case 'EXPORT_MARKDOWN':
              return { ok: await this.exportCurrentMarkdown() };
            case 'SET_PILL_VISIBLE':
              this.settings.showFloatingPill = msg.visible;
              this.pill?.setVisible(msg.visible);
              return { ok: true, visible: msg.visible };
            case 'URL_CHANGED':
              this.evaluateCurrentUrl(msg.url || window.location.href);
              return { ok: true };
            default:
              return { ok: false };
          }
        };

        handle()
          .then((res) => sendResponse(res))
          .catch((err) => sendResponse({ ok: false, error: err instanceof Error ? err.message : 'Error' }));
        return true;
      }
    );

    chrome.storage.onChanged.addListener((changes, areaName) => {
      if (areaName !== 'local') return;
      if (changes.memodock_settings?.newValue) {
        const wasPaused = this.isCurrentPlatformPaused();
        const next = changes.memodock_settings.newValue as ExtensionSettings;
        this.settings = {
          ...DEFAULT_EXTENSION_SETTINGS,
          ...next,
          pausedPlatforms: next.pausedPlatforms || {},
          authToken: undefined,
        };
        this.pill?.setVisible(this.settings.showFloatingPill);
        const nowPaused = this.isCurrentPlatformPaused();
        if (nowPaused) {
          if (this.debounceTimer !== null) {
            window.clearTimeout(this.debounceTimer);
            this.debounceTimer = null;
          }
        } else if (wasPaused && this.isAutoSyncActive()) {
          this.scheduleSync(600);
        }
        this.refreshPillStatus();
      }
    });
  }

  private scheduleSync(delayMs: number): void {
    if (this.debounceTimer !== null) {
      window.clearTimeout(this.debounceTimer);
    }
    this.debounceTimer = window.setTimeout(() => {
      this.debounceTimer = null;
      void this.syncCurrentConversation(false);
    }, delayMs);
  }

  private safeGetExplicitConversationId(rawUrl = window.location.href): string | null {
    if (!this.adapter) return null;
    try {
      return this.adapter.getExplicitConversationId(new URL(rawUrl), document) || null;
    } catch {
      return null;
    }
  }

  private safeGetConversationId(rawUrl = window.location.href): string {
    if (!this.adapter) return '';
    try {
      return this.adapter.getConversationId(new URL(rawUrl), document) || '';
    } catch {
      return '';
    }
  }

  /**
   * Waits up to ROUTE_STABILITY_MAX_MS (3.5s) on unassigned homepage / new-chat URLs
   * so SPA platforms (ChatGPT, Claude, Gemini, DeepSeek, etc.) finish assigning their real conversation URL ID.
   */
  private async waitForRouteStability(): Promise<'explicit' | 'timeout' | 'aborted'> {
    if (!this.adapter) return 'aborted';
    const startPlatform = this.adapter.platform;
    const deadline = Date.now() + ROUTE_STABILITY_MAX_MS;

    while (Date.now() < deadline) {
      if (!this.adapter || this.adapter.platform !== startPlatform) {
        return 'aborted';
      }
      if (this.adapter.isStreaming(document)) {
        return 'aborted';
      }
      const explicitId = this.safeGetExplicitConversationId(window.location.href);
      if (explicitId) {
        this.lastUrl = window.location.href;
        return 'explicit';
      }
      await new Promise((resolve) => window.setTimeout(resolve, ROUTE_STABILITY_POLL_MS));
    }

    if (!this.adapter || this.adapter.platform !== startPlatform || this.adapter.isStreaming(document)) {
      return 'aborted';
    }
    return this.safeGetExplicitConversationId(window.location.href) ? 'explicit' : 'timeout';
  }

  private async extractPayload(): Promise<{
    payload: UpsertConversationInput;
    hasExplicitId: boolean;
    firstUserFingerprint: string;
  } | null> {
    if (!this.adapter) return null;
    const adapter = this.adapter;
    const href = window.location.href;
    const urlObj = new URL(href);
    const explicitId = adapter.getExplicitConversationId(urlObj, document);
    const messages = await adapter.extractMessages(document);
    // 提取附件期间可能已经切换会话，避免把上一页的正文和新标题一起保存。
    if (this.adapter !== adapter || window.location.href !== href || this.safeGetExplicitConversationId() !== explicitId) {
      if (this.adapter && this.isAutoSyncActive()) this.scheduleSync(DEBOUNCE_QUIET_MS);
      return null;
    }
    if (!messages || messages.length === 0) return null;

    const hasExplicitId = Boolean(explicitId);
    const firstUserFingerprint = computeFirstUserFingerprint(messages);

    let externalId = explicitId;
    if (!externalId) {
      const seed = messages[0]?.content?.slice(0, 120) || window.location.pathname;
      externalId = `${this.adapter.platform}-${hashString(`${urlObj.origin}${urlObj.pathname}|${seed}`)}`;
    }

    const title = this.adapter.getTitle(document, messages);
    const model = this.adapter.getModel?.(document) || '';

    const payload: UpsertConversationInput = {
      externalId,
      sourceKind: 'web_dom',
      platform: this.adapter.platform,
      title,
      url: window.location.href,
      model,
      updatedAt: new Date().toISOString(),
      messages,
    };

    // If this tab previously synced under a temporary fallback ID and now gained an explicit URL ID
    // for the same conversation (matching first user prompt), tell backend & local storage to migrate it
    if (
      hasExplicitId &&
      this.lastFallbackSync &&
      this.lastFallbackSync.platform === this.adapter.platform &&
      this.lastFallbackSync.externalId !== externalId &&
      Date.now() - this.lastFallbackSync.syncedAtMs < FALLBACK_MIGRATION_WINDOW_MS &&
      this.lastFallbackSync.firstUserFingerprint &&
      this.lastFallbackSync.firstUserFingerprint === firstUserFingerprint
    ) {
      payload.previousExternalId = this.lastFallbackSync.externalId;
    }

    return { payload, hasExplicitId, firstUserFingerprint };
  }

  private computePayloadHash(payload: UpsertConversationInput): string {
    const compact = {
      id: payload.externalId,
      prev: payload.previousExternalId || '',
      title: payload.title,
      model: payload.model || '',
      messages: payload.messages.map((m: MessageInput) => ({
        i: m.externalId || '',
        r: m.role,
        c: m.content,
        t: m.thinking || '',
        // 原件可能晚于链接和文件名加载，摘要参与判断，避免把整段图片内容再拼进快照。
        a: m.attachments?.map((att) => [
          att.sourceUrl, att.filename, att.mimeType, att.dataUrl && hashString(att.dataUrl),
        ]),
      })),
    };
    return hashString(JSON.stringify(compact));
  }

  private refreshPillStatus(detailText?: string): void {
    if (!this.pill || !this.adapter) return;
    this.pill.updateStatus({
      state: this.lastSyncState,
      platformName: platformLabel(this.adapter.name),
      messageCount: this.lastMessageCount,
      paused: this.isCurrentPlatformPaused(),
      lastSyncedAt: this.lastSyncedAt,
      pendingCount: this.lastPendingCount,
      detailText,
    });
  }

  public async syncCurrentConversation(manual: boolean): Promise<void> {
    if (!this.adapter) return;
    if (!manual && !this.isAutoSyncActive()) {
      this.refreshPillStatus();
      return;
    }
    if (this.isSyncingNow && !manual) return;

    // Wait cleanly while AI is actively streaming output (unless user manually forced sync)
    if (!manual && this.adapter.isStreaming(document)) {
      this.lastSyncState = 'syncing';
      this.refreshPillStatus(ui('streaming'));
      this.scheduleSync(STREAMING_RECHECK_MS);
      return;
    }

    this.isSyncingNow = true;
    try {
      let extracted = await this.extractPayload();
      if (!extracted) {
        this.lastMessageCount = 0;
        if (manual) {
          this.pill?.showToast(ui('nothingToSync'));
        }
        this.refreshPillStatus();
        return;
      }

      // On unassigned homepage / new-chat URLs (e.g. chatgpt.com/, claude.ai/new, gemini.google.com/app),
      // wait briefly (up to 3.5s) for the SPA to assign a real conversation ID before falling back
      if (!manual && !extracted.hasExplicitId) {
        const alreadySyncedSameFallback =
          this.lastFallbackSync &&
          this.lastFallbackSync.platform === this.adapter.platform &&
          this.lastFallbackSync.externalId === extracted.payload.externalId;

        if (!alreadySyncedSameFallback) {
          this.lastSyncState = 'syncing';
          this.refreshPillStatus(ui('waitingId'));
          const stability = await this.waitForRouteStability();
          if (stability === 'aborted') {
            this.scheduleSync(STREAMING_RECHECK_MS);
            return;
          }
          // Re-extract after route stabilized so URL and explicit ID are fresh
          extracted = await this.extractPayload();
          if (!extracted) {
            this.refreshPillStatus();
            return;
          }
        }
      }

      const { payload, hasExplicitId, firstUserFingerprint } = extracted;
      const contentHash = this.computePayloadHash(payload);
      if (!manual && contentHash === this.lastContentHash && this.lastConvId === payload.externalId) {
        if (this.lastSyncState === 'syncing') {
          this.lastSyncState = 'synced';
          this.refreshPillStatus();
        }
        return;
      }

      this.lastSyncState = 'syncing';
      this.lastMessageCount = payload.messages.length;
      this.lastTitle = payload.title;
      this.lastConvId = payload.externalId;
      this.refreshPillStatus();

      const resp = (await chrome.runtime.sendMessage({
        type: 'SYNC_CONVERSATION',
        payload,
      } as BackgroundRequest)) as SyncResponse | undefined;

      // 临时编号的成功记录仍用于正式编号迁移，但旧请求的结果不能改写新会话的状态。
      if (resp?.ok && !hasExplicitId && this.adapter?.platform === payload.platform) {
        this.lastFallbackSync = {
          platform: payload.platform,
          externalId: payload.externalId,
          firstUserFingerprint,
          syncedAtMs: Date.now(),
        };
      }
      if (this.adapter?.platform !== payload.platform || this.lastConvId !== payload.externalId || window.location.href !== payload.url) {
        if (this.adapter && this.isAutoSyncActive()) this.scheduleSync(DEBOUNCE_QUIET_MS);
        return;
      }

      if (resp && resp.ok) {
        this.lastContentHash = contentHash;
        this.lastSyncedAt = resp.syncedAt || new Date().toISOString();
        this.lastPendingCount = resp.pendingCount || 0;
        this.lastSyncState = resp.status === 'synced' ? 'synced' : 'cached';

        if (hasExplicitId && (
          payload.previousExternalId ||
          (this.lastFallbackSync && this.lastFallbackSync.firstUserFingerprint !== firstUserFingerprint)
        )) {
          this.lastFallbackSync = null;
        }

        this.refreshPillStatus(
          resp.status === 'synced' ? resp.error : resp.authRequired ? ui('pairAndCache') : undefined
        );
        if (manual) {
          this.pill?.showToast(
            resp.status === 'synced'
              ? resp.error || ui('syncedCount', payload.messages.length)
              : resp.authRequired
                ? ui('pairCacheHelp')
                : ui('desktopOffline')
          );
        }
      } else {
        this.lastSyncState = 'error';
        this.refreshPillStatus(resp?.error || ui('syncFailed'));
        if (manual) {
          this.pill?.showToast(resp?.status === 'error' && resp.error ? resp.error : ui('syncTryAgain'));
        }
      }
    } catch {
      this.lastSyncState = 'error';
      this.refreshPillStatus();
      if (manual) {
        this.pill?.showToast(ui('syncException'));
      }
    } finally {
      this.isSyncingNow = false;
    }
  }

  private async openSidePanel(): Promise<void> {
    try {
      const res = (await chrome.runtime.sendMessage({
        type: 'OPEN_SIDE_PANEL',
      } as BackgroundRequest)) as { ok?: boolean } | undefined;
      if (!res?.ok) {
        this.pill?.showToast(ui('useToolbar'));
      }
    } catch {
      this.pill?.showToast(ui('useToolbar'));
    }
  }

  private async toggleCurrentPlatformPause(): Promise<void> {
    if (!this.adapter) return;
    const platform = this.adapter.platform;
    const nextPaused = !this.isCurrentPlatformPaused();
    try {
      const updated = (await chrome.runtime.sendMessage({
        type: 'TOGGLE_PLATFORM_PAUSE',
        platform,
        paused: nextPaused,
      } as BackgroundRequest)) as ExtensionSettings | undefined;
      if (updated && typeof updated.port === 'number') {
        this.settings = {
          ...DEFAULT_EXTENSION_SETTINGS,
          ...updated,
          pausedPlatforms: updated.pausedPlatforms || {},
        };
      } else {
        const map = { ...(this.settings.pausedPlatforms || {}) };
        if (nextPaused) map[platform] = true;
        else delete map[platform];
        this.settings.pausedPlatforms = map;
      }
      if (nextPaused && this.debounceTimer !== null) {
        window.clearTimeout(this.debounceTimer);
        this.debounceTimer = null;
      }
      this.refreshPillStatus();
      this.pill?.showToast(
        nextPaused
          ? ui('pausedFor', platformLabel(this.adapter.name))
          : ui('resumedFor', platformLabel(this.adapter.name))
      );
      if (!nextPaused && this.isAutoSyncActive()) {
        this.scheduleSync(600);
      }
    } catch {
      this.pill?.showToast(ui('pauseFailed'));
    }
  }

  private async copyTextToClipboard(text: string): Promise<boolean> {
    try {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
        await navigator.clipboard.writeText(text);
        return true;
      }
    } catch {
      // fallback below
    }
    try {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand('copy');
      ta.remove();
      return ok;
    } catch {
      return false;
    }
  }

  private handleInsertTextToInput(text: string): InsertTextResponse {
    const res = insertTextIntoAiComposer(text, this.adapter);
    if (res.ok && res.inserted) {
      this.pill?.showToast(ui('insertedDraft'));
    }
    return res;
  }

  private async insertContinuePrompt(): Promise<boolean> {
    const adapter = this.adapter;
    if (!adapter) return false;
    const href = window.location.href;
    const id = this.safeGetConversationId();
    const samePage = () => this.adapter === adapter && window.location.href === href && this.safeGetConversationId() === id;
    const emptyChat = () => !this.safeGetExplicitConversationId() && !this.lastMessageCount && !adapter.isStreaming(document);
    const extracted = await this.extractPayload();
    if (!samePage()) return false;
    let prompt = '';
    let sourceLabel = ui('currentChat');

    if (extracted) {
      prompt = buildContinuationPromptFromConversation(extracted.payload);
    } else if (emptyChat()) {
      // On an empty new-chat page, automatically pull the latest MemoDock conversation for 1-click continuation!
      try {
        const latest = (await chrome.runtime.sendMessage({
          type: 'GET_LATEST_CONTINUATION_PROMPT',
        } as BackgroundRequest)) as { ok?: boolean; prompt?: string; title?: string } | undefined;
        if (latest?.ok && latest.prompt) {
          // 等待本机返回时，网页可能已切到另一段对话，或在原地址加载出了消息。
          if (!samePage() || !emptyChat() || await this.extractPayload()) return false;
          if (!samePage()) return false;
          prompt = latest.prompt;
          sourceLabel = latest.title ? `「${latest.title.slice(0, 16)}」` : ui('recentChat');
        }
      } catch {
        // fall through
      }
    }

    if (!prompt) {
      this.pill?.showToast(ui('noDraft'));
      return false;
    }

    const res = insertTextIntoAiComposer(prompt, adapter);
    if (res.ok && res.inserted) {
      this.pill?.showToast(ui('insertedFrom', sourceLabel));
      return true;
    }

    // Automatic fallback to clipboard if AI composer rejected injection
    const copied = await this.copyTextToClipboard(prompt);
    this.pill?.showToast(
      copied
        ? ui('fallbackClipboard')
        : ui('insertFailed')
    );
    return copied;
  }

  private async copyContinuePrompt(): Promise<boolean> {
    const extracted = await this.extractPayload();
    if (!extracted) {
      this.pill?.showToast(ui('noDraftSource'));
      return false;
    }
    const prompt = buildContinuationPromptFromConversation(extracted.payload);
    const copied = await this.copyTextToClipboard(prompt);
    this.pill?.showToast(copied ? ui('copiedPrompt') : ui('clipboardPermissions'));
    return copied;
  }

  private async exportCurrentMarkdown(): Promise<boolean> {
    const extracted = await this.extractPayload();
    if (!extracted) {
      this.pill?.showToast(ui('noChatExport'));
      return false;
    }
    const { payload } = extracted;
    const md = buildMarkdownFromConversation(payload);
    const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${sanitizeFilename(payload.title)}.md`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1500);
    this.pill?.showToast(ui('chatExported'));
    return true;
  }

  private async hidePill(): Promise<void> {
    this.pill?.showToast(ui('restoreButton'));
    window.setTimeout(async () => {
      this.settings.showFloatingPill = false;
      this.pill?.setVisible(false);
      try {
        await chrome.runtime.sendMessage({
          type: 'UPDATE_SETTINGS',
          patch: { showFloatingPill: false },
        } as BackgroundRequest);
      } catch {
        // ignore
      }
    }, 900);
  }

  private getTabStatus(): CurrentTabStatus {
    const paused = this.isCurrentPlatformPaused();
    return {
      supported: Boolean(this.adapter),
      platform: this.adapter?.platform,
      platformName: this.adapter?.name,
      title: this.lastTitle || document.title,
      messageCount: this.lastMessageCount,
      syncState: paused && this.lastSyncState !== 'syncing' ? 'paused' : this.lastSyncState,
      paused,
      lastSyncedAt: this.lastSyncedAt,
      pillVisible: this.pill?.isVisible() ?? this.settings.showFloatingPill,
    };
  }
}

// Guard against duplicate injection
if (!(window as unknown as { __MEMODOCK_CONTENT_LOADED__?: boolean }).__MEMODOCK_CONTENT_LOADED__) {
  (window as unknown as { __MEMODOCK_CONTENT_LOADED__?: boolean }).__MEMODOCK_CONTENT_LOADED__ = true;
  const controller = new MemoDockContentSync();
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => void controller.start(), { once: true });
  } else {
    void controller.start();
  }
}
