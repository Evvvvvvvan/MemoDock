import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { DatabaseSync } from 'node:sqlite';
import { after, before, test } from 'node:test';
import { buildBackend } from './legacy-desktop/bundle.mjs';
import { buildMcpConfig, MemoDockStore, resolveMcpRuntime } from '@memodock/core';

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-backend-'));
const resources = path.join(root, 'MemoDock.app', 'Contents', 'Resources', 'mcp');
const entry = path.join(resources, 'backend.cjs');

before(() => buildBackend(resources));
after(() => fs.rmSync(root, { recursive: true, force: true }));

test('桌面离线公式脚本和许可与锁定安装的KaTeX一致', () => {
  const upstream = new URL('../node_modules/katex/', import.meta.url);
  const shipped = new URL('../packages/desktop/assets/math/', import.meta.url);
  for (const name of ['katex.min.js', 'LICENSE']) {
    const original = new URL(name === 'LICENSE' ? name : 'dist/' + name, upstream);
    assert.ok(fs.readFileSync(original).equals(fs.readFileSync(new URL(name, shipped))), name);
  }
});

async function start(t, initial = false, empty = false) {
  const home = fs.mkdtempSync(path.join(root, 'home-'));
  const dataDir = path.join(home, 'data');
  const project = path.join(home, '测试项目');
  const store = new MemoDockStore(dataDir);
  store.saveConfig({ port: 0, autoSyncAgents: false, requirePairingToken: true });
  const { id } = empty ? { id: null } : store.upsertConversation({
    title: '交接记录', platform: 'antigravity', externalId: 'sample', workspaceCwd: project,
    messages: [{ role: 'user', content: 'handofftracker\n核对项目接力出处' }],
  });
  store.close();
  const child = spawn(process.execPath, initial ? [entry, '--initial', '32'] : [entry], {
    cwd: home, env: { HOME: home, USERPROFILE: home, MEMODOCK_DATA_DIR: dataDir, PATH: process.env.PATH },
  });
  const exit = once(child, 'exit');
  t.after(async () => {
    if (child.exitCode === null && !child.signalCode) child.kill('SIGKILL');
    await exit;
  });
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  async function receive() {
    const { value, done } = await lines.next();
    assert.equal(done, false, '后端提前退出');
    return JSON.parse(value);
  }
  let sequence = 0;
  function send(method, ...args) {
    const id = ++sequence;
    child.stdin.write(JSON.stringify({ id, method, args }) + '\n');
    return id;
  }
  async function call(method, ...args) {
    const id = send(method, ...args);
    const message = await receive();
    assert.equal(message.id, id);
    assert.equal(message.error, undefined);
    return message.result;
  }
  if (initial && !empty) {
    const page = await receive();
    assert.equal(page.event, 'initial');
    assert.equal(page.data.items[0].id, id);
    assert.equal(page.data.conversation.id, id);
    assert.equal(page.data.conversation.messages[0].content, 'handofftracker\n核对项目接力出处');
    assert.equal(page.data.stats.totalConversations, 1);
    assert.equal(page.data.authToken, undefined);
  }
  const ready = await receive();
  assert.equal(ready.event, 'ready');
  const runtime = ready.data;
  assert.equal(runtime.dataDir, dataDir);
  assert.equal(runtime.isPackaged, true);
  assert.ok(runtime.authToken && runtime.version && runtime.port);
  assert.equal(runtime.apiBaseUrl, 'http://127.0.0.1:' + runtime.port);
  const runtimeFile = path.join(dataDir, 'runtime.json');
  assert.ok(fs.existsSync(runtimeFile));
  async function stopped() {
    assert.deepEqual(await exit, [0, null]);
    assert.equal(fs.existsSync(runtimeFile), false);
  }
  return { child, runtime, call, send, receive, stopped, project, id };
}

