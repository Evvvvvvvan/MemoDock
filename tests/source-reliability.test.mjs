import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { it } from 'node:test';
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

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-sources-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
}

function lines(...rows) {
  return rows.map((row) => JSON.stringify(row)).join('\n') + '\n';
}

for (const mode of ['定时全量', '单来源']) {
  it(`关闭服务等待${mode}同步完成归档和健康记录，拒绝新任务`, async (t) => {
    t.mock.timers.enable({ apis: ['setInterval'] });
    const root = fixture(t);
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

it('只从系统工作区元数据补齐旧归档，保留既有标题和手动归属', (t) => {
  const root = fixture(t);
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
  const file = path.join(fixture(t), 'codex.jsonl');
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
  const file = path.join(fixture(t), 'session.v4.jsonl.zstd');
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
  const root = fixture(t);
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
