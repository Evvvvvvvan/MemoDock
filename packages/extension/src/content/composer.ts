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

function findBestComposer(adapter: PlatformAdapter | null): { el: HTMLElement; selector: string } | null {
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
  if (fallbackMatches.length > 0) {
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
    el.dispatchEvent(
      new InputEvent('beforeinput', {
        bubbles: true,
        cancelable: true,
        inputType: 'insertText',
        data: text,
      })
    );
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

function insertIntoContentEditable(el: HTMLElement, text: string): boolean {
  el.focus();
  moveCaretToEnd(el);

  const existing = (el.textContent || '').replace(/\u200b/g, '').trim();
  const toInsert = existing.length > 0 ? `\n\n${text}` : text;
  const checkToken = text.trim().slice(0, 24);

  // Strategy 1: execCommand('insertText') — native integration with ProseMirror / Quill / ChatGPT
  try {
    const ok = document.execCommand('insertText', false, toInsert);
    if (ok && (!checkToken || (el.textContent || '').includes(checkToken))) {
      el.dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    }
  } catch {
    // try next strategy
  }

  // Strategy 2: synthetic ClipboardEvent('paste') — works with Lexical / Slate / React editors
  try {
    if (typeof DataTransfer !== 'undefined' && typeof ClipboardEvent !== 'undefined') {
      const dt = new DataTransfer();
      dt.setData('text/plain', toInsert);
      const pasteEvent = new ClipboardEvent('paste', {
        bubbles: true,
        cancelable: true,
        clipboardData: dt,
      });
      el.dispatchEvent(pasteEvent);
      if (!checkToken || (el.textContent || '').includes(checkToken)) {
        return true;
      }
    }
  } catch {
    // try fallback DOM injection
  }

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
    return !checkToken || (el.textContent || '').includes(checkToken);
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
