import { ui } from '../shared/language';
import { formatRelativeTime } from '../shared/formatters';
import { PillPosition, SyncVisualState } from '../shared/types';

const PILL_POS_KEY = 'memodock_pill_position';
const DEFAULT_POS: PillPosition = { right: 20, bottom: 24 };

export interface FloatingPillCallbacks {
  onSyncNow: () => Promise<unknown>;
  onOpenSidePanel: () => Promise<unknown>;
  onInsertContinuePrompt: () => Promise<unknown>;
  onCopyContinuePrompt: () => Promise<unknown>;
  onExportMarkdown: () => Promise<unknown>;
  onTogglePlatformPause: () => Promise<unknown>;
  onHidePill: () => Promise<unknown>;
}

export interface PillStatusUpdate {
  state: SyncVisualState;
  platformName: string;
  messageCount: number;
  paused?: boolean;
  lastSyncedAt?: string;
  pendingCount?: number;
  detailText?: string;
}

const BRAND_SVG = `<svg width="16" height="16" viewBox="0 0 128 128" fill="none" aria-hidden="true">
  <defs>
    <linearGradient id="md-p-bg" x1="12" y1="116" x2="116" y2="12" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#0B132B"/>
      <stop offset="52%" stop-color="#1D4ED8"/>
      <stop offset="100%" stop-color="#06B6D4"/>
    </linearGradient>
  </defs>
  <rect x="4" y="4" width="120" height="120" rx="28" fill="url(#md-p-bg)"/>
  <path d="M35.2 82.8 A32.2 32.2 0 0 0 92.8 82.8" stroke="#BAE6FD" stroke-width="11" stroke-linecap="round"/>
  <line x1="64" y1="70" x2="64" y2="98" stroke="#BAE6FD" stroke-width="9" stroke-linecap="round"/>
  <rect x="28" y="30" width="72" height="42" rx="17" fill="#FFFFFF"/>
  <circle cx="46.5" cy="51" r="6" fill="#1D4ED8"/>
  <circle cx="64" cy="51" r="6" fill="#2563EB"/>
  <circle cx="81.5" cy="51" r="6" fill="#0891B2"/>
</svg>`;

const ICON_SYNC = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>`;
const ICON_SEARCH = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/><circle cx="9.5" cy="10.5" r="2.5"/><path d="m11.5 12.5 1.5 1.5"/></svg>`;
const ICON_INSERT = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m8 11 4 4 4-4"/><rect x="3" y="17" width="18" height="4" rx="1.5"/></svg>`;
const ICON_CONTINUE = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`;
const ICON_DOWNLOAD = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" x2="12" y1="15" y2="3"/></svg>`;
const ICON_PAUSE = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>`;
const ICON_PLAY = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="6 4 20 12 6 20 6 4"/></svg>`;
const ICON_HIDE = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/></svg>`;

const PILL_STYLES = `
:host {
  all: initial;
  position: fixed;
  inset: 0;
  pointer-events: none;
  z-index: 2147483647;
  font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Segoe UI", Roboto, sans-serif;
  -webkit-font-smoothing: antialiased;
}

.md-root {
  --md-surface: rgba(255, 255, 255, 0.84);
  --md-surface-solid: rgba(255, 255, 255, 0.96);
  --md-border: rgba(15, 23, 42, 0.11);
  --md-text: #0f172a;
  --md-text-muted: #64748b;
  --md-hover: rgba(15, 23, 42, 0.06);
  --md-divider: rgba(15, 23, 42, 0.08);
  --md-shadow: 0 8px 28px rgba(15, 23, 42, 0.14), 0 2px 6px rgba(15, 23, 42, 0.08);
  --md-toast-bg: #0f172a;
  --md-toast-text: #f8fafc;
}

.md-root[data-theme="dark"] {
  --md-surface: rgba(18, 24, 38, 0.82);
  --md-surface-solid: rgba(18, 24, 38, 0.95);
  --md-border: rgba(248, 250, 252, 0.14);
  --md-text: #f1f5f9;
  --md-text-muted: #94a3b8;
  --md-hover: rgba(248, 250, 252, 0.09);
  --md-divider: rgba(248, 250, 252, 0.1);
  --md-shadow: 0 12px 34px rgba(0, 0, 0, 0.45), 0 2px 8px rgba(0, 0, 0, 0.3);
  --md-toast-bg: #e2e8f0;
  --md-toast-text: #0f172a;
}

