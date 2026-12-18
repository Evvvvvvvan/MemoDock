import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { it } from 'node:test';
import { zstdCompressSync } from 'node:zlib';
import { MemoDockStore, parseDeepSeekHarnessSession, syncLocalAgents } from '@memodock/core';

const header = { type: 'session', version: 4, id: 'main', cwd: '/work/demo', isSeeded: false };
const user = {
  type: 'user/message',
  surfaceOp: 'append',
  data: { source: { kind: 'user' }, content: '请核实交接结果' },
};
const reply = {
  type: 'assistant/message',
  surfaceOp: 'append',
  data: { message: { content: [{ type: 'text', text: '原文已核实' }] } },
};

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-dsh-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
}

function write(file, meta, ...events) {
  const rows = [meta, ...events.map((event, seq) => ({ seq, time: 1700000000000 + seq, ...event }))];
  const text = rows.map((row) => JSON.stringify(row)).join('\n') + '\n';
  fs.writeFileSync(file, file.endsWith('.zstd') ? zstdCompressSync(text) : text);
}

it('DSH 只收录人看到的原文，按活动节点顺序检查替换，不把压缩、任务和反馈当成编辑或撤回', (t) => {
  const file = path.join(fixture(t), 'session.v4.jsonl.zstd');
  write(file, header,
    { type: 'system/message', surfaceOp: 'append' },
    user,
    { type: 'tool/result', surfaceOp: 'append' },
    reply,
    { type: 'job/settled' },
    { type: 'tool/result', surfaceOp: { op: 'replace', startSeq: 2, endSeq: 2 }, sourceEventSeqs: [2] },
    {
      type: 'user/message',
      data: { source: { kind: 'compact-checkpoint' }, content: '模型上下文摘要' },
      surfaceOp: { op: 'replace', startSeq: 5, endSeq: 3 },
      sourceEventSeqs: [[3, 5]],
    },
    { type: 'feedback/message-delete' },
    { type: 'opaque/extension', surfaceOp: 'opaque', ignorable: true },
  );
  const parsed = parseDeepSeekHarnessSession(file);
  assert.equal(parsed.parseHadBadLines, false);
  assert.deepEqual(parsed.messages.map((message) => message.content), ['请核实交接结果', '原文已核实']);
});

it('DSH v0 至 v4 区分各版本替换端点，模型副本不会重复进入归档', (t) => {
  const root = fixture(t);
  for (const version of [0, 1, 2, 3, 4]) {
    const file = path.join(root, version ? `session.v${version}.jsonl` : 'session.jsonl');
    const range = version < 3 ? { start: 0, end: 0 } : { startSeq: 0, endSeq: 0 };
    write(file, { ...header, version }, user, {
      ...user,
      surfaceOp: { op: 'replace', ...range },
      sourceEventSeqs: [0],
    }, reply);
    const parsed = parseDeepSeekHarnessSession(file);
    assert.equal(parsed.parseHadBadLines, false);
    assert.deepEqual(parsed.messages.map((message) => message.role), ['user', 'assistant']);
  }
});

it('DSH rewind 按自身会话归档，有来源会话的子代理仍跳过', (t) => {
  const file = path.join(fixture(t), 'session.v4.jsonl');
  const child = { ...header, id: 'child', parentSession: 'main', isSeeded: true };
  write(file, { ...child, origin: 'rewind' }, user, { type: 'session/end-seed' }, reply);
  assert.equal(parseDeepSeekHarnessSession(file).externalId, 'child');
  write(file, { ...child, origin: 'subagent' }, user, reply);
  assert.equal(parseDeepSeekHarnessSession(file), null);
});

it('DSH 未知版本、必需事件及无法核对的替换报告缺口，保留原档并可重试', (t) => {
  const root = fixture(t);
  const file = path.join(root, 'session.v4.jsonl');
  const store = new MemoDockStore(path.join(root, 'archive'));
  t.after(() => store.close());
  const sync = () => syncLocalAgents(store, { roots: { deepseekHarnessDir: root }, only: ['deepseek_harness'] });
  const health = () => store.getSourceHealth().find((row) => row.agent === 'deepseek_harness');
  write(file, header, user, reply);
  assert.equal(sync().totalSynced, 1);
  const id = store.search({ platform: 'deepseek_harness' }).items[0].id;
  const stamp = new Date('2025-01-01T00:00:00Z');
  for (const [meta, event] of [
    [{ ...header, version: 5 }, reply],
    [{ ...header, version: 3 }, reply],
    [header, { type: 'opaque/extension' }],
    [header, { ...user, surfaceOp: 'unsupported' }],
    [header, { ...user, surfaceOp: { op: 'replace', startSeq: 0, endSeq: 3 }, sourceEventSeqs: [0] }],
    [header, { ...user, surfaceOp: { op: 'replace', startSeq: 0, endSeq: 0 }, sourceEventSeqs: [] }],
  ]) {
    write(file, meta, user, event);
    fs.utimesSync(file, stamp, stamp);
    assert.equal(sync().totalSynced, 0);
    assert.equal(health().suspectedGaps, 1);
    assert.equal(store.getConversation(id).messages.at(-1).content, '原文已核实');
  }
  write(file, header, user, reply);
  fs.utimesSync(file, stamp, stamp);
  assert.equal(sync().totalSynced, 1);
  assert.equal(health().suspectedGaps, 0);
  fs.renameSync(file, path.join(root, 'session.v5.jsonl'));
  assert.equal(sync().totalSynced, 0);
  assert.equal(health().suspectedGaps, 1);
});
