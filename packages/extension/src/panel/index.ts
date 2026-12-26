import { ui, platformLabel } from '../shared/language';
import {
  buildContinuationPromptFromConversation,
  buildMarkdownFromConversation,
  escapeHtml,
  formatRelativeTime,
  renderSafeHighlightedHtml,
  renderSafeMarkdownHtml,
  sanitizeFilename,
  sanitizeHttpUrl,
  sanitizeImageDataUrl,
} from '../shared/formatters';
import {
  BackgroundRequest,
  ConversationDetail,
  ConversationDetailResponse,
  CurrentTabStatus,
  DEFAULT_EXTENSION_SETTINGS,
  ExtensionSettings,
  HealthResponse,
  InsertTextResponse,
  PairResponse,
  PLATFORM_META,
  PLATFORM_ORDER,
  PlatformId,
  SearchResponse,
  SearchResultItem,
  ToggleStarResponse,
} from '../shared/types';
import { platformIcons } from '../../../shared/platform-icons';

function renderPlatformIcon(platform: PlatformId): string {
  const src = platformIcons[platform];
  return src ? `<img class="md-platform-icon" src="${escapeHtml(src)}" alt="" draggable="false">` : '';
}

const BRAND_LOGO_SVG = `<svg class="md-brand-icon" viewBox="0 0 128 128" fill="none" aria-hidden="true">
  <defs>
    <linearGradient id="md-ui-bg" x1="12" y1="116" x2="116" y2="12" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#132D32"/>
      <stop offset="52%" stop-color="#087664"/>
      <stop offset="100%" stop-color="#47D6AF"/>
    </linearGradient>
  </defs>
  <rect x="4" y="4" width="120" height="120" rx="28" fill="url(#md-ui-bg)"/>
  <path d="M35.2 82.8 A32.2 32.2 0 0 0 92.8 82.8" stroke="#B3F8E4" stroke-width="11" stroke-linecap="round"/>
  <line x1="64" y1="70" x2="64" y2="98" stroke="#B3F8E4" stroke-width="9" stroke-linecap="round"/>
  <rect x="28" y="30" width="72" height="42" rx="17" fill="#FFFFFF"/>
  <circle cx="46.5" cy="51" r="6" fill="#087664"/>
  <circle cx="64" cy="51" r="6" fill="#087664"/>
  <circle cx="81.5" cy="51" r="6" fill="#087664"/>
</svg>`;

const ICON_SEARCH = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`;
const ICON_SIDEBAR = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/></svg>`;
const ICON_STAR = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`;
const ICON_EXTERNAL = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" x2="21" y1="14" y2="3"/></svg>`;
const ICON_COPY = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`;
const ICON_INSERT = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m8 11 4 4 4-4"/><rect x="3" y="17" width="18" height="4" rx="1.5"/></svg>`;
const ICON_DOWNLOAD = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" x2="12" y1="15" y2="3"/></svg>`;
const ICON_REFRESH = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>`;
const ICON_BACK = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m15 18-6-6 6-6"/></svg>`;

document.documentElement.lang = ui('documentLang');
document.title = ui('extensionTitle');
const isPopupMode = document.documentElement.getAttribute('data-mode') === 'popup';

interface PanelState {
  settings: ExtensionSettings;
  health: HealthResponse;
  tabStatus: CurrentTabStatus;
  authRequired: boolean;
  pairingPromptVisible: boolean;
  query: string;
  platform: PlatformId | 'all';
  starredOnly: boolean;
  loading: boolean;
  searchFailed: boolean;
  settingsOpen: boolean;
  items: SearchResultItem[];
  total: number;
  byPlatform: Record<string, number>;
  // Built-in reader detail state
  viewMode: 'list' | 'detail';
  detailLoading: boolean;
  detail: ConversationDetail | null;
  detailIsLocalOnly: boolean;
  detailApiBase: string;
  detailError: string;
  savedListScrollTop: number;
}

const state: PanelState = {
  settings: { ...DEFAULT_EXTENSION_SETTINGS, pausedPlatforms: {} },
  health: { online: false, port: 43127, pendingCount: 0, localCount: 0 },
  tabStatus: { supported: false, messageCount: 0, syncState: 'idle' },
  authRequired: false,
  pairingPromptVisible: false,
  query: '',
  platform: 'all',
  starredOnly: false,
  loading: true,
  searchFailed: false,
  settingsOpen: false,
  items: [],
  total: 0,
  byPlatform: {},
  viewMode: 'list',
  detailLoading: false,
  detail: null,
  detailIsLocalOnly: false,
  detailApiBase: '',
  detailError: '',
  savedListScrollTop: 0,
};

function isPairingNeeded(): boolean {
  return (
    state.health.online &&
    (state.authRequired ||
      Boolean(state.health.pairingRequired && state.health.authenticated === false))
  );
}

// 列表、阅读器和设置刷新可并行。各自只接受最近一次操作的结果，包括错误和加载状态。
let searchRevision = 0;
let detailRevision = 0;
let refreshRevision = 0;
let searchDebounce: number | null = null;
let toastTimer: number | null = null;

async function sendBg<T>(req: BackgroundRequest): Promise<T> {
  return (await chrome.runtime.sendMessage(req)) as T;
}

function applyTheme(theme: ExtensionSettings['theme']): void {
  if (theme === 'system') {
    document.documentElement.removeAttribute('data-theme');
  } else {
    document.documentElement.setAttribute('data-theme', theme);
  }
}

function showToast(msg: string): void {
  const el = document.getElementById('md-toast');
  if (!el) return;
  el.textContent = msg;
  el.classList.add('show');
  if (toastTimer !== null) window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    el.classList.remove('show');
    toastTimer = null;
  }, 2600);
}

async function copyClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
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
}

