import { MessageInput } from '../../shared/types';
import {
  cleanConversationTitle,
  extractFallbackSemanticTurns,
  extractInterleavedTurns,
  fallbackConversationId,
  isAnyVisible,
  matchUrlPatterns,
  normalizeExplicitId,
  pickFirstText,
} from './base';
import { PlatformAdapter } from './types';

const URL_PATTERNS = [/^https:\/\/gemini\.google\.com(\/|$)/i];

const THINKING_SELECTORS = [
  'model-thoughts',
  '.thoughts-container',
  '[class*="thoughts-content"]',
  '[data-test-id*="thought"]',
];

const STRIP_SELECTORS = [
  'message-actions',
  '.response-footer',
  '.action-buttons',
  '.tts-button',
];

export const geminiAdapter: PlatformAdapter = {
  platform: 'gemini',
  name: 'Gemini',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'rich-textarea .ql-editor[contenteditable="true"]',
    '.ql-editor[contenteditable="true"]',
    'rich-textarea [contenteditable="true"]',
    'div[role="textbox"][contenteditable="true"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/app\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/gem\/[^/]+\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/share\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('gemini', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    // 侧栏按最近活动排序。页面切换时选中样式可能滞后，先按当前会话的完整路径匹配。
    const current = new URL(doc.URL);
    let active = '';
    let staleSelection = false;
    if (this.getExplicitConversationId(current)) {
      const path = current.pathname.replace(/\/$/, '');
      let hasLinks = false;
      for (const link of doc.querySelectorAll('a[href*="/app/"], a[href*="/gem/"], a[href*="/share/"]')) {
        const title = link.querySelector('.title-text, .conversation-title, [data-test-id="conversation-title"]');
        if (!title) continue;
        let target: URL;
        try {
          target = new URL(link.getAttribute('href')!, current);
        } catch {
          // 正文中损坏的链接不能阻止当前会话归档。
          continue;
        }
        if (target.origin !== current.origin || !this.getExplicitConversationId(target)) continue;
        hasLinks = true;
        if (target.pathname.replace(/\/$/, '') === path) {
          active = title.textContent?.trim() || '';
          if (active) break;
        } else if (link.getAttribute('aria-current') === 'page' || /\b(?:selected|is-active)\b/.test(link.className)) {
          staleSelection = true;
        }
      }
      if (!hasLinks) {
        active = pickFirstText(doc, [
          'conversations-list .selected .conversation-title',
          'conversations-list .selected [data-test-id="conversation-title"]',
          '[aria-current="page"] .conversation-title',
          '[aria-selected="true"] .conversation-title',
          'main header .conversation-title',
        ]);
      }
    }
    return cleanConversationTitle(
      active || (staleSelection ? '' : doc.title),
      [/\s*[-|–]\s*(?:Google )?Gemini$/i, /^(?:Google )?Gemini\s*[-|–]\s*/i],
      messages
    );
  },

  getModel(doc: Document): string {
    return pickFirstText(doc, [
      '[data-test-id="bard-mode-menu-button"]',
      '.logo-pill-label-container',
    ]);
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        'user-query',
        '.user-query-container',
        '[data-test-id="user-query"]',
      ],
      assistantSelectors: [
        'model-response',
        '.model-response-container',
        '[data-test-id="model-response"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['message-content .markdown', 'message-content', '.markdown'],
      },
      userOptions: {
        contentSelectors: ['.query-text', '.user-query-bubble-with-background'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[aria-label*="Stop"]',
      'button[aria-label*="停止"]',
      'model-response .avatar_spinner_animation',
      '.stop-icon',
    ]);
  },
};
