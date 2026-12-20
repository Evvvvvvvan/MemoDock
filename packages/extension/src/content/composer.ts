import { InsertTextResponse } from '../shared/types';
import { PlatformAdapter } from './adapters';

const GENERIC_COMPOSER_SELECTORS = [
  '#prompt-textarea',
  'div.ProseMirror[contenteditable="true"]',
  '.ql-editor[contenteditable="true"]',
  'rich-textarea [contenteditable="true"]',
  'textarea[data-testid*="input"]',
  'textarea[data-testid*="chat"]',
  'textarea[id*="chat"]',
  'textarea[id*="prompt"]',
  'main textarea',
  'footer textarea',
  'form textarea',
  'div[role="textbox"][contenteditable="true"]',
  'textarea',
  '[contenteditable="true"]',
];

function isElementVisibleAndEditable(el: Element): el is HTMLElement {
  if (!(el instanceof HTMLElement)) return false;
  if (el.closest('#memodock-floating-pill-host')) return false;

  if (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) {
    if (el.disabled || el.readOnly) return false;
    if (el instanceof HTMLInputElement) {
      const t = (el.type || 'text').toLowerCase();
      if (t !== 'text' && t !== 'search' && t !== '') return false;
    }
  } else {
    if (el.getAttribute('contenteditable') === 'false') return false;
    if (el.getAttribute('aria-disabled') === 'true') return false;
  }

  const style = window.getComputedStyle(el);
  if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') {
    return false;
  }
  const rect = el.getBoundingClientRect();
  if (rect.width < 24 || rect.height < 14) return false;
  return true;
}

function isLikelySearchInput(el: HTMLElement): boolean {
  if (el.closest('nav, aside, header')) return true;
  if (el instanceof HTMLInputElement && el.type === 'search') return true;
  const hint = `${el.getAttribute('placeholder') || ''} ${el.getAttribute('aria-label') || ''} ${el.id || ''}`.toLowerCase();
  return /\bsearch\b|搜索历史|搜索对话/.test(hint);
}

function findBestComposer(adapter: PlatformAdapter | null, strict = false): { el: HTMLElement; selector: string } | null {
  const selectors = [
    ...(adapter?.inputSelectors || []),
    ...GENERIC_COMPOSER_SELECTORS,
  ];
  const seen = new Set<Element>();
  const primaryMatches: { el: HTMLElement; selector: string }[] = [];
  const fallbackMatches: { el: HTMLElement; selector: string }[] = [];

  for (const sel of selectors) {
    let nodes: NodeListOf<Element>;
    try {
      nodes = document.querySelectorAll(sel);
    } catch {
      continue;
    }
    for (const node of Array.from(nodes)) {
      if (seen.has(node)) continue;
      seen.add(node);
      if (!isElementVisibleAndEditable(node)) continue;
      if (strict && !(node instanceof HTMLTextAreaElement) && !node.isContentEditable) continue;
      if (isLikelySearchInput(node)) {
        fallbackMatches.push({ el: node, selector: sel });
      } else {
        primaryMatches.push({ el: node, selector: sel });
      }
    }
  }

  if (primaryMatches.length > 0) {
    return primaryMatches[0];
  }
  if (!strict && fallbackMatches.length > 0) {
    return fallbackMatches[0];
  }
  return null;
}