.md-anchor {
  position: fixed;
  pointer-events: auto;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
  user-select: none;
  touch-action: none;
}

.md-anchor.hidden {
  display: none !important;
}

.md-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 36px;
  padding: 0 12px 0 9px;
  border-radius: 999px;
  background: var(--md-surface);
  border: 1px solid var(--md-border);
  box-shadow: var(--md-shadow);
  backdrop-filter: blur(16px) saturate(180%);
  -webkit-backdrop-filter: blur(16px) saturate(180%);
  color: var(--md-text);
  font-size: 12.5px;
  font-weight: 550;
  letter-spacing: -0.01em;
  cursor: grab;
  transition: transform 0.16s ease, box-shadow 0.16s ease, border-color 0.16s ease;
}

.md-pill:hover {
  transform: translateY(-1px);
  border-color: rgba(37, 99, 235, 0.35);
}

.md-pill.dragging {
  cursor: grabbing;
  transform: scale(1.03);
}

.md-brand {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.md-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: #94a3b8;
  transition: background-color 0.2s ease, box-shadow 0.2s ease;
}

.md-dot[data-state="synced"] {
  background: #10b981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.2);
}

.md-dot[data-state="syncing"] {
  background: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.25);
  animation: md-pulse 1.3s ease-in-out infinite;
}

.md-dot[data-state="cached"] {
  background: #f59e0b;
  box-shadow: 0 0 0 3px rgba(245, 158, 11, 0.22);
}

.md-dot[data-state="paused"] {
  background: #64748b;
  box-shadow: 0 0 0 3px rgba(100, 116, 139, 0.24);
}

.md-dot[data-state="error"] {
  background: #ef4444;
  box-shadow: 0 0 0 3px rgba(239, 68, 68, 0.2);
}

@keyframes md-pulse {
  0%, 100% { opacity: 1; transform: scale(1); }
  50% { opacity: 0.55; transform: scale(0.84); }
}

.md-pill-label {
  white-space: nowrap;
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.md-menu {
  position: absolute;
  width: 262px;
  border-radius: 14px;
  background: var(--md-surface-solid);
  border: 1px solid var(--md-border);
  box-shadow: var(--md-shadow);
  backdrop-filter: blur(20px) saturate(180%);
  -webkit-backdrop-filter: blur(20px) saturate(180%);
  color: var(--md-text);
  overflow: hidden;
  opacity: 0;
  transform: translateY(6px) scale(0.97);
  pointer-events: none;
  transition: opacity 0.16s ease, transform 0.16s ease;
}

.md-menu.open {
  opacity: 1;
  transform: translateY(0) scale(1);
  pointer-events: auto;
}

.md-menu-header {
  padding: 12px 14px 10px;
  border-bottom: 1px solid var(--md-divider);
}

.md-menu-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.md-menu-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}

.md-badge {
  font-size: 11px;
  font-weight: 500;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--md-hover);
  color: var(--md-text-muted);
}

.md-status-row {
  margin-top: 6px;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--md-text-muted);
}

.md-menu-list {
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.md-action {
  all: unset;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 8px 10px;
  border-radius: 9px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--md-text);
  cursor: pointer;
  transition: background-color 0.12s ease;
}

.md-action:hover {
  background: var(--md-hover);
}

.md-action:active {
  transform: scale(0.99);
}

.md-action-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--md-text-muted);
  flex-shrink: 0;
}

.md-action-divider {
  height: 1px;
  margin: 4px 6px;
  background: var(--md-divider);
}

.md-action-muted {
  color: var(--md-text-muted);
}

.md-toast {
  position: absolute;
  bottom: 44px;
  right: 0;
  padding: 6px 11px;
  border-radius: 9px;
  background: var(--md-toast-bg);
  color: var(--md-toast-text);
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.22);
  opacity: 0;
  transform: translateY(4px);
  pointer-events: none;
  transition: opacity 0.16s ease, transform 0.16s ease;
}

