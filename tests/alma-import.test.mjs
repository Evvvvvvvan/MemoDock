import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';
import { build } from 'esbuild';
import { zipSync } from 'fflate';
import { createMemoDockServer, exportConversationsZip, importBufferIntoStore, MemoDockStore } from '@memodock/core';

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
    return db.prepare(`SELECT id, platform, external_id, import_origin, title, starred, tags_json, message_count, attachment_count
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
    for (const hint of ['alma', 'alma-link']) {
      const result = load(data, hint);
      assert.equal(result.detectedFormat, 'alma');
      assert.match(result.errors.join(' '), /threads\.json|MemoDock/);
      assert.deepEqual(read(), []);
    }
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

test('auto scans the entire array for Alma and identifies every skipped item without quoting bodies', t => {
  const claude = { name: '路线规划', chat_messages: [{ sender: 'human', text: 'Claude 私密正文' }] };
  const others = [claude, ordinary, null, { title: '空对话', messages: [] },
    { ...claude, name: '旅行计划' }, { ...claude, name: '旅行备忘' }];
  for (const items of [[...others, thread], [thread, ...others]]) {
    const { load, read } = fixture(t);
    const result = load(items);
    const errors = result.errors.join(' ');
    assert.equal(result.detectedFormat, 'alma');
    assert.deepEqual([result.imported, result.updated, result.skipped], [1, 0, others.length]);
    for (const [index, item] of items.entries()) {
      if (item === thread) continue;
      const title = item?.name ?? item?.title ?? '未命名';
      assert.ok(errors.includes(`#${index + 1} ${item?.chat_messages ? 'Claude ' : ''}「${title}」`), errors);
    }
    assert.doesNotMatch(errors, /正文|路线？|向北/);
    assert.deepEqual(read().map(c => [c.external_id, c.import_origin, c.message_count]), [['alma:atlas', 'alma', 2]]);
    const conflict = load([claude, { ...thread, title: '', messages: [question] }]);
    assert.deepEqual([conflict.imported, conflict.updated, conflict.skipped], [0, 0, 2]);
    assert.match(conflict.errors.join(' '), /#2 .*不完整/);
    assert.doesNotMatch(conflict.errors.join(' '), /私密正文|路线？/);
  }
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
  assert.equal(saved.import_origin, 'custom');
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

test('only generic prefixed custom imports can update their own reserved IDs', t => {
  const { store, load, read } = fixture(t);
  assert.equal(load([ordinary]).imported, 1);
  const messages = [...ordinary.messages, { role: 'assistant', content: '普通回复' }];
  assert.deepEqual(load([{ ...ordinary, messages }]),
    { detectedFormat: 'generic', imported: 0, updated: 1, skipped: 0, errors: [] });
  const [saved] = read();
  assert.equal(saved.import_origin, 'custom');
  assert.equal(saved.message_count, 2);
  assert.deepEqual(saved.messages, [['0', 'user', '普通正文', ''], ['1', 'assistant', '普通回复', '']]);
  for (const importOrigin of ['custom', 'alma', 'alma-pending', 'alma-link']) {
    const forged = { ...backup.conversations[0], importOrigin, sourceKind: 'import', forceReplace: true };
    assert.throws(() => store.upsertConversation(forged), /来源/);
    assert.throws(() => store.upsertConversation({ ...forged, externalId: 'other', previousExternalId: ordinary.id }), /来源/);
    assertKept(load(zip({ 'backup.json': { ...backup, conversations: [forged] } })), /来源/);
  }
  assertKept(load(thread, 'alma-link'), /待关联/);
  assert.deepEqual(read(), [saved]);
  const plain = { ...ordinary, id: 'custom:atlas', importOrigin: 'custom' };
  assert.equal(load([plain]).imported, 1);
  assert.equal(load([{ ...plain, messages }]).updated, 1);
  assert.equal(load([ordinary], 'deepseek').imported, 1);
  assert.deepEqual(read().filter(c => c.id !== saved.id).map(c => [c.platform, c.import_origin, c.message_count]),
    [['deepseek', '', 1], ['custom', '', 2]]);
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
  assertKept(importBufferIntoStore(store, json([ordinary]), 'ordinary.json'), /来源/);
  assertKept(importBufferIntoStore(store, zip({ 'backup.json': backup }), 'backup.zip'), /来源/);
  assertKept(importBufferIntoStore(store, json(thread), 'thread.json', 'alma-link'), /待关联/);
  assert.deepEqual(readArchive(store.dbPath), saved);
});

