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
  /^https:\/\/(www\.)?grok\.com(\/|$)/i,
  /^https:\/\/(www\.)?x\.com\/i\/grok(\/|$|\?)/i,
];

const THINKING_SELECTORS = [
  '[class*="thinking"]',
  '[class*="reasoning"]',
  '[data-testid*="thought"]',
];

const STRIP_SELECTORS = [
  '[class*="action-buttons"]',
  '[data-testid="message-actions"]',
];

export const grokAdapter: PlatformAdapter = {
  platform: 'grok',
  name: 'Grok',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea[aria-label*="Grok"]',
    'textarea[aria-label*="Ask"]',
    'form textarea',
    '.ProseMirror[contenteditable="true"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const convParam = normalizeExplicitId(url.searchParams.get('conversation'));
    if (convParam) return convParam;
    const m =
      /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/c\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('grok', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      'header h1',
      '[data-testid="chat-title"]',
      'nav a[aria-current="page"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–/]\s*(Grok|X)$/i, /^Grok\s*[-|–/]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[data-testid="user-message"]',
        '[class*="items-end"] .message-bubble',
        '[class*="user-message"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[data-testid="assistant-message"]',
        '[class*="items-start"] .message-bubble',
        '[class*="assistant-message"]',
        '.response-content-markdown',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.response-content-markdown', '.markdown', '.prose'],
      },
      userOptions: {
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[aria-label*="Stop"]',
      '[data-testid="stop-button"]',
    ]);
  },
};
