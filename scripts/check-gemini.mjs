import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

// 用真实编辑器元素核对页面切换、消息加载和输入截断。只替代扩展消息通道和测试会话编号。
async function checkDrafts(gemini, content, channel) {
  const input = document.createElement('textarea');
  document.body.append(input);
  const draft = 'A saved handoff with more than twenty-four characters.';
  const controller = new content.MemoDockContentSync();
  controller.settings.autoSync = false;
  let active = 'second';
  let loaded = false;
  let copied = false;
  let requests = 0;
  controller.adapter = {
    ...gemini,
    getExplicitConversationId: () => active,
    extractMessages: async () => loaded ? [{ role: 'user', content: 'on-page' }] : [],
    isStreaming: () => false,
  };
  controller.copyTextToClipboard = async () => { copied = true; return true; };
  channel.runtime.sendMessage = async () => {
    requests++;
    return { ok: true, prompt: draft };
  };
  if (await controller.insertContinuePrompt() || requests || input.value || copied) return 'loading';

  active = null;
  if (!await controller.insertContinuePrompt() || input.value !== draft || requests !== 1) return 'new-chat';
  input.value = '';
  channel.runtime.sendMessage = async () => {
    active = 'another';
    return { ok: true, prompt: draft };
  };
  if (await controller.insertContinuePrompt() || input.value || copied) return 'switched';
  active = null;
  channel.runtime.sendMessage = async () => {
    loaded = true;
    return { ok: true, prompt: draft };
  };
  if (await controller.insertContinuePrompt() || input.value || copied) return 'late-messages';
  if (!await controller.insertContinuePrompt() || !input.value.includes('on-page')) return 'current';

  const insert = () => content.insertTextIntoAiComposer(draft, gemini).inserted;
  input.value = 'original';
  input.setAttribute('aria-label', 'Search chats');
  if (insert() || input.value !== 'original') return 'search';
  input.removeAttribute('aria-label');
  input.maxLength = 40;
  if (insert() || input.value !== 'original') return 'max-length';
  input.removeAttribute('maxlength');
  input.addEventListener('input', () => { input.value = input.value.slice(0, 36); }, { once: true });
  if (insert() || input.value !== 'original') return 'truncated';
  if (!insert() || input.value !== 'original\n\n' + draft) return 'append';
  return 'verified';
}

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
  const contentDir = 'packages/extension/src/content';
  const content = buildSync({
    stdin: {
      contents: readFileSync(join(contentDir, 'index.ts'), 'utf8') +
        '\nexport { MemoDockContentSync, insertTextIntoAiComposer };',
      resolveDir: contentDir,
      loader: 'ts',
    },
    bundle: true,
    globalName: 'content',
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
    window.__MEMODOCK_CONTENT_LOADED__ = true;
    const chrome = { runtime: {}, i18n: { getMessage: key => key } };
    ` + content.outputFiles[0].text.replaceAll('</script', '<\\/script') + `
    (` + checkDrafts.toString() + `)(gemini, content, chrome).then(status => {
      document.body.setAttribute('data-draft', status);
    });
    </script>`);
  const result = execFileSync(browser, [
    '--headless', '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
    '--disable-sync', '--user-data-dir=' + join(dir, 'profile'), '--dump-dom', pathToFileURL(page).href,
  ], { encoding: 'utf8', timeout: 45000, stdio: ['ignore', 'pipe', 'pipe'] });
  assert.ok(result.includes('data-verified="gemini"'), 'Gemini did not match the active chat in both layouts');
  const status = result.match(/data-draft="([a-z-]+)"/)?.[1];
  assert.equal(status, 'verified', 'Browser draft check failed: ' + status);
  console.log('Draft OK in browser DOM, chat switch, delayed messages, search fields and truncation');
  console.log('Gemini OK in browser DOM, old and new sidebars, stale selection and tab title');
} finally {
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}
