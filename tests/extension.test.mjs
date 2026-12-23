import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { describe, it } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, '..');
const EXT_ROOT = path.join(REPO_ROOT, 'packages', 'extension');
const EXT_DIST = path.join(EXT_ROOT, 'dist');

const domToMdMod = await import(pathToFileURL(path.join(EXT_ROOT, 'lib', 'dom-to-md.mjs')).href);
const adaptersMod = await import(pathToFileURL(path.join(EXT_ROOT, 'lib', 'adapters.mjs')).href);

const { htmlElementToMarkdown, htmlStringToMarkdown, parseHtmlToDomLike } = domToMdMod;
const { ADAPTERS, findAdapterForPage, findAdapterForUrl, getSupportedWebPlatforms } = adaptersMod;

const PNG_MAGIC = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

function readPngDimensions(filePath) {
  const buf = fs.readFileSync(filePath);
  assert.ok(buf.length >= 24, `PNG too small: ${filePath}`);
  assert.deepEqual(buf.subarray(0, 8), PNG_MAGIC, `Invalid PNG magic bytes: ${filePath}`);
  return {
    width: buf.readUInt32BE(16),
    height: buf.readUInt32BE(20),
  };
}

describe('Browser Extension Manifest, Build Artifacts & DOM-to-Markdown Suite', () => {
  it('扩展面板随包携带与桌面端一致的平台图标，离线可用', () => {
    const sources = path.join(EXT_ROOT, '..', 'shared', 'platforms');
    const assets = path.join(EXT_DIST, 'platforms');
    const names = fs.readdirSync(sources).filter((name) => /\.(svg|png|ico)$/.test(name));
    assert.ok(names.length > 0);
    assert.deepEqual(fs.readdirSync(assets).sort(), names.sort());
    for (const name of names) {
      const icon = fs.readFileSync(path.join(assets, name));
      assert.deepEqual(icon, fs.readFileSync(path.join(sources, name)));
      if (name.endsWith('.svg')) {
        assert.doesNotMatch(icon.toString(), /<script|<foreignObject|(?:href=|url\()["']?https?:/i);
      }
    }
  });

  it('validates packages/extension/dist/manifest.json, icons (exact PNG dimensions), scripts, HTML & least-privilege host permissions', () => {
    const manifestPath = path.join(EXT_DIST, 'manifest.json');
    assert.ok(fs.existsSync(manifestPath), `manifest.json missing at ${manifestPath}`);

    const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf-8'));
    assert.equal(manifest.manifest_version, 3);
    assert.ok(manifest.name && manifest.version);

    // Check icons exist and have exact PNG dimensions
    for (const size of ['16', '32', '48', '128']) {
      const rel = manifest.icons?.[size];
      assert.ok(rel, `missing manifest.icons[${size}]`);
      const full = path.join(EXT_DIST, rel);
      assert.ok(fs.existsSync(full), `missing icon file: ${full}`);
      const dims = readPngDimensions(full);
      assert.equal(dims.width, Number(size), `icon ${rel} width mismatch`);
      assert.equal(dims.height, Number(size), `icon ${rel} height mismatch`);
    }

    // Check entry scripts, popup, side panel, CSS
    const requiredFiles = [
      manifest.background?.service_worker,
      manifest.action?.default_popup,
      manifest.side_panel?.default_path,
      ...(manifest.content_scripts || []).flatMap((cs) => cs.js || []),
      'panel.js',
      'panel.css',
    ].filter(Boolean);

    for (const rel of requiredFiles) {
      const full = path.join(EXT_DIST, rel);
      assert.ok(fs.existsSync(full), `missing extension dist asset: ${rel}`);
      assert.ok(fs.statSync(full).size > 0, `extension dist asset is empty: ${rel}`);
    }

    // Strict least-privilege host_permissions: NO broad wildcards; only local loopback + 14 AI sites + known image CDNs
    assert.ok(Array.isArray(manifest.host_permissions) && manifest.host_permissions.length > 0);
    const forbiddenWildcards = new Set(['<all_urls>', '*://*/*', 'https://*/*', 'http://*/*']);
    for (const hp of manifest.host_permissions) {
      assert.ok(!forbiddenWildcards.has(hp), `forbidden overly broad host_permission: ${hp}`);
    }
    assert.ok(manifest.host_permissions.includes('http://127.0.0.1/*'), 'missing loopback 127.0.0.1 permission');
    assert.ok(manifest.host_permissions.includes('http://localhost/*'), 'missing loopback localhost permission');

    // Verify known image CDN host permissions are present for cross-origin image hydration
    for (const cdn of [
      'oaiusercontent.com',
      'oaistatic.com',
      'googleusercontent.com',
      'gstatic.com',
      'deepseek.com',
      'moonshot.cn',
      'byteimg.com',
      'alicdn.com',
      'myqcloud.com',
      'poecdn.net',
      'coze.cn',
      'chatglm.cn',
      'zhipuai.cn',
    ]) {
      assert.ok(
        manifest.host_permissions.some((hp) => hp.includes(cdn)),
        `host_permissions missing image CDN domain: ${cdn}`
      );
    }

    // Content script matches cover all 15 major web AI platforms
    const matches = (manifest.content_scripts || []).flatMap((cs) => cs.matches || []);
    for (const domain of [
      'chatgpt.com',
      'claude.ai',
      'gemini.google.com',
      'chat.deepseek.com',
      'kimi.com',
      'doubao.com',
      'chat.qwen.ai',
      'yuanbao.tencent.com',
      'grok.com',
      'perplexity.ai',
      'aistudio.google.com',
      'poe.com',
      'coze.cn',
      'coze.com',
      'chatglm.cn',
      'google.com/search',
      'google.com/aimode',
    ]) {
      assert.ok(
        matches.some((m) => m.includes(domain)),
        `content_scripts.matches missing domain: ${domain}`
      );
      assert.ok(
        manifest.host_permissions.some((hp) => hp.includes(domain)),
        `host_permissions missing AI site domain: ${domain}`
      );
    }
  });

  it('converts code blocks preserving language tags, indentation & fence escalation while stripping Copy chrome buttons', () => {
    const html = `
      <div class="code-block">
        <div class="code-header">
          <span>typescript</span>
          <button>Copy code</button>
          <button>复制代码</button>
        </div>
        <pre><code class="language-typescript">function add(a: number, b: number): number {
  return a + b;
}</code></pre>
      </div>
      <pre data-lang="python"><code>for i in range(3):
    print(i)</code></pre>
      <pre><code class="language-markdown">示例围栏：
\`\`\`js
console.log(1);
\`\`\`</code></pre>
    `;

    const md = htmlStringToMarkdown(html);
    assert.ok(md.includes('```typescript\nfunction add(a: number, b: number): number {\n  return a + b;\n}\n```'), `unexpected ts block:\n${md}`);
    assert.ok(!md.includes('Copy code'), 'Copy code button text must be stripped');
    assert.ok(!md.includes('复制代码'), '复制代码 button text must be stripped');
    assert.ok(md.includes('```python\nfor i in range(3):\n    print(i)\n```'), `unexpected python block:\n${md}`);
    assert.ok(md.includes('````markdown'), `nested triple backticks should escalate fence to 4 backticks:\n${md}`);
  });

  it('converts GFM tables with pipe escaping, alignment, and inline breaks', () => {
    const html = `
      <table>
        <thead>
          <tr>
            <th align="left">平台</th>
            <th align="center">模式</th>
            <th align="right">说明</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>DeepSeek</td>
            <td>R1 | V3</td>
            <td>支持思考块<br>本地归档</td>
          </tr>
          <tr>
            <td>ChatGPT</td>
            <td>GPT-4o</td>
            <td>支持ZIP导入</td>
          </tr>
        </tbody>
      </table>
    `;

    const md = htmlStringToMarkdown(html);
    assert.ok(md.includes('| 平台 | 模式 | 说明 |'), `missing header row:\n${md}`);
    assert.ok(md.includes('R1 \\| V3'), `pipe inside cell must be escaped:\n${md}`);
    assert.ok(md.includes('DeepSeek') && md.includes('ChatGPT'));
    // Table rows should remain intact (no raw newline splitting a row)
    const tableLines = md
      .split('\n')
      .map((l) => l.trim())
      .filter((l) => l.startsWith('|'));
    assert.equal(tableLines.length, 4, `expected 4 GFM table rows, got:\n${md}`);
  });

  it('extracts KaTeX display & inline formulas, MathJax scripts, and data-latex without duplicating katex-html junk', () => {
    const html = `
      <p>质能方程为
        <span class="katex">
          <span class="katex-mathml">
            <math><semantics><annotation encoding="application/x-tex">E = mc^2</annotation></semantics></math>
          </span>
          <span class="katex-html" aria-hidden="true">E=mc2GARBAGE</span>
        </span>
        ，以及行内参数<span data-latex="\\alpha + \\beta">α+β</span>。
      </p>
      <div class="katex-display">
        <span class="katex">
          <span class="katex-mathml">
            <math><semantics><annotation encoding="application/x-tex">\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}</annotation></semantics></math>
          </span>
          <span class="katex-html" aria-hidden="true">RENDERED_HTML_JUNK</span>
        </span>
      </div>
      <script type="math/tex; mode=display">a^2 + b^2 = c^2</script>
    `;

    const dom = parseHtmlToDomLike(html);
    const md = htmlElementToMarkdown(dom);

    assert.ok(md.includes('$E = mc^2$'), `missing inline KaTeX:\n${md}`);
    assert.ok(!md.includes('E=mc2GARBAGE'), `katex-html duplicate text must be stripped:\n${md}`);
    assert.ok(!md.includes('RENDERED_HTML_JUNK'), `katex-display katex-html junk must be stripped:\n${md}`);
    assert.ok(
      md.includes('$$') && md.includes('\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}'),
      `missing display KaTeX:\n${md}`
    );
    assert.ok(md.includes('$\\alpha + \\beta$'), `missing data-latex inline formula:\n${md}`);
    assert.ok(md.includes('a^2 + b^2 = c^2'), `missing MathJax formula:\n${md}`);
  });

  it('preserves nested lists, blockquotes, links, and inline formatting', () => {
    const html = `
      <blockquote>
        <p>重要提示：<strong>本地优先</strong>且<em>零上传</em>，详见<a href="https://example.com/docs">文档</a>。</p>
      </blockquote>
      <ul>
        <li>父项一
          <ol>
            <li>子项A使用<code>SQLite</code></li>
            <li>子项B使用<code>FTS5</code></li>
          </ol>
        </li>
        <li>父项二</li>
      </ul>
    `;

    const md = htmlStringToMarkdown(html);
    assert.ok(md.includes('> 重要提示：**本地优先**且*零上传*，详见[文档](https://example.com/docs)。'), md);
    assert.ok(md.includes('- 父项一'), md);
    assert.ok(md.includes('  1. 子项A使用`SQLite`'), md);
    assert.ok(md.includes('  2. 子项B使用`FTS5`'), md);
    assert.ok(md.includes('- 父项二'), md);
  });

  it('Gemini只采用当前会话的标题，兼容新旧侧栏及切换中的选中状态', () => {
    const gemini = findAdapterForUrl('https://gemini.google.com/app');
    const read = (path, html, title = 'Google Gemini') => {
      const doc = parseHtmlToDomLike(html);
      doc.URL = 'https://gemini.google.com' + path;
      doc.title = title;
      return gemini.getTitle(doc, [{ role: 'user', content: 'Current question' }]);
    };
    const old = `<conversations-list>
      <a class="selected" href="/app/first"><span class="conversation-title">第一段</span></a>
      <a href="/app/second-more"><span class="conversation-title">相似编号</span></a>
      <a href="/app/second"><span class="conversation-title">第二段</span></a>
    </conversations-list>`;
    assert.equal(read('/app/first', old), '第一段');
    assert.equal(read('/app/second?hl=zh-CN', old, '第一段'), '第二段');
    assert.equal(read('/app/third', old, '第一段'), 'Current question');
    assert.equal(read('/app', old), 'Current question');
    assert.equal(read('/app/second', `<conversations-list>
      <div class="conversation-title">First</div>
      <div class="selected"><span data-test-id="conversation-title">Second</span></div>
    </conversations-list>`), 'Second');
    const menu = `<nav>
      <a href="https://outside.example/app/second"><span class="title-text">External</span></a>
      <a href="/u/1/app/second"><span class="title-text">Other account</span></a>
      <a href="/app/first"><span class="title-text">First</span></a>
      <a aria-current="page" class="gem-nav-list-item is-active" href="/app/second/">
        <span class="title-text gds-emphasized-body-s">Second session</span><span>Pinned</span>
      </a>
    </nav>`;
    assert.equal(read('/app/second', menu, 'First'), 'Second session');
    assert.equal(read('/app/first', menu), 'First');
    assert.equal(read('/share/xyz', '', 'Shared chat - Google Gemini'), 'Shared chat');
    assert.equal(read('/gem/abc/xyz', '<div class="conversation-title">Not selected</div>'), 'Current question');
  });

  it('registers all 15 web AI adapters, matches URLs & Google AI Mode DOM safely, separates explicit vs unassigned routes, and enforces route isolation', () => {
    const supported = getSupportedWebPlatforms();
    assert.equal(ADAPTERS.length, 15);
    assert.deepEqual(
      new Set(supported),
      new Set([
        'chatgpt',
        'claude',
        'gemini',
        'deepseek',
        'kimi',
        'doubao',
        'qwen',
        'yuanbao',
        'grok',
        'perplexity',
        'aistudio',
        'poe',
        'coze',
        'chatglm',
        'google_ai_mode',
      ])
    );

    const explicitUrlCases = [
      ['https://chatgpt.com/c/67a1b2c3-d4e5-6789-0000-111122223333', 'chatgpt', '67a1b2c3-d4e5-6789-0000-111122223333'],
      ['https://claude.ai/chat/11111111-2222-3333-4444-555555555555', 'claude', '11111111-2222-3333-4444-555555555555'],
      ['https://gemini.google.com/app/abcdef123456', 'gemini', 'abcdef123456'],
      ['https://chat.deepseek.com/a/chat/s/ds-9999', 'deepseek', 'ds-9999'],
      ['https://www.kimi.com/chat/kimi-001', 'kimi', 'kimi-001'],
      ['https://www.doubao.com/chat/12345678', 'doubao', '12345678'],
      ['https://chat.qwen.ai/c/qwen-42', 'qwen', 'qwen-42'],
      ['https://yuanbao.tencent.com/chat/naQivTmsDa/yb-88', 'yuanbao', 'yb-88'],
      ['https://grok.com/chat/grok-77', 'grok', 'grok-77'],
      ['https://x.com/i/grok?conversation=9988', 'grok', '9988'],
      ['https://www.perplexity.ai/search/what-is-sqlite-fts5-abc', 'perplexity', 'what-is-sqlite-fts5-abc'],
      ['https://aistudio.google.com/prompts/prompt-abc123', 'aistudio', 'prompt-abc123'],
      ['https://poe.com/chat/poe-chat-99', 'poe', 'poe-chat-99'],
      ['https://www.coze.cn/space/sp1/bot/bot-88', 'coze', 'bot-88'],
      ['https://www.coze.com/chat/coze-conv-77', 'coze', 'coze-conv-77'],
      ['https://chatglm.cn/main/gdetail/659e54b1b8006379b4b2abd6/glm-55', 'chatglm', 'glm-55'],
      ['https://chatglm.cn/detail/glm-99', 'chatglm', 'glm-99'],
      ['https://www.google.com/search?q=sqlite+fts5&udm=50&thread_id=aim-thread-01', 'google_ai_mode', 'aim-thread-01'],
      ['https://www.google.com/aimode/aim-chat-42', 'google_ai_mode', 'aim-chat-42'],
    ];

    for (const [url, expectedPlatform, expectedId] of explicitUrlCases) {
      const adapter = findAdapterForUrl(url);
      assert.ok(adapter, `expected adapter match for ${url}`);
      assert.equal(adapter.platform, expectedPlatform, `wrong platform for ${url}`);
      assert.equal(
        adapter.getExplicitConversationId(new URL(url)),
        expectedId,
        `wrong explicit conversation id for ${url}`
      );
      assert.ok(Array.isArray(adapter.inputSelectors) && adapter.inputSelectors.length > 0, `missing inputSelectors for ${expectedPlatform}`);
    }

    // Unassigned homepage / new-chat routes must return null for getExplicitConversationId (prevents ghost duplicates)
    const unassignedRoutes = [
      'https://chatgpt.com/',
      'https://claude.ai/new',
      'https://gemini.google.com/app',
      'https://chat.deepseek.com/',
      'https://yuanbao.tencent.com/chat/naQivTmsDa',
      'https://aistudio.google.com/prompts/new_chat',
      'https://poe.com/',
      'https://www.coze.cn/home',
      'https://chatglm.cn/main/alltoolsdetail',
      'https://www.google.com/search?q=hello&udm=50',
    ];
    for (const url of unassignedRoutes) {
      const adapter = findAdapterForUrl(url);
      assert.ok(adapter, `expected adapter match for unassigned route ${url}`);
      assert.equal(
        adapter.getExplicitConversationId(new URL(url)),
        null,
        `unassigned route ${url} must not produce an explicit conversation id`
      );
    }

    // Route isolation: ordinary Google Search, x.com/home, and unrelated domains must NOT match any adapter
    assert.equal(findAdapterForUrl('https://x.com/home'), null);
    assert.equal(findAdapterForUrl('https://www.google.com/search?q=test'), null);
    assert.equal(findAdapterForUrl('https://www.google.com/search?q=test&udm=2'), null);
    assert.equal(findAdapterForUrl('https://google.com/search?q=test'), null);
    assert.equal(findAdapterForUrl('https://github.com/openai'), null);

    // DOM-gated matching on google.com/search without udm=50
    const ordinaryGoogleDoc = { querySelector: () => null };
    assert.equal(
      findAdapterForPage('https://www.google.com/search?q=ordinary+query', ordinaryGoogleDoc),
      null,
      'ordinary Google Search page without AI Mode DOM must NEVER trigger floating pill'
    );
    const aiModeGoogleDoc = {
      querySelector: (sel) => (sel.includes('data-aim-container') ? { tagName: 'DIV' } : null),
    };
    const domMatched = findAdapterForPage('https://www.google.com/search?q=ai+mode+query', aiModeGoogleDoc);
    assert.equal(domMatched?.platform, 'google_ai_mode');
  });
});
