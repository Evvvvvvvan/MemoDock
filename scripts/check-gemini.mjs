import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

// 用临时浏览器目录运行随扩展构建的适配器，不访问账号、线上会话或本机用户的浏览器配置。
const browser = process.argv[2];
assert.ok(browser, 'Expected a browser executable');
const dir = mkdtempSync(join(tmpdir(), 'memodock-gemini-'));
try {
  const { outputFiles } = buildSync({
    entryPoints: ['packages/extension/lib/adapters.mjs'],
    bundle: true,
    globalName: 'adapters',
    write: false,
  });
  mkdirSync(join(dir, 'app'));
  const page = join(dir, 'app', 'second.html');
  writeFileSync(page, `<!doctype html><meta charset="utf-8"><title>First - Google Gemini</title>
    <nav>
      <a href="../app/first.html" class="selected"><span class="conversation-title">First</span></a>
      <a href="../app/second.html?hl=zh"><span class="conversation-title">第二段</span></a>
    </nav>
    <script>` + outputFiles[0].text.replaceAll('</script', '<\\/script') + `
    const gemini = adapters.findAdapterForUrl('https://gemini.google.com/app');
    const oldLayout = gemini.getTitle(document);
    document.querySelector('nav').innerHTML =
      '<a href="../app/first.html"><span class="title-text">First</span></a>' +
      '<a href="../app/second.html" aria-current="page" class="gem-nav-list-item is-active">' +
      '<span class="title-text">Second</span><span>Pinned</span></a>';
    const newLayout = gemini.getTitle(document);
    if (oldLayout === '第二段' && newLayout === 'Second') {
      document.body.setAttribute('data-verified', 'gemini');
    }
    </script>`);
  const result = execFileSync(browser, [
    '--headless', '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
    '--disable-sync', '--user-data-dir=' + join(dir, 'profile'), '--dump-dom', pathToFileURL(page).href,
  ], { encoding: 'utf8', timeout: 45000, stdio: ['ignore', 'pipe', 'pipe'] });
  assert.ok(result.includes('data-verified="gemini"'), 'Gemini did not match the active chat in both layouts');
  console.log('Gemini OK in browser DOM, old and new sidebars, stale selection and tab title');
} finally {
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}
