import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import vm from 'node:vm';
import { describe, it } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { MemoDockStore, createMemoDockServer } from '@memodock/core';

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
  it('多标签并发暂存不丢对话，重试与新消息交叠时保留最新内容和星标', async (t) => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-extension-'));
    const store = new MemoDockStore(path.join(dir, 'data'));
    store.saveConfig({ autoSyncAgents: false });
    const server = createMemoDockServer(store, { port: 0, homeDir: dir });
    t.after(async () => {
      await server.close();
      store.close();
      fs.rmSync(dir, { recursive: true, force: true });
    });
    const port = await server.ready;
    const state = { memodock_settings: { port } };
    let listener;
    // 仅替代浏览器事件和存储边界，按值复制每次读取的快照。后台脚本、配对校验和写库使用实际实现。
    const event = { addListener() {} };
    const chrome = {
      runtime: {
        id: 'test', getURL: (name) => 'chrome-extension://test/' + name, onInstalled: event, onStartup: event,
        onMessage: { addListener(fn) { listener = fn; } },
      },
      alarms: { onAlarm: event }, tabs: { onUpdated: event }, i18n: { getMessage: (key) => key },
      action: { async setBadgeText() {}, async setBadgeBackgroundColor() {} },
      storage: { local: {
        async get(keys) {
          return structuredClone(Object.fromEntries([keys].flat().map((k) => [k, state[k]])));
        },
        async set(values) {
          await new Promise((resolve) => setImmediate(resolve));
          Object.assign(state, structuredClone(values));
        },
      } },
    };
    const started = Promise.withResolvers();
    const release = Promise.withResolvers();
    let pause = false;
    const request = async (url, options) => {
      assert.ok(url.startsWith('http://127.0.0.1:' + port + '/'));
      if (pause && url.endsWith('/upsert')) {
        pause = false;
        started.resolve(JSON.parse(options.body).externalId);
        await release.promise;
      }
      return fetch(url, { ...options, headers: { ...options.headers, Origin: 'chrome-extension://test' } });
    };
    const startBackground = () => vm.runInNewContext(fs.readFileSync(path.join(EXT_DIST, 'background.js'), 'utf8'), {
      chrome, fetch: request, setTimeout, clearTimeout, AbortController, URL, URLSearchParams,
    });
    startBackground();
    const sender = { id: 'test', url: chrome.runtime.getURL('panel.html') };
    const send = (input) => new Promise((resolve) => listener(input, sender, resolve));
    const sync = (externalId, content = '初稿') => send({
      type: 'SYNC_CONVERSATION',
      payload: {
        platform: 'chatgpt', externalId, title: '样本', tags: ['离线资料'],
        messages: [{ role: 'user', content, attachments: [{ filename: externalId + '.txt' }] }],
      },
    });
    const ids = ['map', 'design', 'route', 'atlas', 'tiles', 'plan'];
    const responses = await Promise.all(ids.map((id) => sync(id)));
    assert.ok(responses.every((r) => r.status === 'cached'));
    assert.equal(Object.keys(state.memodock_pending_queue).length, ids.length);
    assert.equal(Object.keys(state.memodock_local_snapshots).length, ids.length);
    const find = (q) => send({ type: 'SEARCH_CONVERSATIONS', query: { q } });
    const hit = await find('plan.txt');
    assert.equal(hit.total, 1);
    assert.equal(hit.items[0].matchedField, 'attachment');
    assert.ok(hit.items[0].snippet.includes('plan.txt'));
    assert.equal((await find('离线资料')).total, ids.length);
    const star = await send({ type: 'TOGGLE_CONVERSATION_STAR', id: hit.items[0].id, isLocalOnly: true });
    assert.equal(star.starred, true);
    await sync('plan', '待重试');
    state.memodock_auth_token = server.authToken;
    pause = true;
    const drain = send({ type: 'FLUSH_QUEUE' });
    const first = await Promise.race([started.promise, drain.then(() => assert.fail('未执行重试'))]);
    const update = sync(first, '最终稿');
    await new Promise((resolve) => setImmediate(resolve));
    release.resolve();
    const [retry, latest] = await Promise.all([drain, update]);
    assert.equal(retry.flushed, ids.length);
    assert.equal(latest.status, 'synced');
    assert.equal(Object.keys(state.memodock_pending_queue).length, 0);
    const saved = store.getAllConversations();
    assert.equal(saved.length, ids.length);
    assert.equal(saved.find((c) => c.externalId === 'plan').starred, true);
    assert.equal(saved.find((c) => c.externalId === first).messages[0].content, '最终稿');
    assert.equal(state.memodock_local_snapshots['chatgpt:' + first].messages[0].content, '最终稿');

    const synced = saved.find((c) => c.externalId === 'map');
    const toggle = () => send({ type: 'TOGGLE_CONVERSATION_STAR', id: synced.id });
    delete state.memodock_auth_token;
    assert.equal((await toggle()).starred, true);
    const denied = await send({ type: 'FLUSH_QUEUE' });
    assert.equal(denied.authRequired, true);
    assert.equal(denied.remaining, 1);
    store.upsertConversation({
      platform: 'chatgpt', externalId: 'map', title: '桌面标题',
      messages: [{ role: 'user', content: '桌面上的新原文' }],
    });
    state.memodock_auth_token = server.authToken;
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    const current = store.getConversation(synced.id);
    assert.equal(current.starred, true);
    assert.equal(current.title, '桌面标题');
    assert.equal(current.messages[0].content, '桌面上的新原文');

    delete state.memodock_auth_token;
    await Promise.all([toggle(), toggle()]);
    assert.equal(state.memodock_pending_queue['chatgpt:map'].starred, true);
    store.deleteConversation(synced.id);
    state.memodock_auth_token = server.authToken;
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    assert.equal(store.getConversation(synced.id), null);

    // 第一次联网之前，网页隐藏的消息和附件只能从待送达的正文恢复。
    delete state.memodock_auth_token;
    const windowSync = (externalId, messages, previousExternalId) => send({
      type: 'SYNC_CONVERSATION',
      payload: { platform: 'chatgpt', externalId, previousExternalId, title: '长对话', messages },
    });
    const turns = ['第一问', '第一答', '第二问', '第二答', '第三问', '第三答'].map((content, i) => ({
      role: i % 2 ? 'assistant' : 'user', content,
    }));
    const file = { filename: 'draft.txt', mimeType: 'text/plain', dataUrl: 'data:text/plain;base64,YWJj' };
    const original = structuredClone(turns);
    original[2].attachments = [file];
    original[3].thinking = '第二答思考';
    assert.equal((await windowSync('temp', original)).status, 'cached');
    await windowSync('final', turns.slice(2, 4), 'temp');
    const pendingWindow = () => state.memodock_pending_queue['chatgpt:final'].payload;
    assert.equal(pendingWindow().messages.length, 6);
    assert.equal(pendingWindow().previousExternalId, 'temp');
    assert.equal(state.memodock_pending_queue['chatgpt:temp'], undefined);
    assert.equal((await windowSync('final', [{ role: 'assistant', content: '  ' }])).status, 'error');
    await windowSync('final', turns.slice(0, 2));
    const withNameOnly = structuredClone(turns);
    withNameOnly[2].attachments = [{ filename: file.filename }];
    await windowSync('final', withNameOnly);
    assert.equal(pendingWindow().messages[2].attachments[0].dataUrl, file.dataUrl);
    assert.equal(state.memodock_local_snapshots['chatgpt:final'].messageCount, 6);
    assert.equal(state.memodock_local_snapshots['chatgpt:final'].messages[2].attachments[0].dataUrl, undefined);
    state.memodock_auth_token = server.authToken;
    const next = { role: 'user', content: '第四问' };
    const posted = await windowSync('final', [...turns.slice(4), next]);
    assert.equal(posted.status, 'synced');
    const received = store.getConversation(posted.remoteId);
    assert.deepEqual(received.messages.map((m) => m.content), [...turns, next].map((m) => m.content));
    assert.equal(received.messages[3].thinking, original[3].thinking);
    assert.equal(fs.readFileSync(received.messages[2].attachments[0].localPath, 'utf8'), 'abc');
    assert.equal(state.memodock_pending_queue['chatgpt:final'], undefined);

    delete state.memodock_auth_token;
    await windowSync('older', original.slice(2));
    await windowSync('older', turns.slice(0, 4));
    const older = state.memodock_pending_queue['chatgpt:older'].payload.messages;
    assert.deepEqual(older.map((m) => m.content), turns.map((m) => m.content));
    assert.equal(older[2].attachments[0].dataUrl, file.dataUrl);
    state.memodock_auth_token = server.authToken;
    const delivered = await windowSync('older', turns.slice(0, 4));
    const history = store.getConversation(delivered.remoteId).messages;
    assert.deepEqual(history.map((m) => m.content), turns.map((m) => m.content));
    assert.equal(history[3].thinking, original[3].thinking);
    assert.equal(fs.readFileSync(history[2].attachments[0].localPath, 'utf8'), 'abc');

    // 滚动后关闭桌面端仍能搜索整段，本地快照里的旧原文不能跟着重试发回桌面。
    assert.equal((await windowSync('older', turns.slice(4))).status, 'synced');
    delete state.memodock_auth_token;
    const cached = () => state.memodock_local_snapshots['chatgpt:older'];
    assert.equal(cached().messageCount, 6);
    assert.equal(cached().attachmentCount, 1);
    assert.equal(cached().preview, turns[0].content);
    assert.equal(cached().messages[2].attachments[0].dataUrl, undefined);
    for (const q of [turns[0].content, file.filename, original[3].thinking]) {
      assert.ok((await find(q)).items.some((m) => m.id === delivered.remoteId));
    }
    assert.equal((await windowSync('older', turns.slice(4))).status, 'cached');
    assert.equal(state.memodock_pending_queue['chatgpt:older'].payload.messages.length, 2);
    assert.equal(cached().messageCount, 6);
    const localEdit = structuredClone(turns);
    localEdit[0].content = '桌面端后来补录的第一问';
    store.upsertConversation({ platform: 'chatgpt', externalId: 'older', title: '长对话', messages: localEdit });
    state.memodock_auth_token = server.authToken;
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    assert.equal(store.getConversation(delivered.remoteId).messages[0].content, localEdit[0].content);
    assert.equal(cached().messageCount, 6);

    // 搜索缓存不保存图片正文。换了一张同名图片时，不能把上一次回答的思考或附件带过去。
    const image = (body, first = false) => windowSync('image', [
      { role: 'user', content: '[图片附件]', attachments: [{ filename: 'image.png', dataUrl: 'data:image/png,' + body }] },
      { role: 'assistant', content: 'OK', ...(first ? { thinking: '仅限A', attachments: [file] } : {}) },
    ]);
    const imageCache = () => state.memodock_local_snapshots['chatgpt:image'].messages;
    assert.equal((await image('A', true)).status, 'synced');
    await image('A');
    assert.equal(imageCache()[0].attachments[0].dataUrl, undefined);
    assert.equal(imageCache()[1].thinking, '仅限A');
    assert.equal(imageCache()[1].attachments.length, 1);
    const changed = await image('B');
    for (const messages of [store.getConversation(changed.remoteId).messages, imageCache()]) {
      assert.equal(messages[0].attachments.length, 1);
      assert.ok(!messages[1].thinking);
      assert.equal(messages[1].attachments?.length ?? 0, 0);
    }

    // 提问文字没有变化时，离线队列和搜索快照也要区分换图和分批加载。
    delete state.memodock_auth_token;
    const pictures = (keys, first = false) => windowSync('pictures', [
      ...turns.slice(0, 2),
      { role: 'user', content: '核对图片', attachments: [...keys].map((key, i) => ({
        filename: 'image-' + i + '.png', mimeType: 'image/png', dataUrl: 'data:image/png,' + key,
      })) },
      { role: 'assistant', content: 'OK', ...(first ? { thinking: '依据A', attachments: [file] } : {}) },
      ...turns.slice(4),
    ].slice(keys === 'SB' ? 2 : 0));
    const snapshot = () => state.memodock_local_snapshots['chatgpt:pictures'].messages;
    assert.equal((await pictures('AS', true)).status, 'cached');
    await pictures('SA');
    await pictures('S');
    assert.equal(snapshot()[2].attachments.length, 2);
    assert.equal(snapshot()[3].thinking, '依据A');
    await pictures('SB');
    assert.ok(snapshot()[2].attachments.every(a => !a.dataUrl));
    const pending = state.memodock_pending_queue['chatgpt:pictures'].payload.messages;
    assert.deepEqual(pending[2].attachments.map(a => a.dataUrl), ['data:image/png,S', 'data:image/png,B']);
    state.memodock_auth_token = server.authToken;
    const result = await pictures('SB');
    assert.equal(result.status, 'synced');
    for (const messages of [pending, snapshot(), store.getConversation(result.remoteId).messages]) {
      assert.equal(messages.length, 6);
      assert.equal(messages[0].content, turns[0].content);
      assert.equal(messages[2].attachments.length, 2);
      assert.ok(!messages[3].thinking);
      assert.equal(messages[3].attachments?.length ?? 0, 0);
      assert.equal(messages[5].content, turns[5].content);
    }

    // 模拟浏览器写入中断。未成功写入的更新不能挤掉已排队的原件。
    delete state.memodock_auth_token;
    await windowSync('storage', original);
    const persist = chrome.storage.local.set;
    let failure = 'Storage write interrupted';
    chrome.storage.local.set = async (values) => {
      if (failure && values.memodock_pending_queue) {
        const reason = failure;
        failure = '';
        throw new Error(reason);
      }
      // 浏览器空间只够保留一份正文。桌面确认送达后应先释放队列里的副本。
      const snapshot = values.memodock_local_snapshots?.['chatgpt:storage'];
      if (snapshot && !snapshot.pendingSync && state.memodock_pending_queue['chatgpt:storage']) {
        throw new Error('QUOTA_BYTES quota exceeded');
      }
      await persist(values);
    };
    const pendingOriginal = () => state.memodock_pending_queue['chatgpt:storage'].payload.messages[2].attachments[0];
    assert.equal((await windowSync('storage', turns.slice(4))).ok, false);
    assert.equal(pendingOriginal().dataUrl, file.dataUrl);
    failure = 'QUOTA_BYTES quota exceeded';
    const linked = { ...file, sourceUrl: 'https://example.invalid/other.txt', filename: 'other.txt' };
    const withFile = [...turns.slice(4), { ...next, attachments: [linked] }];
    assert.equal((await windowSync('storage', withFile)).status, 'cached');
    assert.equal(pendingOriginal().dataUrl, file.dataUrl);
    const pendingLink = state.memodock_pending_queue['chatgpt:storage'].payload.messages.at(-1).attachments[0];
    assert.equal(pendingLink.sourceUrl, linked.sourceUrl);
    assert.equal(pendingLink.dataUrl, undefined);
    state.memodock_auth_token = server.authToken;
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    chrome.storage.local.set = persist;
    const restored = store.getAllConversations().find((c) => c.externalId === 'storage');
    assert.equal(fs.readFileSync(restored.messages[2].attachments[0].localPath, 'utf8'), 'abc');

    // 桌面提交后的搜索快照可能超出浏览器容量。重启后台后仍要用已送达的标题核对。
    const gemini = (title, messages = turns.slice(2)) => send({
      type: 'SYNC_CONVERSATION', payload: { platform: 'gemini', externalId: 'quota', title, messages },
    });
    const firstTitle = await gemini('A', turns.slice(0, 4));
    assert.equal(firstTitle.status, 'synced');
    chrome.storage.local.set = async values => {
      if (values.memodock_local_snapshots) throw new Error('Resource::kQuotaBytes quota exceeded');
      await persist(values);
    };
    const accepted = await gemini('B');
    assert.equal(accepted.ok, true);
    assert.equal(accepted.status, 'synced');
    assert.equal(accepted.cacheWarning, 'syncedWithoutCache');
    assert.equal(store.getConversation(firstTitle.remoteId).title, 'B');
    assert.equal(state.memodock_pending_queue['gemini:quota'], undefined);
    delete state.memodock_auth_token;
    const queuedOnly = await sync('saved-offline');
    assert.equal(queuedOnly.status, 'cached');
    assert.equal(queuedOnly.cacheWarning, 'queuedWithoutCache');
    assert.ok(state.memodock_pending_queue['chatgpt:saved-offline'].payload.messages.length);
    state.memodock_auth_token = server.authToken;
    chrome.storage.local.set = persist;
    startBackground();
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    assert.equal((await gemini('C')).status, 'synced');
    assert.equal(store.getConversation(firstTitle.remoteId).title, 'C');
    // 完整快照和单独的标题都放不下时，已送达的旧缓存可以腾出空间。
    const capacity = Buffer.byteLength(JSON.stringify(state)) + 5;
    chrome.storage.local.set = async values => {
      if (Buffer.byteLength(JSON.stringify({ ...state, ...values })) > capacity) throw new Error('QUOTA_BYTES quota exceeded');
      await persist(values);
    };
    assert.equal((await gemini('更长的新标题', [...turns, { role: 'user', content: '追加'.repeat(2000) }])).ok, true);
    chrome.storage.local.set = persist;
    startBackground();
    assert.equal((await gemini('恢复空间')).status, 'synced');
    assert.equal(store.getConversation(firstTitle.remoteId).title, '恢复空间');
    store.updateConversation(firstTitle.remoteId, { title: '手动名' });
    await gemini('D');
    assert.equal(store.getConversation(firstTitle.remoteId).title, '手动名');

    delete state.memodock_auth_token;
    for (let i = 0; i < 80; i++) await sync('offline-' + i);
    const queued = Object.keys(state.memodock_pending_queue);
    assert.equal(queued.length, 80);
    const separate = saved.find((c) => c.externalId === 'design');
    await send({ type: 'TOGGLE_CONVERSATION_STAR', id: separate.id });
    assert.ok(queued.every((key) => state.memodock_pending_queue[key]?.payload));
    assert.equal(state.memodock_pending_queue['chatgpt:design'].starred, true);
    const overflow = await sync('offline-80');
    assert.equal(overflow.ok, false);
    assert.equal(overflow.status, 'error');
    assert.equal(overflow.pendingCount, 81);
    assert.equal(overflow.error, 'queueFull');
    assert.ok(queued.every((key) => state.memodock_pending_queue[key]?.payload));
    assert.equal(state.memodock_local_snapshots['chatgpt:offline-80'], undefined);
    assert.equal((await sync('offline-0', '满队列时仍可更新')).status, 'cached');
    assert.equal((await windowSync('permanent', turns, 'offline-1')).status, 'cached');
    assert.equal(state.memodock_pending_queue['chatgpt:offline-1'], undefined);
    state.memodock_auth_token = server.authToken;
    assert.equal((await send({ type: 'FLUSH_QUEUE' })).remaining, 0);
    const recovered = store.getAllConversations();
    assert.equal(recovered.filter((m) => m.externalId.startsWith('offline-')).length, 79);
    assert.equal(recovered.find((m) => m.externalId === 'offline-0').messages[0].content, '满队列时仍可更新');
    assert.equal(recovered.find((m) => m.externalId === 'permanent').messages.length, turns.length);
    assert.equal((await sync('offline-80')).status, 'synced');
  });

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
