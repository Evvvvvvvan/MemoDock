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

const URL_PATTERNS = [/^https:\/\/(www\.)?poe\.com(\/|$)/i];

const THINKING_SELECTORS = [
  '[class*="Message_thought"]',
  '[class*="Thinking"]',
  '[class*="Reasoning"]',
  '[data-testid*="thought"]',
];

const STRIP_SELECTORS = [
  '[class*="ChatMessageActionBar"]',
  '[class*="Message_actionBar"]',
  '[class*="ChatMessageSuggestedReplies"]',
  '[class*="Feedback"]',
];

export const poeAdapter: PlatformAdapter = {
  platform: 'poe',
  name: 'Poe',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea[class*="GrowingTextArea_textArea"]',
    'textarea[placeholder*="Talk to"]',
    'textarea[placeholder*="Message"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/s\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('poe', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[class*="ChatHeader_title"]',
      '[class*="ChatHeader"] h1',
      'aside a[aria-current="page"]',
      'header h1',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*Poe$/i, /^Poe\s*[-|–]\s*/i],
      messages
    );
  },

  getModel(doc: Document): string {
    return pickFirstText(doc, [
      '[class*="BotHeader_boldTitle"]',
      '[class*="ChatHeader_botName"]',
      '[class*="BotInfoCard"] [class*="name"]',
    ]);
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[class*="Message_humanMessageBubble"]',
        '[class*="ChatMessage_humanMessage"]',
        '[data-testid="human-message"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[class*="Message_botMessageBubble"]',
        '[class*="ChatMessage_botMessage"]',
        '[data-testid="bot-message"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['[class*="Markdown_markdownContainer"]', '.markdown', '[class*="Message_messageText"]'],
      },
      userOptions: {
        contentSelectors: ['[class*="Markdown_markdownContainer"]', '[class*="Message_messageText"]'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      '[class*="ChatBreakButton"]',
      '[class*="StopButton"]',
      'button[aria-label*="Stop"]',
      '[class*="Message_streaming"]',
    ]);
  },
};
