import { AttachmentInput } from './types';

export interface DomLikeNode {
  nodeType: number; // 1 = ELEMENT, 3 = TEXT, 11 = FRAGMENT
  tagName?: string;
  nodeName?: string;
  nodeValue?: string | null;
  textContent?: string | null;
  className?: string;
  childNodes: ArrayLike<DomLikeNode>;
  parentNode?: DomLikeNode | null;
  getAttribute?(name: string): string | null;
  hasAttribute?(name: string): boolean;
  querySelector?(selector: string): DomLikeNode | null;
  querySelectorAll?(selector: string): ArrayLike<DomLikeNode>;
}

export interface DomToMdOptions {
  /** Base URL for resolving relative links/images */
  baseUrl?: string;
  /** Skip tiny decorative images below this pixel threshold (default: 24) */
  minImageSize?: number;
  /** Preserve HTML <details> blocks (default: true) */
  preserveDetails?: boolean;
}

const ELEMENT_NODE = 1;
const TEXT_NODE = 3;
const DOCUMENT_FRAGMENT_NODE = 11;

const VOID_TAGS = new Set([
  'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
  'link', 'meta', 'param', 'source', 'track', 'wbr',
]);

const RAW_TEXT_TAGS = new Set(['script', 'style', 'textarea', 'title']);

const SKIP_TAGS = new Set([
  'style', 'noscript', 'template', 'iframe', 'object', 'embed',
  'nav', 'footer', 'header', 'aside', 'form',
]);

const CODE_CHROME_WORDS = new Set([
  'copy', 'copy code', 'copied', 'copied!', 'copy to clipboard',
  '复制', '复制代码', '已复制', '一键复制', '拷贝', '拷贝代码',
  'run', 'run code', '运行', '运行代码', 'edit', '编辑',
  'wrap', 'unwrap', '自动换行', '换行', 'download', '下载',
  'collapse', 'expand', '折叠', '展开', 'preview', '预览',
  'share', '分享', 'explain', '解释',
]);

const KNOWN_CODE_LANGS = new Set([
  'js', 'javascript', 'ts', 'typescript', 'jsx', 'tsx', 'mjs', 'cjs',
  'py', 'python', 'python3', 'java', 'kotlin', 'kt', 'scala', 'groovy',
  'c', 'cpp', 'c++', 'cc', 'cxx', 'h', 'hpp', 'cs', 'csharp', 'c#',
  'go', 'golang', 'rs', 'rust', 'swift', 'objc', 'objective-c',
  'rb', 'ruby', 'php', 'perl', 'lua', 'r', 'matlab', 'julia', 'dart', 'elixir', 'erlang', 'haskell', 'zig', 'nim', 'solidity', 'sol',
  'sh', 'bash', 'zsh', 'shell', 'fish', 'powershell', 'ps1', 'bat', 'cmd', 'dos', 'console', 'terminal',
  'html', 'xml', 'svg', 'xhtml', 'css', 'scss', 'sass', 'less', 'stylus',
  'json', 'jsonc', 'json5', 'yaml', 'yml', 'toml', 'ini', 'conf', 'cfg', 'env', 'properties', 'dotenv',
  'sql', 'mysql', 'postgresql', 'postgres', 'plsql', 'sqlite', 'tsql', 'graphql', 'gql', 'prisma',
  'md', 'markdown', 'mdx', 'latex', 'tex', 'rst', 'asciidoc', 'org',
  'dockerfile', 'docker', 'makefile', 'make', 'cmake', 'nginx', 'apache', 'terraform', 'hcl', 'nix', 'vim', 'diff', 'patch', 'git',
  'mermaid', 'dot', 'plantuml', 'proto', 'protobuf', 'thrift', 'avro',
  'csv', 'tsv', 'log', 'text', 'txt', 'plaintext', 'plain', 'http', 'regex', 'asm', 'assembly', 'wasm', 'glsl', 'wgsl', 'verilog', 'vhdl',
]);

// ============================================================================
// Minimal zero-dependency HTML -> DomLikeNode parser (for Node.js tests & fallback)
// ============================================================================

const NAMED_ENTITIES: Record<string, string> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' ',
  ndash: '–',
  mdash: '—',
  hellip: '…',
  copy: '©',
  reg: '®',
  trade: '™',
  times: '×',
  divide: '÷',
  plusmn: '±',
  le: '≤',
  ge: '≥',
  ne: '≠',
  rarr: '→',
  larr: '←',
  bull: '•',
  middot: '·',
};

export function decodeHtmlEntities(input: string): string {
  if (!input || !input.includes('&')) return input;
  return input.replace(/&(#x[0-9a-fA-F]+|#\d+|[a-zA-Z]+);/g, (full, entity: string) => {
    if (entity.startsWith('#x') || entity.startsWith('#X')) {
      const code = Number.parseInt(entity.slice(2), 16);
      return Number.isFinite(code) ? String.fromCodePoint(code) : full;
    }
    if (entity.startsWith('#')) {
      const code = Number.parseInt(entity.slice(1), 10);
      return Number.isFinite(code) ? String.fromCodePoint(code) : full;
    }
    return NAMED_ENTITIES[entity] ?? full;
  });
}

class ParsedNode implements DomLikeNode {
  nodeType: number;
  tagName?: string;
  nodeName: string;
  nodeValue: string | null;
  attrs: Map<string, string>;
  childNodes: ParsedNode[] = [];
  parentNode: ParsedNode | null = null;

  constructor(nodeType: number, name: string, value: string | null = null, attrs?: Map<string, string>) {
    this.nodeType = nodeType;
    this.nodeName = name;
    if (nodeType === ELEMENT_NODE) {
      this.tagName = name.toUpperCase();
    }
    this.nodeValue = value;
    this.attrs = attrs ?? new Map();
  }

  get className(): string {
    return this.attrs.get('class') || '';
  }

  get textContent(): string {
    if (this.nodeType === TEXT_NODE) return this.nodeValue || '';
    let out = '';
    for (const child of this.childNodes) {
      out += child.textContent;
    }
    return out;
  }

  getAttribute(name: string): string | null {
    const key = name.toLowerCase();
    return this.attrs.has(key) ? (this.attrs.get(key) ?? '') : null;
  }

  hasAttribute(name: string): boolean {
    return this.attrs.has(name.toLowerCase());
  }

  appendChild(child: ParsedNode): void {
    child.parentNode = this;
    this.childNodes.push(child);
  }

  querySelector(selector: string): DomLikeNode | null {
    const all = this.querySelectorAll(selector);
    return all.length > 0 ? all[0] : null;
  }