function insertIntoTextAreaOrInput(
  el: HTMLTextAreaElement | HTMLInputElement,
  text: string
): boolean {
  el.focus();
  const existing = el.value || '';
  const nextVal = existing.trim().length > 0 ? `${existing.trimEnd()}\n\n${text}` : text;

  const proto =
    el instanceof HTMLTextAreaElement
      ? HTMLTextAreaElement.prototype
      : HTMLInputElement.prototype;
  const nativeSetter = Object.getOwnPropertyDescriptor(proto, 'value')?.set;

  try {
    const proceed = el.dispatchEvent(
      new InputEvent('beforeinput', {
        bubbles: true,
        cancelable: true,
        inputType: 'insertText',
        data: text,
      })
    );
    if (!proceed || el.value !== existing || !el.isConnected) return false;
  } catch {
    // ignore if InputEvent constructor options unsupported
  }

  if (nativeSetter) {
    nativeSetter.call(el, nextVal);
  } else {
    el.value = nextVal;
  }

  try {
    el.setSelectionRange(nextVal.length, nextVal.length);
  } catch {
    // ignore
  }

  try {
    el.dispatchEvent(
      new InputEvent('input', {
        bubbles: true,
        inputType: 'insertText',
        data: text,
      })
    );
  } catch {
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  el.dispatchEvent(new Event('change', { bubbles: true }));

  const checkToken = text.trim().slice(0, 24);
  return !checkToken || el.value.includes(checkToken);
}

function moveCaretToEnd(el: HTMLElement): void {
  const sel = window.getSelection();
  if (!sel) return;
  const range = document.createRange();
  range.selectNodeContents(el);
  range.collapse(false);
  sel.removeAllRanges();
  sel.addRange(range);
}

// 空段落会被浏览器读成额外的换行。按编辑器的块节点还原行边界，再和原文核对。
function editorText(el: HTMLElement): string {
  if (el instanceof HTMLTextAreaElement) return el.value;
  if (!el.querySelector(':scope > div, :scope > p')) return el.innerText;
  let text = '';
  for (const node of Array.from(el.childNodes)) {
    if (node instanceof HTMLElement && (node.tagName === 'DIV' || node.tagName === 'P')) {
      if (node.previousSibling) text += '\n';
      if (node.childNodes.length === 1 && node.firstChild instanceof HTMLBRElement) continue;
      text += node.innerText;
    } else {
      text += node instanceof HTMLBRElement ? '\n' : node.textContent || '';
    }
  }
  return text;
}

// Strategy 2: synthetic ClipboardEvent('paste') — works with Lexical / Slate / React editors
function pasteText(el: HTMLElement, text: string): boolean {
  if (typeof DataTransfer === 'undefined' || typeof ClipboardEvent === 'undefined') return false;
  try {
    const dt = new DataTransfer();
    dt.setData('text/plain', text);
    const event = new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: dt });
    el.dispatchEvent(event);
    return event.defaultPrevented;
  } catch {
    // try fallback DOM injection
    return false;
  }
}

function insertIntoContentEditable(el: HTMLElement, text: string): boolean {
  el.focus();
  moveCaretToEnd(el);

  const existing = (el.textContent || '').replace(/\u200b/g, '').trim();
  const toInsert = existing.length > 0 ? `\n\n${text}` : text;
  const before = editorText(el);
  const inserted = () => editorText(el) !== before && editorText(el).replace(/\r\n?/g, '\n').trimEnd().endsWith(text.replace(/\r\n?/g, '\n').trimEnd());

  // Strategy 1: execCommand('insertText') — native integration with ProseMirror / Quill / ChatGPT
  try {
    const ok = document.execCommand('insertText', false, toInsert);
    if (ok && inserted()) {
      el.dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    }
  } catch {
    // try next strategy
  }

  if (editorText(el) !== before) return inserted();

  if (pasteText(el, toInsert) || editorText(el) !== before) return inserted();

  // Strategy 3: structured paragraph DOM insertion + InputEvent
  try {
    const lines = toInsert.split('\n');
    const frag = document.createDocumentFragment();
    for (const line of lines) {
      const p = document.createElement('p');
      if (line.length > 0) {
        p.textContent = line;
      } else {
        p.appendChild(document.createElement('br'));
      }
      frag.appendChild(p);
    }
    if (!existing) {
      el.innerHTML = '';
    }
    el.appendChild(frag);
    moveCaretToEnd(el);
    try {
      el.dispatchEvent(
        new InputEvent('input', {
          bubbles: true,
          inputType: 'insertText',
          data: toInsert,
        })
      );
    } catch {
      el.dispatchEvent(new Event('input', { bubbles: true }));
    }
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return inserted();
  } catch {
    return false;
  }
}

