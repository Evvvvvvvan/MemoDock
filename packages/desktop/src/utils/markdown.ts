import DOMPurify from 'dompurify';
import hljs from 'highlight.js';
import katex from 'katex';
import { Marked, type Tokens } from 'marked';

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function renderSafeKatex(expr: string, displayMode: boolean): string {
  try {
    return katex.renderToString(expr.trim(), {
      displayMode,
      throwOnError: false,
      strict: false,
      trust: false,
    });
  } catch {
    return `<code>${escapeHtml(expr)}</code>`;
  }
}

const markedInstance = new Marked({
  gfm: true,
  breaks: true,
});

markedInstance.use({
  renderer: {
    code({ text, lang }: Tokens.Code): string {
      const normalizedLang = (lang || '').trim().split(/\s+/)[0].toLowerCase();
      let highlighted: string;
      let displayLang = normalizedLang || 'text';
      try {
        if (normalizedLang && hljs.getLanguage(normalizedLang)) {
          highlighted = hljs.highlight(text, { language: normalizedLang }).value;
        } else if (text.length > 16 && text.length < 24000) {
          const auto = hljs.highlightAuto(text);
          highlighted = auto.value;
          if (!normalizedLang && auto.language) {
            displayLang = auto.language;
          }
        } else {
          highlighted = escapeHtml(text);
        }
      } catch {
        highlighted = escapeHtml(text);
      }

      return `<div class="md-code-block"><div class="md-code-header"><span class="md-code-lang">${escapeHtml(
        displayLang
      )}</span><button type="button" class="md-code-copy" data-copy-code="1">复制代码</button></div><pre><code class="hljs">${highlighted}</code></pre></div>`;
    },

    table(token: Tokens.Table): string {
      let headerHtml = '';
      for (const cell of token.header) {
        const align = cell.align ? ` style="text-align:${cell.align}"` : '';
        headerHtml += `<th${align}>${this.parser.parseInline(cell.tokens)}</th>`;
      }
      let bodyHtml = '';
      for (const row of token.rows) {
        let cells = '';
        for (const cell of row) {
          const align = cell.align ? ` style="text-align:${cell.align}"` : '';
          cells += `<td${align}>${this.parser.parseInline(cell.tokens)}</td>`;
        }
        bodyHtml += `<tr>${cells}</tr>`;
      }
      return `<div class="md-table-wrap"><table><thead><tr>${headerHtml}</tr></thead><tbody>${bodyHtml}</tbody></table></div>`;
    },

    link({ href, title, tokens }: Tokens.Link): string {
      const label = this.parser.parseInline(tokens);
      const safeHref = /^(https?:|mailto:)/i.test(href || '') ? href : '#';
      const titleAttr = title ? ` title="${escapeHtml(title)}"` : '';
      return `<a href="${escapeHtml(safeHref)}" target="_blank" rel="noopener noreferrer"${titleAttr}>${label}</a>`;
    },
  },
});

const KATEX_TAGS = [
  'math',
  'semantics',
  'mrow',
  'mi',
  'mo',
  'mn',
  'msup',
  'msub',
  'msubsup',
  'mfrac',
  'msqrt',
  'mroot',
  'mtext',
  'mspace',
  'mtable',
  'mtr',
  'mtd',
  'munder',
  'mover',
  'munderover',
  'mpadded',
  'mstyle',
  'menclose',
  'annotation',
  'button',
];

const KATEX_ATTRS = [
  'class',
  'style',
  'aria-hidden',
  'xmlns',
  'encoding',
  'target',
  'rel',
  'type',
  'data-copy-code',
  'mathvariant',
  'stretchy',
  'fence',
  'separator',
  'lspace',
  'rspace',
  'columnalign',
  'rowspacing',
  'columnspacing',
];

/**
 * Line-based CommonMark fence extractor supporting 3+ backticks or tildes (`{3,}|~{3,})
 * so nested triple-backtick blocks inside 4-backtick fences remain completely intact.
 */
