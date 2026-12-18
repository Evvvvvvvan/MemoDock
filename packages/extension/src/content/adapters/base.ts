import { extractImagesFromElement, htmlElementToMarkdown } from '../../shared/dom-to-md';
import { hashString } from '../../shared/formatters';
import { MessageInput, MessageRole, PlatformId } from '../../shared/types';

export interface TurnExtractionOptions {
  /** Selectors for thinking/reasoning containers inside an assistant turn */
  thinkingSelectors?: string[];
  /** Selectors for chrome/noise elements inside a turn to strip before Markdown conversion */
  stripSelectors?: string[];
  /** Preferred inner content selector (e.g. '.markdown', '.ds-markdown') */
  contentSelectors?: string[];
}

export function matchUrlPatterns(url: URL, patterns: RegExp[]): boolean {
  const full = url.href;
  return patterns.some((re) => re.test(full));
}

const RESERVED_NON_CONV_IDS = new Set([
  'new',
  'new_chat',
  'new-chat',
  'new_freeform',
  'new_tuned_model',
  'home',
  'app',
  'chat',
  'local',
  'discover',
  'library',
  'spaces',
  'settings',
  'recents',
  'projects',
]);

export function normalizeExplicitId(raw: string | null | undefined, extraReserved?: Set<string>): string | null {
  const val = (raw || '').trim();
  if (!val) return null;
  const lower = val.toLowerCase();
  if (RESERVED_NON_CONV_IDS.has(lower)) return null;
  if (extraReserved && extraReserved.has(lower)) return null;
  return val;
}

