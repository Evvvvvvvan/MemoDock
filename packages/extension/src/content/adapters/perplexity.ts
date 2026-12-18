import { MessageInput, MessageRole } from '../../shared/types';
import {
  cleanConversationTitle,
  dedupeConsecutiveMessages,
  extractFallbackSemanticTurns,
  extractMessageFromElement,
  fallbackConversationId,
  filterOutNestedElements,
  isAnyVisible,
  matchUrlPatterns,
  normalizeExplicitId,
  queryAllSafe,
  sortElementsInDomOrder,
} from './base';
import { PlatformAdapter } from './types';

const URL_PATTERNS = [/^https:\/\/(www\.)?perplexity\.ai(\/|$)/i];

const THINKING_SELECTORS = [
  '[class*="reasoning"]',
  '[class*="thinking"]',
  '[data-testid*="thought"]',
];

const STRIP_SELECTORS = [
  '[data-testid="answer-actions"]',
  '[class*="citation-popover"]',
  '[class*="related-questions"]',
];

const ANSWER_CONTAINER_SELECTORS = [
  '[data-testid="answer-content"]',
  '[class*="answer-body"]',
  'main .prose',
  '[class*="markdown"]',
];

const USER_QUERY_SELECTORS = [
  '[data-testid="thread-query"]',
  '[data-testid="user-query"]',
  '.group\\/query',
  '[class*="query-text"]',
  '[class*="user-query"]',
  'main h1[class*="font-display"]',
  'main h2[class*="font-display"]',
  'main h1',
];

function isInsideAnswerContainer(el: Element, answerEls: Element[]): boolean {
  if (answerEls.some((ans) => ans === el || ans.contains(el))) {
    return true;
  }
  try {
    if (
      el.closest(
        '.prose, [data-testid="answer-content"], [class*="answer-body"], [class*="markdown"], [class*="related-questions"]'
      )
    ) {
      return true;
    }
  } catch {
    // ignore closest errors in non-standard DOM
  }
  return false;
}

export const perplexityAdapter: PlatformAdapter = {
  platform: 'perplexity',
  name: 'Perplexity',
  urlPatterns: URL_PATTERNS,
  inputSelectors: [
    '#ask-input',
    'textarea[placeholder*="Ask"]',
    'textarea[placeholder*="追问"]',
    'div[contenteditable="true"][role="textbox"]',
    'textarea',
  ],

  match(url: URL): boolean {
    return matchUrlPatterns(url, URL_PATTERNS);
  },

  getExplicitConversationId(url: URL): string | null {
    const m =
      /\/search\/([a-zA-Z0-9_.-]+)/.exec(url.pathname) ||
      /\/thread\/([a-zA-Z0-9_.-]+)/.exec(url.pathname);
    return normalizeExplicitId(m?.[1]);
  },

  getConversationId(url: URL, doc: Document): string | null {
    return this.getExplicitConversationId(url, doc) || fallbackConversationId('perplexity', url, doc);
  },

  getTitle(doc: Document, messages?: MessageInput[]): string {
    const answerEls = filterOutNestedElements(queryAllSafe(doc, ANSWER_CONTAINER_SELECTORS));
    const queryCandidates = queryAllSafe(doc, USER_QUERY_SELECTORS).filter(
      (el) => !isInsideAnswerContainer(el, answerEls)
    );
    let heading = '';
    for (const cand of queryCandidates) {
      const txt = cand.textContent?.replace(/\s+/g, ' ').trim() || '';
      if (txt.length >= 2 && txt.length <= 160) {
        heading = txt;
        break;
      }
    }
    return cleanConversationTitle(
      heading || doc.title,
      [/\s*[-|–]\s*Perplexity$/i, /^Perplexity\s*[-|–]\s*/i],
      messages
    );
  },

  async extractMessages(doc: Document): Promise<MessageInput[]> {
    // 1. Identify assistant answer blocks first so markdown <h1> headings inside answers are NEVER mistaken for user queries
    const answerEls = filterOutNestedElements(queryAllSafe(doc, ANSWER_CONTAINER_SELECTORS));

    // 2. Identify user queries (initial query + follow-up questions) strictly outside answer containers
    const rawUserEls = queryAllSafe(doc, USER_QUERY_SELECTORS).filter(
      (el) => !isInsideAnswerContainer(el, answerEls)
    );
    const userEls = filterOutNestedElements(rawUserEls);

    if (userEls.length > 0 || answerEls.length > 0) {
      const tagged: { el: Element; role: MessageRole }[] = [];
      for (const u of userEls) {
        tagged.push({ el: u, role: 'user' });
      }
      for (const a of answerEls) {
        // Avoid duplicate if an answer somehow equals a user query element
        if (userEls.includes(a)) continue;
        tagged.push({ el: a, role: 'assistant' });
      }

      const ordered = sortElementsInDomOrder(tagged.map((t) => t.el));
      const roleMap = new Map(tagged.map((t) => [t.el, t.role]));
      const messages: MessageInput[] = [];

      for (const el of ordered) {
        const role = roleMap.get(el) || 'assistant';
        const msg = await extractMessageFromElement(
          el,
          role,
          role === 'assistant'
            ? {
                thinkingSelectors: THINKING_SELECTORS,
                stripSelectors: STRIP_SELECTORS,
              }
            : {
                stripSelectors: STRIP_SELECTORS,
              }
        );
        if (msg) messages.push(msg);
      }

      if (messages.length > 0) return dedupeConsecutiveMessages(messages);
    }

    return extractFallbackSemanticTurns(doc);
  },

  isStreaming(doc: Document): boolean {
    return isAnyVisible(doc, [
      'button[aria-label*="Stop"]',
      '[data-testid="stop-generating"]',
      '[class*="streaming"]',
    ]);
  },
};
