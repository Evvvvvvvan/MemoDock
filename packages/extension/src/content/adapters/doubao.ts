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

const URL_PATTERNS = [/^https:\/\/(www\.)?doubao\.com(\/|$)/i];

const THINKING_SELECTORS = [
  '[data-testid*="think"]',
  '[class*="think-block"]',
  '[class*="think-content"]',
  '[class*="reasoning"]',
];

const STRIP_SELECTORS = [
  '[data-testid="message_action_bar"]',
  '[class*="message-action"]',
  '[class*="suggest-list"]',
];

export const doubaoAdapter: PlatformAdapter = {
  platform: 'doubao',
  name: '豆包',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea[data-testid="chat_input_input"]',
    '[data-testid="chat_input_input"]',
    'textarea[placeholder*="发消息"]',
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
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('doubao', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[data-testid="chat_header_title"]',
      '[class*="chat-title"]',
      '[aria-current="page"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*豆包$/i, /^豆包\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[data-testid="send_message"]',
        '[class*="send-message"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[data-testid="receive_message"]',
        '[class*="receive-message"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['[data-testid="message_text_content"]', '[class*="markdown"]', '.flow-markdown-body'],
      },
      userOptions: {
        contentSelectors: ['[data-testid="message_text_content"]'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      '[data-testid="chat_input_stop_button"]',
      '[class*="stop-btn"]',
      'button[aria-label*="停止"]',
    ]);
  },
};
