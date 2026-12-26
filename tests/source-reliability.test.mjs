import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { after, it } from 'node:test';
import { DatabaseSync } from 'node:sqlite';
import { pathToFileURL } from 'node:url';
import { zstdCompressSync } from 'node:zlib';
import {
  createMemoDockServer,
  MemoDockStore,
  parseAntigravityTranscript,
  parseCodexSession,
  parseDeepSeekHarnessSession,
  syncLocalAgents,
  syncLocalAgentsAsync,
} from '@memodock/core';

// Windows要求所有用例关闭数据库和服务后才能移除临时目录。
const suiteRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-sources-'));
after(() => fs.rmSync(suiteRoot, { recursive: true, force: true }));

function fixture() {
  return fs.mkdtempSync(path.join(suiteRoot, 'case-'));
}

function lines(...rows) {
  return rows.map((row) => JSON.stringify(row)).join('\n') + '\n';
}

it('外部WAL来源只读时不创建或改写日志和共享索引，也不返回过期状态', () => {
  const home = fixture();
  const dir = path.join(home, 'sessions');
  const file = path.join(dir, 'entry.jsonl');
  fs.mkdirSync(dir);
  fs.writeFileSync(file, lines(
    { type: 'session_meta', payload: { id: 'external' } },
    { type: 'response_item', payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text: '外部来源' }] } },
  ));
  const seed = path.join(home, 'original.sqlite');
  const writer = new DatabaseSync(seed);
  writer.exec('PRAGMA page_size=1024; PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0; CREATE TABLE threads(id TEXT, archived INTEGER, rollout_path TEXT); CREATE TABLE notes(body BLOB)');
  writer.prepare('INSERT INTO threads VALUES(?,0,?)').run('external', file);
  writer.exec('PRAGMA wal_checkpoint(TRUNCATE); BEGIN; UPDATE threads SET archived=1; INSERT INTO notes VALUES(zeroblob(5242880)); COMMIT');
  const main = fs.readFileSync(seed);
  const wal = fs.readFileSync(seed + '-wal');
  const shm = fs.readFileSync(seed + '-shm');
  writer.close();
  assert.ok(shm.length >= 65536);
  const cold = fs.readFileSync(seed);
  const store = new MemoDockStore(path.join(home, 'archive'));
  const index = path.join(home, 'state_5.sqlite');
  try {
    for (const [name, files, required] of [
      ['cold', [cold], true],
      ['empty-wal', [cold, Buffer.alloc(0)], true],
      ['missing', [main, wal], false],
      ['empty', [main, wal, Buffer.alloc(0)], false],
      ['short', [main, wal, shm.subarray(0, 128)], false],
      ['truncated', [main, wal, shm.subarray(0, 32768)], false],
      ['complete', [main, wal, shm], true],
    ]) {
      const names = ['', '-wal', '-shm'].map(suffix => index + suffix);
      files.forEach((bytes, i) => fs.writeFileSync(names[i], bytes));
      const before = fs.readdirSync(home).sort();
      const result = syncLocalAgents(store, { only: ['codex'], roots: { codexSessionsDir: dir }, rescan: true });
      const errors = result.results.find(item => item.agent === 'codex').errors;
      if (required) assert.deepEqual(errors, [], name);
      assert.equal(store.search({ platform: 'codex' }).items[0].sourceArchive, 'archived', name);
      assert.deepEqual(fs.readdirSync(home).sort(), before, name);
      files.forEach((bytes, i) => {
        assert.ok(fs.readFileSync(names[i]).equals(bytes), name);
        fs.renameSync(names[i], names[i] + '.' + name);
      });
    }
  } finally {
    store.close();
  }
});

