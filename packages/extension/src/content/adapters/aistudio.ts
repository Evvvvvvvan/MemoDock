import { MessageInput } from '../../shared/types';
import {
  cleanConversationTitle,
  dedupeConsecutiveMessages,
  extractFallbackSemanticTurns,
  extractInterleavedTurns,
  extractMessageFromElement,
  fallbackConversationId,
  filterOutNestedElements,
  isAnyVisible,
  matchUrlPatterns,
  normalizeExplicitId,
  pickFirstText,
  queryAllSafe,
  sortElementsInDomOrder,
} from './base';
import { PlatformAdapter } from './types';

const URL_PATTERNS = [/^https:\/\/aistudio\.google\.com(\/|$)/i];

const THINKING_SELECTORS = [
  'ms-thought-chunk',
  '.thought-container',
  '[class*="thought-panel"]',
  '[class*="thinking"]',
  '[class*="reasoning"]',
];

const STRIP_SELECTORS = [
  'ms-chat-turn-options',
  '.turn-footer',
  '.actions-container',
  '[class*="turn-actions"]',
  '.sr-only',
];

const RESERVED_IDS = new Set(['new_chat', 'new_freeform', 'new_tuned_model', 'apikey', 'library']);

export const aistudioAdapter: PlatformAdapter = {
  platform: 'aistudio',
  name: 'Google AI Studio',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'ms-autosize-textarea textarea',
    'textarea[aria-label*="Type something"]',
    'textarea[aria-label*="Enter a prompt"]',
    'footer textarea',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const paramId = normalizeExplicitId(
      url.searchParams.get('promptId') || url.searchParams.get('id'),
      RESERVED_IDS
    );
    if (paramId) return paramId;
    const m =
      /\/(?:app\/)?prompts\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/(?:app\/)?chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1], RESERVED_IDS);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('aistudio', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      'input.prompt-title-input',
      '[data-testid="prompt-title"]',
      '.toolbar-title',
      'ms-toolbar h1',
      'header h1',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*Google AI Studio$/i, /^Google AI Studio\s*[-|–]\s*/i, /\s*[-|–]\s*AI Studio$/i],
      messages
    );
  },

  getModel(doc: Document): string {
    return pickFirstText(doc, [
      'ms-model-selector button',
      '[data-testid="model-selector"]',
      '.model-selector-card .title',
      'button[aria-label*="Model"]',
    ]);
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    // Tier 1: Google AI Studio <ms-chat-turn> custom elements
    const turnEls = filterOutNestedElements(
      queryAllSafe(doc, ['ms-chat-turn', '.chat-turn-container'])
    );
    if (turnEls.length > 0) {
      const ordered = sortElementsInDomOrder(turnEls);
      const messages: MessageInput[] = [];
      for (const el of ordered) {
        const roleAttr = (
          el.getAttribute('data-turn-role') ||
          el.querySelector('[data-turn-role]')?.getAttribute('data-turn-role') ||
          ''
        ).toLowerCase();
        const cls = `${el.className || ''} ${el.querySelector('.chat-turn-container')?.className || ''}`.toLowerCase();
        const isUser =
          roleAttr === 'user' ||
          /\buser\b/.test(cls) ||
          Boolean(el.querySelector('.user-prompt-container, [data-turn-role="User"]'));
        const isModel =
          roleAttr === 'model' ||
          roleAttr === 'assistant' ||
          /\bmodel\b|\bassistant\b/.test(cls) ||
          Boolean(el.querySelector('.model-prompt-container, [data-turn-role="Model"]'));

        if (!isUser && !isModel) continue;
        const role = isUser ? 'user' : 'assistant';
        const msg = await extractMessageFromElement(el, role, {
          thinkingSelectors: role === 'assistant' ? THINKING_SELECTORS : [],
          stripSelectors: STRIP_SELECTORS,
          contentSelectors:
            role === 'assistant'
              ? ['ms-cmark-node', '.turn-content', '.markdown-content', '.markdown']
              : ['.user-prompt-container', '.turn-content', 'ms-text-chunk'],
        });
        if (msg) messages.push(msg);
      }
      if (messages.length > 0) return dedupeConsecutiveMessages(messages);
    }

    // Tier 2: explicit user / model containers
    const interleaved = await extractInterleavedTurns(doc, {
      userSelectors: ['.user-prompt-container', '[data-turn-role="User"]', '[data-role="user"]'],
      assistantSelectors: ['.model-prompt-container', '[data-turn-role="Model"]', '[data-role="assistant"]'],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['ms-cmark-node', '.markdown-content', '.markdown'],
      },
      userOptions: {
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (interleaved.length > 0) return interleaved;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[aria-label*="Stop"]',
      'button.stop-button',
      'ms-run-button[aria-label*="Stop"]',
      '.generating-indicator',
      'mat-progress-bar',
    ]);
  },
};