test('real MemoDock ZIP restores pending; only explicit Alma link can append, then normal refresh works', async t => {
  const source = fixture(t);
  assert.equal(source.load(thread).imported, 1);
  const id = source.read()[0].id;
  source.store.updateConversation(id, { title: '我的线路', tags: ['私人', '旅行'], starred: true });
  const archive = Buffer.from(exportConversationsZip([source.store.getConversation(id)]));
  const { store, load, read } = fixture(t);
  assert.deepEqual(load(archive), { detectedFormat: 'memodock', imported: 1, updated: 0, skipped: 0, errors: [] });
  const pending = { ...source.read()[0], import_origin: 'alma-pending' };
  assert.deepEqual(read(), [pending]);
  assert.equal(store.getConversation(id).importOrigin, 'alma-pending');
  const next = { ...thread, messages: [...thread.messages, row('q2', 'user', '多远？')] };
  for (const hint of ['auto', 'alma']) {
    const result = load({ ...next, importOrigin: 'alma-link', linkAlma: true, format: 'alma-link' }, hint);
    assertKept(result, /Alma 关联.*原始导出.*Alma: link/);
  }
  assertKept(load(archive), /来源/);
  assertKept(load(zip({ 'backup.json': backup })), /来源/);
  assertKept(load([ordinary]), /来源/);
  assert.throws(() => store.upsertConversation({ ...backup.conversations[0], importOrigin: 'alma-link',
    messages: store.getConversation(id).messages, linkAlma: true }), /来源/);
  assert.deepEqual(read(), [pending]);

  const handle = createMemoDockServer(store, { port: 0, homeDir: store.dataDir });
  t.after(() => handle.close());
  const response = await fetch(`http://127.0.0.1:${await handle.ready}/api/import`, {
    method: 'POST', headers: { 'x-memodock-format': 'alma-link', 'x-memodock-filename': 'original.zip' },
    body: zip({ 'backup.json': backup, 'data/threads.json': [next, { ...thread, id: 'unrelated', title: '无关' }] }),
  });
  const { summary } = await response.json();
  assert.deepEqual([summary.detectedFormat, summary.imported, summary.updated, summary.skipped], ['alma', 0, 1, 1]);
  assert.match(summary.errors.join(' '), /#2 .*无关.*待关联/);
  const linked = { ...pending, import_origin: 'alma', message_count: 3,
    messages: [...pending.messages, ['q2', 'user', '多远？', '']] };
  assert.deepEqual(read(), [linked]);
  assertKept(load(next, 'alma-link'), /待关联/);
  assertKept(load(archive), /来源/);
  assert.deepEqual(read(), [linked]);
  const latest = { ...next, title: '源标题', messages: [...next.messages, row('a2', 'assistant', '三公里')] };
  assert.deepEqual(load(latest), { detectedFormat: 'alma', imported: 0, updated: 1, skipped: 0, errors: [] });
  assert.deepEqual(read(), [{ ...linked, tags_json: '["私人","旅行","Alma"]', message_count: 4,
    messages: [...linked.messages, ['a2', 'assistant', '三公里', '']] }]);
});

test('link checks an exact prefix, never upgrades unknown rows or trusts duplicate ZIP claims', t => {
  const source = fixture(t);
  source.load(thread);
  const detail = source.store.getConversation(source.read()[0].id);
  const { load, read } = fixture(t);
  const archive = { ...backup, conversations: [{ ...detail, importOrigin: 'alma-pending' }, backup.conversations[0]] };
  const result = load(zip({ 'backup.json': archive }));
  assert.deepEqual([result.imported, result.updated, result.skipped], [1, 0, 1]);
  const saved = [{ ...source.read()[0], import_origin: 'alma-pending' }];
  assert.deepEqual(read(), saved);
  const extra = row('x', 'user', '新增');
  for (const messages of [
    [answer, question], [question], [question, { ...answer, _dbId: 'other' }],
    [question, { ...answer, role: 'user' }], [question, { ...answer, content: '向北走' }],
    [question, { ...answer, content: '向北 ' }], [extra, question, answer], [question, extra, answer],
  ]) {
    assertKept(load({ ...thread, messages }, 'alma-link'), /完全匹配/);
    assert.deepEqual(read(), saved);
  }
  assert.deepEqual(load(thread, 'alma-link'), { detectedFormat: 'alma', imported: 0, updated: 1, skipped: 0, errors: [] });
  for (const data of [{ ...backup, conversations: [detail] },
    ...[undefined, 'custom', 'alma-link'].map(importOrigin => zip({ 'backup.json': {
      ...backup, conversations: [{ ...detail, importOrigin }],
    } }))]) {
    const unknown = fixture(t);
    assert.equal(unknown.load(data).imported, 1);
    const before = unknown.read();
    assert.equal(before[0].import_origin, '');
    assertKept(unknown.load(thread, 'alma-link'), /待关联/);
    assert.deepEqual(unknown.read(), before);
  }
});

test('failed message write rolls back the Alma link, manual title and history together', t => {
  const source = fixture(t);
  source.load(thread);
  const id = source.read()[0].id;
  const { store, load, read } = fixture(t);
  load(Buffer.from(exportConversationsZip([source.store.getConversation(id)])));
  const pending = read();
  assert.equal(pending[0].import_origin, 'alma-pending');
  const db = new DatabaseSync(store.dbPath);
  try {
    db.exec(`CREATE TRIGGER fail_append BEFORE INSERT ON messages WHEN NEW.seq = 2
      BEGIN SELECT RAISE(ABORT, 'append failed'); END`);
    const next = { ...thread, messages: [...thread.messages, row('q2', 'user', '多远？')] };
    assertKept(load(next, 'alma-link'), /append failed/);
    assert.deepEqual(read(), pending);
    assert.equal(db.prepare('SELECT 1 FROM manual_titles WHERE conversation_id=?').get(id), undefined);
  } finally {
    db.close();
  }
});

test('link never discards stored thinking, attachments or an empty history', t => {
  const message = { externalId: 'q', role: 'user', content: question.content };
  for (const extra of [{ thinking: '额外推理' }, { content: ' ' },
    { attachments: [{ filename: 'note.txt', dataUrl: 'data:text/plain;base64,YQ==' }] }]) {
    const { store, load, read } = fixture(t);
    const conv = { ...backup.conversations[0], messages: [{ ...message, ...extra }] };
    assert.equal(load(zip({ 'backup.json': { ...backup, conversations: [conv] } })).imported, 1);
    const before = read();
    const detail = store.getConversation(before[0].id);
    assert.equal(before[0].import_origin, 'alma-pending');
    if (extra.attachments) assert.equal(detail.messages[0].attachments.length, 1);
    if (extra.thinking) assert.equal(before[0].messages[0][3], extra.thinking);
    if (extra.content) assert.equal(before[0].messages.length, 0);
    assertKept(load(thread, 'alma-link'), /纯文本/);
    assert.deepEqual(read(), before);
    assert.deepEqual(store.getConversation(before[0].id), detail);
  }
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
    for (const importOrigin of ['', 'custom', 'alma-pending']) {
      assert.equal(client.conversationBrand({ ...item, importOrigin }).id, 'custom');
    }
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