export function cleanConversationTitle(
  rawTitle: string,
  suffixPatterns: RegExp[],
  messages?: MessageInput[]
): string {
  let title = (rawTitle || '').replace(/\s+/g, ' ').trim();
  for (const re of suffixPatterns) {
    title = title.replace(re, '').trim();
  }
  const genericNames = new Set([
    '',
    'new chat',
    '新对话',
    '新建对话',
    'untitled prompt',
    '未命名提示',
    'chatgpt',
    'claude',
    'gemini',
    'google gemini',
    'deepseek',
    'kimi',
    'kimi.ai',
    '豆包',
    '通义千问',
    '通义',
    'qwen',
    '腾讯元宝',
    '元宝',
    'grok',
    'perplexity',
    'google ai studio',
    'ai studio',
    'google ai mode',
    'ai mode',
    'google',
    'google search',
    'google 搜索',
    'poe',
    'coze',
    '扣子',
    '扣子coze',
    '智谱清言',
    '清言',
    'chatglm',
  ]);

  if (genericNames.has(title.toLowerCase()) && messages && messages.length > 0) {
    const firstUser = messages.find((m) => m.role === 'user' && m.content.trim().length > 0);
    if (firstUser) {
      const firstLine = firstUser.content
        .replace(/```[\s\S]*?```/g, '')
        .replace(/[#>*`[\]()]/g, ' ')
        .replace(/\s+/g, ' ')
        .trim();
      if (firstLine) {
        return firstLine.slice(0, 60);
      }
    }
  }
  return title || '未命名对话';
}

export function pickFirstText(doc: Document, selectors: string[]): string {
  for (const sel of selectors) {
    try {
      const el = doc.querySelector(sel);
      if (!el) continue;
      const raw =
        el.tagName === 'INPUT' || el.tagName === 'TEXTAREA'
          ? (el as HTMLInputElement | HTMLTextAreaElement).value
          : el.textContent;
      const txt = raw?.replace(/\s+/g, ' ').trim();
      if (txt && txt.length >= 2 && txt.length <= 160) {
        return txt;
      }
    } catch {
      // ignore invalid selector
    }
  }
  return '';
}

export function fallbackConversationId(platform: PlatformId, url: URL, doc?: Document): string {
  const pathKey = `${url.origin}${url.pathname}${url.search}`;
  const titleHint = (doc?.title || '').trim().slice(0, 60);
  return `${platform}-${hashString(`${pathKey}|${titleHint}`)}`;
}

export function sortElementsInDomOrder(elements: Element[]): Element[] {
  return elements.slice().sort((a, b) => {
    if (a === b) return 0;
    const pos = a.compareDocumentPosition(b);
    if (pos & Node.DOCUMENT_POSITION_FOLLOWING) return -1;
    if (pos & Node.DOCUMENT_POSITION_PRECEDING) return 1;
    return 0;
  });
}

/**
 * Removes nested elements when an ancestor is already in the list.
 */
export function filterOutNestedElements(elements: Element[]): Element[] {
  return elements.filter((el) => !elements.some((other) => other !== el && other.contains(el)));
}

export function queryAllSafe(root: ParentNode, selectors: string[]): Element[] {
  const found: Element[] = [];
  const seen = new Set<Element>();
  for (const sel of selectors) {
    try {
      const list = root.querySelectorAll(sel);
      for (const el of Array.from(list)) {
        if (!seen.has(el)) {
          seen.add(el);
          found.push(el);
        }
      }
    } catch {
      // ignore unsupported selector
    }
  }
  return found;
}

export async function extractMessageFromElement(
  el: Element,
  role: MessageRole,
  options?: TurnExtractionOptions
): Promise<MessageInput | null> {
  const baseUrl = typeof location !== 'undefined' ? location.href : '';

  // Clone element so we can remove thinking/chrome nodes without mutating live page DOM
  const clone = el.cloneNode(true) as Element;

  // 1. Extract thinking/reasoning blocks if assistant
  const thinkingParts: string[] = [];
  if (role === 'assistant' && options?.thinkingSelectors && options.thinkingSelectors.length > 0) {
    const thinkEls = filterOutNestedElements(queryAllSafe(clone, options.thinkingSelectors));
    for (const tEl of thinkEls) {
      const tMd = htmlElementToMarkdown(tEl, { baseUrl });
      if (tMd) thinkingParts.push(tMd);
      tEl.remove();
    }
  }

  // 2. Strip platform chrome/action bars inside the turn
  if (options?.stripSelectors && options.stripSelectors.length > 0) {
    for (const chrome of queryAllSafe(clone, options.stripSelectors)) {
      chrome.remove();
    }
  }

  // 3. Extract markdown content (preferring dedicated content sub-containers if present)
  let content = '';
  if (options?.contentSelectors && options.contentSelectors.length > 0) {
    const parts: string[] = [];
    for (const sel of options.contentSelectors) {
      try {
        const subNodes = filterOutNestedElements(Array.from(clone.querySelectorAll(sel)));
        if (subNodes.length > 0) {
          for (const sub of subNodes) {
            const md = htmlElementToMarkdown(sub, { baseUrl });
            if (md) parts.push(md);
          }
          break;
        }
      } catch {
        // continue
      }
    }
    content = parts.join('\n\n').trim();
  }

  if (!content) {
    content = htmlElementToMarkdown(clone, { baseUrl }).trim();
  }

  // 4. Extract image attachments from the live DOM element (needed for naturalWidth / Canvas)
  const attachments = await extractImagesFromElement(el);

  const thinking = thinkingParts.join('\n\n').trim();
  if (!content && !thinking && attachments.length === 0) {
    return null;
  }

  const externalId =
    el.getAttribute('data-message-id') ||
    el.getAttribute('data-testid') ||
    el.getAttribute('id') ||
    undefined;

  const msg: MessageInput = {
    role,
    content: content || (attachments.length > 0 ? '[图片附件]' : ''),
  };
  if (externalId) msg.externalId = externalId;
  if (thinking) msg.thinking = thinking;
  if (attachments.length > 0) msg.attachments = attachments;

  return msg;
}

export async function extractInterleavedTurns(
  doc: Document,
  config: {
    userSelectors: string[];
    assistantSelectors: string[];
    assistantOptions?: TurnExtractionOptions;
    userOptions?: TurnExtractionOptions;
  }
): Promise<MessageInput[]> {
  const tagged: { el: Element; role: MessageRole }[] = [];

  const userEls = filterOutNestedElements(queryAllSafe(doc, config.userSelectors));
  const assistantEls = filterOutNestedElements(queryAllSafe(doc, config.assistantSelectors));

  const userSet = new Set(userEls);
  for (const el of userEls) {
    tagged.push({ el, role: 'user' });
  }
  for (const el of assistantEls) {
    if (userSet.has(el)) continue;
    // Skip if nested inside a user element or containing a user element
    if (userEls.some((u) => u.contains(el) || el.contains(u))) continue;
    tagged.push({ el, role: 'assistant' });
  }

  const ordered = sortElementsInDomOrder(tagged.map((t) => t.el));
  const roleMap = new Map(tagged.map((t) => [t.el, t.role]));

  const messages: MessageInput[] = [];
  for (const el of ordered) {
    const role = roleMap.get(el) || 'assistant';
    const opts = role === 'assistant' ? config.assistantOptions : config.userOptions;
    const msg = await extractMessageFromElement(el, role, opts);
    if (msg) messages.push(msg);
  }

  return dedupeConsecutiveMessages(messages);
}

/**
 * Fallback semantic extractor when a platform updates DOM classes drastically.
 */
export async function extractFallbackSemanticTurns(doc: Document): Promise<MessageInput[]> {
  const main = doc.querySelector('main') || doc.body;
  if (!main) return [];

  const candidates = filterOutNestedElements(
    queryAllSafe(main, [
      'article',
      '[role="article"]',
      '[data-message-author-role]',
      '[data-role="user"], [data-role="assistant"]',
      '.markdown, .markdown-body, .prose',
    ])
  );

  if (candidates.length === 0) return [];
  const ordered = sortElementsInDomOrder(candidates);
  const messages: MessageInput[] = [];

  for (let i = 0; i < ordered.length; i++) {
    const el = ordered[i];
    const roleAttr = (
      el.getAttribute('data-message-author-role') ||
      el.getAttribute('data-role') ||
      ''
    ).toLowerCase();
    const cls = `${el.className || ''} ${el.getAttribute('data-testid') || ''}`.toLowerCase();

    let role: MessageRole = i % 2 === 0 ? 'user' : 'assistant';
    if (roleAttr === 'user' || /user|human|query|question|send/.test(cls)) {
      role = 'user';
    } else if (roleAttr === 'assistant' || roleAttr === 'model' || /assistant|model|bot|answer|reply|receive|markdown|prose/.test(cls)) {
      role = 'assistant';
    }

    const msg = await extractMessageFromElement(el, role);
    if (msg) messages.push(msg);
  }

  return dedupeConsecutiveMessages(messages);
}

export function dedupeConsecutiveMessages(messages: MessageInput[]): MessageInput[] {
  const out: MessageInput[] = [];
  for (const msg of messages) {
    const prev = out[out.length - 1];
    if (
      prev &&
      prev.role === msg.role &&
      prev.content === msg.content &&
      (prev.thinking || '') === (msg.thinking || '')
    ) {
      continue;
    }
    out.push(msg);
  }
  return out;
}

export function isAnyVisible(doc: Document, selectors: string[]): boolean {
  for (const sel of selectors) {
    try {
      const els = doc.querySelectorAll(sel);
      for (const el of Array.from(els)) {
        const htmlEl = el as HTMLElement;
        if (htmlEl.offsetParent !== null) return true;
        const rect = htmlEl.getBoundingClientRect();
        if (rect.width > 0 && rect.height > 0) return true;
      }
    } catch {
      // ignore
    }
  }
  return false;
}
