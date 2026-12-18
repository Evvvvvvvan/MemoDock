import { htmlElementToMarkdown } from '../../shared/dom-to-md';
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

const URL_PATTERNS = [/^https:\/\/chat\.deepseek\.com(\/|$)/i];

const THINKING_SELECTORS = [
  '.ds-think-content',
  '[class*="ds-think"]',
  '[class*="think-content"]',
  '[class*="reasoning-content"]',
  '[class*="thought-content"]',
  '[data-testid*="think"]',
];

const STRIP_SELECTORS = [
  '.ds-flex[class*="icon"]',
  '[class*="message-actions"]',
  '[class*="feedback"]',
  '.ds-icon-button',
  '[class*="ds-message-toolbar"]',
];

const RESERVED_IDS = new Set(['s', 'a']);

export const deepseekAdapter: PlatformAdapter = {
  platform: 'deepseek',
  name: 'DeepSeek',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea#chat-input',
    'textarea[placeholder*="DeepSeek"]',
    'textarea[placeholder*="发消息"]',
    'textarea[placeholder*="Message"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/a\/chat\/s\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/s\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1], RESERVED_IDS);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('deepseek', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[class*="chat-header"] [class*="title"]',
      '[class*="session-item"][class*="active"]',
      '[aria-current="page"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*DeepSeek$/i, /^DeepSeek\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const baseUrl = typeof location !== 'undefined' ? location.href : '';

    // Tier 1: DeepSeek .ds-message turns (handles unified and sibling thinking containers)
    const dsMessages = filterOutNestedElements(
      queryAllSafe(doc, [
        '.ds-message',
        '[data-testid="ds-message"]',
        '[class*="ds-message--"]',
      ])
    );
    if (dsMessages.length > 0) {
      const ordered = sortElementsInDomOrder(dsMessages);
      const messages: MessageInput[] = [];
      let pendingThinking = '';

      for (const el of ordered) {
        const hasMarkdown = Boolean(
          el.querySelector('.ds-markdown, [class*="ds-markdown"], .markdown-body')
        );
        const hasThink = THINKING_SELECTORS.some((s) => Boolean(el.querySelector(s)));
        const cls = (el.className || '').toLowerCase();
        const roleAttr = (el.getAttribute('data-role') || '').toLowerCase();
        const isExplicitUser = roleAttr === 'user' || /\buser\b|human|question/.test(cls);
        const isAssistant =
          !isExplicitUser &&
          (roleAttr === 'assistant' || hasMarkdown || hasThink || /assistant|bot|ai|reply/.test(cls));

        if (hasThink && !hasMarkdown && !isExplicitUser) {
          // Standalone thinking block preceding assistant response
          const thinkMd = htmlElementToMarkdown(el, { baseUrl }).trim();
          if (thinkMd) {
            pendingThinking = pendingThinking ? `${pendingThinking}\n\n${thinkMd}` : thinkMd;
          }
          continue;
        }

        const msg = await extractMessageFromElement(el, isAssistant ? 'assistant' : 'user', {
          thinkingSelectors: isAssistant ? THINKING_SELECTORS : [],
          stripSelectors: STRIP_SELECTORS,
          contentSelectors: isAssistant ? ['.ds-markdown', '[class*="ds-markdown"]', '.markdown-body'] : [],
        });

        if (msg) {
          if (isAssistant && pendingThinking) {
            msg.thinking = msg.thinking
              ? `${pendingThinking}\n\n${msg.thinking}`
              : pendingThinking;
            pendingThinking = '';
          }
          messages.push(msg);
        }
      }

      if (pendingThinking) {
        messages.push({ role: 'assistant', content: '', thinking: pendingThinking });
      }

      if (messages.length > 0) return dedupeConsecutiveMessages(messages);
    }

    // Tier 2: explicit user / assistant class patterns across DeepSeek UI versions
    const interleaved = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[class*="user-message"]',
        '[data-role="user"]',
        '[data-testid="user-message"]',
        '.fbb737a4',
      ],
      assistantSelectors: [
        '[class*="assistant-message"]',
        '[data-role="assistant"]',
        '[data-testid="assistant-message"]',
        '.ds-markdown',
        '[class*="ds-markdown"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.ds-markdown', '[class*="ds-markdown"]', '.markdown-body'],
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
      '[class*="stop-btn"]',
      '[class*="ds-typing"]',
      '[data-testid="stop-button"]',
      'button[aria-label*="停止"]',
      'button[aria-label*="Stop"]',
    ]);
  },
};
