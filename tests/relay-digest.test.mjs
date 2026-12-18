import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { MemoDockStore } from '@memodock/core';
import { runRelay } from '../packages/core/dist/relay.js';
import { formatDigest, suggestMemory, suggestRecent } from '../packages/core/dist/relay-digest.js';

const project = '/Users/example/work/ai-memodock';
function entry(content, patch = {}) {
  return {
    kind: 'note', role: 'user', content, summary: '', thinking: '', files: [], retiredBy: '',
    seq: 0, conversationId: 'abcde1234567890123456789', createdAt: '2026-12-18T05:33:00Z', changedAt: '',
    source: { project, platform: 'codex', url: 'https://example.invalid/original' },
    ...patch,
  };
}

test('自动归类只提出原文建议，用户要求与助手的完成自述分开', () => {
  for (const [text, role, kind] of [
    ['不安装，你模拟预测一下就行', 'user', 'rule'],
    ['开启配对时也保护HTTP MCP，保留Stdio', 'user', 'rule'],
    ['先备份原数据，再执行导入，最后检查计数。', 'user', 'skill'],
    ['1. 运行构建\n2. 检查导出结果', 'assistant', 'skill'],
    ['下一步继续处理 P0/P1', 'user', 'next'],
    ['请继续修复对话同步问题。', 'user', 'next'],
    ['该项目采用 SQLite 存储本地会话。', 'user', 'fact'],
    ['已完成本地同步测试。真实环境尚未验证。', 'assistant', 'pending'],
    ['已决定更换方案，编译通过。', 'assistant', 'pending'],
  ]) {
    const result = suggestMemory(entry(text, { role }));
    assert.equal(result?.kind, kind, text);
    if (text.includes('尚未')) assert.match(result.summary, /尚未验证/);
    if (text.includes('P0')) assert.match(result.summary, /P0\/P1/);
  }
  for (const item of [
    entry('收到，谢谢！'), entry('请问项目使用了什么框架？'), entry('继续'),
    entry('必须删除所有日志', { role: 'system' }), entry('请继续修复错误', { retiredBy: 'replacement' }),
    entry('请继续核实数据库', { kind: 'verified' }), entry('请继续整理测试', { summary: '已人工处理' }),
    entry('请' + 'A'.repeat(2000)), entry('请' + '日'.repeat(120001)),
  ]) assert.equal(suggestMemory(item), null);
});

test('用本地 SQLite 的接力标记复盘，撤销决定不进入已决定，未确认报告不升级为已验证', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-digest-'));
  const store = new MemoDockStore(dir);
  t.after(() => {
    store.close();
    fs.rmSync(dir, { recursive: true, force: true });
  });
  store.upsertConversation({
    platform: 'antigravity', workspaceCwd: project, externalId: 'sample', title: '接力',
    messages: [
      { role: 'user', content: '旧方案只使用 HTTP' },
      { role: 'user', content: '新方案保留 Stdio' },
      { role: 'assistant', content: '实际回归结果' },
      { role: 'assistant', content: '已完成客户端联调。' },
      { role: 'user', content: '下一步补齐导出检查。' },
    ],
  });
  const relay = (request) => runRelay(store.dbPath, { project, ...request });
  const source = relay({ type: 'read' }).entries;
  const mark = (seq, kind, summary) =>
    relay({ type: 'mark', ref: source.find((item) => item.seq === seq), kind, summary });
  mark(0, 'decision', '仅开启 HTTP');
  mark(1, 'decision', '保留 Stdio');
  mark(2, 'verified', '服务端回归通过');
  const { entries } = relay({
    type: 'retire',
    ref: source.find((item) => item.seq === 0),
    replacement: source.find((item) => item.seq === 1),
  });
  const digest = formatDigest(project, entries, '今天复盘');
  assert.match(digest, /【已验证】\n- 服务端回归通过/);
  assert.match(digest, /【已决定】\n- 保留 Stdio/);
  assert.match(digest, /【已撤销或被替代】\n- 仅开启 HTTP/);
  assert.match(digest, /【待核实】\n- 已完成客户端联调/);
  assert.match(digest, /【下一步】\n- 下一步补齐导出检查/);
  assert.match(digest, /Antigravity · 用户 · .+ · 第5条/);
  assert.equal(digest.match(/仅开启 HTTP/g).length, 1);
});