export function insertTextIntoAiComposer(
  text: string,
  adapter: PlatformAdapter | null
): InsertTextResponse {
  if (!text || !text.trim()) {
    return { ok: false, inserted: false, error: '续聊文本为空' };
  }

  const found = findBestComposer(adapter);
  if (!found) {
    return { ok: false, inserted: false, error: '当前页面未检测到可写入的AI输入框' };
  }

  const { el, selector } = found;
  try {
    el.scrollIntoView({ behavior: 'smooth', block: 'center' });
  } catch {
    // ignore
  }

  const ok =
    el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement
      ? insertIntoTextAreaOrInput(el, text)
      : insertIntoContentEditable(el, text);

  if (ok) {
    return { ok: true, inserted: true, selector };
  }
  return { ok: false, inserted: false, selector, error: 'AI输入框拒绝写入内容' };
}

export async function fillNewChat(adapter: PlatformAdapter | null, target: string, origin: string, text?: string): Promise<string> {
  const url = new URL(window.location.href);
  if (!adapter || adapter.platform !== target || url.origin !== origin || url.protocol !== 'https:' || !adapter.match(url)) {
    return 'wrongPage';
  }
  if (document.readyState === 'loading' || document.hidden) return 'missing';
  if (adapter.getExplicitConversationId(url, document) || adapter.isStreaming(document)) return 'occupied';
  const found = findBestComposer(adapter, true);
  if (!found) return 'missing';
  const { el } = found;
  if (el instanceof HTMLInputElement || el.closest('[role="dialog"],[role="search"]')) return 'missing';
  const value = () => editorText(el);
  if (value().replace(/[\u200b\ufeff]/g, '').trim() || el.querySelector('img,video,audio,[contenteditable="false"]')) return 'occupied';
  if (text === undefined) return 'ready';
  if (!text.trim()) return 'rejected';
  if (el instanceof HTMLTextAreaElement && el.maxLength >= 0 && el.maxLength < text.length) return 'truncated';

  // 页面初始化或输入框重新挂载时，不能把整段历史追加到已有草稿。
  el.focus();
  // 部分网站会在获得焦点后恢复草稿，下一帧仍是同一个空输入框才可写入。
  await new Promise((resolve) => setTimeout(resolve, 120));
  if (window.location.href !== url.href) return 'wrongPage';
  if (document.hidden || !el.isConnected || document.activeElement !== el || findBestComposer(adapter, true)?.el !== el) return 'rejected';
  if (value().replace(/[\u200b\ufeff]/g, '').trim() || el.querySelector('img,video,audio,[contenteditable="false"]')) return 'occupied';
  if (el instanceof HTMLTextAreaElement) {
    insertIntoTextAreaOrInput(el, text);
  } else if (el.hasAttribute('data-lexical-editor')) {
    // Lexical 异步处理粘贴。再执行一次 DOM 写入会重复正文，甚至丢失段落。
    moveCaretToEnd(el);
    pasteText(el, text);
  } else {
    insertIntoContentEditable(el, text);
  }

  // 只核对当前可见的编辑器。页面替换控件、清空输入框或截断内容时不再写入。
  const normalized = (v: string) => v.replace(/\r\n?/g, '\n').trim();
  const expected = normalized(text);
  let matches = 0;
  for (let i = 0; i < 5; i++) {
    await new Promise((resolve) => setTimeout(resolve, 400));
    if (window.location.href !== url.href) return 'wrongPage';
    const current = findBestComposer(adapter, true)?.el;
    if (!current || current instanceof HTMLInputElement || current.closest('[role="dialog"],[role="search"]')) return 'rejected';
    const actual = normalized(editorText(current));
    matches = actual === expected ? matches + 1 : 0;
    if (i === 4 && !matches) return actual ? 'truncated' : 'rejected';
  }
  return matches >= 2 ? 'filled' : 'rejected';
}
