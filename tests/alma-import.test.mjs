import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';
import { build } from 'esbuild';
import { zipSync } from 'fflate';
import { createMemoDockServer, importBufferIntoStore, MemoDockStore } from '@memodock/core';

const json = value => Buffer.from(JSON.stringify(value));
const zip = files => Buffer.from(zipSync(Object.fromEntries(Object.entries(files).map(([name, data]) => [name, json(data)]))));
const row = (_dbId, role, content, extra = {}) => ({ _dbId, _createdAt: 1735689600000, role, content, ...extra });
const question = row('q', 'user', '路线？');
const answer = row('a', 'assistant', '向北', { parts: [] });
const thread = { id: 'atlas', title: '行程', messages: [question, answer] };
const ordinary = { id: 'alma:atlas', title: '普通会话', messages: [{ role: 'user', content: '普通正文' }] };
const backup = { format: 'memodock-backup', conversations: [{
  platform: 'custom', externalId: 'alma:atlas', title: '备份', importOrigin: 'alma', tags: ['Alma'],
  messages: [{ role: 'system', content: '系统消息' }],
}] };

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-alma-'));
  const store = new MemoDockStore(root);
  t.after(() => {
    store.close();
    fs.rmSync(root, { recursive: true, force: true });
  });
  const load = (data, hint = 'auto') => Buffer.isBuffer(data)
    ? importBufferIntoStore(store, data, 'sample.zip', hint)
    : importBufferIntoStore(store, json(data), 'sample.json', hint);
  return { store, load, read: () => readArchive(store.dbPath) };
}

// Read committed rows through an independent connection, not the import summary or store mapper.
function readArchive(filename) {
  const db = new DatabaseSync(filename, { readOnly: true });
  try {
    return db.prepare(`SELECT id, platform, external_id, import_origin, title, starred, tags_json
      FROM conversations ORDER BY external_id`).all().map(c => ({
      ...c, messages: db.prepare(`SELECT external_id, role, content, thinking FROM messages
        WHERE conversation_id=? ORDER BY seq`).all(c.id).map(m => [m.external_id, m.role, m.content, m.thinking]),
    }));
  } finally {
    db.close();
  }
}

function assertKept(result, pattern) {
  assert.equal(result.imported, 0);
  assert.equal(result.updated, 0);
  assert.equal(result.skipped, 1);
  assert.match(result.errors.join(' '), pattern);
}

test('Alma selection rejects missing, ambiguous and non-Alma ZIP targets before writing', t => {
  const { load, read } = fixture(t);
  // zipSync takes a map, so rename the equal-length second path in both ZIP headers.
  const duplicate = zip({ 'threads.json': [thread], 'threads.jso2': [thread] });
  for (let offset = duplicate.indexOf('threads.jso2'); offset !== -1; offset = duplicate.indexOf('threads.jso2')) {
    duplicate.write('threads.json', offset);
  }
  for (const data of [
    duplicate,
    zip({ 'backup.json': backup, 'not-threads.json': [thread] }),
    zip({ 'threads.json': [thread], 'nested/threads.json': [thread], 'backup.json': backup }),
    zip({ 'threads.json': backup }), backup,
  ]) {
    const result = load(data, 'alma');
    assert.equal(result.detectedFormat, 'alma');
    assert.match(result.errors.join(' '), /threads\.json|MemoDock/);
    assert.deepEqual(read(), []);
  }
  const nested = zip({ 'data/manifest.json': {}, '__MACOSX/threads.json': backup, 'data/threads.json': [thread] });
  assert.equal(load(nested).imported, 1);
  assert.deepEqual(read()[0].messages, [['q', 'user', '路线？', ''], ['a', 'assistant', '向北', '']]);
});

test('Alma detects foreign flat rows without generic fallback and counts skipped conversations', t => {
  const { load, read } = fixture(t);
  const foreign = row('other', 'user', '另一个线程', { threadId: 'other' });
  assertKept(load([{ ...thread, messages: [foreign] }]), /Alma/);
  assert.deepEqual(read(), []);
  const result = load([ordinary, { id: 'empty', messages: [] }, null, { ...thread, messages: [
    question, foreign, { ...answer, threadId: 'atlas' },
    row('r', 'assistant', '非正文', { parts: [{ type: 'reasoning', text: '推理' }] }),
    row('t', 'assistant', '非正文', { parts: [{ type: 'tool-result', text: '工具' }] }),
    row('child', 'assistant', '嵌套', { parentToolCallId: 'tool' }),
  ] }]);
  assert.equal(result.skipped, 3);
  assert.match(result.errors.join(' '), /3/);
  assert.equal(read().length, 1);
  assert.deepEqual(read()[0].messages, [['q', 'user', '路线？', ''], ['a', 'assistant', '向北', '']]);
});

