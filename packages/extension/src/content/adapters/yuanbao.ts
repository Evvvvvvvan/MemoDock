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

const URL_PATTERNS = [/^https:\/\/yuanbao\.tencent\.com(\/|$)/i];

const THINKING_SELECTORS = [
  '.hyc-component-reasoner',
  '[class*="reasoner"]',
  '[class*="think-content"]',
  '[class*="deep-think"]',
];

const STRIP_SELECTORS = [
  '.agent-chat__toolbar',
  '[class*="chat-toolbar"]',
  '[class*="feedback"]',
];

// Default Yuanbao bot landing slug before a real session ID is created
const RESERVED_IDS = new Set(['naqivtmsda', 'agent']);

export const yuanbaoAdapter: PlatformAdapter = {
  platform: 'yuanbao',
  name: '腾讯元宝',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    '.ql-editor[contenteditable="true"]',
    '[class*="chat-input"] [contenteditable="true"]',
    'textarea',
    '[contenteditable="true"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const twoSeg = /\/chat\/[^/]+\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    if (twoSeg) {
      return normalizeExplicitId(twoSeg[1]);
    }
    const oneSeg = /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(oneSeg?.[1], RESERVED_IDS);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('yuanbao', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '.agent-chat__header__title',
      '[class*="conv-item--active"]',
      '[class*="chat-title"]',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*(腾讯元宝|元宝)$/i, /^(腾讯元宝|元宝)\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '.agent-chat__list__item--human',
        '[class*="bubble--human"]',
        '[class*="item--human"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '.agent-chat__list__item--ai',
        '[class*="bubble--ai"]',
        '[class*="item--ai"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.hyc-content-md', '.yb-markdown', '.markdown-body', '.markdown'],
      },
      userOptions: {
        contentSelectors: ['.hyc-content-text', '.agent-chat__bubble__text'],
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      '.agent-chat__input-box__stop',
      '[class*="stop-btn"]',
      'button[aria-label*="停止"]',
    ]);
  },
};
