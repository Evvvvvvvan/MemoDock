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
  input.remove();

  // 富文本编辑器可能在输入事件中裁剪正文、覆盖原草稿或重建整个输入框。
  const rich = document.createElement('div');
  rich.contentEditable = 'true';
  rich.style.cssText = 'height:80px;width:480px;white-space:pre-wrap';
  const before = '<p>My <strong>original</strong> note</p>';
  document.body.append(rich);
  for (const action of ['trim', 'replace', 'restore', 'normal', 'detach']) {
    rich.innerHTML = before;
    const filter = () => {
      if (action === 'trim' && rich.innerText.length > 32) rich.textContent = rich.innerText.slice(0, 32);
      if (action === 'replace' && rich.textContent !== 'My original note') rich.textContent = draft;
      if (action === 'restore') rich.textContent = 'Another draft';
      if (action === 'detach' && rich.textContent.includes(draft)) rich.remove();
    };
    rich.addEventListener('input', filter);
    const ok = insert();
    rich.removeEventListener('input', filter);
    if (ok !== (action === 'normal')) return 'rich-' + action;
    if (['trim', 'replace'].includes(action) && rich.innerHTML !== before) return 'lost-draft';
    if (action === 'normal' && (!rich.querySelector('strong') || !rich.innerText.includes(draft))) return 'format';
    if (action === 'restore' && rich.textContent !== 'Another draft') return 'overwritten';
  }
  rich.remove();

  // 虚拟滚动可能连续显示完全相同的文字，原件也可能晚于文件名加载。
  active = 'repeat';
  controller.settings.autoSync = true;
  const question = { role: 'user', content: '继续', externalId: 'turn-1' };
  controller.adapter.extractMessages = async () => [question];
  const posted = [];
  channel.runtime.sendMessage = async ({ payload }) => {
    posted.push(payload.messages[0].externalId);
    return { ok: true, status: 'synced' };
  };
  await controller.syncCurrentConversation(false);
  await controller.syncCurrentConversation(false);
  question.externalId = 'turn-3';
  await controller.syncCurrentConversation(false);
  question.attachments = [{ filename: 'proof.txt', mimeType: 'text/plain' }];
  await controller.syncCurrentConversation(false);
  question.attachments[0].dataUrl = 'data:text/plain;base64,YWJj';
  await controller.syncCurrentConversation(false);
  await controller.syncCurrentConversation(false);
  question.attachments[0].dataUrl = 'data:text/plain;base64,eHl6';
  await controller.syncCurrentConversation(false);
  if (posted.join() !== 'turn-1,turn-3,turn-3,turn-3,turn-3') return 'repeated-sync';
  let notice = '';
  controller.pill = { updateStatus() {}, showToast(text) { notice = text; } };
  channel.runtime.sendMessage = async () => ({ ok: false, status: 'error', error: 'queueFull' });
  await controller.syncCurrentConversation(true);
  if (notice !== 'queueFull') return 'queue-full';
  return 'verified';
}

// 在打包后的侧栏里点击列表和返回按钮，让较早的浏览器消息晚于新请求完成。
async function checkPanel(start, channel) {
  const conversations = ['A', 'B'].map(id => ({
    id, platform: 'gemini', title: 'Chat ' + id, messageCount: 1, messages: [{ role: 'user', content: id }],
  }));
  const pending = [];
  const first = Promise.withResolvers();
  channel.runtime.sendMessage = ({ type }) => {
    if (type === 'SEARCH_CONVERSATIONS' || type === 'GET_CONVERSATION_DETAIL') {
      const task = Promise.withResolvers();
      pending.push(task);
      first.resolve();
      return task.promise;
    }
    return Promise.resolve({});
  };
  const rendered = selector => new Promise(resolve => {
    const observer = new MutationObserver(() => {
      observer.disconnect();
      resolve();
    });
    observer.observe(document.querySelector(selector), { childList: true });
  });
  const app = document.createElement('div');
  app.id = 'app';
  document.body.append(app);
  start();
  await first.promise;
  const list = { online: true, total: 2, items: conversations };
  pending.shift().resolve(list);
  await rendered('#result-list');
  const click = selector => document.querySelector(selector).click();
  for (const failed of [false, true]) {
    click('.md-card[data-id="A"]');
    click('[data-detail-act="back"]');
    click('.md-card[data-id="B"]');
    const older = pending.shift();
    pending.shift().resolve({ ok: true, online: true, conversation: conversations[1] });
    if (failed) older.reject(new Error('old detail'));
    else older.resolve({ ok: true, online: true, conversation: conversations[0] });
    await rendered('#detail-view');
    if (document.querySelector('.md-detail-title')?.textContent !== 'Chat B') return 'old-detail';
    click('[data-detail-act="back"]');
    click('#btn-star-filter');
    click('#btn-star-filter');
    const earlier = pending.shift();
    pending.shift().resolve(list);
    if (failed) earlier.reject(new Error('old search'));
    else earlier.resolve({ online: true, total: 0, items: [] });
    await rendered('#result-list');
    if (document.querySelectorAll('.md-card').length !== 2) return 'old-search';
  }
  click('#btn-star-filter');
  pending.shift().reject(new Error('search unavailable'));
  await rendered('#result-list');
  if (document.getElementById('result-summary').textContent !== 'searchFailed') return 'missing-error';
  click('#btn-star-filter');
  pending.shift().resolve(list);
  await rendered('#result-list');
  return document.querySelectorAll('.md-card').length === 2 ? 'verified' : 'retry';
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
  const panel = readFileSync('packages/extension/dist/panel.js', 'utf8');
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
      return (` + checkPanel.toString() + `)(() => {
        ` + panel.replaceAll('</script', '<\\/script') + `
      }, chrome);
    }).then(status => {
      document.body.setAttribute('data-panel', status);
    });
    </script>`);
  const result = execFileSync(browser, [
    '--headless', '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
    '--disable-sync', '--user-data-dir=' + join(dir, 'profile'), '--dump-dom', pathToFileURL(page).href,
  ], { encoding: 'utf8', timeout: 45000, stdio: ['ignore', 'pipe', 'pipe'] });
  assert.ok(result.includes('data-verified="gemini"'), 'Gemini did not match the active chat in both layouts');
  const status = result.match(/data-draft="([a-z-]+)"/)?.[1];
  assert.equal(status, 'verified', 'Browser draft check failed: ' + status);
  const panelStatus = result.match(/data-panel="([a-z-]+)"/)?.[1];
  assert.equal(panelStatus, 'verified', 'Panel request order check failed: ' + panelStatus);
  console.log('Panel OK in browser DOM, late search and detail results, failure and retry');
  console.log('Draft OK in browser DOM, chat switch, delayed messages, search fields and truncation');
  console.log('Sync OK in browser DOM, repeated turns, delayed attachment and full queue notice');
  console.log('Gemini OK in browser DOM, old and new sidebars, stale selection and tab title');
} finally {
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}