it('Codex索引不可读时只保留同一日志同一会话的已知状态，恢复后校准', () => {
  const home = fixture();
  const dir = path.join(home, 'sessions');
  fs.mkdirSync(dir);
  const file = path.join(dir, 'first.jsonl');
  const write = (name, id) => fs.writeFileSync(name, lines(
    { type: 'session_meta', payload: { id } },
    { type: 'response_item', payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text: '样本' }] } },
  ));
  write(file, 'first');
  const index = path.join(home, 'state_5.sqlite');
  const create = (archived) => {
    const db = new DatabaseSync(index);
    try {
      db.exec('CREATE TABLE threads(id TEXT, archived INTEGER, rollout_path TEXT)');
      if (archived) db.prepare('INSERT INTO threads VALUES(?,1,?)').run('first', file);
    } finally {
      db.close();
    }
  };
  const store = new MemoDockStore(path.join(home, 'archive'));
  const check = (rescan, warnings, expected) => {
    const result = syncLocalAgents(store, { only: ['codex'], roots: { codexSessionsDir: dir }, rescan });
    const item = result.results.find(row => row.agent === 'codex');
    assert.equal(item.errors.length, warnings);
    if (warnings) assert.match(item.errors[0], /Codex index/);
    const rows = store.search({ platform: 'codex' }).items;
    for (const [id, state] of Object.entries(expected)) {
      assert.equal(rows.find(row => row.externalId === id)?.sourceArchive, state, id);
    }
  };
  try {
    create(true);
    check(false, 0, { first: 'archived' });
    fs.renameSync(index, index + '.prior');
    fs.mkdirSync(index);
    check(false, 1, { first: 'archived' });
    fs.renameSync(index, index + '.directory');
    fs.writeFileSync(index, 'index being rebuilt');
    check(false, 1, { first: 'archived' });
    write(path.join(dir, 'second.jsonl'), 'second');
    check(true, 1, { first: 'archived', second: 'unknown' });
    write(file, 'replacement');
    check(true, 1, { replacement: 'unknown' });
    fs.renameSync(index, index + '.unreadable');
    create(false);
    check(false, 0, { replacement: 'active', second: 'active' });
  } finally {
    store.close();
  }
});

for (const mode of ['定时全量', '单来源']) {
  it(`关闭服务等待${mode}同步完成归档和健康记录，拒绝新任务`, async (t) => {
    t.mock.timers.enable({ apis: ['setInterval'] });
    const root = fixture();
    const store = new MemoDockStore(path.join(root, 'archive'));
    const enabledAgents = Object.fromEntries(
      Object.keys(store.getConfig().enabledAgents).map((id) => [id, id === 'codex'])
    );
    store.saveConfig({ autoSyncAgents: true, syncIntervalSec: 15, enabledAgents });
    for (const name of ['first', 'second']) {
      fs.writeFileSync(path.join(root, name + '.jsonl'), lines({
        type: 'response_item', payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text: name }] },
      }));
    }
    const server = createMemoDockServer(store, { port: 0, roots: { codexSessionsDir: root } });
    t.after(async () => {
      await server.close();
      store.close();
    });
    await server.ready;
    let single;
    if (mode === '定时全量') t.mock.timers.tick(15_000);
    else single = server.triggerAgentSyncAsync(['codex']);
    assert.equal(server.getLastSync(), null);
    const closing = server.close();
    await assert.rejects(server.triggerAgentSyncAsync(), /正在关闭/);
    await closing;
    assert.equal(server.getLastSync()?.totalSynced, 2);
    assert.equal(store.search({ platform: 'codex' }).total, 2);
    assert.ok(store.getSourceHealth().find((item) => item.agent === 'codex')?.lastSuccessAt);
    if (single) assert.equal((await single).totalSynced, 2);
  });
}

