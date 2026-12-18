import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { MemoDockStore, runRecall } from '@memodock/core';
import { evidenceLabel, resolveEvidence } from '../packages/desktop/src/evidence.ts';

test('召回结果和审计能定位同一段原文，缺失或重新同步后不误指', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-evidence-'));
  const store = new MemoDockStore(dir);
  t.after(() => {
    store.close();
    fs.rmSync(dir, { recursive: true, force: true });
  });
  const { id } = store.upsertConversation({
    platform: 'antigravity',
    externalId: 'relay-source',
    title: '接力记录',
    messages: Array.from({ length: 100 }, (_, index) => ({
      role: index % 2 ? 'assistant' : 'user',
      content: index === 80 ? '请继续处理 memodockhandover' : `进度 ${index}`,
    })),
  });
  const capturedAt = new Date().toISOString();
  const [region] = runRecall(store, { query: 'memodockhandover' }).regions;
  const [activity] = store.listRecallActivity(1);
  const current = store.getConversation(id);
  const result = { ...region, origin: 'mcp', capturedAt };
  const audit = { ...activity.evidence[0], origin: 'mcp', capturedAt: activity.createdAt };
  const { seqStart, seqEnd } = region;
  assert.ok(seqStart > 0 && seqStart <= 80 && seqEnd >= 80);
  const expected = { firstId: current.messages[seqStart].id, seqStart, seqEnd };
  assert.deepEqual(resolveEvidence(current, result), expected);
  assert.deepEqual(resolveEvidence(current, audit), expected);
  assert.equal(resolveEvidence(current, { ...audit, seqEnd: undefined }), null);
  assert.equal(resolveEvidence(current, { ...audit, seqEnd: 100 }), null);
  assert.equal(resolveEvidence({ ...current, messages: current.messages.filter((m) => m.seq !== 80) }, audit), null);
  const syncedAt = new Date(Date.parse(activity.createdAt) + 1).toISOString();
  assert.equal(resolveEvidence({ ...current, syncedAt }, audit), null);
  assert.equal(resolveEvidence({ ...current, updatedAt: syncedAt }, result), null);
});

test('接力引用从第 1 条开始展示，序号和消息 ID 复用时必须核对正文', () => {
  const message = { id: 'same-id', seq: 0, content: '交给 Codex 继续' };
  const conversation = { id: 'source', messages: [message] };
  const target = {
    origin: 'relay',
    conversationId: conversation.id,
    seqStart: 0,
    messageId: message.id,
    content: message.content,
  };
  assert.deepEqual(resolveEvidence(conversation, target), { firstId: message.id, seqStart: 0, seqEnd: 0 });
  assert.equal(evidenceLabel(0, 0), '第 1 条');
  assert.equal(evidenceLabel(0, 3), '第 1–4 条');
  assert.equal(resolveEvidence(conversation, { ...target, conversationId: 'other' }), null);
  assert.equal(resolveEvidence(conversation, { ...target, seqStart: 1 }), null);
  assert.equal(resolveEvidence(conversation, { ...target, messageId: 'deleted' }), null);
  assert.equal(resolveEvidence(conversation, { ...target, content: '原文已变更' }), null);
});