  querySelectorAll(selector: string): DomLikeNode[] {
    const groups = selector.split(',').map((s) => s.trim()).filter(Boolean);
    const out: DomLikeNode[] = [];
    const seen = new Set<ParsedNode>();

    const walk = (node: ParsedNode) => {
      for (const child of node.childNodes) {
        if (child.nodeType === ELEMENT_NODE) {
          for (const g of groups) {
            if (matchesSelectorChain(child, g, this) && !seen.has(child)) {
              seen.add(child);
              out.push(child);
              break;
            }
          }
          walk(child);
        }
      }
    };
    walk(this);
    return out;
  }
}

function matchesSimpleSelector(node: ParsedNode, simple: string): boolean {
  if (node.nodeType !== ELEMENT_NODE) return false;
  if (simple === '*') return true;

  let rest = simple;
  // Tag prefix
  const tagMatch = /^[a-zA-Z][a-zA-Z0-9_-]*/.exec(rest);
  if (tagMatch) {
    if ((node.tagName || '').toLowerCase() !== tagMatch[0].toLowerCase()) return false;
    rest = rest.slice(tagMatch[0].length);
  }

  // Remaining tokens: #id, .class, [attr...]
  while (rest.length > 0) {
    if (rest.startsWith('#')) {
      const m = /^#([a-zA-Z0-9_-]+)/.exec(rest);
      if (!m) return false;
      if ((node.getAttribute('id') || '') !== m[1]) return false;
      rest = rest.slice(m[0].length);
    } else if (rest.startsWith('.')) {
      const m = /^\.([a-zA-Z0-9_-]+)/.exec(rest);
      if (!m) return false;
      const classes = node.className.split(/\s+/).filter(Boolean);
      if (!classes.includes(m[1])) return false;
      rest = rest.slice(m[0].length);
    } else if (rest.startsWith('[')) {
      const m = /^\[([^\s~|^$*=]+)(?:([~|^$*]?=)(?:"([^"]*)"|'([^']*)'|([^\]]*)))?\]/.exec(rest);
      if (!m) return false;
      const attrName = m[1].toLowerCase();
      const op = m[2];
      const expected = m[3] ?? m[4] ?? m[5] ?? '';
      if (!node.hasAttribute(attrName)) return false;
      if (op) {
        const actual = node.getAttribute(attrName) || '';
        if (op === '=' && actual !== expected) return false;
        if (op === '^=' && !actual.startsWith(expected)) return false;
        if (op === '$=' && !actual.endsWith(expected)) return false;
        if (op === '*=' && !actual.includes(expected)) return false;
        if (op === '~=' && !actual.split(/\s+/).includes(expected)) return false;
        if (op === '|=' && actual !== expected && !actual.startsWith(`${expected}-`)) return false;
      }
      rest = rest.slice(m[0].length);
    } else {
      return false;
    }
  }
  return true;
}

function matchesSelectorChain(node: ParsedNode, selector: string, scopeRoot: ParsedNode): boolean {
  // Tokenize by spaces and '>' combinators
  const tokens: string[] = [];
  let buf = '';
  let inBrackets = 0;
  for (let i = 0; i < selector.length; i++) {
    const c = selector[i];
    if (c === '[') inBrackets++;
    else if (c === ']') inBrackets = Math.max(0, inBrackets - 1);
    if (inBrackets === 0 && (c === '>' || /\s/.test(c))) {
      if (buf) {
        tokens.push(buf);
        buf = '';
      }
      if (c === '>') tokens.push('>');
    } else {
      buf += c;
    }
  }
  if (buf) tokens.push(buf);
  if (tokens.length === 0) return false;

  const matchAt = (curr: ParsedNode | null, idx: number): boolean => {
    if (!curr || curr === scopeRoot) return false;
    const part = tokens[idx];
    if (!matchesSimpleSelector(curr, part)) return false;
    if (idx === 0) return true;
    const prev = tokens[idx - 1];
    if (prev === '>') {
      return matchAt(curr.parentNode, idx - 2);
    }
    let anc = curr.parentNode;
    while (anc && anc !== scopeRoot) {
      if (matchAt(anc, idx - 1)) return true;
      anc = anc.parentNode;
    }
    return false;
  };

  return matchAt(node, tokens.length - 1);
}

function parseAttributes(raw: string): Map<string, string> {
  const map = new Map<string, string>();
  const re = /([a-zA-Z_:][a-zA-Z0-9_.:-]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(raw)) !== null) {
    const name = m[1].toLowerCase();
    const val = m[2] ?? m[3] ?? m[4] ?? '';
    map.set(name, decodeHtmlEntities(val));
  }
  return map;
}

export function parseHtmlToDomLike(html: string): DomLikeNode {
  const root = new ParsedNode(DOCUMENT_FRAGMENT_NODE, '#fragment');
  const stack: ParsedNode[] = [root];
  const len = html.length;
  let pos = 0;

  while (pos < len) {
    const lt = html.indexOf('<', pos);
    if (lt === -1) {
      const text = decodeHtmlEntities(html.slice(pos));
      if (text) stack[stack.length - 1].appendChild(new ParsedNode(TEXT_NODE, '#text', text));
      break;
    }

    if (lt > pos) {
      const text = decodeHtmlEntities(html.slice(pos, lt));
      if (text) stack[stack.length - 1].appendChild(new ParsedNode(TEXT_NODE, '#text', text));
    }

    // HTML comment
    if (html.startsWith('<!--', lt)) {
      const endComment = html.indexOf('-->', lt + 4);
      pos = endComment === -1 ? len : endComment + 3;
      continue;
    }

    // DOCTYPE / processing instruction
    if (html.startsWith('<!', lt) || html.startsWith('<?', lt)) {
      const gt = html.indexOf('>', lt + 2);
      pos = gt === -1 ? len : gt + 1;
      continue;
    }

    // Closing tag
    if (html[lt + 1] === '/') {
      const gt = html.indexOf('>', lt + 2);
      if (gt === -1) break;
      const closeTag = html.slice(lt + 2, gt).trim().toLowerCase();
      for (let i = stack.length - 1; i >= 1; i--) {
        if ((stack[i].tagName || '').toLowerCase() === closeTag) {
          stack.length = i;
          break;
        }
      }
      pos = gt + 1;
      continue;
    }

    // Opening tag (handle quoted '>' safely)
    const tagNameMatch = /^<([a-zA-Z][a-zA-Z0-9:-]*)/.exec(html.slice(lt));
    if (!tagNameMatch) {
      stack[stack.length - 1].appendChild(new ParsedNode(TEXT_NODE, '#text', '<'));
      pos = lt + 1;
      continue;
    }

    const tagName = tagNameMatch[1].toLowerCase();
    let scan = lt + tagNameMatch[0].length;
    let quote: string | null = null;
    while (scan < len) {
      const ch = html[scan];
      if (quote) {
        if (ch === quote) quote = null;
      } else if (ch === '"' || ch === "'") {
        quote = ch;
      } else if (ch === '>') {
        break;
      }
      scan++;
    }
    if (scan >= len) break;

    let rawAttrs = html.slice(lt + tagNameMatch[0].length, scan);
    const selfClosing = /\/\s*$/.test(rawAttrs);
    if (selfClosing) rawAttrs = rawAttrs.replace(/\/\s*$/, '');

    const attrs = parseAttributes(rawAttrs);
    const el = new ParsedNode(ELEMENT_NODE, tagName, null, attrs);
    stack[stack.length - 1].appendChild(el);
    pos = scan + 1;

    if (RAW_TEXT_TAGS.has(tagName) && !selfClosing) {
      const closeRe = new RegExp(`</${tagName}\\s*>`, 'i');
      const rest = html.slice(pos);
      const closeMatch = closeRe.exec(rest);
      if (closeMatch) {
        const rawBody = rest.slice(0, closeMatch.index);
        if (rawBody) el.appendChild(new ParsedNode(TEXT_NODE, '#text', rawBody));
        pos += closeMatch.index + closeMatch[0].length;
      } else {
        el.appendChild(new ParsedNode(TEXT_NODE, '#text', rest));
        pos = len;
      }
      continue;
    }

    if (!selfClosing && !VOID_TAGS.has(tagName)) {
      stack.push(el);
    }
  }

  return root;
}