it('反重力按全部工作区归属，索引单独变化和旧缓存也能识别', (t) => {
  const root = fixture();
  const brain = path.join(root, 'antigravity', 'brain');
  const store = new MemoDockStore(path.join(root, 'archive'));
  t.after(() => store.close());
  const project = path.join(root, '前端 A');
  const other = path.join(root, '后端 B');
  const dir = path.join(brain, 'dual', '.system_generated', 'logs');
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, 'transcript.jsonl');
  fs.writeFileSync(file, lines(
    { type: 'SYSTEM_MESSAGE', source: 'SYSTEM_SDK', workspacePaths: [other, project, project] },
    { type: 'USER_INPUT', source: 'USER_EXPLICIT', content: 'Workspace Path: /unrelated' },
  ));
  const input = parseAntigravityTranscript(file);
  assert.equal(input.workspaceCwd, '');
  store.upsertConversation({ ...input, title: '保留标题', workspaceCwd: other });
  store.setSourceScanMtime(file, input.sourceMtimeMs, 'recheck');
  const db = new DatabaseSync(store.dbPath);
  const index = new DatabaseSync(path.join(root, 'antigravity', 'conversation_summaries.db'));
  t.after(() => { db.close(); index.close(); });
  index.exec('CREATE TABLE conversation_summaries(conversation_id TEXT PRIMARY KEY,workspace_uris TEXT,app_data_dir TEXT)');
  const sync = (cwd, folders) => {
    const result = syncLocalAgents(store, { roots: { antigravityBrainDir: brain }, only: ['antigravity'] });
    assert.deepEqual(result.results.find(item => item.agent === 'antigravity').errors, []);
    const row = db.prepare('SELECT workspace_cwd,title FROM conversations').get();
    assert.equal(row.title, '保留标题');
    assert.equal(row.workspace_cwd, cwd);
    assert.deepEqual(db.prepare('SELECT folder FROM conversation_folders ORDER BY folder').all().map(r => r.folder), folders.sort());
  };
  sync('', [project, other]);
  const update = folders => index.prepare("INSERT OR REPLACE INTO conversation_summaries VALUES('dual',?,'antigravity')")
    .run(JSON.stringify(folders.map(p => pathToFileURL(p).href)));
  update([project]);
  sync(project, []);
  update([other, project]);
  sync('', [project, other]);
  sync('', [project, other]);
  for (const invalid of ['null', '{}', JSON.stringify([pathToFileURL(other).href, 'https://example.invalid/project'])]) {
    update([project]);
    sync(project, []);
    index.prepare('UPDATE conversation_summaries SET workspace_uris=?').run(invalid);
    sync('', []);
  }
  update([other]);
  sync(other, []);
});

it('只从系统工作区元数据补齐旧归档，保留既有标题和手动归属', (t) => {
  const root = fixture();
  const store = new MemoDockStore(path.join(root, 'archive'));
  t.after(() => store.close());
  const options = { roots: { antigravityBrainDir: root }, only: ['antigravity'] };
  const user = { type: 'USER_INPUT', source: 'USER_EXPLICIT', content: 'Workspace Path: /other/project' };
  const env = { type: 'SYSTEM_MESSAGE', source: 'SYSTEM_SDK', content: '项目根路径：`/work/中文 目录`' };
  for (const [name, cwd] of [['unassigned', ''], ['assigned', '/manual']]) {
    const folder = path.join(root, name, '.system_generated', 'logs');
    fs.mkdirSync(folder, { recursive: true });
    const file = path.join(folder, 'transcript.jsonl');
    fs.writeFileSync(file, lines(user));
    assert.equal(parseAntigravityTranscript(file).workspaceCwd, '');
    fs.writeFileSync(file, lines(user, env));
    const input = parseAntigravityTranscript(file);
    assert.equal(input.workspaceCwd, '/work/中文 目录');
    store.upsertConversation({ ...input, title: name, workspaceCwd: cwd });
    store.setSourceScanMtime(file, input.sourceMtimeMs);
  }
  const first = syncLocalAgents(store, options);
  assert.equal(first.totalSynced, 1);
  const rows = store.search({ platform: 'antigravity' }).items.map((row) => store.getConversation(row.id));
  assert.equal(rows.find((row) => row.title === 'unassigned').workspaceCwd, '/work/中文 目录');
  assert.equal(rows.find((row) => row.title === 'assigned').workspaceCwd, '/manual');
  assert.equal(syncLocalAgents(store, options).results[0].skippedUnchanged, 2);
});

it('Codex 按会话和轮次目录归属，避免正文中的上下文样例覆盖真实工作区', (t) => {
  const file = path.join(fixture(), 'codex.jsonl');
  const message = (role, text) => ({
    type: 'response_item', payload: { type: 'message', role, content: [{ type: 'input_text', text }] },
  });
  const sample = '<environment_context><cwd>/other</cwd></environment_context>';
  const request = '# Files mentioned by the user:\n## shot.png: /other/shot.png\n\n## My request:\n请调整图标';
  fs.writeFileSync(file, lines(message('user', sample), message('user', request)));
  const fromScreenshot = parseCodexSession(file);
  assert.equal(fromScreenshot.workspaceCwd, '');
  assert.equal(fromScreenshot.messages[0].content, '请调整图标');
  fs.writeFileSync(file, lines(message('user', '问题'), message('assistant', sample)));
  assert.equal(parseCodexSession(file).workspaceCwd, '');
  fs.writeFileSync(file, lines(
    message('user', sample),
    { type: 'turn_context', payload: { cwd: '/work/session' } },
    message('user', '问题'),
  ));
  assert.equal(parseCodexSession(file).workspaceCwd, '/work/session');
});

