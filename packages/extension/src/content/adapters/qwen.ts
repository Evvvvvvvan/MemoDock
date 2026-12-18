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
  /^https:\/\/chat\.qwen\.ai(\/|$)/i,
  /^https:\/\/tongyi\.aliyun\.com(\/|$)/i,
  /^https:\/\/qianwen\.aliyun\.com(\/|$)/i,
];

const THINKING_SELECTORS = [
  '[class*="think-content"]',
  '[class*="deep-think"]',
  '[class*="reasoning"]',
  '[data-testid*="think"]',
];

const STRIP_SELECTORS = [
  '[class*="message-actions"]',
  '[class*="operate-bar"]',
  '[class*="feedback"]',
];

const RESERVED_IDS = new Set(['qianwen', 'tongyi']);

export const qwenAdapter: PlatformAdapter = {
  platform: 'qwen',
  name: '通义千问',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea#chat-input',
    'textarea[placeholder*="千问"]',
    'textarea[placeholder*="Ask"]',
    'textarea',
    '[contenteditable="true"][role="textbox"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const queryId = normalizeExplicitId(
      url.searchParams.get('sessionId') || url.searchParams.get('chatId'),
      RESERVED_IDS
    );
    if (queryId) return queryId;
    const m =
      /\/c\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1], RESERVED_IDS);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('qwen', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[class*="session-title"]',
      '[class*="chat-title"]',
      '[aria-current="page"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*(Qwen|通义千问|通义)$/i, /^(Qwen|通义千问|通义)\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '.user-message',
        '[class*="user-message"]',
        '[class*="questionItem"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '.assistant-message',
        '[class*="response-message"]',
        '[class*="assistant-message"]',
        '[class*="answerItem"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.markdown-prose', '.tongyi-markdown', '.markdown-body', '.markdown'],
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
      '[class*="stop-btn"]',
      'button[aria-label*="Stop"]',
      'button[aria-label*="停止"]',
      '[data-testid="stop-button"]',
    ]);
  },
};