function triggerDownloadMarkdown(markdown: string, title: string): void {
  const blob = new Blob([markdown], { type: 'text/markdown;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${sanitizeFilename(title)}.md`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1500);
}

async function insertPromptOrFallbackCopy(prompt: string): Promise<'inserted' | 'copied' | 'failed'> {
  try {
    const res = await sendBg<InsertTextResponse>({
      type: 'INSERT_TEXT_TO_ACTIVE_TAB',
      text: prompt,
    });
    if (res?.ok && res.inserted) {
      showToast(ui('insertedDraft'));
      return 'inserted';
    }
  } catch {
    // fallback to clipboard below
  }

  const copied = await copyClipboard(prompt);
  if (copied) {
    showToast(ui('copiedFallback'));
    return 'copied';
  }
  showToast(ui('insertCopyFailed'));
  return 'failed';
}

function renderShell(): void {
  const app = document.getElementById('app');
  if (!app) return;

  app.innerHTML = `
    <header class="md-header">
      <div class="md-brand">
        ${BRAND_LOGO_SVG}
        <div>
          <span class="md-brand-name">MemoDock</span>
          <span class="md-brand-sub">${ui('brandSubtitle')}</span>
        </div>
      </div>
      <div class="md-header-actions">
        <button id="btn-conn" class="md-conn-pill offline" aria-controls="settings-drawer" aria-expanded="false" title="${ui('connectionSettings')}">
          <span class="md-status-dot"></span>
          <span id="conn-label">${ui('checking')}</span>
        </button>
        ${
          isPopupMode
            ? `<button id="btn-open-panel" class="md-icon-btn" title="${ui('openSidebar')}">${ICON_SIDEBAR}</button>`
            : `<button id="btn-refresh" class="md-icon-btn" title="${ui('refresh')}">${ICON_REFRESH}</button>`
        }
      </div>
    </header>

    <section id="settings-drawer" class="md-settings hidden">
      <div class="md-settings-row">
        <strong>${ui('extensionSettings')}</strong>
        <button type="button" id="btn-close-settings" class="md-btn md-btn-sm">${ui('closeSettings')}</button>
      </div>
      <div class="md-settings-row">
        <div>
          <div class="md-settings-label">${ui('port')}</div>
          <div id="conn-detail" class="md-settings-desc">http://127.0.0.1:43127</div>
        </div>
        <div class="md-port-group">
          <input id="input-port" class="md-port-input" type="number" min="1024" max="65535" value="43127" />
          <button id="btn-test-port" class="md-btn md-btn-primary">${ui('testPort')}</button>
        </div>
      </div>
      <div id="flush-row" class="md-settings-row" style="display:none;">
        <div>
          <div class="md-settings-label">${ui('queue')}</div>
          <div id="flush-desc" class="md-settings-desc">${ui('queueHelp')}</div>
        </div>
        <button id="btn-flush-queue" class="md-btn">${ui('flush')}</button>
      </div>
      <div class="md-settings-row">
        <div>
          <div class="md-settings-label">${ui('autoSync')}</div>
          <div class="md-settings-desc">${ui('autoSyncHelp')}</div>
        </div>
        <input id="toggle-autosync" class="md-switch" type="checkbox" checked />
      </div>
      <div id="current-site-pause-row" class="md-settings-row" style="display:none;">
        <div>
          <div id="current-site-pause-label" class="md-settings-label">${ui('pauseSite')}</div>
          <div class="md-settings-desc">${ui('pauseHelp')}</div>
        </div>
        <input id="toggle-site-pause" class="md-switch" type="checkbox" />
      </div>
      <div id="paused-platforms-row" class="md-paused-section hidden">
        <div class="md-settings-label">${ui('pausedSites')}</div>
        <div id="paused-platforms-list" class="md-paused-chips"></div>
      </div>
      <div id="auth-settings-row" class="md-settings-row">
        <div>
          <div class="md-settings-label">${ui('pairing')}</div>
          <div id="auth-settings-desc" class="md-settings-desc">${ui('pairingHelp')}</div>
        </div>
        <div class="md-port-group">
          <button type="button" id="btn-open-pair" class="md-btn md-btn-sm">${ui('enterCode')}</button>
          <button type="button" id="btn-clear-token" class="md-btn md-btn-sm hidden">${ui('unpair')}</button>
        </div>
      </div>
      <div class="md-settings-row">
        <div>
          <div class="md-settings-label">${ui('floating')}</div>
          <div class="md-settings-desc">${ui('floatingHelp')}</div>
        </div>
        <input id="toggle-pill" class="md-switch" type="checkbox" checked />
      </div>
      <div class="md-settings-row">
        <div class="md-settings-label">${ui('theme')}</div>
        <div class="md-theme-seg" id="theme-seg">
          <button class="md-theme-opt" data-theme-val="system">${ui('systemTheme')}</button>
          <button class="md-theme-opt" data-theme-val="light">${ui('light')}</button>
          <button class="md-theme-opt" data-theme-val="dark">${ui('dark')}</button>
        </div>
      </div>
    </section>

    <div id="list-view" class="md-list-view">
      <section id="current-bar" class="md-current-bar hidden">
        <div class="md-current-info">
          <div class="md-current-top">
            <span id="cur-icon"></span>
            <span id="cur-platform">${ui('currentPage')}</span>
            <span id="cur-paused-badge" class="md-paused-badge hidden">${ui('paused')}</span>
          </div>
          <div id="cur-sub" class="md-current-sub">${ui('ready')}</div>
        </div>
        <div class="md-current-actions">
          <button id="btn-cur-sync" class="md-btn md-btn-sm">${ui('sync')}</button>
          <button id="btn-cur-continue" class="md-btn md-btn-sm md-btn-primary">${ui('continueChat')}</button>
        </div>
      </section>

      <section class="md-controls">
        <div class="md-search-wrap">
          <div class="md-search-box">
            <span class="md-search-icon">${ICON_SEARCH}</span>
            <input id="search-input" class="md-search-input" type="text" placeholder="${ui('searchHint')}" autocomplete="off" />
            <button id="search-clear" class="md-search-clear hidden" title="${ui('clear')}">×</button>
          </div>
          <button id="btn-star-filter" class="md-star-filter" title="${ui('onlyStarred')}">${ICON_STAR}</button>
        </div>
        <div id="platform-chips" class="md-platform-groups"></div>
      </section>

      <div id="pairing-banner" class="md-pairing-banner hidden">
        <div class="md-pairing-head">
          <span class="md-pairing-title">${ui('pairTitle')}</span>
          <span class="md-pairing-desc">${ui('pairDescription')}</span>
        </div>
        <div class="md-pairing-form">
          <input id="input-pair-code" class="md-pair-input" type="text" inputmode="numeric" aria-label="${ui('pairAria')}" placeholder="${ui('pairPlaceholder')}" autocomplete="off" />
          <button type="button" id="btn-pair-submit" class="md-btn md-btn-primary md-btn-sm">${ui('pairSubmit')}</button>
        </div>
      </div>

      <div id="offline-banner" class="md-offline-banner hidden">
        <span id="offline-text">${ui('offlineNotice')}</span>
        <button id="btn-retry-conn" class="md-btn md-btn-sm">${ui('retry')}</button>
      </div>

      <div class="md-meta-strip">
        <span id="result-summary">${ui('loading')}</span>
        <span id="source-summary"></span>
      </div>

      <main id="result-list" class="md-list"></main>
    </div>

    <section id="detail-view" class="md-detail-view hidden"></section>

    <div id="md-toast" class="md-toast"></div>
  `;

  bindShellEvents();
}

function updateHeaderAndSettings(): void {
  const connBtn = document.getElementById('btn-conn');
  const connLabel = document.getElementById('conn-label');
  const connDetail = document.getElementById('conn-detail');
  const drawer = document.getElementById('settings-drawer');
  const portInput = document.getElementById('input-port') as HTMLInputElement | null;
  const flushRow = document.getElementById('flush-row');
  const flushDesc = document.getElementById('flush-desc');
  const toggleAuto = document.getElementById('toggle-autosync') as HTMLInputElement | null;
  const togglePill = document.getElementById('toggle-pill') as HTMLInputElement | null;
  const sitePauseRow = document.getElementById('current-site-pause-row');
  const sitePauseLabel = document.getElementById('current-site-pause-label');
  const toggleSitePause = document.getElementById('toggle-site-pause') as HTMLInputElement | null;
  const pausedRow = document.getElementById('paused-platforms-row');
  const pausedList = document.getElementById('paused-platforms-list');
  const authSettingsDesc = document.getElementById('auth-settings-desc');
  const btnOpenPair = document.getElementById('btn-open-pair');
  const btnClearToken = document.getElementById('btn-clear-token');
  const pairingBanner = document.getElementById('pairing-banner');
  const offlineBanner = document.getElementById('offline-banner');
  const offlineText = document.getElementById('offline-text');

  const needsPairing = isPairingNeeded();
  const hasToken = Boolean(state.settings.authToken && state.settings.authToken.trim());

  if (connBtn && connLabel) {
    connBtn.classList.toggle('online', state.health.online && !needsPairing);
    connBtn.classList.toggle('offline', !state.health.online || needsPairing);
    if (needsPairing) {
      connLabel.textContent = ui('pairNeeded');
    } else if (state.health.online) {
      connLabel.textContent =
        state.health.pendingCount > 0
          ? ui('connectedPending', state.health.pendingCount)
          : ui('connected');
    } else {
      connLabel.textContent =
        state.health.pendingCount > 0
          ? ui('offlinePending', state.health.pendingCount)
          : ui('offline');
    }
  }

  if (connDetail) {
    if (needsPairing) {
      connDetail.textContent = ui('pairAtPort', state.health.port);
    } else if (state.health.online) {
      const totalStr =
        typeof state.health.totalConversations === 'number'
          ? ui('totalChatsSuffix', state.health.totalConversations)
          : '';
      connDetail.textContent = ui('connectionInfo', state.health.port, state.health.version || '1.0.0', totalStr);
    } else {
      connDetail.textContent = ui('serviceMissing', state.health.port, state.health.localCount);
    }
  }

  if (authSettingsDesc && btnOpenPair && btnClearToken) {
    if (needsPairing) {
      authSettingsDesc.textContent = ui('pairRequired');
      btnOpenPair.classList.remove('hidden');
      btnClearToken.classList.toggle('hidden', !hasToken);
    } else if (hasToken) {
      authSettingsDesc.textContent = ui('tokenSet');
      btnOpenPair.classList.add('hidden');
      btnClearToken.classList.remove('hidden');
    } else {
      authSettingsDesc.textContent = ui('getCode');
      btnOpenPair.classList.remove('hidden');
      btnClearToken.classList.add('hidden');
    }
  }

  drawer?.classList.toggle('hidden', !state.settingsOpen);
  connBtn?.setAttribute('aria-expanded', String(state.settingsOpen));
  if (portInput && document.activeElement !== portInput) {
    portInput.value = String(state.settings.port);
  }
  if (toggleAuto) toggleAuto.checked = state.settings.autoSync;
  if (togglePill) togglePill.checked = state.settings.showFloatingPill;

  // Per-platform pause switch for current active AI tab
  if (sitePauseRow && sitePauseLabel && toggleSitePause) {
    if (state.tabStatus.supported && state.tabStatus.platform) {
      const meta = PLATFORM_META[state.tabStatus.platform] || PLATFORM_META.custom;
      sitePauseRow.style.display = 'flex';
      sitePauseLabel.textContent = ui('pausePlatform', platformLabel(meta.name));
      toggleSitePause.checked = Boolean(state.settings.pausedPlatforms?.[state.tabStatus.platform]);
    } else {
      sitePauseRow.style.display = 'none';
    }
  }

  // Paused platforms list with one-click resume
  if (pausedRow && pausedList) {
    const pausedIds = Object.entries(state.settings.pausedPlatforms || {})
      .filter(([, isPaused]) => Boolean(isPaused))
      .map(([pid]) => pid as PlatformId);

    if (pausedIds.length > 0) {
      pausedRow.classList.remove('hidden');
      pausedList.innerHTML = pausedIds
        .map((pid) => {
          const meta = PLATFORM_META[pid] || PLATFORM_META.custom;
          return `
            <span class="md-paused-chip">
              ${renderPlatformIcon(meta.id)}
              <span>${escapeHtml(platformLabel(meta.name))}</span>
              <button type="button" class="md-paused-resume" data-resume-platform="${escapeHtml(pid)}" title="${ui('resumeAuto')}">${ui('resume')}</button>
            </span>
          `;
        })
        .join('');
    } else {
      pausedRow.classList.add('hidden');
      pausedList.innerHTML = '';
    }
  }

  if (flushRow && flushDesc) {
    if (state.health.pendingCount > 0) {
      flushRow.style.display = 'flex';
      flushDesc.textContent = ui('queuedChats', state.health.pendingCount);
    } else {
      flushRow.style.display = 'none';
    }
  }

  document.querySelectorAll('#theme-seg .md-theme-opt').forEach((btn) => {
    const val = btn.getAttribute('data-theme-val');
    btn.classList.toggle('active', val === state.settings.theme);
  });

  if (pairingBanner) {
    pairingBanner.classList.toggle('hidden', !(needsPairing || state.pairingPromptVisible));
  }

  if (offlineBanner && offlineText) {
    offlineBanner.classList.toggle('hidden', state.health.online);
    offlineText.textContent =
      state.health.pendingCount > 0
        ? ui('offlineQueue', state.health.pendingCount)
        : ui('offlineSearch');
  }
}

function updateCurrentTabBar(): void {
  const bar = document.getElementById('current-bar');
  const icon = document.getElementById('cur-icon');
  const plat = document.getElementById('cur-platform');
  const pausedBadge = document.getElementById('cur-paused-badge');
  const sub = document.getElementById('cur-sub');
  if (!bar || !icon || !plat || !sub) return;

  if (!state.tabStatus.supported) {
    bar.classList.add('hidden');
    return;
  }

  bar.classList.remove('hidden');
  const meta = state.tabStatus.platform ? PLATFORM_META[state.tabStatus.platform] : PLATFORM_META.custom;
  const isPaused =
    Boolean(state.tabStatus.paused) ||
    Boolean(state.tabStatus.platform && state.settings.pausedPlatforms?.[state.tabStatus.platform]);
  icon.innerHTML = renderPlatformIcon(meta.id);
  plat.textContent = ui('currentPlatform', platformLabel(meta.name));
  pausedBadge?.classList.toggle('hidden', !isPaused);

  const stateText = isPaused
    ? ui('autoPaused')
    : state.tabStatus.syncState === 'synced'
      ? ui('syncedDesktop')
      : state.tabStatus.syncState === 'cached'
        ? ui('cachedHere')
        : state.tabStatus.syncState === 'syncing'
          ? ui('syncing')
          : ui('waiting');
  const countText = state.tabStatus.messageCount > 0 ? ui('totalMessagesSuffix', state.tabStatus.messageCount) : '';
  const timeText = state.tabStatus.lastSyncedAt ? ` · ${formatRelativeTime(state.tabStatus.lastSyncedAt)}` : '';
  sub.textContent = `${stateText}${countText}${timeText}`;
}

function sourceLabel(platform: PlatformId): string {
  const meta = PLATFORM_META[platform];
  const name = platformLabel(meta.name);
  if (meta.category === 'other') return name;
  return ui(meta.category === 'agent' ? 'localAgents' : 'webApps') + ' · ' + name;
}

function renderPlatformChips(): void {
  const container = document.getElementById('platform-chips');
  if (!container) return;

  const totalCount = Object.values(state.byPlatform).reduce((a, b) => a + b, 0);
  const withCount = PLATFORM_ORDER.filter((p) => (state.byPlatform[p] || 0) > 0);
  const withoutCount = PLATFORM_ORDER.filter((p) => (state.byPlatform[p] || 0) === 0 && p !== 'custom');
  const ordered = [...withCount, ...withoutCount];

  const chip = (pid: PlatformId | 'all') => {
    const meta = pid === 'all' ? null : PLATFORM_META[pid];
    const count = pid === 'all' ? totalCount : state.byPlatform[pid] || 0;
    const active = state.platform === pid;
    return `<button class="md-chip ${active ? 'active' : ''}" data-platform="${pid}" aria-pressed="${active}">
      ${meta ? renderPlatformIcon(meta.id) : ''}
      <span>${meta ? escapeHtml(platformLabel(meta.shortName)) : ui('all')}</span>
      ${count > 0 ? `<span class="md-chip-count">${count}</span>` : ''}
    </button>`;
  };
  const previous = Array.from(container.querySelectorAll('.md-chips'), (row) => row.scrollLeft);
  const groups = (['web', 'agent'] as const).map((category) => {
    const label = ui(category === 'agent' ? 'localAgents' : 'webApps');
    const chips = ordered.filter((id) => PLATFORM_META[id].category === category).map(chip);
    return `<span class="md-source-label">${label}</span>
      <div class="md-chips" role="group" aria-label="${label}">${chips.join('')}</div>`;
  });
  container.innerHTML = `<div class="md-source-general">${chip('all')}${ordered.includes('custom') ? chip('custom') : ''}</div>${groups.join('')}`;
  container.querySelectorAll('.md-chips').forEach((row, index) => {
    row.scrollLeft = previous[index] || 0;
  });
}

function renderResults(): void {
  const listEl = document.getElementById('result-list');
  const summaryEl = document.getElementById('result-summary');
  const sourceEl = document.getElementById('source-summary');
  if (!listEl || !summaryEl || !sourceEl) return;

  if (state.loading) {
    summaryEl.textContent = ui('searching');
    sourceEl.textContent = '';
    listEl.innerHTML = `<div class="md-skeleton"></div><div class="md-skeleton"></div><div class="md-skeleton"></div>`;
    return;
  }

  if (state.searchFailed) {
    summaryEl.textContent = ui('searchFailed');
    sourceEl.textContent = '';
    listEl.replaceChildren();
    return;
  }

  summaryEl.textContent = state.query.trim()
    ? ui('matches', state.total)
    : ui('chats', state.total);
  sourceEl.textContent = isPairingNeeded()
    ? ui('pairCache')
    : state.health.online
      ? ui('localLibrary')
      : ui('browserCache');

  if (state.items.length === 0) {
    const isFiltered = Boolean(state.query.trim() || state.platform !== 'all' || state.starredOnly);
    listEl.innerHTML = `
      <div class="md-empty">
        <div class="md-empty-title">${isFiltered ? ui('noMatches') : ui('noChats')}</div>
        <div class="md-empty-desc">${
          isFiltered
            ? ui('noMatchesHelp')
            : ui('noChatsHelp')
        }</div>
      </div>
    `;
    return;
  }

  listEl.innerHTML = state.items
    .map((item) => {
      const meta = PLATFORM_META[item.platform] || PLATFORM_META.custom;
      const titleHtml = renderSafeHighlightedHtml(item.title || ui('untitled'), state.query);
      const snippetRaw = item.snippet || item.preview || '';
      const snippetHtml = renderSafeHighlightedHtml(snippetRaw, state.query);
      const timeLabel = formatRelativeTime(item.updatedAt || item.syncedAt);
      const encodedId = escapeHtml(item.id);
      const localAttr = item.isLocalOnly ? '1' : '0';

      return `
        <article class="md-card" data-id="${encodedId}" data-local="${localAttr}" title="${ui('readChat')}">
          <div class="md-card-top">
            <div class="md-card-badges">
              <span class="md-plat-tag">
                ${renderPlatformIcon(meta.id)}
                <span>${escapeHtml(sourceLabel(meta.id))}</span>
              </span>
              <button type="button" class="md-card-star ${item.starred ? 'active' : ''}" data-act="toggle-star" title="${item.starred ? ui('unstar') : ui('star')}">${item.starred ? '★' : '☆'}</button>
              ${item.isLocalOnly ? `<span class="md-local-tag">${ui('localOnly')}</span>` : ''}
            </div>
            <span class="md-card-meta">${ui('messageTotal', item.messageCount)}${timeLabel ? ` · ${escapeHtml(timeLabel)}` : ''}</span>
          </div>
          <div class="md-card-title">${titleHtml}</div>
          ${snippetHtml ? `<div class="md-card-snippet">${snippetHtml}</div>` : ''}
          ${item.workspaceCwd ? `<div class="md-card-cwd" title="${escapeHtml(item.workspaceCwd)}">${escapeHtml(item.workspaceCwd)}</div>` : ''}
          <div class="md-card-actions">
            <button type="button" class="md-card-btn md-card-btn-accent" data-act="insert">${ICON_INSERT}<span>${ui('insert')}</span></button>
            <button type="button" class="md-card-btn" data-act="continue">${ICON_COPY}<span>${ui('copyDraft')}</span></button>
            <button type="button" class="md-card-btn" data-act="export">${ICON_DOWNLOAD}<span>${ui('exportMd')}</span></button>
            ${
              sanitizeHttpUrl(item.url)
                ? `<button type="button" class="md-card-btn" data-act="open" data-url="${escapeHtml(sanitizeHttpUrl(item.url))}">${ICON_EXTERNAL}<span>${ui('original')}</span></button>`
                : ''
            }
          </div>
        </article>
      `;
    })
    .join('');
}

// ============================================================================
// Built-in Conversation Detail Reader View
// ============================================================================

function syncViewVisibility(): void {
  const listView = document.getElementById('list-view');
  const detailView = document.getElementById('detail-view');
  if (!listView || !detailView) return;

  if (state.viewMode === 'detail') {
    listView.classList.add('hidden');
    detailView.classList.remove('hidden');
  } else {
    detailView.classList.add('hidden');
    listView.classList.remove('hidden');
  }
}

function closeDetailView(): void {
  state.viewMode = 'list';
  state.detailLoading = false;
  state.detail = null;
  state.detailError = '';
  syncViewVisibility();
  const listEl = document.getElementById('result-list');
  if (listEl) {
    listEl.scrollTop = state.savedListScrollTop;
  }
  renderResults();
}

function renderDetailView(): void {
  const container = document.getElementById('detail-view');
  if (!container) return;

  if (state.detailLoading) {
    container.innerHTML = `
      <div class="md-detail-topbar">
        <button type="button" class="md-btn md-btn-sm" data-detail-act="back">${ICON_BACK}<span>${ui('back')}</span></button>
        <span class="md-detail-loading-label">${ui('loadingChat')}</span>
      </div>
      <div class="md-detail-scroll">
        <div class="md-skeleton"></div>
        <div class="md-skeleton"></div>
        <div class="md-skeleton"></div>
      </div>
    `;
    return;
  }

  if (state.detailError || !state.detail) {
    container.innerHTML = `
      <div class="md-detail-topbar">
        <button type="button" class="md-btn md-btn-sm" data-detail-act="back">${ICON_BACK}<span>${ui('back')}</span></button>
      </div>
      <div class="md-empty">
        <div class="md-empty-title">${ui('cannotLoad')}</div>
        <div class="md-empty-desc">${escapeHtml(state.detailError || ui('chatMissing'))}</div>
      </div>
    `;
    return;
  }

  const conv = state.detail;
  const meta = PLATFORM_META[conv.platform] || PLATFORM_META.custom;
  const timeLabel = formatRelativeTime(conv.updatedAt || conv.syncedAt);
  const messagesHtml = (conv.messages || [])
    .map((msg, idx) => {
      const roleClass = msg.role === 'user' ? 'role-user' : msg.role === 'system' ? 'role-system' : 'role-assistant';
      const roleName = msg.role === 'user' ? ui('me') : msg.role === 'system' ? ui('system') : platformLabel(meta.name);
      const msgTime = msg.createdAt ? formatRelativeTime(msg.createdAt) : '';
      const thinkingHtml = msg.thinking
        ? `
          <details class="md-thinking-box">
            <summary>${ui('thinking', msg.thinking.length)}</summary>
            <div class="md-md-body md-thinking-body">${renderSafeMarkdownHtml(msg.thinking)}</div>
          </details>
        `
        : '';
      const bodyHtml = renderSafeMarkdownHtml(msg.content || '');

      let attHtml = '';
      if (msg.attachments && msg.attachments.length > 0) {
        const itemsHtml = msg.attachments
          .map((att) => {
            const safeApiUrl =
              att.id && state.detailApiBase && /^http:\/\/127\.0\.0\.1:\d+$/.test(state.detailApiBase)
                ? `${state.detailApiBase}/api/attachments/${encodeURIComponent(att.id)}`
                : '';
            const safeDataUrl = sanitizeImageDataUrl(att.dataUrl);
            const safeSourceUrl = sanitizeHttpUrl(att.sourceUrl);
            const imgSrc = safeApiUrl || safeDataUrl || safeSourceUrl;
            const label = escapeHtml(att.filename || ui('image'));
            const isImg =
              !att.mimeType ||
              (att.mimeType.startsWith('image/') && att.mimeType.toLowerCase() !== 'image/svg+xml');
            if (imgSrc && isImg) {
              const attIdAttr = att.id ? ` data-att-id="${escapeHtml(att.id)}"` : '';
              const fallbackAttr = safeSourceUrl ? ` data-fallback-src="${escapeHtml(safeSourceUrl)}"` : '';
              return `<figure class="md-att-item"><img class="md-att-img" src="${escapeHtml(imgSrc)}" alt="${label}" loading="lazy"${attIdAttr}${fallbackAttr} /><figcaption class="md-att-cap">${label}</figcaption></figure>`;
            }
            return `<span class="md-att-pill">${label}</span>`;
          })
          .join('');
        attHtml = `<div class="md-att-strip">${itemsHtml}</div>`;
      }

      return `
        <article class="md-msg-card ${roleClass}">
          <div class="md-msg-head">
            <div class="md-msg-role-wrap">
              <span class="md-msg-role">${escapeHtml(roleName)}</span>
              <span class="md-msg-seq">#${idx + 1}${msgTime ? ` · ${escapeHtml(msgTime)}` : ''}</span>
            </div>
            <button type="button" class="md-msg-copy-btn" data-detail-act="copy-msg" data-msg-idx="${idx}">${ICON_COPY}<span>${ui('copy')}</span></button>
          </div>
          ${thinkingHtml}
          <div class="md-md-body">${bodyHtml || `<p class="md-muted-p">${ui('emptyMessage')}</p>`}</div>
          ${attHtml}
        </article>
      `;
    })
    .join('');

  container.innerHTML = `
    <div class="md-detail-topbar">
      <button type="button" class="md-btn md-btn-sm" data-detail-act="back">${ICON_BACK}<span>${ui('back')}</span></button>
      <div class="md-detail-top-actions">
        <button type="button" class="md-icon-btn md-detail-star-btn ${conv.starred ? 'active' : ''}" data-detail-act="star" title="${conv.starred ? ui('unstar') : ui('star')}">${conv.starred ? '★' : '☆'}</button>
        ${
          sanitizeHttpUrl(conv.url)
            ? `<button type="button" class="md-icon-btn" data-detail-act="open" data-url="${escapeHtml(sanitizeHttpUrl(conv.url))}" title="${ui('openOriginal')}">${ICON_EXTERNAL}</button>`
            : ''
        }
      </div>
    </div>

    <div class="md-detail-scroll">
      <div class="md-detail-header-card">
        <div class="md-card-badges">
          <span class="md-plat-tag">
            ${renderPlatformIcon(meta.id)}
            <span>${escapeHtml(sourceLabel(meta.id))}</span>
          </span>
          ${conv.model ? `<span class="md-model-tag">${escapeHtml(conv.model)}</span>` : ''}
          ${conv.isLocalOnly ? `<span class="md-local-tag">${ui('localOnly')}</span>` : ''}
          <span class="md-card-meta">${ui('messageTotal', conv.messages.length)}${timeLabel ? ` · ${escapeHtml(timeLabel)}` : ''}</span>
        </div>
        <h2 class="md-detail-title">${escapeHtml(conv.title || ui('untitled'))}</h2>
        ${conv.workspaceCwd ? `<div class="md-card-cwd" title="${escapeHtml(conv.workspaceCwd)}">${escapeHtml(conv.workspaceCwd)}</div>` : ''}
        <div class="md-detail-actions">
          <button type="button" class="md-btn md-btn-sm md-btn-primary" data-detail-act="insert">${ICON_INSERT}<span>${ui('insertHere')}</span></button>
          <button type="button" class="md-btn md-btn-sm" data-detail-act="continue">${ICON_COPY}<span>${ui('copyPrompt')}</span></button>
          <button type="button" class="md-btn md-btn-sm" data-detail-act="export">${ICON_DOWNLOAD}<span>${ui('exportMarkdown')}</span></button>
        </div>
      </div>

      <div class="md-msg-list">
        ${messagesHtml || `<div class="md-empty"><div class="md-empty-title">${ui('noMessages')}</div></div>`}
      </div>
    </div>
  `;

  // Bind CSP-safe image error fallbacks (supports authenticated attachment fetch when strict pairing is ON)
  container.querySelectorAll<HTMLImageElement>('img.md-att-img').forEach((img) => {
    img.addEventListener('error', () => {
      const attId = img.getAttribute('data-att-id');
      if (attId && !img.dataset.triedAuthFetch) {
        img.dataset.triedAuthFetch = '1';
        void sendBg<{ ok: boolean; dataUrl?: string }>({
          type: 'FETCH_ATTACHMENT_DATA_URL',
          id: attId,
        }).then((res) => {
          const safeData = sanitizeImageDataUrl(res?.dataUrl);
          if (res?.ok && safeData) {
            img.src = safeData;
            return;
          }
          const fallback = sanitizeHttpUrl(img.getAttribute('data-fallback-src'));
          if (fallback && img.src !== fallback && !img.dataset.triedFallback) {
            img.dataset.triedFallback = '1';
            img.src = fallback;
            return;
          }
          img.style.display = 'none';
        });
        return;
      }
      const fallback = sanitizeHttpUrl(img.getAttribute('data-fallback-src'));
      if (fallback && img.src !== fallback && !img.dataset.triedFallback) {
        img.dataset.triedFallback = '1';
        img.src = fallback;
        return;
      }
      img.style.display = 'none';
    });
  });
}

async function openConversationDetail(id: string, isLocalOnly: boolean): Promise<void> {
  const revision = ++detailRevision;
  const authToken = state.settings.authToken;
  const listEl = document.getElementById('result-list');
  if (listEl) {
    state.savedListScrollTop = listEl.scrollTop;
  }
  state.viewMode = 'detail';
  state.detailLoading = true;
  state.detail = null;
  state.detailError = '';
  state.detailIsLocalOnly = isLocalOnly;
  syncViewVisibility();
  renderDetailView();

  const res = await sendBg<ConversationDetailResponse>({
    type: 'GET_CONVERSATION_DETAIL',
    id,
    isLocalOnly,
  }).catch(() => null);
  if (revision !== detailRevision || authToken !== state.settings.authToken || state.viewMode !== 'detail') return;
  if (res?.authRequired) {
    state.authRequired = true;
    state.health.online = true;
    state.health.pairingRequired = true;
    state.health.authenticated = false;
    updateHeaderAndSettings();
  }
  if (res?.ok && res.conversation) {
    state.detail = res.conversation;
    state.detailApiBase = res.apiBase || '';
    state.detailIsLocalOnly = !res.online || Boolean(res.conversation.isLocalOnly);
  } else {
    state.detailError = res ? res.error || ui('detailMissing') : ui('detailFailed');
  }
  state.detailLoading = false;
  renderDetailView();
}

async function toggleStarById(id: string, isLocalOnly: boolean): Promise<boolean | null> {
  const res = await sendBg<ToggleStarResponse>({
    type: 'TOGGLE_CONVERSATION_STAR',
    id,
    isLocalOnly,
  }).catch(() => null);
  if (res?.authRequired) {
    state.authRequired = true;
    state.health.online = true;
    state.health.pairingRequired = true;
    state.health.authenticated = false;
    updateHeaderAndSettings();
  }
  if (!res?.ok || typeof res.starred !== 'boolean') {
    showToast(res?.error || ui('starFailed'));
    return null;
  }

  // Update cached list items
  const item = state.items.find((it) => it.id === id);
  if (item) item.starred = res.starred;
  if (item && state.starredOnly && !res.starred) {
    state.items = state.items.filter((it) => it.id !== id);
    state.total = Math.max(0, state.total - 1);
  }
  if (state.detail && state.detail.id === id) {
    state.detail.starred = res.starred;
  }

  showToast(res.starred ? ui('starred') : ui('unstarred'));
  return res.starred;
}

async function runSearch(): Promise<void> {
  if (searchDebounce !== null) {
    window.clearTimeout(searchDebounce);
    searchDebounce = null;
  }
  const revision = ++searchRevision;
  const authToken = state.settings.authToken;
  state.loading = true;
  renderResults();
  const res = await sendBg<SearchResponse>({
    type: 'SEARCH_CONVERSATIONS',
    query: {
      q: state.query,
      platform: state.platform,
      starred: state.starredOnly || undefined,
      limit: 60,
    },
  }).catch(() => null);
  if (revision !== searchRevision || authToken !== state.settings.authToken) return;
  state.searchFailed = !Array.isArray(res?.items);
  if (res && !state.searchFailed) {
    state.health.online = res.online;
    state.health.pendingCount = res.pendingCount;
    state.authRequired = Boolean(res.authRequired);
    if (res.authRequired) {
      state.health.pairingRequired = true;
      state.health.authenticated = false;
    } else if (res.online) {
      state.health.authenticated = true;
    }
    if (res.port) {
      state.health.port = res.port;
      state.settings.port = res.port;
    }
    state.items = res.items;
    state.total = res.total ?? state.items.length;
    if (res.byPlatform) {
      state.byPlatform = res.byPlatform;
    }
  } else {
    state.items = [];
    state.total = 0;
  }
  state.loading = false;
  updateHeaderAndSettings();
  renderPlatformChips();
  renderResults();
}

async function refreshAll(): Promise<void> {
  const revision = ++refreshRevision;
  const [settings, health, tabStatus] = await Promise.all([
    sendBg<ExtensionSettings>({ type: 'GET_SETTINGS' }).catch(() => ({
      ...DEFAULT_EXTENSION_SETTINGS,
      pausedPlatforms: {},
    })),
    sendBg<HealthResponse>({ type: 'HEALTH_CHECK' }).catch(() => state.health),
    sendBg<CurrentTabStatus>({ type: 'GET_ACTIVE_TAB_STATUS' }).catch(() => state.tabStatus),
  ]);
  if (revision !== refreshRevision) return;
  state.settings = {
    ...DEFAULT_EXTENSION_SETTINGS,
    ...settings,
    pausedPlatforms: settings.pausedPlatforms || {},
  };
  state.health = health;
  state.authRequired = Boolean(health.online && health.pairingRequired && health.authenticated === false);
  if (health.online && health.port) {
    state.settings.port = health.port;
  }
  state.tabStatus = tabStatus;
  applyTheme(state.settings.theme);
  updateHeaderAndSettings();
  updateCurrentTabBar();
  await runSearch();
}

function bindShellEvents(): void {
  const btnConn = document.getElementById('btn-conn');
  const btnOpenPanel = document.getElementById('btn-open-panel');
  const btnRefresh = document.getElementById('btn-refresh');
  const btnTestPort = document.getElementById('btn-test-port');
  const btnFlush = document.getElementById('btn-flush-queue');
  const btnRetryConn = document.getElementById('btn-retry-conn');
  const toggleAuto = document.getElementById('toggle-autosync') as HTMLInputElement | null;
  const toggleSitePause = document.getElementById('toggle-site-pause') as HTMLInputElement | null;
  const pausedList = document.getElementById('paused-platforms-list');
  const btnOpenPair = document.getElementById('btn-open-pair');
  const btnClearToken = document.getElementById('btn-clear-token');
  const pairInput = document.getElementById('input-pair-code') as HTMLInputElement | null;
  const btnPairSubmit = document.getElementById('btn-pair-submit') as HTMLButtonElement | null;
  const togglePill = document.getElementById('toggle-pill') as HTMLInputElement | null;
  const themeSeg = document.getElementById('theme-seg');
  const btnCurSync = document.getElementById('btn-cur-sync');
  const btnCurContinue = document.getElementById('btn-cur-continue');
  const searchInput = document.getElementById('search-input') as HTMLInputElement | null;
  const searchClear = document.getElementById('search-clear');
  const starFilter = document.getElementById('btn-star-filter');
  const chips = document.getElementById('platform-chips');
  const listEl = document.getElementById('result-list');
  const detailView = document.getElementById('detail-view');

  btnConn?.addEventListener('click', () => {
    state.settingsOpen = !state.settingsOpen;
    updateHeaderAndSettings();
  });

  document.getElementById('btn-close-settings')?.addEventListener('click', () => {
    state.settingsOpen = false;
    updateHeaderAndSettings();
    btnConn?.focus();
  });

  btnOpenPanel?.addEventListener('click', async () => {
    const res = await sendBg<{ ok: boolean }>({ type: 'OPEN_SIDE_PANEL' });
    if (res?.ok) {
      window.close();
    } else {
      showToast(ui('noSidePanel'));
    }
  });

  btnRefresh?.addEventListener('click', () => void refreshAll());

  btnTestPort?.addEventListener('click', async () => {
    const portInput = document.getElementById('input-port') as HTMLInputElement | null;
    const nextPort = Number(portInput?.value || 43127);
    if (!Number.isInteger(nextPort) || nextPort < 1024 || nextPort > 65535) {
      showToast(ui('invalidPort'));
      return;
    }
    state.settings = await sendBg<ExtensionSettings>({
      type: 'UPDATE_SETTINGS',
      patch: { port: nextPort },
    });
    state.health = await sendBg<HealthResponse>({
      type: 'HEALTH_CHECK',
      portOverride: nextPort,
    });
    updateHeaderAndSettings();
    if (state.health.online) {
      showToast(ui('portConnected', nextPort));
      await runSearch();
    } else {
      showToast(ui('portMissing', nextPort));
    }
  });

  btnFlush?.addEventListener('click', async () => {
    const res = await sendBg<{ flushed: number; remaining: number; online: boolean; authRequired?: boolean }>({
      type: 'FLUSH_QUEUE',
    });
    state.health = await sendBg<HealthResponse>({ type: 'HEALTH_CHECK' });
    if (res.authRequired) {
      state.authRequired = true;
      state.health.pairingRequired = true;
      state.health.authenticated = false;
    }
    updateHeaderAndSettings();
    if (res.authRequired) {
      showToast(ui('pairBeforeSync'));
    } else if (!res.online) {
      showToast(ui('startDesktop'));
    } else if (res.flushed > 0) {
      showToast(ui('flushed', res.flushed));
      await runSearch();
    } else {
      showToast(ui('queueEmpty'));
    }
  });

  const submitPairingCode = async (): Promise<void> => {
    if (btnPairSubmit?.disabled) return;
    const code = (pairInput?.value || '').replace(/\s+/g, '').trim();
    if (!/^\d{6}$/.test(code)) {
      showToast(ui('codeHint'));
      pairInput?.focus();
      return;
    }
    if (btnPairSubmit) {
      btnPairSubmit.disabled = true;
      btnPairSubmit.textContent = ui('pairingNow');
    }
    let res: PairResponse;
    try {
      res = await sendBg<PairResponse>({ type: 'PAIR_WITH_CODE', code });
    } catch {
      showToast(ui('workerUnavailable'));
      return;
    } finally {
      if (btnPairSubmit) {
        btnPairSubmit.disabled = false;
        btnPairSubmit.textContent = ui('pairSubmit');
      }
    }
    if (res?.ok) {
      if (pairInput) pairInput.value = '';
      state.authRequired = false;
      state.pairingPromptVisible = false;
      showToast(ui('pairSuccess'));
      await refreshAll();
    } else {
      showToast(res?.error || ui('pairFailed'));
      pairInput?.focus();
    }
  };

  btnPairSubmit?.addEventListener('click', () => void submitPairingCode());
  pairInput?.addEventListener('input', () => {
    pairInput.value = pairInput.value.replace(/\s+/g, '');
  });
  pairInput?.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      void submitPairingCode();
    }
  });

  btnOpenPair?.addEventListener('click', () => {
    state.pairingPromptVisible = true;
    state.settingsOpen = false;
    if (state.viewMode === 'detail') closeDetailView();
    updateHeaderAndSettings();
    window.setTimeout(() => pairInput?.focus(), 40);
  });

  btnClearToken?.addEventListener('click', async () => {
    state.settings = await sendBg<ExtensionSettings>({ type: 'CLEAR_AUTH_TOKEN' });
    // 解绑时先清除已打开的桌面端原文，再重新加载本机离线缓存。
    state.settingsOpen = false;
    state.items = [];
    state.total = 0;
    state.byPlatform = {};
    state.loading = true;
    closeDetailView();
    document.getElementById('detail-view')?.replaceChildren();
    showToast(ui('unpaired'));
    await refreshAll();
  });

  btnRetryConn?.addEventListener('click', async () => {
    state.health = await sendBg<HealthResponse>({ type: 'HEALTH_CHECK' });
    if (state.health.online && state.health.port) {
      state.settings.port = state.health.port;
    }
    updateHeaderAndSettings();
    if (state.health.online) {
      showToast(
        state.health.discovered
          ? ui('portDiscovered', state.health.port)
          : ui('reconnected')
      );
      await runSearch();
    } else {
      showToast(ui('stillOffline'));
    }
  });

  toggleAuto?.addEventListener('change', async () => {
    state.settings = await sendBg<ExtensionSettings>({
      type: 'UPDATE_SETTINGS',
      patch: { autoSync: toggleAuto.checked },
    });
    showToast(toggleAuto.checked ? ui('autoEnabled') : ui('autoDisabled'));
  });

  toggleSitePause?.addEventListener('change', async () => {
    const platform = state.tabStatus.platform;
    if (!platform) return;
    const paused = toggleSitePause.checked;
    state.settings = await sendBg<ExtensionSettings>({
      type: 'TOGGLE_PLATFORM_PAUSE',
      platform,
      paused,
    });
    state.tabStatus.paused = paused;
    updateHeaderAndSettings();
    updateCurrentTabBar();
    const meta = PLATFORM_META[platform] || PLATFORM_META.custom;
    showToast(paused ? ui('pausedFor', platformLabel(meta.name)) : ui('resumedFor', platformLabel(meta.name)));
  });

  pausedList?.addEventListener('click', async (e) => {
    const btn = (e.target as HTMLElement)?.closest('[data-resume-platform]') as HTMLElement | null;
    if (!btn) return;
    const pid = btn.getAttribute('data-resume-platform') as PlatformId | null;
    if (!pid) return;
    state.settings = await sendBg<ExtensionSettings>({
      type: 'TOGGLE_PLATFORM_PAUSE',
      platform: pid,
      paused: false,
    });
    if (state.tabStatus.platform === pid) {
      state.tabStatus.paused = false;
    }
    updateHeaderAndSettings();
    updateCurrentTabBar();
    const meta = PLATFORM_META[pid] || PLATFORM_META.custom;
    showToast(ui('resumedFor', platformLabel(meta.name)));
  });

  togglePill?.addEventListener('change', async () => {
    state.settings = await sendBg<ExtensionSettings>({
      type: 'UPDATE_SETTINGS',
      patch: { showFloatingPill: togglePill.checked },
    });
    showToast(togglePill.checked ? ui('floatingShown') : ui('floatingHidden'));
  });

  themeSeg?.addEventListener('click', async (e) => {
    const btn = (e.target as HTMLElement)?.closest('[data-theme-val]') as HTMLElement | null;
    if (!btn) return;
    const val = btn.getAttribute('data-theme-val') as ExtensionSettings['theme'];
    state.settings = await sendBg<ExtensionSettings>({
      type: 'UPDATE_SETTINGS',
      patch: { theme: val },
    });
    applyTheme(val);
    updateHeaderAndSettings();
  });

  btnCurSync?.addEventListener('click', async () => {
    btnCurSync.textContent = ui('syncing');
    const nextStatus = await sendBg<CurrentTabStatus | null>({
      type: 'TRIGGER_ACTIVE_TAB_ACTION',
      action: 'SYNC_NOW',
    });
    btnCurSync.textContent = ui('sync');
    if (nextStatus) {
      state.tabStatus = nextStatus;
      updateCurrentTabBar();
    }
    showToast(ui('syncRequested'));
    await runSearch();
  });

  btnCurContinue?.addEventListener('click', async () => {
    const res = await sendBg<{ ok?: boolean } | null>({
      type: 'TRIGGER_ACTIVE_TAB_ACTION',
      action: 'COPY_CONTINUE_PROMPT',
    });
    showToast(res?.ok ? ui('currentDraftCopied') : ui('currentEmpty'));
  });

  searchInput?.addEventListener('input', () => {
    // 等待输入停顿时，旧查询也不能再更新列表。
    searchRevision++;
    state.query = searchInput.value;
    searchClear?.classList.toggle('hidden', state.query.length === 0);
    if (searchDebounce !== null) window.clearTimeout(searchDebounce);
    searchDebounce = window.setTimeout(() => {
      searchDebounce = null;
      void runSearch();
    }, 180);
  });

  searchClear?.addEventListener('click', () => {
    if (!searchInput) return;
    searchInput.value = '';
    state.query = '';
    searchClear.classList.add('hidden');
    searchInput.focus();
    void runSearch();
  });

  starFilter?.addEventListener('click', () => {
    state.starredOnly = !state.starredOnly;
    starFilter.classList.toggle('active', state.starredOnly);
    void runSearch();
  });

  // Smooth horizontal wheel scroll for chips
  chips?.addEventListener('wheel', (e) => {
    const row = (e.target as HTMLElement).closest('.md-chips');
    if (row && row.scrollWidth > row.clientWidth && Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
      row.scrollLeft += e.deltaY;
      e.preventDefault();
    }
  });

  chips?.addEventListener('click', (e) => {
    const btn = (e.target as HTMLElement)?.closest('[data-platform]') as HTMLElement | null;
    if (!btn) return;
    state.platform = (btn.getAttribute('data-platform') || 'all') as PlatformId | 'all';
    renderPlatformChips();
    void runSearch();
  });

  // Card list clicks: action buttons OR open built-in reader detail view
  listEl?.addEventListener('click', async (e) => {
    const targetEl = e.target as HTMLElement;
    const card = targetEl.closest('.md-card') as HTMLElement | null;
    if (!card) return;

    const id = card.getAttribute('data-id') || '';
    const isLocalOnly = card.getAttribute('data-local') === '1';
    const btn = targetEl.closest('[data-act]') as HTMLButtonElement | null;

    // Click anywhere on card body -> open built-in conversation reader!
    if (!btn) {
      await openConversationDetail(id, isLocalOnly);
      return;
    }

    const act = btn.getAttribute('data-act');

    if (act === 'toggle-star') {
      const nextStar = await toggleStarById(id, isLocalOnly);
      if (nextStar !== null) {
        renderResults();
      }
      return;
    }

    if (act === 'open') {
      const safeUrl = sanitizeHttpUrl(btn.getAttribute('data-url'));
      if (safeUrl) {
        await chrome.tabs.create({ url: safeUrl });
      } else {
        showToast(ui('unsupportedUrl'));
      }
      return;
    }

    if (act === 'insert') {
      const origHtml = btn.innerHTML;
      btn.disabled = true;
      const res = await sendBg<{ ok: boolean; prompt?: string; error?: string }>({
        type: 'GET_CONTINUATION_PROMPT',
        id,
        isLocalOnly,
      });
      btn.disabled = false;
      if (res?.ok && res.prompt) {
        const outcome = await insertPromptOrFallbackCopy(res.prompt);
        if (outcome === 'inserted' || outcome === 'copied') {
          btn.classList.add('done');
          btn.textContent = outcome === 'inserted' ? ui('insertDone') : ui('copyDone');
          window.setTimeout(() => {
            btn.classList.remove('done');
            btn.innerHTML = origHtml;
          }, 1600);
        }
      } else {
        showToast(res?.error || ui('draftFailed'));
      }
      return;
    }

    if (act === 'continue') {
      const origHtml = btn.innerHTML;
      btn.disabled = true;
      const res = await sendBg<{ ok: boolean; prompt?: string; error?: string }>({
        type: 'GET_CONTINUATION_PROMPT',
        id,
        isLocalOnly,
      });
      btn.disabled = false;
      if (res?.ok && res.prompt) {
        const copied = await copyClipboard(res.prompt);
        if (copied) {
          btn.classList.add('done');
          btn.textContent = ui('draftCopied');
          showToast(ui('pasteDraft'));
          window.setTimeout(() => {
            btn.classList.remove('done');
            btn.innerHTML = origHtml;
          }, 1600);
        } else {
          showToast(ui('clipboardFailed'));
        }
      } else {
        showToast(res?.error || ui('draftFailed'));
      }
      return;
    }

    if (act === 'export') {
      btn.disabled = true;
      const res = await sendBg<{ ok: boolean; markdown?: string; title?: string; error?: string }>({
        type: 'GET_CONVERSATION_MARKDOWN',
        id,
        isLocalOnly,
      });
      btn.disabled = false;
      if (res?.ok && res.markdown) {
        const title = res.title || card.querySelector('.md-card-title')?.textContent || 'memodock-conversation';
        triggerDownloadMarkdown(res.markdown, title);
        showToast(ui('markdownSaved'));
      } else {
        showToast(res?.error || ui('markdownFailed'));
      }
    }
  });

  // Conversation Detail Reader interactions
  detailView?.addEventListener('click', async (e) => {
    const target = e.target as HTMLElement;

    // Copy individual fenced code block
    const copyCodeBtn = target.closest('[data-copy-code]') as HTMLButtonElement | null;
    if (copyCodeBtn) {
      const wrap = copyCodeBtn.closest('.md-code-wrap');
      const codeText = wrap?.querySelector('pre code')?.textContent || '';
      const copied = await copyClipboard(codeText);
      if (copied) {
        const orig = copyCodeBtn.textContent || ui('copyCode');
        copyCodeBtn.textContent = ui('copyDone');
        showToast(ui('codeCopied'));
        window.setTimeout(() => {
          copyCodeBtn.textContent = orig;
        }, 1400);
      } else {
        showToast(ui('codeFailed'));
      }
      return;
    }

    const btn = target.closest('[data-detail-act]') as HTMLButtonElement | null;
    if (!btn) return;
    const act = btn.getAttribute('data-detail-act');

    if (act === 'back') {
      closeDetailView();
      return;
    }

    const conv = state.detail;
    if (!conv) return;

    if (act === 'star') {
      const nextStar = await toggleStarById(conv.id, state.detailIsLocalOnly);
      if (nextStar !== null) {
        renderDetailView();
      }
      return;
    }

    if (act === 'open') {
      const safeUrl = sanitizeHttpUrl(btn.getAttribute('data-url') || conv.url);
      if (safeUrl) {
        await chrome.tabs.create({ url: safeUrl });
      } else {
        showToast(ui('unsupportedUrl'));
      }
      return;
    }

    if (act === 'copy-msg') {
      const idx = Number(btn.getAttribute('data-msg-idx'));
      const msg = conv.messages[idx];
      if (!msg) return;
      const text = msg.thinking
        ? `【思考过程】\n${msg.thinking}\n\n${msg.content}`
        : msg.content;
      const copied = await copyClipboard(text || '');
      if (copied) {
        const origHtml = btn.innerHTML;
        btn.classList.add('done');
        btn.textContent = ui('copyDone');
        showToast(ui('messageCopied'));
        window.setTimeout(() => {
          btn.classList.remove('done');
          btn.innerHTML = origHtml;
        }, 1400);
      } else {
        showToast(ui('messageFailed'));
      }
      return;
    }

    if (act === 'insert') {
      const origHtml = btn.innerHTML;
      btn.disabled = true;
      const prompt = buildContinuationPromptFromConversation(conv);
      const outcome = await insertPromptOrFallbackCopy(prompt);
      btn.disabled = false;
      if (outcome === 'inserted' || outcome === 'copied') {
        btn.textContent = outcome === 'inserted' ? ui('inputFilled') : ui('promptCopied');
        window.setTimeout(() => {
          btn.innerHTML = origHtml;
        }, 1600);
      }
      return;
    }

    if (act === 'continue') {
      const origHtml = btn.innerHTML;
      const prompt = buildContinuationPromptFromConversation(conv);
      const copied = await copyClipboard(prompt);
      if (copied) {
        btn.classList.add('done');
        btn.textContent = ui('draftCopied');
        showToast(ui('copiedPrompt'));
        window.setTimeout(() => {
          btn.classList.remove('done');
          btn.innerHTML = origHtml;
        }, 1600);
      } else {
        showToast(ui('copyPromptFailed'));
      }
      return;
    }

    if (act === 'export') {
      const md = buildMarkdownFromConversation(conv);
      triggerDownloadMarkdown(md, conv.title || 'memodock-conversation');
      showToast(ui('markdownSaved'));
    }
  });

  // Keyboard shortcuts: '/' focuses search, 'Escape' closes detail -> settings -> clears search
  window.addEventListener('keydown', (e) => {
    if (
      e.key === '/' &&
      state.viewMode === 'list' &&
      !state.settingsOpen &&
      document.activeElement !== searchInput &&
      document.activeElement?.tagName !== 'INPUT'
    ) {
      e.preventDefault();
      searchInput?.focus();
    } else if (e.key === 'Escape') {
      if (state.settingsOpen) {
        state.settingsOpen = false;
        updateHeaderAndSettings();
        btnConn?.focus();
      } else if (state.viewMode === 'detail') {
        closeDetailView();
      } else if (searchInput && state.query) {
        searchInput.value = '';
        state.query = '';
        searchClear?.classList.add('hidden');
        void runSearch();
      }
    }
  });
}

renderShell();
void refreshAll();