const header = { type: 'session', version: 4, id: 'main', cwd: '/work' };
const user = { type: 'user/message', seq: 0, data: { content: '问题' } };
const tool = { type: 'tool/result', seq: 1 };
const assistant = { type: 'assistant/message', seq: 2, data: { content: '回答' } };

it('DSH 逐帧识别半写尾部和坏行，按完整事件流检查序号', (t) => {
  const file = path.join(fixture(), 'session.v4.jsonl.zstd');
  const first = zstdCompressSync(lines(header, user, tool));
  const last = zstdCompressSync(lines(assistant));
  for (const n of [1, 3, 4, last.length - 1, last.length]) {
    fs.writeFileSync(file, Buffer.concat([first, last.subarray(0, n)]));
    const parsed = parseDeepSeekHarnessSession(file);
    assert.equal(parsed.parseHadBadLines, n < last.length);
    assert.equal(parsed.messages.length, n < last.length ? 1 : 2);
  }
  fs.writeFileSync(file, zstdCompressSync(lines(header, user, assistant)));
  assert.equal(parseDeepSeekHarnessSession(file).parseHadBadLines, true);
  fs.writeFileSync(file, zstdCompressSync(lines(header, user, tool, assistant) + '{'));
  assert.equal(parseDeepSeekHarnessSession(file).parseHadBadLines, true);
});

it('疑似缺口跨重启保留，单独重试可修复同时间戳的文件且不误报其他来源', async (t) => {
  const root = fixture();
  const dir = path.join(root, 'archive');
  let store = new MemoDockStore(dir);
  t.after(() => store.close());
  const options = { roots: { deepseekHarnessDir: root }, only: ['deepseek_harness'] };
  const file = path.join(root, 'session.v4.jsonl');
  const complete = lines(header, user, tool, assistant);
  fs.writeFileSync(file, complete);
  const health = () => store.getSourceHealth().find((row) => row.agent === 'deepseek_harness');
  assert.equal(syncLocalAgents(store, options).totalSynced, 1);
  const success = health().lastSuccessAt;
  assert.ok(success);
  const id = store.search({ platform: 'deepseek_harness' }).items[0].id;
  fs.writeFileSync(file, lines(header, user, tool) + '{');
  const stamp = new Date('2026-01-01T00:00:00Z');
  fs.utimesSync(file, stamp, stamp);
  await syncLocalAgentsAsync(store, options);
  assert.equal(store.getConversation(id).messages.length, 2);
  assert.equal(store.getSourceScanRecord(file).status, 'partial');
  store.close();
  store = new MemoDockStore(dir);
  assert.equal(health().lastSuccessAt, success);
  assert.equal(health().suspectedGaps, 1);
  syncLocalAgents(store, { only: ['codex'], roots: { codexSessionsDir: path.join(root, 'absent') } });
  assert.equal(health().suspectedGaps, 1);
  assert.equal(store.getSourceHealth().find((row) => row.agent === 'codex').lastSuccessAt, null);
  fs.writeFileSync(file, complete);
  fs.utimesSync(file, stamp, stamp);
  await syncLocalAgentsAsync(store, options);
  assert.equal(health().suspectedGaps, 0);
  assert.equal(store.getSourceScanRecord(file).status, 'synced');
  syncLocalAgents(store, options);
  assert.equal(health().skippedUnchanged, 1);
});

