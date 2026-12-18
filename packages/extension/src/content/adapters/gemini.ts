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
    const active = pickFirstText(doc, [
      '.conversation-title',
      '[data-test-id="conversation-title"]',
      'conversations-list .selected .conversation-title',
    ]);
    return cleanConversationTitle(
      active || doc.title,
      [/\s*[-|–]\s*Google Gemini$/i, /\s*[-|–]\s*Gemini$/i, /^Gemini\s*[-|–]\s*/i],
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
