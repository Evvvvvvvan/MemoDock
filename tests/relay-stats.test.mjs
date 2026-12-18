import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { it } from 'node:test';
import { MemoDockStore } from '@memodock/core';
import { runRelay } from '../packages/core/dist/relay.js';

it('项目概览按完整归属汇总七个本地自然日，分页与正文搜索不改变统计范围', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-relay-stats-'));
  const store = new MemoDockStore(root);
  t.after(() => {
    store.close();
    fs.rmSync(root, { recursive: true, force: true });
  });
  const project = path.join(root, 'project');
  const message = (daysAgo, role = 'user') => {
    const time = new Date();
    time.setDate(time.getDate() - daysAgo);
    time.setHours(0, 30, 0, 0);
    return { role, content: '项目消息', createdAt: time.toISOString() };
  };
  const add = (platform, workspaceCwd, messages) => store.upsertConversation({
    externalId: platform, platform, workspaceCwd, title: '同名项目', messages,
  }).id;
  const current = add('codex', project, [
    ...Array.from({ length: 91 }, () => message(0)),
    message(0, 'system'), message(6, 'assistant'), message(7),
  ]);
  add('claude_code', project + '-other', [message(0)]);
  const loose = add('antigravity', '', [message(1)]);
  const relay = (action) => runRelay(store.dbPath, { type: 'read', project, ...action });
  const first = relay({ limit: 5 });
  assert.equal(first.entries.length, 5);
  assert.equal(first.hasMore, true);
  assert.deepEqual(first.stats.sources.map((s) => s.platform), ['codex']);
  assert.deepEqual(first.stats.days.map((d) => d.messages), [1, 0, 0, 0, 0, 0, 91]);
  relay({ type: 'attach', conversationId: loose });
  const filtered = relay({ conversationIdFilter: current, query: '无此内容', limit: 1 });
  assert.equal(filtered.entries.length, 0);
  assert.deepEqual(filtered.stats.sources.map((s) => s.platform), ['antigravity', 'codex']);
  assert.deepEqual(filtered.stats.days.map((d) => d.messages), [1, 0, 0, 0, 0, 1, 91]);
  const detached = relay({ type: 'detach', conversationId: loose });
  assert.deepEqual(detached.stats, first.stats);
  const empty = relay({ project: path.join(root, 'absent') });
  assert.deepEqual(empty.stats.sources, []);
  assert.deepEqual(empty.stats.days.map((d) => d.messages), Array(7).fill(0));
});