function extractFencedCodeBlocks(raw: string, placeholders: string[]): string {
  const lines = raw.split(/\r?\n/);
  const out: string[] = [];
  let i = 0;

  while (i < lines.length) {
    const openMatch = lines[i].match(/^[ \t]{0,3}(`{3,}|~{3,})([^\n]*)$/);
    if (openMatch) {
      const fence = openMatch[1];
      const fenceChar = fence[0];
      const fenceLen = fence.length;
      const info = openMatch[2];
      // CommonMark spec: info string for backtick fences cannot contain backticks
      if (fenceChar === '`' && info.includes('`')) {
        out.push(lines[i]);
        i += 1;
        continue;
      }

      const blockLines: string[] = [lines[i]];
      i += 1;
      const closeRe = new RegExp(`^[ \\t]{0,3}${fenceChar}{${fenceLen},}[ \\t]*$`);
      while (i < lines.length) {
        blockLines.push(lines[i]);
        if (closeRe.test(lines[i])) {
          i += 1;
          break;
        }
        i += 1;
      }
      const idx = placeholders.push(blockLines.join('\n')) - 1;
      out.push(`@@MEMODOCK_CODE_${idx}@@`);
    } else {
      out.push(lines[i]);
      i += 1;
    }
  }

  return out.join('\n');
}

function looksLikeCurrencyOrProse(expr: string): boolean {
  const trimmed = expr.trim();
  if (!trimmed) return true;
  // Pure numbers or numeric ranges like "100", "1,200.50", "100-200", "100~200"
  if (/^\d[\d,._]*(?:\s*[-~–—/]\s*\d[\d,._]*)?$/.test(trimmed)) return true;
  // Currency amounts with trailing range/unit/punctuation/prose (e.g. "$100-$200", "$50k-", "$100 USD")
  if (
    /^\d+(?:[.,]\d+)?(?:\s*[kKmMbB万亿%元刀]|[-~–—]|[,，、。；：!?！？]|\s+[A-Za-z\u4e00-\u9fff])/.test(
      trimmed
    )
  ) {
    return true;
  }
  // Chinese prose between two dollar signs without explicit LaTeX commands
  if (/[\u4e00-\u9fff]/.test(trimmed) && !/\\[a-zA-Z]+/.test(trimmed)) {
    return true;
  }
  return false;
}

function replaceInlineDollarMath(text: string, mathPlaceholders: string[]): string {
  const lines = text.split('\n');
  const renderedLines = lines.map((line) => {
    if (!line.includes('$')) return line;
    let out = '';
    let i = 0;
    while (i < line.length) {
      if (line[i] !== '$') {
        out += line[i];
        i += 1;
        continue;
      }

      const prev = i > 0 ? line[i - 1] : '';
      const next = i + 1 < line.length ? line[i + 1] : '';
      // Skip escaped \$, word-attached $, $$, or whitespace after opening $
      if (prev === '\\' || /[\w$]/.test(prev) || !next || next === '$' || /\s/.test(next)) {
        out += '$';
        i += 1;
        continue;
      }

      // Find next unescaped closing $ on the same line
      let close = -1;
      for (let j = i + 1; j < line.length; j += 1) {
        if (line[j] === '$' && line[j - 1] !== '\\') {
          close = j;
          break;
        }
      }

      if (close === -1) {
        out += '$';
        i += 1;
        continue;
      }

      const beforeClose = line[close - 1];
      const afterClose = close + 1 < line.length ? line[close + 1] : '';
      const expr = line.slice(i + 1, close);

      const invalidBoundary =
        /\s/.test(beforeClose) ||
        afterClose === '$' ||
        /[0-9A-Za-z_]/.test(afterClose) ||
        looksLikeCurrencyOrProse(expr);

      if (invalidBoundary) {
        // Keep opening $ literally and advance by 1 so `close` can still start a real math expression
        out += '$';
        i += 1;
        continue;
      }

      const idx = mathPlaceholders.push(renderSafeKatex(expr, false)) - 1;
      out += `@@MEMODOCK_MATH_${idx}@@`;
      i = close + 1;
    }
    return out;
  });

  return renderedLines.join('\n');
}

export function renderMarkdownSafe(raw: string): string {
  if (!raw) return '';

  const codePlaceholders: string[] = [];
  const mathPlaceholders: string[] = [];

  // 1. Protect 3+/4+ fenced code blocks & multi-backtick inline code spans so math ignores them
  let working = extractFencedCodeBlocks(raw, codePlaceholders);

  working = working.replace(/(`+)(?!`)([^\n]+?)(?<!`)\1(?!`)/g, (span) => {
    const idx = codePlaceholders.push(span) - 1;
    return `@@MEMODOCK_CODE_${idx}@@`;
  });

  // 2. Render block math $$...$$ and \[...\]
  working = working.replace(/\$\$([\s\S]+?)\$\$/g, (_m, expr) => {
    const idx = mathPlaceholders.push(renderSafeKatex(expr, true)) - 1;
    return `\n\n@@MEMODOCK_MATH_${idx}@@\n\n`;
  });

  working = working.replace(/\\\[([\s\S]+?)\\\]/g, (_m, expr) => {
    const idx = mathPlaceholders.push(renderSafeKatex(expr, true)) - 1;
    return `\n\n@@MEMODOCK_MATH_${idx}@@\n\n`;
  });

  // 3. Render inline math \(...\) and guarded $...$ (immune to currency like $100-$200)
  working = working.replace(/\\\(([^)\n]+?)\\\)/g, (_m, expr) => {
    const idx = mathPlaceholders.push(renderSafeKatex(expr, false)) - 1;
    return `@@MEMODOCK_MATH_${idx}@@`;
  });

  working = replaceInlineDollarMath(working, mathPlaceholders);

  // 4. Restore code blocks before marked runs
  working = working.replace(/@@MEMODOCK_CODE_(\d+)@@/g, (_m, idx) => codePlaceholders[Number(idx)] ?? '');

  // 5. Parse Markdown
  let html = markedInstance.parse(working, { async: false }) as string;

  // 6. Restore rendered KaTeX fragments
  html = html.replace(/@@MEMODOCK_MATH_(\d+)@@/g, (_m, idx) => mathPlaceholders[Number(idx)] ?? '');

  // 7. Strict DOMPurify sanitization
  return DOMPurify.sanitize(html, {
    ADD_TAGS: KATEX_TAGS,
    ADD_ATTR: KATEX_ATTRS,
    FORBID_TAGS: ['script', 'iframe', 'object', 'embed', 'form'],
    FORBID_ATTR: ['onerror', 'onload', 'onclick', 'onmouseover'],
  });
}

const SKIP_HIGHLIGHT_SELECTOR =
  'code, pre, .katex, .katex-display, math, script, style, button, .md-code-block, .md-code-header';

/**
 * Safely wraps matched search keywords inside sanitized HTML text nodes only,
 * strictly skipping code blocks, inline code, KaTeX formulas, and interactive controls.
 */
export function highlightSafeHtml(sanitizedHtml: string, terms: string[]): string {
  if (!sanitizedHtml || terms.length === 0 || typeof document === 'undefined') {
    return sanitizedHtml;
  }

  const cleanTerms = Array.from(
    new Set(terms.map((t) => t.trim()).filter((t) => t.length > 0))
  ).sort((a, b) => b.length - a.length);
  if (cleanTerms.length === 0) return sanitizedHtml;

  const escaped = cleanTerms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const re = new RegExp(`(${escaped.join('|')})`, 'gi');

  const container = document.createElement('div');
  container.innerHTML = sanitizedHtml;

  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT);
  const textNodes: Text[] = [];
  let node = walker.nextNode();
  while (node) {
    const parentEl = node.parentElement;
    if (parentEl && !parentEl.closest(SKIP_HIGHLIGHT_SELECTOR)) {
      if ((node.nodeValue || '').trim().length > 0) {
        textNodes.push(node as Text);
      }
    }
    node = walker.nextNode();
  }

  for (const textNode of textNodes) {
    const text = textNode.nodeValue || '';
    re.lastIndex = 0;
    if (!re.test(text)) continue;
    re.lastIndex = 0;

    const frag = document.createDocumentFragment();
    let lastIndex = 0;
    let match: RegExpExecArray | null;
    while ((match = re.exec(text)) !== null) {
      if (match[0].length === 0) {
        re.lastIndex += 1;
        continue;
      }
      if (match.index > lastIndex) {
        frag.appendChild(document.createTextNode(text.slice(lastIndex, match.index)));
      }
      const mark = document.createElement('mark');
      mark.className = 'md-search-hit';
      mark.textContent = match[0];
      frag.appendChild(mark);
      lastIndex = match.index + match[0].length;
    }
    if (lastIndex < text.length) {
      frag.appendChild(document.createTextNode(text.slice(lastIndex)));
    }
    textNode.parentNode?.replaceChild(frag, textNode);
  }

  return container.innerHTML;
}
