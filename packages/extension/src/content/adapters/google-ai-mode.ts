import { MessageInput } from '../../shared/types';
import {
  cleanConversationTitle,
  extractFallbackSemanticTurns,
  extractInterleavedTurns,
  fallbackConversationId,
  isAnyVisible,
  normalizeExplicitId,
  pickFirstText,
} from './base';
import { PlatformAdapter } from './types';

const URL_PATTERNS = [
  /^https:\/\/(www\.)?google\.com\/search\?(?:.*&)?udm=50(?:&|$)/i,
  /^https:\/\/(www\.)?google\.com\/search\?(?:.*&)?tbm=aimode(?:&|$)/i,
  /^https:\/\/(www\.)?google\.com\/aimode(\/|$|\?)/i,
];

const AI_MODE_DOM_MARKERS = [
  '[data-aim-container]',
  '[data-attrid="ai_mode_thread"]',
  '[data-testid="ai-mode-thread"]',
  '[data-ai-mode="true"]',
  '[data-async-type="aimode"]',
  '[data-aim-role="user"]',
  '[data-aim-role="model"]',
  '[data-testid="ai-mode-response"]',
  '[class*="aim-thread"]',
];

const THINKING_SELECTORS = [
  '[data-aim-thinking]',
  '[class*="aim-thinking"]',
  '[class*="reasoning"]',
  '[data-testid*="thought"]',
];

const STRIP_SELECTORS = [
  '[data-testid="ai-mode-actions"]',
  '[class*="aim-feedback"]',
  '[class*="citation-carousel"]',
  '[role="toolbar"]',
  '.sr-only',
];

function isGoogleSearchHost(url: URL): boolean {
  if (url.protocol !== 'https:') return false;
  const host = url.hostname.toLowerCase();
  if (host !== 'google.com' && host !== 'www.google.com') return false;
  return url.pathname === '/search' || url.pathname === '/aimode' || url.pathname.startsWith('/aimode/');
}

export const googleAiModeAdapter: PlatformAdapter = {
  platform: 'google_ai_mode',
  name: 'Google AI Mode',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    'textarea[aria-label*="Ask anything"]',
    'textarea[aria-label*="Ask a follow-up"]',
    'textarea[aria-label*="追问"]',
    '[data-aim-input] textarea',
    '[data-aim-container] textarea',
    'div[role="textbox"][contenteditable="true"]',
    'textarea[name="q"]',
  ],

  match(url: URL): boolean {
    if (!isGoogleSearchHost(url)) return false;
    if (url.pathname === '/aimode' || url.pathname.startsWith('/aimode/')) {
      return true;
    }
    // Strictly require AI Mode URL parameter on /search so ordinary Google Search pages NEVER match
    const udm = (url.searchParams.get('udm') || '').trim();
    const tbm = (url.searchParams.get('tbm') || '').trim().toLowerCase();
    return udm === '50' || tbm === 'aimode';
  },

  matchDom(url: URL, doc: Document): boolean {
    if (!isGoogleSearchHost(url)) return false;
    if (this.match(url)) return true;
    // Only activate on /search without udm=50 when an explicit Google AI Mode thread container exists in DOM
    try {
      return Boolean(doc.querySelector(AI_MODE_DOM_MARKERS.join(', ')));
    } catch {
      return false;
    }
  },

  getExplicitConversationId(url: URL): string | null {
    const queryId = normalizeExplicitId(
      url.searchParams.get('thread_id') ||
        url.searchParams.get('conversation_id') ||
        url.searchParams.get('chat_id') ||
        url.searchParams.get('aim_id')
    );
    if (queryId) return queryId;

    const pathMatch = /\/aimode\/([a-zA-Z0-9_-]+)/.exec(url.pathname);
    return normalizeExplicitId(pathMatch?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('google_ai_mode', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const firstQuery = pickFirstText(doc, [
      '[data-testid="ai-mode-query"]',
      '[data-aim-query]',
      '[data-aim-role="user"]',
      '[class*="aim-user-query"]',
    ]);
    return cleanConversationTitle(
      firstQuery || doc.title,
      [
        /\s*[-|–]\s*Google\s*(Search|搜索|AI Mode)$/i,
        /^Google\s*(Search|搜索|AI Mode)\s*[-|–]\s*/i,
      ],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    const primary = await extractInterleavedTurns(doc, {
      userSelectors: [
        '[data-aim-role="user"]',
        '[data-testid="ai-mode-user-turn"]',
        '[data-testid="ai-mode-query"]',
        '[data-aim-query]',
        '[class*="aim-user-query"]',
        '[data-role="user"]',
      ],
      assistantSelectors: [
        '[data-aim-role="model"]',
        '[data-aim-role="assistant"]',
        '[data-testid="ai-mode-response"]',
        '[data-aim-response]',
        '[data-attrid="ai_mode_response"]',
        '[class*="aim-response"]',
        '[data-role="assistant"]',
      ],
      assistantOptions: {
        thinkingSelectors: THINKING_SELECTORS,
        stripSelectors: STRIP_SELECTORS,
        contentSelectors: ['[data-testid="ai-mode-markdown"]', '.markdown', '.prose', '[class*="aim-markdown"]'],
      },
      userOptions: {
        stripSelectors: STRIP_SELECTORS,
      },
    });
    if (primary.length > 0) return primary;

    // Only run semantic fallback if an AI Mode container is actually present (avoid scraping regular Google Search)
    const aiRoot = doc.querySelector(AI_MODE_DOM_MARKERS.join(', '));
    if (aiRoot) {
      const scopedDoc = {
        querySelector: (s: string) => aiRoot.querySelector(s),
        querySelectorAll: (s: string) => aiRoot.querySelectorAll(s),
        body: aiRoot,
      } as unknown as Document;
      return extractFallbackSemanticTurns(scopedDoc);
    }

    return [];
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[aria-label*="Stop"]',
      'button[aria-label*="停止"]',
      '[data-aim-streaming="true"]',
      '[class*="aim-loading"]',
    ]);
  },
};