.md-toast.show {
  opacity: 1;
  transform: translateY(0);
}
`;

function detectDarkMode(): boolean {
  const html = document.documentElement;
  const body = document.body;
  const themeAttr = (html.getAttribute('data-theme') || html.getAttribute('data-color-mode') || '').toLowerCase();
  if (themeAttr === 'dark') return true;
  if (themeAttr === 'light') return false;
  if (html.classList.contains('dark') || body?.classList.contains('dark')) return true;
  if (html.classList.contains('light') || body?.classList.contains('light')) return false;

  // Inspect actual page background luminance
  try {
    const bg = getComputedStyle(body || html).backgroundColor;
    const m = /rgba?\((\d+),\s*(\d+),\s*(\d+)/.exec(bg);
    if (m) {
      const r = Number(m[1]);
      const g = Number(m[2]);
      const b = Number(m[3]);
      if (!(r === 0 && g === 0 && b === 0 && bg.includes('0)'))) {
        const lum = 0.299 * r + 0.587 * g + 0.114 * b;
        return lum < 128;
      }
    }
  } catch {
    // ignore
  }
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false;
}

export class FloatingStatusPill {
  private host: HTMLDivElement;
  private shadow: ShadowRoot;
  private rootEl: HTMLDivElement;
  private anchorEl: HTMLDivElement;
  private pillEl: HTMLDivElement;
  private dotEl: HTMLSpanElement;
  private labelEl: HTMLSpanElement;
  private menuEl: HTMLDivElement;
  private badgeEl: HTMLSpanElement;
  private statusDotEl: HTMLSpanElement;
  private statusTextEl: HTMLSpanElement;
  private pauseIconEl: HTMLSpanElement;
  private pauseLabelEl: HTMLSpanElement;
  private toastEl: HTMLDivElement;

  private callbacks: FloatingPillCallbacks;
  private position: PillPosition = { ...DEFAULT_POS };
  private menuOpen = false;
  private visible = true;
  private toastTimer: number | null = null;
  private themeObserver: MutationObserver | null = null;
  private mediaQuery: MediaQueryList | null = null;
  private readonly handleThemeChange = (): void => {
    this.syncTheme();
  };
  private readonly handleWindowPointerDown = (e: PointerEvent): void => {
    if (!this.menuOpen) return;
    const path = e.composedPath();
    if (!path.includes(this.anchorEl)) {
      this.setMenuOpen(false);
    }
  };
  private readonly handleWindowResize = (): void => {
    this.applyPosition();
    if (this.menuOpen) this.positionMenuSmartly();
  };

  private isDragging = false;
  private didDrag = false;
  private dragStartX = 0;
  private dragStartY = 0;
  private dragStartRight = DEFAULT_POS.right;
  private dragStartBottom = DEFAULT_POS.bottom;

  private currentStatus: PillStatusUpdate = {
    state: 'idle',
    platformName: 'AI',
    messageCount: 0,
    paused: false,
  };

  constructor(callbacks: FloatingPillCallbacks) {
    this.callbacks = callbacks;

    this.host = document.createElement('div');
    this.host.id = 'memodock-floating-pill-host';
    this.shadow = this.host.attachShadow({ mode: 'open' });

    const style = document.createElement('style');
    style.textContent = PILL_STYLES;
    this.shadow.appendChild(style);

    this.rootEl = document.createElement('div');
    this.rootEl.className = 'md-root';

    this.anchorEl = document.createElement('div');
    this.anchorEl.className = 'md-anchor';

    // Menu Popover
    this.menuEl = document.createElement('div');
    this.menuEl.className = 'md-menu';
    this.menuEl.innerHTML = `
      <div class="md-menu-header">
        <div class="md-menu-top">
          <span class="md-menu-title">${BRAND_SVG}<span>MemoDock</span></span>
          <span class="md-badge" data-role="platform-badge">AI</span>
        </div>
        <div class="md-status-row">
          <span class="md-dot" data-role="menu-dot" data-state="idle"></span>
          <span data-role="menu-status">${ui('waitingChat')}</span>
        </div>
      </div>
      <div class="md-menu-list">
        <button class="md-action" data-act="sync"><span class="md-action-icon">${ICON_SYNC}</span><span>${ui('syncNow')}</span></button>
        <button class="md-action" data-act="panel"><span class="md-action-icon">${ICON_SEARCH}</span><span>${ui('searchPanel')}</span></button>
        <button class="md-action" data-act="insert-continue"><span class="md-action-icon">${ICON_INSERT}</span><span>${ui('insertContinue')}</span></button>
        <button class="md-action" data-act="continue"><span class="md-action-icon">${ICON_CONTINUE}</span><span>${ui('copyContinue')}</span></button>
        <button class="md-action" data-act="export"><span class="md-action-icon">${ICON_DOWNLOAD}</span><span>${ui('exportChat')}</span></button>
        <div class="md-action-divider"></div>
        <button class="md-action" data-act="toggle-pause"><span class="md-action-icon" data-role="pause-icon">${ICON_PAUSE}</span><span data-role="pause-label">${ui('pauseSite')}</span></button>
        <button class="md-action md-action-muted" data-act="hide"><span class="md-action-icon">${ICON_HIDE}</span><span>${ui('hide')}</span></button>
      </div>
    `;

    // Toast
    this.toastEl = document.createElement('div');
    this.toastEl.className = 'md-toast';

    // Capsule button
    this.pillEl = document.createElement('div');
    this.pillEl.className = 'md-pill';
    this.pillEl.setAttribute('role', 'button');
    this.pillEl.setAttribute('tabindex', '0');
    this.pillEl.setAttribute('title', ui('buttonTitle'));
    this.pillEl.innerHTML = `
      <span class="md-brand">${BRAND_SVG}</span>
      <span class="md-dot" data-role="pill-dot" data-state="idle"></span>
      <span class="md-pill-label" data-role="pill-label">MemoDock</span>
    `;

    this.dotEl = this.pillEl.querySelector('[data-role="pill-dot"]') as HTMLSpanElement;
    this.labelEl = this.pillEl.querySelector('[data-role="pill-label"]') as HTMLSpanElement;
    this.badgeEl = this.menuEl.querySelector('[data-role="platform-badge"]') as HTMLSpanElement;
    this.statusDotEl = this.menuEl.querySelector('[data-role="menu-dot"]') as HTMLSpanElement;
    this.statusTextEl = this.menuEl.querySelector('[data-role="menu-status"]') as HTMLSpanElement;
    this.pauseIconEl = this.menuEl.querySelector('[data-role="pause-icon"]') as HTMLSpanElement;
    this.pauseLabelEl = this.menuEl.querySelector('[data-role="pause-label"]') as HTMLSpanElement;

    this.anchorEl.appendChild(this.menuEl);
    this.anchorEl.appendChild(this.toastEl);
    this.anchorEl.appendChild(this.pillEl);
    this.rootEl.appendChild(this.anchorEl);
    this.shadow.appendChild(this.rootEl);

    this.bindEvents();
    this.syncTheme();
    this.observeThemeChanges();
    void this.restorePosition();
  }

  public mount(): void {
    if (!this.host.isConnected) {
      (document.documentElement || document.body).appendChild(this.host);
    }
    this.applyPosition();
  }

  public destroy(): void {
    if (this.toastTimer !== null) {
      window.clearTimeout(this.toastTimer);
      this.toastTimer = null;
    }
    this.themeObserver?.disconnect();
    this.themeObserver = null;
    this.mediaQuery?.removeEventListener?.('change', this.handleThemeChange);
    this.mediaQuery = null;
    window.removeEventListener('pointerdown', this.handleWindowPointerDown, true);
    window.removeEventListener('resize', this.handleWindowResize);
    this.host.remove();
  }

  public setVisible(visible: boolean): void {
    this.visible = visible;
    this.anchorEl.classList.toggle('hidden', !visible);
    if (!visible) this.setMenuOpen(false);
  }

  public isVisible(): boolean {
    return this.visible;
  }

  public updateStatus(update: PillStatusUpdate): void {
    this.currentStatus = update;
    const visualState: SyncVisualState =
      update.paused && update.state !== 'syncing' ? 'paused' : update.state;

    this.dotEl.setAttribute('data-state', visualState);
    this.statusDotEl.setAttribute('data-state', visualState);
    this.badgeEl.textContent = update.paused ? ui('platformPaused', update.platformName) : update.platformName;

    this.pauseIconEl.innerHTML = update.paused ? ICON_PLAY : ICON_PAUSE;
    this.pauseLabelEl.textContent = update.paused
      ? ui('resumeSite')
      : ui('pauseSite');

    const pillShort =
      visualState === 'syncing'
        ? ui('syncing')
        : visualState === 'paused'
          ? ui('paused')
          : visualState === 'synced'
            ? ui('synced')
            : visualState === 'cached'
              ? ui('localOnly')
              : visualState === 'error'
                ? ui('syncError')
                : 'MemoDock';
    this.labelEl.textContent = pillShort;

    const timePart = update.lastSyncedAt ? ` · ${formatRelativeTime(update.lastSyncedAt)}` : '';
    const countPart = update.messageCount > 0 ? ui('messageCount', update.messageCount) : ui('noMessagesYet');
    if (update.detailText) {
      this.statusTextEl.textContent = update.detailText;
    } else if (visualState === 'paused') {
      this.statusTextEl.textContent = ui('pausedManual');
    } else if (visualState === 'synced') {
      this.statusTextEl.textContent = ui('syncedInfo', countPart, timePart);
    } else if (visualState === 'syncing') {
      this.statusTextEl.textContent = ui('syncingChat');
    } else if (visualState === 'cached') {
      const pendingStr = update.pendingCount ? ui('queued', update.pendingCount) : '';
      this.statusTextEl.textContent = ui('cachedInfo', pendingStr, countPart);
    } else if (visualState === 'error') {
      this.statusTextEl.textContent = ui('retrySync');
    } else {
      this.statusTextEl.textContent = ui('readyInfo', countPart);
    }
  }

  public showToast(message: string, durationMs = 2400): void {
    this.toastEl.textContent = message;
    this.toastEl.classList.add('show');
    if (this.toastTimer !== null) {
      window.clearTimeout(this.toastTimer);
    }
    this.toastTimer = window.setTimeout(() => {
      this.toastEl.classList.remove('show');
      this.toastTimer = null;
    }, durationMs);
  }

  private setMenuOpen(open: boolean): void {
    this.menuOpen = open;
    if (open) {
      this.positionMenuSmartly();
      // Refresh relative time when opening
      this.updateStatus(this.currentStatus);
    }
    this.menuEl.classList.toggle('open', open);
  }

  private positionMenuSmartly(): void {
    const rect = this.pillEl.getBoundingClientRect();
    const spaceAbove = rect.top;
    const spaceLeft = rect.right;

    // Vertical placement: prefer above capsule unless too close to top edge
    if (spaceAbove > 340) {
      this.menuEl.style.bottom = '44px';
      this.menuEl.style.top = 'auto';
    } else {
      this.menuEl.style.top = '44px';
      this.menuEl.style.bottom = 'auto';
    }

    // Horizontal placement: prefer right-aligned unless near left edge
    if (spaceLeft > 270) {
      this.menuEl.style.right = '0';
      this.menuEl.style.left = 'auto';
    } else {
      this.menuEl.style.left = '0';
      this.menuEl.style.right = 'auto';
    }
  }

  private clampPosition(pos: PillPosition): PillPosition {
    const vw = window.innerWidth || 1280;
    const vh = window.innerHeight || 800;
    const maxRight = Math.max(12, vw - 130);
    const maxBottom = Math.max(12, vh - 52);
    return {
      right: Math.min(Math.max(12, Math.round(pos.right)), maxRight),
      bottom: Math.min(Math.max(12, Math.round(pos.bottom)), maxBottom),
    };
  }

  private applyPosition(): void {
    this.position = this.clampPosition(this.position);
    this.anchorEl.style.right = `${this.position.right}px`;
    this.anchorEl.style.bottom = `${this.position.bottom}px`;
  }

  private async restorePosition(): Promise<void> {
    try {
      const data = await chrome.storage.local.get(PILL_POS_KEY);
      const saved = data[PILL_POS_KEY] as PillPosition | undefined;
      if (saved && typeof saved.right === 'number' && typeof saved.bottom === 'number') {
        this.position = this.clampPosition(saved);
        this.applyPosition();
      }
    } catch {
      // ignore
    }
  }

  private persistPosition(): void {
    try {
      void chrome.storage.local.set({ [PILL_POS_KEY]: this.position });
    } catch {
      // ignore
    }
  }

  private syncTheme(): void {
    this.rootEl.setAttribute('data-theme', detectDarkMode() ? 'dark' : 'light');
  }

  private observeThemeChanges(): void {
    this.mediaQuery = window.matchMedia?.('(prefers-color-scheme: dark)') || null;
    this.mediaQuery?.addEventListener?.('change', this.handleThemeChange);
    this.themeObserver = new MutationObserver(() => this.syncTheme());
    this.themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class', 'data-theme', 'data-color-mode', 'style'],
    });
  }

  private bindEvents(): void {
    // Pointer dragging + click toggle
    this.pillEl.addEventListener('pointerdown', (e: PointerEvent) => {
      if (e.button !== 0) return;
      this.isDragging = true;
      this.didDrag = false;
      this.dragStartX = e.clientX;
      this.dragStartY = e.clientY;
      this.dragStartRight = this.position.right;
      this.dragStartBottom = this.position.bottom;
      this.pillEl.setPointerCapture(e.pointerId);
    });

    this.pillEl.addEventListener('pointermove', (e: PointerEvent) => {
      if (!this.isDragging) return;
      const dx = e.clientX - this.dragStartX;
      const dy = e.clientY - this.dragStartY;
      if (!this.didDrag && Math.hypot(dx, dy) > 5) {
        this.didDrag = true;
        this.pillEl.classList.add('dragging');
        this.setMenuOpen(false);
      }
      if (this.didDrag) {
        this.position = this.clampPosition({
          right: this.dragStartRight - dx,
          bottom: this.dragStartBottom - dy,
        });
        this.applyPosition();
      }
    });

    const endDrag = (e: PointerEvent) => {
      if (!this.isDragging) return;
      this.isDragging = false;
      this.pillEl.classList.remove('dragging');
      try {
        this.pillEl.releasePointerCapture(e.pointerId);
      } catch {
        // ignore
      }
      if (this.didDrag) {
        this.persistPosition();
      } else {
        this.setMenuOpen(!this.menuOpen);
      }
    };

    this.pillEl.addEventListener('pointerup', endDrag);
    this.pillEl.addEventListener('pointercancel', endDrag);

    this.pillEl.addEventListener('keydown', (e: KeyboardEvent) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        this.setMenuOpen(!this.menuOpen);
      } else if (e.key === 'Escape') {
        this.setMenuOpen(false);
      }
    });

    // Menu button actions
    this.menuEl.addEventListener('click', (e: MouseEvent) => {
      const target = (e.target as HTMLElement)?.closest('[data-act]') as HTMLElement | null;
      if (!target) return;
      const act = target.getAttribute('data-act');
      this.setMenuOpen(false);

      if (act === 'sync') void this.callbacks.onSyncNow();
      else if (act === 'panel') void this.callbacks.onOpenSidePanel();
      else if (act === 'insert-continue') void this.callbacks.onInsertContinuePrompt();
      else if (act === 'continue') void this.callbacks.onCopyContinuePrompt();
      else if (act === 'export') void this.callbacks.onExportMarkdown();
      else if (act === 'toggle-pause') void this.callbacks.onTogglePlatformPause();
      else if (act === 'hide') void this.callbacks.onHidePill();
    });

    // Close menu on outside click
    window.addEventListener('pointerdown', this.handleWindowPointerDown, true);
    window.addEventListener('resize', this.handleWindowResize);
  }
}
