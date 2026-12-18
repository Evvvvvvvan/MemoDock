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

const URL_PATTERNS = [/^https:\/\/claude\.ai(\/|$)/i];

const THINKING_SELECTORS = [
  '[data-testid*="thinking"]',
  '[class*="thinking-content"]',
  '[class*="extended-thinking"]',
];

const STRIP_SELECTORS = [
  '[data-testid="action-bar-copy"]',
  '[data-testid="message-actions"]',
  '.sr-only',
];

export const claudeAdapter: PlatformAdapter = {
  platform: 'claude',
  name: 'Claude',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'div.ProseMirror[contenteditable="true"]',
    '[data-testid="chat-input"] .ProseMirror',
    '.ProseMirror',
    'fieldset [contenteditable="true"]',
    '[contenteditable="true"][role="textbox"]',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/chat\/([a-zA-Z0-9_-]+)/.exec(url.pathname) ||
      /\/share\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('claude', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const header = pickFirstText(doc, [
      '[data-testid="chat-title-button"]',
      'header button[data-testid*="title"]',
      'header h1',
    ]);
    return cleanConversationTitle(
      header || doc.title,
      [/\s*[-|–]\s*Claude$/i, /^Claude\s*[-|–]\s*/i],
      messages
    );
  },

  getModel(doc: Document): string {
    return pickFirstText(doc, [
      '[data-testid="model-selector-dropdown"]',
      'button[data-testid*="model"]',
    ]);
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[data-testid="user-message"]',
        '.font-user-message',
      ],
      assistantSelectors: [
        '.font-claude-message',
        '.font-claude-response',
        '[data-testid="assistant-message"]',
        '[data-is-streaming]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['.standard-markdown', '.progressive-markdown', '.grid-cols-1'],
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
      '[data-is-streaming="true"]',
      'button[aria-label="Stop Response"]',
      'button[aria-label*="Stop generating"]',
    ]);
  },
};