test('桌面私有桥在独立 Node 中运行，配对、召回线程和 Stdio 路径保持一致', { timeout: 15000 }, async (t) => {
  const { runtime, call, send, receive, stopped, project, id } = await start(t);
  assert.deepEqual(await call('getRuntime'), runtime);
  assert.ok(Array.isArray(await call('getSourceHealth')));
  const url = runtime.apiBaseUrl;
  const headers = { 'X-MemoDock-Token': runtime.authToken, 'Content-Type': 'application/json' };
  assert.equal((await fetch(url + '/mcp/codex', { method: 'POST' })).status, 401);
  const config = await (await fetch(url + '/api/mcp-config?transport=stdio', { headers })).json();
  assert.equal(config.command, process.execPath);
  assert.equal(config.runtimeKind, 'node');
  assert.deepEqual(config.args, [fs.realpathSync(path.join(resources, 'index.cjs'))]);
  assert.equal(config.exists, true);
  assert.deepEqual(config.env, { MEMODOCK_DATA_DIR: runtime.dataDir });
  const query = 'handofftracker';
  const response = await fetch(url + '/api/recall', {
    method: 'POST', headers, body: JSON.stringify({ query, processId: 'backend' }),
  });
  assert.equal(response.status, 200);
  assert.match((await response.json()).formattedText, /核对项目接力出处/);
  const board = await call('relay', { type: 'read', project, query });
  assert.equal(board.entries[0].conversationId, id);
  assert.equal(board.search.order[0], board.entries[0].stamp);
  send('setAutoSync', 'false');
  assert.match((await receive()).error, /开关/);
  const configId = send('setAutoSync', true);
  const change = await receive();
  assert.equal(change.event, 'configChanged');
  assert.equal(change.data.autoSyncAgents, true);
  assert.deepEqual(await receive(), { id: configId, result: change.data });
  const syncId = send('triggerSyncFromTray');
  const sync = await receive();
  assert.equal(sync.event, 'syncCompleted');
  assert.ok(Array.isArray(sync.data.results));
  assert.deepEqual(await receive(), { id: syncId, result: sync.data });
  assert.equal(await call('shutdown'), true);
  await stopped();
});

test('桌面桥读取活动WAL索引，未提交和提交后的归档状态可区分', { timeout: 15000 }, async (t) => {
  const { runtime, call, stopped } = await start(t);
  const home = path.join(path.dirname(runtime.dataDir), '.codex');
  const file = path.join(home, 'sessions', 'case.jsonl');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, [
    { type: 'session_meta', payload: { id: 'wal' } },
    { type: 'response_item', payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text: 'WAL sample' }] } },
  ].map(row => JSON.stringify(row)).join('\n') + '\n');
  const headers = { 'X-MemoDock-Token': runtime.authToken, 'Content-Type': 'application/json' };
  const sync = async expected => {
    const response = await fetch(runtime.apiBaseUrl + '/api/sync/agents', {
      method: 'POST', headers, body: JSON.stringify({ agent: 'codex' }),
    });
    assert.equal(response.status, 200);
    const { summary } = await response.json();
    assert.deepEqual(summary.results.find(item => item.agent === 'codex').errors, []);
    const list = await fetch(runtime.apiBaseUrl + '/api/search?platform=codex', { headers });
    assert.equal((await list.json()).items[0].sourceArchive, expected);
  };
  const writer = new DatabaseSync(path.join(home, 'state_5.sqlite'));
  try {
    writer.exec('PRAGMA journal_mode=WAL; CREATE TABLE threads(id,archived,rollout_path)');
    writer.prepare("INSERT INTO threads VALUES('wal',0,?)").run(file);
    writer.exec('BEGIN IMMEDIATE; UPDATE threads SET archived=1');
    await sync('active');
    writer.exec('COMMIT');
    await sync('archived');
  } finally {
    writer.close();
  }
  assert.equal(await call('shutdown'), true);
  await stopped();
});

