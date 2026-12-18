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

const URL_PATTERNS = [
  /^https:\/\/(www\.)?kimi\.com(\/|$)/i,
  /^https:\/\/kimi\.moonshot\.cn(\/|$)/i,
  /^https:\/\/(www\.)?kimi\.ai(\/|$)/i,
];

const THINKING_SELECTORS = [
  '[class*="think-container"]',
  '[class*="think-content"]',
  '[class*="k1-think"]',
  '[class*="reasoning"]',
];

const STRIP_SELECTORS = [
  '[class*="segment-assistant-actions"]',
  '[class*="action-bar"]',
  '[class*="feedback"]',
];

export const kimiAdapter: PlatformAdapter = {
  platform: 'kimi',
  name: 'Kimi',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    '[data-testid="msh-chatinput-editor"]',
    '.chat-input-editor [contenteditable="true"]',
    'div[role="textbox"][contenteditable="true"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m = /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('kimi', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[class*="chat-header"] [class*="title"]',
      '[class*="history-item"][class*="active"]',
      'header h1',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*Kimi(\.ai)?$/i, /^Kimi(\.ai)?\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[class*="chat-content-item-user"]',
        '[class*="segment-user"]',
        '[data-testid="user-message"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[class*="chat-content-item-assistant"]',
        '[class*="segment-assistant"]',
        '[data-testid="assistant-message"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.markdown', '.markdown-body', '[class*="markdown"]'],
      },
      userOptions: {
        contentSelectors: ['[class*="user-content"]', '[class*="segment-content"]'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      '[class*="stop-btn"]',
      '[class*="stop-generate"]',
      'button[aria-label*="停止"]',
      'button[aria-label*="Stop"]',
    ]);
  },
};
