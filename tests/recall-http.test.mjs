import assert from 'node:assert/strict';
import { channel } from 'node:diagnostics_channel';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { MemoDockStore, createMemoDockServer, runRecall } from '@memodock/core';

const params = { query: 'handofftracker', processId: 'handoff', globalBudget: 400 };

async function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-recall-'));
  const store = new MemoDockStore(dir);
  store.saveConfig({ autoSyncAgents: false });
  const ids = [];
  for (let i = 0; i < 14; i++) {
    const { id } = store.upsertConversation({
      externalId: 'step-' + i,
      platform: i % 2 ? 'antigravity' : 'codex',
      title: '项目接力 ' + i,
      updatedAt: '2026-12-18T00:00:00Z',
      messages: [{ role: 'user', content: params.query + ' 请接手工作 ' + i }],
    });
    ids.push(id);
  }
  const handle = createMemoDockServer(store, { port: 0, homeDir: dir });
  const events = [];
  const diagnostics = channel('memodock.recall');
  const capture = (event) => events.push(event);
  diagnostics.subscribe(capture);
  t.after(async () => {
    diagnostics.unsubscribe(capture);
    await handle.close();
    store.close();
    fs.rmSync(dir, { recursive: true, force: true });
  });
  const url = 'http://127.0.0.1:' + await handle.ready;
  async function post(endpoint, body) {
    const response = await fetch(url + endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(5000),
    });
    const result = await response.json();
    assert.equal(response.status, 200, result.error);
    return result;
  }
  const rest = (request = params) => post('/api/recall', request);
  const mcp = () => post('/mcp/agent', {
    jsonrpc: '2.0',
    id: 1,
    method: 'tools/call',
    params: { name: 'recall', arguments: params },
  });
  // 对真实 HTTP 连接在指定阶段断开，避免用定时器猜测工作线程进度。
  async function interrupt(call, phase) {
    let response;
    handle.server.prependOnceListener('request', (_req, res) => { response = res; });
    const disconnect = (event) => {
      if (event.phase === phase) response.destroy();
    };
    diagnostics.subscribe(disconnect);
    try {
      await assert.rejects(call(), /fetch failed/);
      assert.ok(response.destroyed);
    } finally {
      diagnostics.unsubscribe(disconnect);
    }
  }
  return { store, ids, events, rest, mcp, interrupt };
}

test('HTTP 召回与同步原文和顺序一致，同轮并发不重不漏，调用方隔离', async (t) => {
  const { store, ids, rest, mcp } = await fixture(t);
  const reference = runRecall(store, { ...params, callerId: 'stdio' });
  const [first, second, rpc] = await Promise.all([rest(), rest(), mcp()]);
  assert.equal(rpc.result.content[0].text, reference.formattedText);
  const pages = [first, second];
  assert.ok(pages.some((page) => page.formattedText === reference.formattedText));
  let last = second;
  while (last.hasMore && pages.length < ids.length) {
    last = await rest();
    pages.push(last);
  }
  assert.deepEqual(pages.flatMap((page) => page.regions.map((region) => region.conversationId)).sort(), ids.sort());
  assert.equal(store.listRecallActivity(50).length, pages.length + 2);
});

test('HTTP 召回中断计算不写审计，恢复线程后断线重放同页，再次请求推进', async (t) => {
  const { store, events, rest, interrupt } = await fixture(t);
  const reference = runRecall(store, { ...params, callerId: 'stdio' });
  await interrupt(rest, 'start');
  await interrupt(rest, 'prepared');
  assert.equal(store.listRecallActivity(20).length, 1);
  const first = await rest();
  assert.equal(events.at(-1).replay, true);
  assert.deepEqual(first, reference);
  const next = await rest();
  assert.equal(events.at(-1).replay, false);
  assert.notEqual(first.regions[0].conversationId, next.regions[0].conversationId);
  assert.equal(store.listRecallActivity(20).length, 3);
});

test('HTTP MCP 断线重试遵循同一交付规则，独立连接写入后旧页失效', async (t) => {
  const { store, events, mcp, interrupt } = await fixture(t);
  await interrupt(mcp, 'prepared');
  assert.equal(store.listRecallActivity(20).length, 0);
  const first = await mcp();
  assert.equal(events.at(-1).replay, true);
  assert.match(first.result.content[0].text, /handofftracker/);
  await interrupt(mcp, 'prepared');
  const other = new MemoDockStore(store.dataDir);
  try {
    runRecall(other, { ...params, callerId: 'agent' });
  } finally {
    other.close();
  }
  await mcp();
  assert.equal(events.at(-1).replay, false);
  const entries = store.listRecallActivity(20);
  assert.equal(entries.length, 3);
  const ids = entries.flatMap((entry) => entry.evidence.map((ev) => ev.conversationId));
  assert.equal(new Set(ids).size, ids.length);
});