test('私有桥按请求编号取消检索，标准输入关闭后释放数据库与 HTTP 端口', { timeout: 15000 }, async (t) => {
  const { child, send, receive, call, stopped, project } = await start(t);
  const read = send('relay', { type: 'read', project });
  const stale = send('cancelRelaySearch', read + 100);
  const cancel = send('cancelRelaySearch', read);
  const replies = [await receive(), await receive(), await receive()];
  assert.equal(replies.find((m) => m.id === stale).result, false);
  assert.equal(replies.find((m) => m.id === cancel).result, true);
  assert.match(replies.find((m) => m.id === read).error, /已取消/);
  assert.equal((await call('relay', { type: 'read', project })).entries.length, 1);
  child.stdin.end();
  await stopped();
});

test('精简版识别 current，历史应用入口解析到可执行的 Node 和原有 Stdio 脚本', () => {
  const home = fs.mkdtempSync(path.join(root, 'runtime-'));
  const current = path.join(home, 'work', 'nodejs', 'current', 'bin', 'node');
  fs.mkdirSync(path.dirname(current), { recursive: true });
  fs.symlinkSync(process.execPath, current);
  const detected = resolveMcpRuntime({ homeDir: home, execPath: '/missing-node', nodeVersion: '20.0.0' });
  assert.equal(detected.command, current);
  const contents = path.resolve(resources, '..', '..');
  const host = path.join(contents, 'MacOS', 'MemoDock');
  const helper = path.join(contents, 'Helpers', 'node');
  const mcpEntryPath = path.join(resources, 'index.cjs');
  const getConfig = () => buildMcpConfig({ explicitCommand: host, homeDir: home, dataDir: home, mcpEntryPath });
  assert.equal(getConfig().command, process.execPath);
  fs.mkdirSync(path.dirname(helper));
  fs.symlinkSync(process.execPath, helper);
  const standalone = getConfig();
  assert.equal(standalone.command, helper);
  assert.deepEqual(standalone.args, [mcpEntryPath]);
  assert.deepEqual(standalone.env, { MEMODOCK_DATA_DIR: home });
});

test('原生首屏读取同一快照，续聊核对版本，导入重复文档保留原件', async (t) => {
  const { runtime, call, send, receive, stopped, id } = await start(t, true);
  const headers = { 'X-MemoDock-Token': runtime.authToken };
  const { conversation } = await (await fetch(runtime.apiBaseUrl + '/api/conversations/' + id, { headers })).json();
  const args = { id, syncedAt: conversation.syncedAt, maxMessages: 6, userGoal: '', hideSource: true };
  assert.match((await call('readerContinuation', args)).prompt, /核对项目接力出处/);
  send('readerContinuation', { ...args, syncedAt: 'expired' });
  assert.match((await receive()).error, /原文已变化/);
  const [math] = await call('readerMath', ['x^2']);
  assert.match(math, /<msup>/);
  const encoded = Buffer.from('项目说明\r\n**保留正文**').toString('base64');
  const doc = await call('documentPreview', '说明.md', encoded);
  assert.equal(doc.text, '项目说明\n**保留正文**');
  const imported = await fetch(runtime.apiBaseUrl + '/api/import', {
    method: 'POST', body: JSON.stringify(doc.archive),
    headers: { ...headers, 'X-MemoDock-Format': 'memodock', 'X-MemoDock-Filename': 'document.json' },
  });
  assert.equal((await imported.json()).summary.imported, 1);
  const duplicate = await call('documentPreview', '另一份.txt', encoded);
  assert.ok(duplicate.existing);
  assert.equal(duplicate.title, '说明.md');
  assert.equal(duplicate.archive, undefined);
  assert.equal(await call('shutdown'), true);
  await stopped();
});

test('空库等待正常就绪，未发送伪造的首屏内容', async (t) => {
  const { runtime, call, stopped } = await start(t, true, true);
  const res = await fetch(runtime.apiBaseUrl + '/api/conversations', {
    headers: { 'X-MemoDock-Token': runtime.authToken },
  });
  assert.equal((await res.json()).total, 0);
  assert.equal(await call('shutdown'), true);
  await stopped();
});