it('来源归档与收录分开统计，原路径来回移动、筛选与单独重扫保持稳定ID', async (t) => {
  const root = fixture();
  const home = process.platform === 'win32' ? 'USERPROFILE' : 'HOME';
  const previous = process.env[home];
  process.env[home] = root;
  const store = new MemoDockStore(path.join(root, 'data'));
  store.saveConfig({ autoSyncAgents: false });
  const server = createMemoDockServer(store, { port: 0 });
  try {
    await server.ready;
    const request = async (route, body, status = 200) => {
      const res = await fetch(`http://127.0.0.1:${server.port}/api/${route}`, {
        method: body ? 'POST' : 'GET',
        headers: { Authorization: 'Bearer ' + store.getAuthToken(), 'Content-Type': 'application/json' },
        body: body ? JSON.stringify(body) : undefined,
      });
      assert.equal(res.status, status, route);
      return res.json();
    };
    const folder = (archived) => path.join(root, '.codex', archived ? 'archived_sessions' : 'sessions');
    for (const b of [false, true]) fs.mkdirSync(folder(b), { recursive: true });
    const file = (id, archived) => path.join(folder(archived), id + '.jsonl');
    for (const id of ['a', 'b', 'c']) {
      fs.writeFileSync(file(id, id === 'b'), lines(
        { type: 'session_meta', payload: { id, session_id: id, forked_from_id: 'parent' } },
        { type: 'session_meta', payload: { id: 'parent', session_id: 'parent' } },
        { type: 'response_item', timestamp: '2026-06-02T11:22:33Z',
          payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text: 'Atlas ' + id }] } }
      ));
    }
    fs.writeFileSync(file('empty', false), lines({ type: 'session_meta', payload: { id: 'empty' } }));
    fs.writeFileSync(file('child', false), lines({ type: 'session_meta', payload: { id: 'worker', session_id: 'a', source: { subagent: {} } } }));
    const check = async (expected, rescan = false) => {
      const out = await request('sync/agents', rescan ? { agent: 'codex', rescan: true } : { agent: 'codex' });
      const item = out.summary.results.find(row => row.agent === 'codex');
      assert.deepEqual(item.errors, []);
      if (rescan) assert.ok(item.synced <= 1);
      assert.equal(item.scannedFiles, 5);
      assert.equal(item.recognizedSessions, 3);
      assert.equal(item.matchedSessions, 3);
      assert.equal(item.uncollectedReasons.emptyRecords, 1);
      assert.equal(item.uncollectedReasons.subagents, 1);
      const archived = await request('conversations?sourceArchive=archived&q=Atlas&platform=codex');
      assert.deepEqual(archived.items.map(c => [c.externalId, c.sourceArchive]), [[expected, 'archived']]);
      assert.equal((await request('search?sourceArchive=active')).total, 2);
      assert.equal((await request('search?sourceArchive=unknown')).total, 0);
      assert.equal((await request('conversations')).total, 3);
      return archived.items[0].id;
    };
    const b = await check('b');
    const concurrent = await Promise.all([
      request('sync/agents', { agent: 'codex', rescan: true }),
      request('sync/agents', { agent: 'codex' }),
    ]);
    for (const { summary } of concurrent) {
      const row = summary.results.find(x => x.agent === 'codex');
      assert.equal(row.matchedSessions, 3);
      assert.equal(row.synced, 0);
      assert.deepEqual(row.errors, []);
    }
    store.updateConversation(b, { title: '本机改名', tags: ['focus'], starred: true });
    const move = (id, to) => fs.renameSync(file(id, !to), file(id, to));
    move('a', true);
    move('b', false);
    const a = await check('a');
    assert.equal(await check('a', true), a);
    const combo = await request('search?sourceArchive=active&platform=codex&tag=focus&starred=true&q=Atlas&from=2026-01&to=2026-12');
    assert.deepEqual(combo.items.map(c => [c.id, c.title]), [[b, '本机改名']]);
    move('a', false);
    move('b', true);
    assert.equal(await check('b'), b);
    assert.equal((await request('conversations/' + b)).conversation.sourceArchive, 'archived');
    store.deleteConversation(a);
    const row = (await request('agents/status')).agents.find(a => a.agent === 'codex');
    assert.equal(row.recognizedSessions, 3);
    assert.equal(row.matchedSessions, 2);
    assert.equal(row.syncedConversations, 2);
    assert.equal(await check('b', true), b);
    await request('sync/agents', { rescan: true }, 400);
    await request('sync/agents', { agent: 'codex', rescan: 'yes' }, 400);
    await request('search?sourceArchive=invalid', undefined, 400);
  } finally {
    await server.close();
    store.close();
    if (previous === undefined) delete process.env[home];
    else process.env[home] = previous;
  }
});