// ============================================================================
// DOM inspection helpers (compatible with real browser DOM & ParsedNode)
// ============================================================================

function getTag(node: DomLikeNode): string {
  return (node.tagName || node.nodeName || '').toLowerCase();
}

function getAttr(node: DomLikeNode, name: string): string {
  if (typeof node.getAttribute === 'function') {
    return node.getAttribute(name) || '';
  }
  return '';
}

function getClasses(node: DomLikeNode): string[] {
  const cls = getAttr(node, 'class') || (typeof node.className === 'string' ? node.className : '');
  return cls ? cls.split(/\s+/).filter(Boolean) : [];
}

function hasClass(node: DomLikeNode, name: string): boolean {
  return getClasses(node).includes(name);
}

function hasClassLike(node: DomLikeNode, pattern: RegExp): boolean {
  return getClasses(node).some((c) => pattern.test(c));
}

function queryOne(node: DomLikeNode, selector: string): DomLikeNode | null {
  if (typeof node.querySelector === 'function') {
    return node.querySelector(selector);
  }
  return null;
}

function queryAll(node: DomLikeNode, selector: string): DomLikeNode[] {
  if (typeof node.querySelectorAll === 'function') {
    return Array.from(node.querySelectorAll(selector));
  }
  return [];
}

function getChildArray(node: DomLikeNode): DomLikeNode[] {
  return node.childNodes ? Array.from(node.childNodes) : [];
}

function isHiddenElement(node: DomLikeNode): boolean {
  if (node.nodeType !== ELEMENT_NODE) return false;
  if (typeof node.hasAttribute === 'function' && node.hasAttribute('hidden')) return true;
  const style = getAttr(node, 'style').toLowerCase().replace(/\s+/g, '');
  if (style.includes('display:none') || style.includes('visibility:hidden')) return true;
  if (hasClass(node, 'sr-only') || hasClass(node, 'visually-hidden') || hasClass(node, 'screen-reader-only')) {
    return true;
  }
  return false;
}

function isUiButtonOrChrome(node: DomLikeNode): boolean {
  const tag = getTag(node);
  if (tag === 'button') return true;
  if (getAttr(node, 'role') === 'button' && !queryOne(node, 'pre, code, table, img, .katex')) {
    return true;
  }
  if (hasClassLike(node, /^(copy|toolbar|action|feedback|vote|share|regenerate)-/i)) {
    return true;
  }
  return false;
}

// ============================================================================
// LaTeX Math extraction
// ============================================================================

function cleanLatex(raw: string): string {
  return raw
    .replace(/\u200b/g, '')
    .replace(/\r\n/g, '\n')
    .trim();
}

function extractLatexFromElement(node: DomLikeNode): { tex: string; display: boolean } | null {
  const tag = getTag(node);

  // 1. MathJax v2 <script type="math/tex">
  if (tag === 'script') {
    const type = getAttr(node, 'type').toLowerCase();
    if (type.startsWith('math/tex')) {
      const tex = cleanLatex(node.textContent || '');
      if (!tex) return null;
      return { tex, display: type.includes('display') };
    }
    return null;
  }

  // 2. KaTeX display container (.katex-display)
  if (hasClass(node, 'katex-display') || hasClass(node, 'math-display') || hasClass(node, 'math-block')) {
    const ann = queryOne(node, 'annotation[encoding="application/x-tex"], annotation[encoding="application/x-latex"], annotation');
    const attrTex = getAttr(node, 'data-latex') || getAttr(node, 'data-math') || getAttr(node, 'data-tex');
    const tex = cleanLatex(ann?.textContent || attrTex || '');
    if (tex) return { tex, display: true };
  }

  // 3. KaTeX inline container (.katex)
  if (hasClass(node, 'katex') || hasClass(node, 'math-inline')) {
    const ann = queryOne(node, 'annotation[encoding="application/x-tex"], annotation[encoding="application/x-latex"], annotation');
    const attrTex = getAttr(node, 'data-latex') || getAttr(node, 'data-math') || getAttr(node, 'data-tex');
    const tex = cleanLatex(ann?.textContent || attrTex || '');
    if (tex) {
      const display =
        getAttr(node, 'display') === 'true' ||
        getAttr(node, 'data-display') === 'true' ||
        hasClass(node, 'katex-display');
      return { tex, display };
    }
  }

  // 4. MathJax v3 <mjx-container>
  if (tag === 'mjx-container') {
    const ann = queryOne(node, 'annotation[encoding="application/x-tex"], annotation');
    const attrTex = getAttr(node, 'data-latex') || getAttr(node, 'data-tex') || getAttr(node, 'aria-label');
    const tex = cleanLatex(ann?.textContent || attrTex || '');
    if (tex) {
      const display = getAttr(node, 'display') === 'true' || getAttr(node, 'display') === 'block';
      return { tex, display };
    }
  }

  // 5. Generic [data-latex] / [data-math] / [data-tex] attribute on span/div/math
  const directTex = getAttr(node, 'data-latex') || getAttr(node, 'data-math') || getAttr(node, 'data-tex');
  if (directTex) {
    const tex = cleanLatex(directTex);
    if (tex) {
      const isDisplay =
        tag === 'div' ||
        getAttr(node, 'data-display') === 'true' ||
        getAttr(node, 'data-math-display') === 'block' ||
        hasClassLike(node, /display|block/i);
      return { tex, display: isDisplay };
    }
  }

  // 6. Native <math> with <annotation>
  if (tag === 'math') {
    const ann = queryOne(node, 'annotation[encoding="application/x-tex"], annotation');
    const tex = cleanLatex(ann?.textContent || '');
    if (tex) {
      const display = getAttr(node, 'display') === 'block';
      return { tex, display };
    }
  }

  return null;
}

