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
  /^https:\/\/(www\.)?coze\.cn(\/|$)/i,
  /^https:\/\/(www\.)?coze\.com(\/|$)/i,
];

const THINKING_SELECTORS = [
  '[class*="reasoning"]',
  '[class*="think-content"]',
  '[class*="thought-content"]',
  '[data-testid*="think"]',
];

const STRIP_SELECTORS = [
  '[class*="message-action"]',
  '[class*="chat-suggestion"]',
  '[class*="follow-up"]',
  '[class*="feedback"]',
  '[data-testid="message-actions"]',
];

export const cozeAdapter: PlatformAdapter = {
  platform: 'coze',
  name: '扣子Coze',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea[data-testid="chat-area-input"]',
    'textarea[class*="chat-input"]',
    'textarea[placeholder*="发消息"]',
    'textarea[placeholder*="Message"]',
    '[contenteditable="true"][role="textbox"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const queryId = normalizeExplicitId(
      url.searchParams.get('conversation_id') ||
        url.searchParams.get('conversationId') ||
        url.searchParams.get('chat_id') ||
        url.searchParams.get('chatId')
    );
    if (queryId) return queryId;

    const m =
      /\/(?:chat|c|conversation)\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/space\/[^/]+\/(?:bot|agent)\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/store\/(?:agent|bot)\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('coze', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[class*="chat-header"] [class*="title"]',
      '[class*="bot-name"]',
      '[data-testid="chat-title"]',
      'header h1',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*(扣子|Coze|扣子Coze)$/i, /^(扣子|Coze|扣子Coze)\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[data-testid="chat-message-user"]',
        '[class*="message-item-user"]',
        '[class*="chat-message-right"]',
        '[class*="send-message"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[data-testid="chat-message-bot"]',
        '[data-testid="chat-message-assistant"]',
        '[class*="message-item-bot"]',
        '[class*="message-item-assistant"]',
        '[class*="chat-message-left"]',
        '[class*="receive-message"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.flow-markdown-body', '[class*="markdown-body"]', '[class*="markdown"]', '[data-testid="message-content"]'],
      },
      userOptions: {
        contentSelectors: ['[data-testid="message-content"]', '[class*="message-text"]'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      '[data-testid="stop-generate-btn"]',
      '[class*="stop-btn"]',
      'button[aria-label*="停止"]',
      'button[aria-label*="Stop"]',
    ]);
  },
};
