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

const URL_PATTERNS = [/^https:\/\/(www\.)?chatglm\.cn(\/|$)/i];

const THINKING_SELECTORS = [
  '[class*="think-content"]',
  '[class*="reasoning"]',
  '[class*="thought-box"]',
  '[class*="deep-think"]',
];

const STRIP_SELECTORS = [
  '[class*="interact-operate"]',
  '[class*="answer-footer"]',
  '[class*="action-bar"]',
  '[class*="feedback"]',
  '[class*="recommend-question"]',
];

const RESERVED_IDS = new Set(['alltoolsdetail', 'gdetail', 'main', 'home']);

export const chatglmAdapter: PlatformAdapter = {
  platform: 'chatglm',
  name: '智谱清言',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea.scroll-display-none',
    '.input-box-inner textarea',
    'textarea[placeholder*="输入"]',
    'textarea[placeholder*="清言"]',
    'textarea',
    '[contenteditable="true"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const queryId = normalizeExplicitId(
      url.searchParams.get('cid') ||
        url.searchParams.get('conversation_id') ||
        url.searchParams.get('chat_id') ||
        url.searchParams.get('sessionId'),
      RESERVED_IDS
    );
    if (queryId) return queryId;

    const m =
      /\/(?:detail|chat|c|conversation)\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/main\/gdetail\/[^/]+\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1], RESERVED_IDS);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('chatglm', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '.conversation-title',
      '[class*="chat-title"]',
      '[class*="history-item"][class*="active"]',
      '[class*="session-active"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*(智谱清言|ChatGLM|清言)$/i, /^(智谱清言|ChatGLM|清言)\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '.question-txt',
        '[class*="question-item"]',
        '[class*="user-message"]',
        '[class*="conversation-user"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '.answer-content-wrap',
        '[class*="answer-item"]',
        '[class*="assistant-message"]',
        '[class*="conversation-assistant"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.markdown-body', '.md-body', '[class*="markdown"]'],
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
      '[class*="stop-generating"]',
      '[class*="stop-btn"]',
      'button[aria-label*="停止"]',
      '[class*="generating"]',
    ]);
  },
};