test('Alma re-import retains old replies, manual title, tags and star across export shapes', t => {
  const { store, load, read } = fixture(t);
  const wrapped = thread.messages.map(m => ({ id: m._dbId, threadId: thread.id,
    message: { role: m.role, parts: [{ type: 'text', text: m.content }] } }));
  load({ ...thread, messages: wrapped });
  const [original] = read();
  assert.equal(original.import_origin, 'alma');
  assert.equal(original.title, thread.title);
  assert.deepEqual(original.messages, [['q', 'user', '路线？', ''], ['a', 'assistant', '向北', '']]);
  store.updateConversation(original.id, { title: '我的标题', tags: ['收藏夹'], starred: true });
  assert.equal(load({ ...thread, title: '源标题' }).updated, 1);
  const [saved] = read();
  assert.deepEqual(saved, { ...original, title: '我的标题', starred: 1, tags_json: '["收藏夹","Alma"]' });
  assertKept(load({ ...thread, messages: [] }, 'alma'), /Alma/);
  assert.deepEqual(read(), [saved]);
  for (const messages of [
    [answer, question], [question], [question, row('new', 'assistant', '向北')], [question, { ...answer, content: '向' }],
    [question, { ...answer, role: 'user' }], [question, { ...answer, threadId: 'other' }],
    [question, { ...answer, parts: [{ type: 'reasoning', text: '推理' }] }],
    [question, { ...answer, parts: [{ type: 'tool-call', text: '工具' }] }],
  ]) {
    assertKept(load({ ...thread, messages }), /不完整/);
    assert.deepEqual(read(), [saved]);
  }
  assert.equal(load({ ...thread, messages: [question, { ...answer, content: '向北走' }] }).updated, 1);
  assert.deepEqual(read()[0].messages[1], ['a', 'assistant', '向北走', '']);
  assert.equal(read()[0].title, '我的标题');
});

test('Alma protects both directions of custom ID collisions and refuses untrusted backup provenance', t => {
  const { load, read } = fixture(t);
  load([ordinary]);
  const [saved] = read();
  assert.equal(saved.import_origin, '');
  assert.equal(saved.title, ordinary.title);
  assert.equal(saved.messages[0][2], '普通正文');
  assertKept(load(thread), /来源/);
  assert.deepEqual(read(), [saved]);
  const second = fixture(t);
  second.load(thread);
  const before = second.read();
  assertKept(second.load([ordinary]), /来源/);
  assertKept(second.load(backup), /来源/);
  assert.deepEqual(second.read(), before);
  const third = fixture(t);
  third.load(backup);
  assert.equal(third.read()[0].import_origin, '');
  assertKept(third.load(thread), /来源/);
});

test('Alma migration leaves legacy prefixed rows unknown even when tagged Alma', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-legacy-'));
  const old = new MemoDockStore(root);
  old.upsertConversation({ ...ordinary, externalId: ordinary.id, platform: 'custom', tags: ['Alma'] });
  old.close();
  const db = new DatabaseSync(old.dbPath);
  db.exec('ALTER TABLE conversations DROP COLUMN import_origin');
  db.close();
  const store = new MemoDockStore(root);
  t.after(() => {
    store.close();
    fs.rmSync(root, { recursive: true, force: true });
  });
  const check = new DatabaseSync(store.dbPath, { readOnly: true });
  const column = check.prepare('PRAGMA table_info(conversations)').all().find(c => c.name === 'import_origin');
  check.close();
  assert.deepEqual([column.type, column.notnull, column.dflt_value], ['TEXT', 1, "''"]);
  const saved = readArchive(store.dbPath);
  assert.equal(saved[0].import_origin, '');
  assertKept(importBufferIntoStore(store, json(thread), 'sample.json'), /来源/);
  assertKept(importBufferIntoStore(store, json(backup), 'backup.json'), /来源/);
  assert.deepEqual(readArchive(store.dbPath), saved);
});

test('desktop Alma selection, API routes and React brand use parser provenance, never a client field', async t => {
  let handle;
  t.after(() => handle?.close());
  const { store, read } = fixture(t);
  handle = createMemoDockServer(store, { port: 0, homeDir: store.dataDir });
  const url = `http://127.0.0.1:${await handle.ready}`;
  const { outputFiles } = await build({
    stdin: { contents: `export * from './api'; export * from './components/PlatformIcon';`,
      resolveDir: path.resolve('packages/desktop/src') },
    bundle: true, format: 'esm', platform: 'browser', write: false, jsx: 'automatic',
    loader: { '.png': 'dataurl', '.svg': 'dataurl', '.ico': 'dataurl' },
  });
  const client = await import(`data:text/javascript;base64,${Buffer.from(outputFiles[0].contents).toString('base64')}`);
  client.setApiBaseUrl(url);
  const mixed = zip({ 'backup.json': backup, 'data/threads.json': [thread] });
  const result = await client.importArchiveFile(new File([mixed], '示例.zip'), 'alma');
  assert.deepEqual(result, { detectedFormat: 'alma', imported: 1, updated: 0, skipped: 0, errors: [] });
  const [saved] = read();
  assert.equal(saved.platform, 'custom');
  assert.equal(saved.external_id, 'alma:atlas');
  assert.equal(saved.import_origin, 'alma');
  assert.deepEqual(saved.messages, [['q', 'user', '路线？', ''], ['a', 'assistant', '向北', '']]);
  const [summary] = (await client.searchConversations({ platform: 'custom' })).items;
  const detail = await client.fetchConversation(saved.id);
  for (const item of [summary, detail]) {
    assert.equal(item.importOrigin, 'alma');
    assert.equal(client.conversationBrand(item).id, 'alma');
    assert.equal(client.conversationBrand({ ...item, importOrigin: '' }).id, 'custom');
  }
  const upsert = changes => fetch(`${url}/api/conversations/upsert`, { method: 'POST',
    headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...backup.conversations[0], ...changes }) });
  assert.equal((await upsert({})).status, 409);
  assert.equal((await upsert({ externalId: 'other', previousExternalId: saved.external_id })).status, 409);
  assert.deepEqual(read(), [saved]);
  const forged = await upsert({ externalId: 'alma:other', sourceKind: 'import', forceReplace: true });
  assert.equal(forged.status, 200);
  const ordinaryDetail = await client.fetchConversation((await forged.json()).id);
  assert.equal(ordinaryDetail.importOrigin, '');
  assert.equal(client.conversationBrand(ordinaryDetail).id, 'custom');
});