// ============================================================================
// Code block extraction
// ============================================================================

function normalizeLanguageToken(raw: string): string {
  const cleaned = raw
    .trim()
    .toLowerCase()
    .replace(/^language-/, '')
    .replace(/^lang-/, '')
    .replace(/^hljs-/, '')
    .replace(/^brush:\s*/, '')
    .replace(/[^\w+#.-]/g, '');

  if (!cleaned || CODE_CHROME_WORDS.has(cleaned)) return '';
  if (cleaned === 'plaintext' || cleaned === 'plain' || cleaned === 'text' || cleaned === 'none') {
    return '';
  }
  return cleaned;
}

function detectLanguageFromElement(el: DomLikeNode | null): string {
  if (!el) return '';

  // Check explicit attributes
  for (const attr of ['data-lang', 'data-language', 'data-code-lang', 'data-syntax', 'lang']) {
    const val = getAttr(el, attr);
    if (val) {
      const norm = normalizeLanguageToken(val);
      if (norm) return norm;
    }
  }

  // Check classes like language-typescript, lang-py, hljs language-sql
  for (const cls of getClasses(el)) {
    const m = /^(?:language|lang|syntax|highlight|code)-([a-zA-Z0-9_+#.-]+)$/i.exec(cls);
    if (m) {
      const norm = normalizeLanguageToken(m[1]);
      if (norm) return norm;
    }
  }

  return '';
}

function extractHeaderLanguageText(container: DomLikeNode, codeEl: DomLikeNode | null): string {
  // Look for short language label spans/divs in header outside <code>
  const candidates = queryAll(
    container,
    '.md-code-block-infostring, .code-block-decoration, .code-header, [class*="lang"], [class*="header"] span, [class*="header"] div, [class*="title"], span, div'
  );
  for (const cand of candidates) {
    if (cand === codeEl || isDescendantOf(cand, codeEl)) continue;
    if (isUiButtonOrChrome(cand)) continue;
    if (queryOne(cand, 'pre, code')) continue;

    // Only inspect leaf-ish small labels
    const raw = (cand.textContent || '').trim();
    if (!raw || raw.length > 24 || raw.includes('\n')) continue;
    const lower = raw.toLowerCase();
    if (CODE_CHROME_WORDS.has(lower)) continue;

    // Check if the label looks like a programming language
    const token = normalizeLanguageToken(lower);
    if (token && KNOWN_CODE_LANGS.has(token)) {
      return token;
    }
  }
  return '';
}

function isDescendantOf(node: DomLikeNode, ancestor: DomLikeNode | null): boolean {
  if (!ancestor) return false;
  let cur: DomLikeNode | null | undefined = node.parentNode;
  while (cur) {
    if (cur === ancestor) return true;
    cur = cur.parentNode;
  }
  return false;
}

function isCodeLineNumberNode(node: DomLikeNode): boolean {
  if (node.nodeType !== ELEMENT_NODE) return false;
  if (hasClassLike(node, /^(line-?num|lineno|gutter|hljs-ln-n|react-syntax-highlighter-line-number)/i)) {
    return true;
  }
  return false;
}

function extractRawCodeText(node: DomLikeNode): string {
  if (node.nodeType === TEXT_NODE) {
    return node.nodeValue || '';
  }
  if (node.nodeType !== ELEMENT_NODE && node.nodeType !== DOCUMENT_FRAGMENT_NODE) {
    return '';
  }
  if (node.nodeType === ELEMENT_NODE) {
    const tag = getTag(node);
    if (tag === 'br') return '\n';
    if (isHiddenElement(node) || isUiButtonOrChrome(node) || isCodeLineNumberNode(node)) {
      return '';
    }
    if (tag === 'svg' || tag === 'style' || tag === 'script') return '';
  }

  let out = '';
  const children = getChildArray(node);
  for (let i = 0; i < children.length; i++) {
    const child = children[i];
    const text = extractRawCodeText(child);
    out += text;
    // Some editors (CodeMirror/Monaco/Prism lines) wrap each line in a <div> or <span class="code-line">
    if (child.nodeType === ELEMENT_NODE) {
      const ctag = getTag(child);
      if ((ctag === 'div' || ctag === 'p' || hasClass(child, 'cm-line')) && !text.endsWith('\n') && i < children.length - 1) {
        out += '\n';
      }
    }
  }
  return out;
}

function isCodeBlockWrapper(node: DomLikeNode): boolean {
  if (node.nodeType !== ELEMENT_NODE) return false;
  const tag = getTag(node);
  if (tag === 'pre') return false;
  if (tag !== 'div' && tag !== 'section' && tag !== 'figure' && tag !== 'code-block') return false;

  const hasExplicitCodeClass =
    tag === 'code-block' ||
    getAttr(node, 'data-code-block') !== '' ||
    getAttr(node, 'data-testid') === 'code-block' ||
    hasClassLike(node, /^(md-code-block|code-block|code-container|code-wrapper|highlight|cm-editor)$/i);

  if (!hasExplicitCodeClass) return false;
  // Must contain a <pre> or <code> and no multiple unrelated paragraphs
  const pre = queryOne(node, 'pre');
  if (!pre) return false;
  const paragraphs = queryAll(node, 'p');
  return paragraphs.length === 0;
}

function renderCodeBlock(container: DomLikeNode): string {
  const preEl = getTag(container) === 'pre' ? container : queryOne(container, 'pre');
  const codeEl = queryOne(preEl || container, 'code') || preEl || container;

  let lang =
    detectLanguageFromElement(codeEl) ||
    detectLanguageFromElement(preEl) ||
    detectLanguageFromElement(container) ||
    detectLanguageFromElement(container.parentNode || null);

  if (!lang) {
    lang = extractHeaderLanguageText(container, codeEl);
  }
  // Also inspect previous sibling header if container is bare <pre> inside a generic wrapper
  if (!lang && getTag(container) === 'pre' && container.parentNode) {
    const parent = container.parentNode;
    const parentPreCount = queryAll(parent, 'pre').length;
    const parentPCount = queryAll(parent, 'p').length;
    if (parentPreCount === 1 && parentPCount === 0) {
      lang = detectLanguageFromElement(parent) || extractHeaderLanguageText(parent, codeEl);
    }
  }

  let code = extractRawCodeText(codeEl).replace(/\r\n/g, '\n').replace(/\r/g, '\n');

  // Strip stray leading header/copy lines if the code block had chrome inside <pre> without <code>
  if (codeEl === preEl) {
    const lines = code.split('\n');
    while (lines.length > 1) {
      const first = lines[0].trim().toLowerCase();
      if (CODE_CHROME_WORDS.has(first)) {
        lines.shift();
        continue;
      }
      if (!lang && KNOWN_CODE_LANGS.has(normalizeLanguageToken(first))) {
        lang = normalizeLanguageToken(first);
        lines.shift();
        continue;
      }
      break;
    }
    code = lines.join('\n');
  }

  // Strip a single trailing newline typical inside <pre><code>...\n</code></pre>
  code = code.replace(/\n$/, '');

  // Pick safe backtick fence length
  const matches = code.match(/`{3,}/g);
  let fenceLen = 3;
  if (matches) {
    for (const m of matches) {
      if (m.length >= fenceLen) fenceLen = m.length + 1;
    }
  }
  const fence = '`'.repeat(fenceLen);

  return `\n\n${fence}${lang}\n${code}\n${fence}\n\n`;
}

// ============================================================================
// GFM Table extraction
// ============================================================================

function getCellAlignment(cell: DomLikeNode): 'left' | 'center' | 'right' | '' {
  const align = getAttr(cell, 'align').toLowerCase().trim();
  if (align === 'left' || align === 'center' || align === 'right') return align;
  const style = getAttr(cell, 'style').toLowerCase();
  const m = /text-align\s*:\s*(left|center|right)/.exec(style);
  if (m) return m[1] as 'left' | 'center' | 'right';
  return '';
}

function escapeTableCell(md: string): string {
  return md
    .replace(/\r\n/g, '\n')
    .replace(/\n{2,}/g, '<br>')
    .replace(/\n/g, '<br>')
    .replace(/\|/g, '\\|')
    .trim();
}

function renderTable(table: DomLikeNode, ctx: RenderContext): string {
  const rows: { cells: string[]; aligns: Array<'left' | 'center' | 'right' | ''>; isHeader: boolean }[] = [];

  const collectTrs = (parent: DomLikeNode, inThead: boolean) => {
    for (const child of getChildArray(parent)) {
      if (child.nodeType !== ELEMENT_NODE) continue;
      const t = getTag(child);
      if (t === 'thead') {
        collectTrs(child, true);
      } else if (t === 'tbody' || t === 'tfoot') {
        collectTrs(child, false);
      } else if (t === 'tr') {
        const cellNodes = getChildArray(child).filter(
          (c) => c.nodeType === ELEMENT_NODE && (getTag(c) === 'th' || getTag(c) === 'td')
        );
        if (cellNodes.length === 0) continue;
        const allTh = cellNodes.every((c) => getTag(c) === 'th');
        const cells: string[] = [];
        const aligns: Array<'left' | 'center' | 'right' | ''> = [];
        for (const cell of cellNodes) {
          const cellMd = escapeTableCell(renderChildren(cell, { ...ctx, inTableCell: true }));
          const colspan = Math.max(1, Math.min(12, Number.parseInt(getAttr(cell, 'colspan') || '1', 10) || 1));
          const align = getCellAlignment(cell);
          cells.push(cellMd);
          aligns.push(align);
          for (let k = 1; k < colspan; k++) {
            cells.push('');
            aligns.push(align);
          }
        }
        rows.push({ cells, aligns, isHeader: inThead || allTh });
      }
    }
  };

  collectTrs(table, false);
  if (rows.length === 0) return '';

  const colCount = Math.max(...rows.map((r) => r.cells.length));
  if (colCount === 0) return '';

  const padRow = (cells: string[]): string[] => {
    const copy = cells.slice();
    while (copy.length < colCount) copy.push('');
    return copy;
  };

  const headerRow = rows[0];
  const bodyRows = rows.slice(1);
  const sepCells = Array.from({ length: colCount }, (_, i) => {
    const align = headerRow.aligns[i] || bodyRows[0]?.aligns[i] || '';
    if (align === 'center') return ':---:';
    if (align === 'right') return '---:';
    if (align === 'left') return ':---';
    return '---';
  });

  const lines: string[] = [
    `| ${padRow(headerRow.cells).join(' | ')} |`,
    `| ${sepCells.join(' | ')} |`,
  ];

  for (const row of bodyRows) {
    lines.push(`| ${padRow(row.cells).join(' | ')} |`);
  }

  return `\n\n${lines.join('\n')}\n\n`;
}

// ============================================================================
// Recursive AST-like DOM -> Markdown Renderer
// ============================================================================

interface RenderContext {
  options: Required<DomToMdOptions>;
  listDepth: number;
  inTableCell: boolean;
}

function collapseInlineSpaces(text: string): string {
  return text.replace(/[\t\r\n]+/g, ' ').replace(/ {2,}/g, ' ');
}

function resolveUrl(href: string, baseUrl: string): string {
  const trimmed = href.trim();
  if (!trimmed) return '';
  if (/^(javascript|vbscript):/i.test(trimmed)) return '';
  if (/^(https?:|mailto:|data:|#)/i.test(trimmed)) return trimmed;
  if (baseUrl) {
    try {
      return new URL(trimmed, baseUrl).toString();
    } catch {
      return trimmed;
    }
  }
  return trimmed;
}

function wrapInlineMarker(content: string, marker: string): string {
  const leading = /^(\s*)/.exec(content)?.[1] || '';
  const trailing = /(\s*)$/.exec(content)?.[1] || '';
  const core = content.trim();
  if (!core) return content;
  return `${leading}${marker}${core}${marker}${trailing}`;
}

function renderInlineCode(raw: string): string {
  const text = raw.replace(/\r\n/g, '\n').replace(/\n/g, ' ');
  if (!text) return '';
  const ticks = text.match(/`+/g);
  let len = 1;
  if (ticks) {
    for (const t of ticks) {
      if (t.length >= len) len = t.length + 1;
    }
  }
  const fence = '`'.repeat(len);
  const needsSpace = text.startsWith('`') || text.endsWith('`') || (text.startsWith(' ') && text.endsWith(' ') && text.trim().length > 0);
  return needsSpace ? `${fence} ${text} ${fence}` : `${fence}${text}${fence}`;
}

function renderList(listEl: DomLikeNode, ordered: boolean, ctx: RenderContext): string {
  const startAttr = Number.parseInt(getAttr(listEl, 'start') || '1', 10);
  let counter = Number.isFinite(startAttr) ? startAttr : 1;
  const indent = '  '.repeat(ctx.listDepth);
  const lines: string[] = [];

  for (const child of getChildArray(listEl)) {
    if (child.nodeType !== ELEMENT_NODE) continue;
    const tag = getTag(child);
    if (tag !== 'li') continue;

    // Detect task list checkbox
    let checkboxPrefix = '';
    const firstInput = queryOne(child, 'input[type="checkbox"]');
    if (firstInput && firstInput.parentNode === child) {
      const checked =
        (typeof firstInput.hasAttribute === 'function' && firstInput.hasAttribute('checked')) ||
        (firstInput as unknown as { checked?: boolean }).checked === true;
      checkboxPrefix = checked ? '[x] ' : '[ ] ';
    }

    const marker = ordered ? `${counter++}. ` : '- ';
    const itemContent = renderChildren(child, { ...ctx, listDepth: ctx.listDepth + 1 }).trim();
    if (!itemContent) continue;

    const subLines = itemContent.split('\n');
    const firstLine = `${indent}${marker}${checkboxPrefix}${subLines[0]}`;
    const restLines = subLines.slice(1).map((line) => {
      if (!line.trim()) return '';
      // Already indented nested list lines preserve their own indent
      if (/^\s*(?:[-*+]|\d+\.)\s/.test(line)) return line;
      return `${indent}  ${line}`;
    });

    lines.push([firstLine, ...restLines].join('\n'));
  }

  if (lines.length === 0) return '';
  const body = lines.join('\n');
  return ctx.listDepth === 0 ? `\n\n${body}\n\n` : `\n${body}`;
}

function renderBlockquote(el: DomLikeNode, ctx: RenderContext): string {
  const inner = renderChildren(el, ctx).trim();
  if (!inner) return '';
  const quoted = inner
    .split('\n')
    .map((line) => (line.trim() ? `> ${line}` : '>'))
    .join('\n');
  return `\n\n${quoted}\n\n`;
}

function shouldSkipStandaloneCodeChrome(node: DomLikeNode): boolean {
  if (node.nodeType !== ELEMENT_NODE) return false;
  const tag = getTag(node);
  if (tag !== 'div' && tag !== 'span' && tag !== 'header') return false;
  if (queryOne(node, 'pre, code, table, img, .katex, a')) return false;

  // Check if sibling is a <pre> (typical ChatGPT/Claude/DeepSeek code header bar)
  const parent = node.parentNode;
  if (!parent) return false;
  const siblings = getChildArray(parent).filter((n) => n.nodeType === ELEMENT_NODE);
  const hasPreSibling = siblings.some((s) => s !== node && (getTag(s) === 'pre' || queryOne(s, 'pre') !== null));
  if (!hasPreSibling) return false;

  const text = (node.textContent || '').trim().toLowerCase();
  if (!text) return true;
  if (CODE_CHROME_WORDS.has(text)) return true;

  // Header containing language name + copy button text (e.g., "pythonCopy code" or "typescript 复制代码")
  const tokens = text.split(/\s+/).filter(Boolean);
  if (tokens.length <= 3) {
    const cleaned = text.replace(/(copy code|copied!?|copy|复制代码|已复制|复制|运行)/gi, '').trim();
    if (!cleaned || KNOWN_CODE_LANGS.has(normalizeLanguageToken(cleaned))) {
      return true;
    }
  }
  return false;
}

function renderNode(node: DomLikeNode, ctx: RenderContext): string {
  if (node.nodeType === TEXT_NODE) {
    const raw = node.nodeValue || '';
    if (!raw) return '';
    return collapseInlineSpaces(raw);
  }

  if (node.nodeType === DOCUMENT_FRAGMENT_NODE) {
    return renderChildren(node, ctx);
  }

  if (node.nodeType !== ELEMENT_NODE) {
    return '';
  }

  // 1. Check math BEFORE hidden/aria-hidden checks (KaTeX/MathJax put aria-hidden on parts)
  const math = extractLatexFromElement(node);
  if (math) {
    if (math.display && !ctx.inTableCell) {
      return `\n\n$$\n${math.tex}\n$$\n\n`;
    }
    return `$${math.tex}$`;
  }

  const tag = getTag(node);

  // 2. Skip non-content tags & chrome
  if (tag === 'script' || SKIP_TAGS.has(tag) || isHiddenElement(node) || isUiButtonOrChrome(node)) {
    return '';
  }

  // Skip KaTeX visual duplicate HTML when traversed directly
  if (hasClass(node, 'katex-html') || hasClass(node, 'MathJax_Preview')) {
    return '';
  }

  // Skip aria-hidden decorative icons/svgs (unless it wraps math/code)
  if (getAttr(node, 'aria-hidden') === 'true' && !queryOne(node, '.katex, .katex-display, math, pre, code')) {
    return '';
  }

  if (tag === 'svg') {
    return '';
  }

  if (shouldSkipStandaloneCodeChrome(node)) {
    return '';
  }

  // 3. Code blocks (<pre> or structured code-block wrapper)
  if (tag === 'pre' || isCodeBlockWrapper(node)) {
    if (ctx.inTableCell) {
      const codeEl = queryOne(node, 'code') || node;
      return renderInlineCode(extractRawCodeText(codeEl).trim());
    }
    return renderCodeBlock(node);
  }

  // 4. Tables
  if (tag === 'table') {
    return renderTable(node, ctx);
  }

  // 5. Headings
  const headingMatch = /^h([1-6])$/.exec(tag);
  if (headingMatch) {
    const level = Number.parseInt(headingMatch[1], 10);
    const content = renderChildren(node, ctx).trim();
    if (!content) return '';
    return `\n\n${'#'.repeat(level)} ${content}\n\n`;
  }

  // 6. Paragraphs & breaks
  if (tag === 'p') {
    const content = renderChildren(node, ctx).trim();
    if (!content) return '';
    return ctx.inTableCell ? `${content}\n` : `\n\n${content}\n\n`;
  }

  if (tag === 'br') {
    return ctx.inTableCell ? '<br>' : '  \n';
  }

  if (tag === 'hr') {
    return ctx.inTableCell ? ' ' : '\n\n---\n\n';
  }

  // 7. Lists
  if (tag === 'ul') {
    return renderList(node, false, ctx);
  }
  if (tag === 'ol') {
    return renderList(node, true, ctx);
  }

  // 8. Blockquotes
  if (tag === 'blockquote') {
    return renderBlockquote(node, ctx);
  }

  // 9. Details / Summary
  if (tag === 'details') {
    if (!ctx.options.preserveDetails) {
      return `\n\n${renderChildren(node, ctx).trim()}\n\n`;
    }
    const summaryEl = queryOne(node, 'summary');
    const summaryText = summaryEl ? renderChildren(summaryEl, ctx).trim() : '详情';
    const bodyParts: string[] = [];
    for (const child of getChildArray(node)) {
      if (child === summaryEl) continue;
      bodyParts.push(renderNode(child, ctx));
    }
    const body = bodyParts.join('').trim();
    return `\n\n<details><summary>${summaryText}</summary>\n\n${body}\n\n</details>\n\n`;
  }
  if (tag === 'summary') {
    return '';
  }

  // 10. Inline formatting
  if (tag === 'strong' || tag === 'b') {
    const inner = renderChildren(node, ctx);
    return wrapInlineMarker(inner, '**');
  }

  if (tag === 'em' || tag === 'i') {
    const inner = renderChildren(node, ctx);
    return wrapInlineMarker(inner, '*');
  }

  if (tag === 'del' || tag === 's' || tag === 'strike') {
    const inner = renderChildren(node, ctx);
    return wrapInlineMarker(inner, '~~');
  }

  if (tag === 'code') {
    return renderInlineCode(node.textContent || '');
  }

  if (tag === 'sup') {
    const inner = renderChildren(node, ctx).trim();
    return inner ? `^${inner}^` : '';
  }

  if (tag === 'sub') {
    const inner = renderChildren(node, ctx).trim();
    return inner ? `~${inner}~` : '';
  }

  // 11. Links
  if (tag === 'a') {
    const href = resolveUrl(getAttr(node, 'href'), ctx.options.baseUrl);
    const label = renderChildren(node, ctx).trim();
    if (!href) return label;
    if (!label) return '';
    return `[${label.replace(/\[/g, '\\[').replace(/\]/g, '\\]')}](${href})`;
  }

  // 12. Images
  if (tag === 'img') {
    const src = resolveUrl(getAttr(node, 'src') || getAttr(node, 'data-src'), ctx.options.baseUrl);
    const alt = (getAttr(node, 'alt') || '').replace(/[\r\n]+/g, ' ').trim();
    const w = Number.parseInt(getAttr(node, 'width') || '0', 10);
    const h = Number.parseInt(getAttr(node, 'height') || '0', 10);
    const isTiny = (w > 0 && w <= ctx.options.minImageSize) || (h > 0 && h <= ctx.options.minImageSize);
    if (isTiny) {
      // Emoji images often carry the actual emoji character in alt
      return alt && alt.length <= 4 ? alt : '';
    }
    if (!src) return alt;
    return `![${alt}](${src})`;
  }

  // 13. Inputs (checkboxes already handled in renderList)
  if (tag === 'input') {
    return '';
  }

  // 14. Generic block containers (div, section, article, main, figure, figcaption)
  if (
    tag === 'div' ||
    tag === 'section' ||
    tag === 'article' ||
    tag === 'main' ||
    tag === 'figure' ||
    tag === 'figcaption'
  ) {
    const inner = renderChildren(node, ctx);
    if (!inner.trim()) return '';
    // Keep block separation without creating excessive breaks for inline-wrapping divs
    if (ctx.inTableCell) return inner;
    const hasBlockChildren = getChildArray(node).some(
      (c) =>
        c.nodeType === ELEMENT_NODE &&
        ['p', 'div', 'pre', 'ul', 'ol', 'table', 'blockquote', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6'].includes(getTag(c))
    );
    if (hasBlockChildren) {
      return `\n${inner}\n`;
    }
    return `\n${inner.trim()}\n`;
  }

  // Default inline passthrough (span, mark, font, label, time, etc.)
  return renderChildren(node, ctx);
}

function renderChildren(node: DomLikeNode, ctx: RenderContext): string {
  let out = '';
  for (const child of getChildArray(node)) {
    out += renderNode(child, ctx);
  }
  return out;
}

/**
 * Post-processes generated Markdown while strictly keeping fenced code blocks untouched.
 */
function normalizeMarkdown(raw: string): string {
  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const out: string[] = [];
  let inFence = false;
  let fenceMarker = '';
  let blankStreak = 0;

  for (const line of lines) {
    const trimmed = line.trim();
    if (!inFence) {
      const openMatch = /^(`{3,}|~{3,})/.exec(trimmed);
      if (openMatch) {
        inFence = true;
        fenceMarker = openMatch[1][0].repeat(openMatch[1].length);
        blankStreak = 0;
        out.push(trimmed);
        continue;
      }

      if (trimmed === '') {
        blankStreak++;
        if (blankStreak <= 1) {
          out.push('');
        }
      } else {
        blankStreak = 0;
        // Preserve trailing double-space hard breaks, otherwise trim trailing whitespace
        const cleanLine = line.endsWith('  ') ? `${line.trimEnd()}  ` : line.trimEnd();
        out.push(cleanLine);
      }
    } else {
      out.push(line);
      if (trimmed.startsWith(fenceMarker) && trimmed.replace(new RegExp(`^${fenceMarker[0]}+`), '').trim() === '') {
        inFence = false;
        fenceMarker = '';
      }
    }
  }

  return out.join('\n').replace(/^\n+|\n+$/g, '');
}

/**
 * Converts a live browser Element / Node or DomLikeNode into lossless GFM Markdown.
 */
export function htmlElementToMarkdown(element: DomLikeNode | null | undefined, options?: DomToMdOptions): string {
  if (!element) return '';
  const ctx: RenderContext = {
    options: {
      baseUrl: options?.baseUrl ?? '',
      minImageSize: options?.minImageSize ?? 24,
      preserveDetails: options?.preserveDetails ?? true,
    },
    listDepth: 0,
    inTableCell: false,
  };
  const raw = renderNode(element, ctx);
  return normalizeMarkdown(raw);
}

/**
 * Converts an HTML string into lossless GFM Markdown.
 * Works identically in browser and Node.js (zero external DOM dependencies required).
 */
export function htmlStringToMarkdown(html: string, options?: DomToMdOptions): string {
  if (!html || !html.trim()) return '';
  const root = parseHtmlToDomLike(html);
  return htmlElementToMarkdown(root, options);
}

// ============================================================================
// Browser-side lossless image attachment extractor (Canvas + fetch fallback)
// ============================================================================

const AVATAR_HINT_RE = /avatar|profile|favicon|logo|icon|emoji|badge|sticker/i;

function isContentImageElement(img: HTMLImageElement): boolean {
  const src = img.currentSrc || img.getAttribute('src') || '';
  if (!src) return false;
  if (src.startsWith('data:image/svg+xml')) return false;

  const cls = `${img.className || ''} ${img.getAttribute('alt') || ''} ${img.getAttribute('data-testid') || ''}`;
  if (AVATAR_HINT_RE.test(cls) && Math.max(img.naturalWidth || 0, img.width || 0) < 96) {
    return false;
  }

  // Skip images inside buttons, navbars, or math blocks
  if (img.closest('button, nav, .katex, .katex-display, [role="button"]')) {
    // Allow image preview buttons if image is genuinely large (> 120px)
    const rect = img.getBoundingClientRect();
    if (Math.max(rect.width, rect.height, img.naturalWidth || 0, img.naturalHeight || 0) < 120) {
      return false;
    }
  }

  const w = img.naturalWidth || img.width || img.getBoundingClientRect().width;
  const h = img.naturalHeight || img.height || img.getBoundingClientRect().height;
  if (w > 0 && h > 0 && w < 36 && h < 36) {
    return false;
  }
  return true;
}

function guessFilenameFromUrl(src: string, index: number, mimeType: string): string {
  const ext = mimeType.includes('png')
    ? 'png'
    : mimeType.includes('webp')
      ? 'webp'
      : mimeType.includes('gif')
        ? 'gif'
        : 'jpg';
  try {
    if (!src.startsWith('data:')) {
      const u = new URL(src);
      const last = u.pathname.split('/').filter(Boolean).pop();
      if (last && last.length <= 64 && /\.[a-z0-9]{2,5}$/i.test(last)) {
        return last;
      }
    }
  } catch {
    // fallback
  }
  return `image-${index + 1}.${ext}`;
}

function tryImageToCanvasDataUrl(img: HTMLImageElement): { dataUrl: string; mimeType: string } | null {
  try {
    const nw = img.naturalWidth;
    const nh = img.naturalHeight;
    if (!nw || !nh) return null;
    const maxDim = 2048;
    const scale = Math.min(1, maxDim / Math.max(nw, nh));
    const cw = Math.max(1, Math.round(nw * scale));
    const ch = Math.max(1, Math.round(nh * scale));
    const canvas = document.createElement('canvas');
    canvas.width = cw;
    canvas.height = ch;
    const ctx = canvas.getContext('2d');
    if (!ctx) return null;
    ctx.drawImage(img, 0, 0, cw, ch);
    // Prefer PNG for crisp diagrams/screenshots, JPEG for huge photos
    const mimeType = cw * ch > 900_000 ? 'image/jpeg' : 'image/png';
    const dataUrl = mimeType === 'image/jpeg' ? canvas.toDataURL('image/jpeg', 0.9) : canvas.toDataURL('image/png');
    if (dataUrl && dataUrl.startsWith('data:image/')) {
      return { dataUrl, mimeType };
    }
    return null;
  } catch {
    return null;
  }
}

async function tryFetchImageDataUrl(src: string): Promise<{ dataUrl: string; mimeType: string } | null> {
  try {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 5000);
    const resp = await fetch(src, { credentials: 'include', signal: controller.signal });
    clearTimeout(timer);
    if (!resp.ok) return null;
    const blob = await resp.blob();
    if (!blob.type.startsWith('image/') || blob.size > 12 * 1024 * 1024) {
      return null;
    }
    const dataUrl = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onloadend = () => resolve(typeof reader.result === 'string' ? reader.result : '');
      reader.onerror = () => reject(new Error('FileReader error'));
      reader.readAsDataURL(blob);
    });
    if (!dataUrl.startsWith('data:image/')) return null;
    return { dataUrl, mimeType: blob.type };
  } catch {
    return null;
  }
}

/**
 * Extracts content images inside a DOM message node and converts them into offline-ready dataUrls.
 */
export async function extractImagesFromElement(element: Element): Promise<AttachmentInput[]> {
  if (typeof document === 'undefined') return [];
  const imgs = Array.from(element.querySelectorAll('img'));
  if (imgs.length === 0) return [];

  const attachments: AttachmentInput[] = [];
  const seenSrc = new Set<string>();

  for (let i = 0; i < imgs.length && attachments.length < 10; i++) {
    const img = imgs[i];
    if (!isContentImageElement(img)) continue;
    const src = img.currentSrc || img.getAttribute('src') || '';
    if (!src || seenSrc.has(src)) continue;
    seenSrc.add(src);

    if (src.startsWith('data:image/')) {
      const mimeMatch = /^data:(image\/[a-zA-Z0-9.+-]+);/.exec(src);
      const mimeType = mimeMatch ? mimeMatch[1] : 'image/png';
      attachments.push({
        filename: guessFilenameFromUrl(src, attachments.length, mimeType),
        mimeType,
        dataUrl: src,
      });
      continue;
    }

    const fromCanvas = tryImageToCanvasDataUrl(img);
    if (fromCanvas) {
      attachments.push({
        filename: guessFilenameFromUrl(src, attachments.length, fromCanvas.mimeType),
        mimeType: fromCanvas.mimeType,
        dataUrl: fromCanvas.dataUrl,
        sourceUrl: src,
      });
      continue;
    }

    const fromFetch = await tryFetchImageDataUrl(src);
    if (fromFetch) {
      attachments.push({
        filename: guessFilenameFromUrl(src, attachments.length, fromFetch.mimeType),
        mimeType: fromFetch.mimeType,
        dataUrl: fromFetch.dataUrl,
        sourceUrl: src,
      });
      continue;
    }

    // Preserve sourceUrl even if cross-origin prevents reading bytes
    attachments.push({
      filename: guessFilenameFromUrl(src, attachments.length, 'image/png'),
      mimeType: 'image/png',
      sourceUrl: src,
    });
  }

  return attachments;
}
