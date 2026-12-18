import { MessageInput } from '../../shared/types';
import {
  cleanConversationTitle,
  dedupeConsecutiveMessages,
  extractFallbackSemanticTurns,
  extractInterleavedTurns,
  extractMessageFromElement,
  fallbackConversationId,
  isAnyVisible,
  matchUrlPatterns,
  normalizeExplicitId,
  pickFirstText,
} from './base';
import { PlatformAdapter } from './types';

const URL_PATTERNS = [
  /^https:\/\/chatgpt\.com(\/|$)/i,
  /^https:\/\/chat\.openai\.com(\/|$)/i,
];

const THINKING_SELECTORS = [
  '[data-testid*="thought"]',
  '[data-testid*="reasoning"]',
  '[class*="thought-process"]',
  '[class*="reasoning-content"]',
];

const STRIP_SELECTORS = [
  '[data-testid="copy-turn-action-button"]',
  '[data-testid="good-response-turn-action-button"]',
  '[data-testid="bad-response-turn-action-button"]',
  '.sr-only',
];

export const chatgptAdapter: PlatformAdapter = {
  platform: 'chatgpt',
  name: 'ChatGPT',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    '#prompt-textarea',
    'div#prompt-textarea[contenteditable="true"]',
    'textarea[name="prompt-textarea"]',
    'form textarea',
    '[contenteditable="true"][role="textbox"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/c\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/share\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/g\/[^/]+\/c\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('chatgpt', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const activeNav = pickFirstText(doc, [
      'nav a[aria-current="page"]',
      'aside a[data-active="true"]',
    ]);
    return cleanConversationTitle(
      activeNav || doc.title,
      [/\s*[-|–]\s*ChatGPT$/i, /^ChatGPT\s*[-|–]\s*/i],
      messages
    );
  },

  getModel(doc: Document): string {
    return pickFirstText(doc, [
      '[data-testid="model-switcher-dropdown-button"]',
      'button[aria-label*="Model selector"]',
    ]);
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    // Tier 1: official data-message-author-role attribute
    const roleNodes = Array.from(doc.querySelectorAll('[data-message-author-role]'));
    if (roleNodes.length > 0) {
      const messages: MessageInput[] = [];
      for (const node of roleNodes) {
        const rawRole = (node.getAttribute('data-message-author-role') || '').toLowerCase();
        if (rawRole !== 'user' && rawRole !== 'assistant') continue;
        const msg = await extractMessageFromElement(node, rawRole, {
          thinkingSelectors: THINKING_SELECTORS,
          stripSelectors: STRIP_SELECTORS,
          contentSelectors: rawRole === 'assistant' ? ['.markdown', '.prose'] : ['.whitespace-pre-wrap'],
        });
        if (msg) messages.push(msg);
      }
      if (messages.length > 0) return dedupeConsecutiveMessages(messages);
    }

    // Tier 2: conversation-turn articles
    const interleaved = await extractInterleavedTurns(doc, {
      userSelectors: ['article[data-turn="user"]', '[data-testid^="conversation-turn-"]:has(.whitespace-pre-wrap)'],
      assistantSelectors: ['article[data-turn="assistant"]', 'article .markdown'],
      assistantOptions: { thinkingSelectors: THINKING_SELECTORS, stripSelectors: STRIP_SELECTORS },
    });
    if (interleaved.length > 0) return interleaved;

    // Tier 3: semantic fallback
    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[data-testid="stop-button"]',
      'button[aria-label*="Stop streaming"]',
      'button[aria-label*="Stop generating"]',
      '.result-streaming',
    ]);
  },
};