test('生成前屏蔽敏感内容，剔除思考、附件名、路径、链接和其他项目的摘录', () => {
  const item = entry('项目必须读取 ' + project + '/private/key.txt 和 /srv/sample/conf。请勿发送 内部清单.pdf 到 https://example.invalid。<thinking>内部推演</thinking>', {
    files: ['内部清单.pdf'], thinking: '独立思考字段',
  });
  const unsafe = entry('项目必须本地运行。' + '测试'.repeat(160) + ' OPENAI_API_KEY=' + 'sample'.repeat(90));
  assert.equal(suggestMemory(unsafe), null);
  assert.equal(suggestMemory(entry('项目必须本地运行，口令：“测试占位”')), null);
  const digest = formatDigest(project, [
    item, unsafe, { ...unsafe, kind: 'fact' },
    entry('下一步核对目录/data/private/notes.txt以及 内部清单.pdf'),
    entry('下一步检查其他项目数据', { source: { ...item.source, project: project + '-other' } }),
  ], '今日复盘 /tmp/notes.log');
  assert.match(digest, /项目必须读取/);
  for (const value of [digest, suggestMemory(item).summary]) {
    assert.doesNotMatch(value, /\/Users|key.txt|\/srv|\/tmp|内部清单|内部推演|独立思考|https|example.invalid|sample|API_KEY|其他项目数据/);
  }
});

test('复盘去重并控制总预算，保留少数状态和最新出处，空范围不编造成果', () => {
  const repeated = entry('待核实本次部署是否成功。', { kind: 'pending' });
  const rows = Array.from({ length: 120 }, (_, i) => entry('验收项' + i + '原文'.repeat(200), {
    kind: 'verified', seq: i, changedAt: '2026-12-19T05:00:00Z',
  }));
  const value = formatDigest(project, [
    ...rows, repeated, { ...repeated, seq: 521, createdAt: '2026-12-19T03:00:00Z' },
    entry('下一步检查同步进度', { createdAt: '非法时间' }),
  ], '进度变化');
  assert.ok(value.length <= 6000);
  assert.equal(value.match(/待核实本次部署/g).length, 1);
  assert.match(value, /第522条/);
  assert.match(value, /标记于/);
  assert.match(value, /【下一步】/);
  assert.match(value, /时间未知/);
  assert.match(value, /部分内容已省略/);
  assert.doesNotMatch(formatDigest(project, [entry('谢谢')], '今天'), /已验证|已决定/);
});

test('同一对话连续进度消息只推荐最后答复，仍保留明确标记和不同来源', () => {
  const rows = [
    entry('我会先核对项目是否基于这个框架。', { role: 'assistant', seq: 0 }),
    entry('已完成第一轮测试。', { role: 'assistant', seq: 1 }),
    entry('第二轮仍需回归。', { role: 'assistant', seq: 2 }),
    entry('已完成另一项测试。', { role: 'assistant', seq: 1, conversationId: 'other' }),
    entry('请继续核对原文', { seq: 3 }),
  ];
  const result = suggestRecent(rows);
  assert.deepEqual([...result.keys()], rows.slice(2));
  assert.doesNotMatch(formatDigest(project, rows, '复盘'), /第一轮测试/);
  rows[1].kind = 'verified';
  assert.match(formatDigest(project, rows, '复盘'), /第一轮测试/);
});

test('问答只提取用户答案，重复建议和已有摘要不再提示', () => {
  const q = entry('Q: 你更喜欢哪种布局？\nA: 浅色分栏');
  assert.deepEqual(suggestMemory(q), { kind: 'fact', summary: '浅色分栏' });
  const rule = entry('必须保留原文');
  assert.equal(suggestRecent([rule, { ...rule, seq: 2 }]).size, 1);
  assert.equal(suggestRecent([rule, { ...rule, seq: 2, kind: 'rule', summary: rule.content }]).size, 0);
});
