import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { DatabaseSync } from 'node:sqlite';
import os from 'node:os';
import path from 'node:path';
import { exportConversationsZip, importBufferIntoStore, MemoDockStore } from '@memodock/core';
import { runRelay, proposeProjectMemory, readProjectMemory } from '../packages/core/dist/relay.js';
import { rankMemory } from '../packages/core/dist/memory-search.js';
import { composeRelay, privacyDefault, recentContext, scrub } from '../packages/core/dist/relay-format.js';

function setup(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-project-'));
  const store = new MemoDockStore(root);
  t.after(() => {
    store.close();
    fs.rmSync(root, { recursive: true, force: true });
  });
  const project = path.join(root, 'a', 'same');
  const other = path.join(root, 'b', 'same');
  const write = (platform, workspaceCwd, contents) => store.upsertConversation({
    platform, workspaceCwd, externalId: platform, title: '接力资料', tags: ['交接标签'],
    messages: contents.map((content, seq) => ({
      role: seq % 2 ? 'assistant' : 'user', content, createdAt: new Date(seq * 1000).toISOString(),
    })),
  }).id;
  const load = (action = {}) => runRelay(store.dbPath, { type: 'read', project, ...action });
  const memory = (query) => readProjectMemory(store.dbPath, { project, query }).memories;
  const propose = (entry, summary) => proposeProjectMemory(store.dbPath, {
    project, conversationId: entry.conversationId, seq: entry.seq, kind: 'fact', summary,
  }).id;
  return { store, project, other, write, load, memory, propose };
}

test('Gemini活动重排保留已确认的决定，同一时间同前缀的不同提问不互相覆盖', (t) => {
  const { store, load, memory } = setup(t);
  const time = '2026-08-15T04:34:27.000Z';
  const prefix = 'a'.repeat(23);
  const west = prefix + '📁west';
  const east = prefix + '📁east';
  const entry = (prompt, text) => ({ header: 'Gemini Apps', title: 'Prompted ' + prompt, time, safeHtmlItem: [{ html: text }] });
  const { id } = store.upsertConversation({
    externalId: 'gemini-takeout-' + time + '-' + prefix, platform: 'gemini', title: 'west',
    messages: [
      { externalId: 'u-7', role: 'user', content: west, createdAt: time },
      { externalId: 'a-7', role: 'assistant', content: 'west answer', createdAt: time },
    ],
  });
  const read = rows => importBufferIntoStore(store, Buffer.from(JSON.stringify(rows)), 'activity.json');
  load({ type: 'attach', conversationId: id });
  for (const ref of load().entries) load({ type: 'mark', ref, kind: 'decision', summary: ref.content });
  const rows = [entry(east, 'east answer'), entry(west, 'west answer')];
  assert.equal(read(rows).imported, 1);
  assert.equal(read(rows.reverse()).updated, 2);
  assert.equal(memory().length, 2);
  assert.equal(store.getConversation(id).messages[0].content, west);
  assert.equal(read([entry(west, 'changed answer')]).updated, 1);
  assert.equal(memory().length, 1);
  assert.equal(read([entry('', 'only alpha'), entry('', 'only beta')]).imported, 2);
  assert.equal(store.getStats().totalConversations, 4);
});

test('网页控件重新编号或切换成真实消息编号时，历史、原件和标记跟随同一条原话', (t) => {
  const { store, load, memory, project } = setup(t);
  const window = (start, end, stable) => Array.from({ length: end - start }, (_, j) => ({
    role: (start + j) % 2 ? 'assistant' : 'user', content: '原文' + (start + j),
    externalId: stable ? 'id-' + (start + j) : 'conversation-turn-' + j,
  }));
  const save = messages => store.getConversation(store.upsertConversation({
    platform: 'chatgpt', sourceKind: 'web_dom', externalId: 'web', workspaceCwd: project, title: '网页', messages,
  }).id);
  const messages = window(0, 8, false);
  for (const i of [0, 4]) messages[i].attachments = [{ filename: i + '.txt', dataUrl: 'data:text/plain;base64,YWJj' }];
  const saved = save(messages);
  const ref = load().entries.find(e => e.seq === 4);
  load({ type: 'mark', ref, kind: 'decision', summary: '原件' });
  for (const stable of [false, true, false]) {
    const updated = save(window(4, 10, stable));
    assert.equal(updated.messages.length, 10);
    assert.equal(updated.attachmentCount, 2);
    assert.equal(updated.messages[4].id, saved.messages[4].id);
    assert.equal(fs.readFileSync(updated.messages[4].attachments[0].localPath, 'utf8'), 'abc');
    assert.equal(memory().length, 1);
  }
  assert.equal(store.getConversation(saved.id).messages[4].externalId, 'id-4');
});

test('不同问题的相同回复不能复用旧原件、思考和已确认标记', (t) => {
  const { store, load, memory, project } = setup(t);
  const template = '我没有找到足够的信息，请补充具体情况后再试一次。';
  for (const [i, externalId] of ['response-assistant', 'conversation-turn-1', undefined, '1', undefined, undefined].entries()) {
    const sync = (question, first) => store.getConversation(store.upsertConversation({
      platform: 'chatgpt', sourceKind: 'web_dom', externalId: 'pair-' + i, workspaceCwd: project, title: '对照',
      messages: [i < 4 ? { role: 'user', content: question } : {
        role: 'user', content: '[图片附件]', attachments: [{
          filename: 'image.png', ...(i === 4 ? { sourceUrl: 'https://example.invalid/' + question } : { dataUrl: 'data:image/png,' + question }),
        }],
      }, {
        role: 'assistant', content: i < 2 ? 'OK' : template,
        externalId: i === 3 && !first ? '3' : externalId,
        ...(first && i !== 3 ? { attachments: [{ filename: 'A.txt' }] } : {}),
        ...(first && i === 0 ? { thinking: '仅限A' } : {}),
      }],
    }).id);
    const old = sync('A', true);
    const ref = load().entries.find(e => e.conversationId === old.id && e.seq === 1);
    load({ type: 'mark', ref, kind: 'decision', summary: '适用A' });
    assert.equal(memory().length, 1);
    if (i >= 4) {
      assert.equal(sync('A', false).messages[1].attachments.length, 1);
      assert.equal(memory().length, 1);
    }
    for (const question of ['B', 'C']) {
      const updated = sync(question, false);
      if (i >= 4) assert.equal(updated.messages[0].attachments.length, 1);
      const answer = updated.messages[1];
      assert.equal(answer.attachments.length, 0);
      assert.equal(answer.thinking, '');
      assert.notEqual(answer.id, old.messages[1].id);
      assert.equal(memory().length, 0);
    }
  }
});

test('不同问题的相同回复在换图后失效，重排或分批加载仍保留原件和决定', (t) => {
  const { store, load, memory, project } = setup(t);
  for (const [i, content] of ['[图片附件]', '核对图片', '核对图片'].entries()) {
    const save = (keys, first = false, start = 0) => store.getConversation(store.upsertConversation({
      platform: 'chatgpt', sourceKind: 'web_dom', externalId: 'images-' + i, workspaceCwd: project, title: '资料',
      messages: [
        { role: 'user', content: '早期提问' }, { role: 'assistant', content: '早期决定' },
        { role: 'user', content, externalId: i === 2 ? 'photo' : undefined, attachments: [...keys].map((key, j) => ({
          filename: 'image-' + j + '.png',
          ...(i === 1 ? { sourceUrl: 'https://example.invalid/' + key } : { dataUrl: 'data:image/png,' + key }),
          ...(i === 2 ? { sourceUrl: 'https://example.invalid/preview/' + j } : {}),
        })) },
        { role: 'assistant', content: 'OK', ...(first ? { thinking: '依据A', attachments: [{ filename: 'A.txt' }] } : {}) },
        { role: 'user', content: '后续提问' }, { role: 'assistant', content: '后续决定' },
      ].slice(start),
    }).id);
    const old = save('AS', true);
    const refs = load().entries.filter(e => e.conversationId === old.id && e.role === 'assistant');
    for (const ref of refs) load({ type: 'mark', ref, kind: 'decision', summary: ref.content });
    const decisions = () => memory().filter(m => m.conversationId === old.id).map(m => m.summary).sort();
    for (const keys of ['SA', 'S']) {
      const [question, answer] = save(keys).messages.slice(2);
      assert.equal(question.attachments.length, 2);
      assert.equal(answer.id, old.messages[3].id);
      assert.equal(decisions().length, 3);
    }
    const updated = save('SB', false, 2);
    assert.equal(updated.messages.length, 6);
    const [question, answer] = updated.messages.slice(2);
    assert.equal(question.attachments.length, 2);
    assert.notEqual(answer.id, old.messages[3].id);
    assert.equal(answer.thinking, '');
    assert.equal(answer.attachments.length, 0);
    assert.deepEqual(decisions(), ['后续决定', '早期决定']);
  }
});

test('网页局部加载时已确认的原话仍可检索', (t) => {
  const { store, load, memory } = setup(t);
  const messages = ['问题一', '回答一', '问题二', '回答二'].map((content, i) => ({
    role: i % 2 ? 'assistant' : 'user', content,
  }));
  const sync = visible => store.upsertConversation({
    platform: 'gemini', externalId: 'thread', sourceKind: 'web_dom', title: '会话', messages: visible,
  });
  load({ type: 'attach', conversationId: sync(messages).id });
  const refs = load().entries;
  for (const ref of refs) load({ type: 'mark', ref, kind: 'decision', summary: ref.content });
  for (const visible of [messages.slice(2), messages.slice(0, 2), messages]) {
    sync(visible);
    assert.equal(load().invalid, 0);
    assert.equal(memory().length, 4);
  }
});

test('网页局部加载时向前补齐两次，标记、进度和待审核记忆仍指向原话', (t) => {
  const { store, load, memory, propose } = setup(t);
  const turns = ['问题一', '回答一', '问题二', '回答二', '原决定', '新决定', '补充', '依据'].map((content, i) => ({
    role: i % 2 ? 'assistant' : 'user', content,
  }));
  const sync = messages => store.upsertConversation({
    platform: 'gemini', sourceKind: 'web_dom', externalId: 'scroll-up', title: '项目讨论', messages,
  });
  const original = turns.slice(4);
  original[2] = { ...original[2], thinking: '补充的依据', attachments: [{ filename: 'proof.txt' }] };
  const id = sync(original).id;
  const board = load({ type: 'attach', conversationId: id });
  const [first, next, pending] = [...board.entries].sort((a, b) => a.seq - b.seq);
  for (const ref of [first, next]) load({ type: 'mark', ref, kind: 'decision', summary: ref.content });
  load({ type: 'retire', ref: first, replacement: next });
  load({ type: 'save', refs: [next], goal: '保留进度' });
  const candidate = propose(pending, '待核实');
  const numbered = turns.map((m, i) => ({ ...m, externalId: 'turn-' + i }));
  for (const visible of [numbered.slice(2, 6), turns.slice(0, 4), numbered, turns]) {
    sync(visible);
    const current = load();
    assert.equal(current.invalid, 0);
    assert.equal(current.saved.length, 1);
    assert.equal(current.entries.some((e) => e.fresh), false);
    assert.deepEqual(memory().map((m) => m.summary), ['新决定']);
    assert.equal(propose(current.entries.find((e) => e.content === '补充'), '待核实'), candidate);
  }
  assert.deepEqual(store.getConversation(id).messages.map((m) => m.externalId), numbered.map((m) => m.externalId));
  load({ type: 'review', ids: [candidate], approve: true });
  assert.deepEqual(memory().map((m) => m.seq).sort(), [5, 6]);
  sync(turns.map((m, i) => i === 5 ? { ...m, content: '真正改写的决定' } : m));
  assert.deepEqual(memory().map((m) => m.seq), [6]);
  const tail = store.getConversation(id).messages[6];
  assert.equal(tail.id, pending.id);
  assert.equal(tail.thinking, original[2].thinking);
  assert.equal(tail.attachments[0].filename, 'proof.txt');
});

test('恢复快照再导入完整ZIP时保留已确认决定，实际改写的原话仍会失效', (t) => {
  const { store, project, load, memory } = setup(t);
  const { id } = store.upsertConversation({
    platform: 'codex', externalId: 'sample', workspaceCwd: project, title: '报表',
    messages: [{ role: 'user', content: '按地区展示' }],
  });
  const [ref] = load().entries;
  load({ type: 'mark', ref, kind: 'decision', summary: '按地区展示' });
  load({ type: 'save', refs: [ref], goal: '完成报表' });
  const backup = store.createSnapshotBackup();
  const zip = Buffer.from(exportConversationsZip(store.getAllConversations()));
  store.restoreBackup(path.basename(backup.path));
  for (let i = 0; i < 2; i++) {
    assert.equal(importBufferIntoStore(store, zip, 'data.zip').updated, 1);
    const board = load();
    assert.equal(board.invalid, 0);
    assert.equal(board.saved[0].stamp, ref.stamp);
    assert.equal(board.entries[0].stamp, ref.stamp);
    assert.deepEqual(memory().map(m => m.summary), ['按地区展示']);
  }
  const chat = store.getConversation(id);
  chat.messages[0].content = '按来源展示';
  const edited = Buffer.from(exportConversationsZip([chat]));
  assert.equal(importBufferIntoStore(store, edited, 'edit.zip').updated, 1);
  assert.equal(memory().length, 0);
  assert.equal(load().invalid, 1);
});

test('关联目录按同一项目检索和审核，移出后标记仍属于原目录', (t) => {
  const { store, project, other, write, load, memory, propose } = setup(t);
  write('codex', project, ['前端使用地图']);
  const id = write('antigravity', other, ['后端使用本地索引']);
  const db = new DatabaseSync(store.dbPath);
  try {
    assert.equal(load().conversations.length, 1);
    db.prepare('INSERT INTO project_folders(folder,project) VALUES(?,?)').run(other, project);
    const both = load({ project: other });
    assert.equal(both.project, project);
    assert.equal(both.conversations.length, 2);
    const row = both.entries.find(entry => entry.conversationId === id);
    const proposal = propose(row, '使用本地索引');
    load({ type: 'review', ids: [proposal], approve: true });
    assert.equal(memory().length, 1);
    assert.equal(readProjectMemory(store.dbPath, { project: other }).memories.length, 1);
    db.prepare('DELETE FROM project_folders WHERE folder=?').run(other);
    assert.equal(load().conversations.length, 1);
    assert.equal(memory().length, 0);
    assert.equal(readProjectMemory(store.dbPath, { project: other }).memories[0].summary, '使用本地索引');
    assert.throws(() => propose(row, '已解除关联'), /当前项目没有可引用/);
  } finally {
    db.close();
  }
});

test('同名项目隔离、手动关联、保存和恢复原文位置，晚到的历史可增量接手', (t) => {
  const { store, project, other, write, load } = setup(t);
  write('antigravity', project + '/', Array.from({ length: 102 }, (_, i) => `原文${i}`));
  write('codex', other, ['不属于本项目']);
  const loose = write('chatgpt', '', ['网页讨论']);
  const first = load({ query: '文0' }).entries[0];
  for (const query of ['交接标签', '接力资料', 'Antigravity']) assert.equal(load({ query, limit: 3 }).entries.length, 3);
  const saved = load({ type: 'save', refs: [first], goal: '继续' });
  assert(saved.entries.some((m) => m.stamp === first.stamp));
  assert(!saved.entries.some((m) => m.fresh));
  const backup = store.createSnapshotBackup();
  const attached = load({ type: 'attach', conversationId: loose });
  assert.equal(attached.conversations.length, 2);
  assert.equal(attached.entries.find((m) => m.conversationId === loose)?.fresh ?? load({ conversationIdFilter: loose }).entries[0].fresh, 1);
  assert.throws(() => load({ type: 'attach', conversationId: loose, project: other }));
  assert.throws(() => load({ type: 'save', refs: [first], goal: '混入', project: other }));
  assert.equal(load({ project: other }).snapshots.length, 0);
  assert.equal(load({ type: 'detach', conversationId: loose }).conversations.length, 1);
  load({ type: 'save', refs: [first], goal: '之后' });
  assert(store.restoreBackup(path.basename(backup.path)).ok);
  const restored = load();
  assert.equal(restored.snapshots.length, 1);
  assert.equal(restored.saved[0].stamp, first.stamp);
  assert.equal(restored.snapshots[0].goal, '继续');
});

test('旧决定可显式替代并恢复，改写原文不能沿用批准状态或旧进度', (t) => {
  const { project, write, load, memory } = setup(t);
  write('chatgpt', project, ['旧方案', '新方案']);
  const [next, old] = load().entries;
  for (const ref of [old, next]) load({ type: 'mark', kind: 'decision', ref, summary: ref.content });
  const retired = load({ type: 'retire', ref: old, replacement: next });
  assert.equal(retired.entries.find((e) => e.id === old.id).retiredBy, next.stamp);
  assert.deepEqual(memory().map((m) => m.summary), ['新方案']);
  assert.throws(() => load({ type: 'save', refs: [next, old], goal: '错误快照' }));
  assert.equal(load().snapshots.length, 0);
  assert.throws(() => load({ type: 'retire', ref: next, replacement: old }));
  load({ type: 'retire', ref: old });
  assert.equal(memory().length, 2);
  write('chatgpt', project, ['旧方案已改写', '新方案']);
  assert.equal(memory().length, 1);
  assert.throws(() => load({ type: 'mark', ref: old, kind: 'verified', summary: '错误声明' }));
  assert.equal(load().invalid, 1);
});

test('候选重试去重，批量确认保持原子性，用户可以编辑、忽略、忘记摘要', (t) => {
  const { project, write, load, memory, propose } = setup(t);
  write('antigravity', project, ['本地接力', '构建完成']);
  const [a, b] = load().entries;
  const first = propose(a, '开发进展');
  assert.equal(first, propose(a, '开发进展'));
  const duplicate = propose(a, '另一条建议');
  const other = propose(b, 'OPENAI_API_KEY=examplevalue');
  assert.equal(load().proposals.length, 3);
  assert(!load().proposals.some((p) => p.summary.includes('examplevalue')));
  assert.throws(() => load({ type: 'review', ids: [first, duplicate], approve: true }));
  assert.equal(memory().length, 0);
  assert.equal(load().proposals.length, 3);
  load({ type: 'review', ids: [duplicate], approve: false });
  load({ type: 'review', ids: [first], approve: true, summary: '第二轮回归待确认' });
  load({ type: 'review', ids: [other], approve: true });
  assert.equal(memory('回归')[0].seq, a.seq);
  assert.equal(memory('无关').length, 0);
  assert(!JSON.stringify(memory()).includes('examplevalue'));
  load({ type: 'mark', kind: 'fact', ref: a, summary: '' });
  assert.equal(memory('回归').length, 0);
});

test('交接检查覆盖选中内容、目标与手写稿，目录和链接独立，禁止旧决定误带', (t) => {
  const { project, write, load } = setup(t);
  write('codex', project, [`交接 ${project}/src/private.ts https://example.org/query 报告.pdf OPENAI_API_KEY=examplevalue`]);
  const entry = { ...load().entries[0], files: ['报告.pdf'], thinking: '不应保留', source: { ...load().entries[0].source, url: 'https://example.org/task' } };
  const selected = [entry, { ...entry, retiredBy: 'new', content: '过时决定' }];
  assert.equal(recentContext(selected).length, 1);
  const blocked = /examplevalue|private\.ts|报告\.pdf|example\.org|不应保留|过时决定|foo123|Users/;
  for (const draft of [undefined, `${entry.content} password=foo123 /Users/example/src`]) {
    const { value } = composeRelay(project, 'password=foo123 /Users/example/src', selected, privacyDefault, draft);
    assert.doesNotMatch(value, blocked);
  }
  const visible = composeRelay(project, '', selected, { ...privacyDefault, links: true, thinking: true }).value;
  assert.match(visible, /https:\/\/example.org\/query/);
  assert.match(visible, /不应保留/);
  assert.doesNotMatch(visible, /private\.ts|examplevalue/);
  assert.doesNotMatch(scrub('C:\\test\\folder\\private.txt', privacyDefault, project, []).value, /private/);
});

test('跨工具初稿保留更早的来源，分页和同名目录不混入项目接力', (t) => {
  const { project, other, write, load, memory } = setup(t);
  write('antigravity', project, ['请核对配对', '桌面端仍在联调']);
  write('deepseek_harness', project, ['核对文档', '接口对照']);
  write('codex', project, Array.from({ length: 100 }, (_, i) => `Codex消息${i}`));
  write('claude_code', other, ['无关的文字']);
  const relay = load({ includeRecent: true });
  assert.equal(relay.hasMore, true);
  const selected = recentContext(relay.entries);
  assert.equal(selected.length, 6);
  const outside = load({ project: other }).entries[0];
  const draft = composeRelay(project, '', [...selected, outside], privacyDefault);
  assert.equal(draft.value, draft.lines.join('\n'));
  assert.equal(draft.origins.size, selected.length);
  assert.doesNotMatch(draft.value, /无关的文字/);
  const ag = selected.find((m) => m.source.platform === 'antigravity');
  load({ type: 'mark', ref: ag, summary: '继续核对双主题', kind: 'pending' });
  assert.equal(memory('Antigravity')[0].conversationId, ag.conversationId);
  assert.equal(memory('待验证')[0].summary, '继续核对双主题');
  assert.equal(memory('Claude Code').length, 0);
});

test('一次核对去重后的用户要求，冲突或助手转述时整批回滚', (t) => {
  const { project, write, load, memory, propose } = setup(t);
  write('codex', project, ['Q: 是否必须启用同步？\nA: 必须离线使用', '必须同步', '仅限本机处理']);
  const [local, assistant, offline] = load().entries;
  const rules = [{ ...offline, summary: '必须离线使用' }, { ...local, summary: local.content }];
  const approve = (rules) => load({ type: 'confirmRules', rules });
  assert.throws(() => approve([rules[0], { ...assistant, summary: assistant.content }]));
  assert.throws(() => approve([rules[0], { ...rules[1], summary: '篡改摘要' }]));
  const id = propose(local, '第三方建议');
  assert.throws(() => approve(rules));
  assert.equal(memory().length, 0);
  load({ type: 'review', ids: [id], approve: false });
  approve(rules);
  assert.deepEqual(memory('offline').map((m) => m.summary), ['必须离线使用']);
  assert.equal(memory('同步').length, 0);
  assert.equal(memory().length, 2);
  assert.throws(() => approve(rules));
});

test('记忆检索按精确短语和跨语言词排序，保留来源过滤与无关词空结果', (t) => {
  const { project, write, load, memory } = setup(t);
  write('codex', project, ['只读数据库备份', '只读运行', '先备份再导出']);
  for (const ref of load().entries) load({ type: 'mark', ref, kind: 'fact', summary: ref.content });
  assert.equal(memory('backup 数据库')[0].seq, 0);
  assert.equal(memory('只读数据库')[0].seq, 0);
  assert.equal(memory('Ｃｏｄｅｘ').length, 3);
  assert.equal(memory('xxxxxxxx').length, 0);
});

test('别名检索独立分页，近200条无关消息不会挤掉较早命中', (t) => {
  const { project, write, load } = setup(t);
  write('codex', project, [
    ...Array.from({ length: 81 }, (_, i) => `备份${i}`),
    ...Array.from({ length: 200 }, (_, i) => `其他消息${i}`),
  ]);
  const first = load({ query: 'backup' });
  assert.equal(first.entries.length, 80);
  assert.equal(first.hasMore, true);
  const all = load({ query: 'backup', limit: 160 });
  assert.equal(all.hasMore, false);
  assert.equal(all.entries.at(-1).content, '备份0');
});

test('候选占满时重试幂等，解绑后的候选不占当前项目额度', (t) => {
  const { write, project, load, propose } = setup(t);
  write('codex', project, ['本项目原文']);
  const ref = load().entries[0];
  const conversationId = write('chatgpt', '', ['网页原文']);
  const web = load({ type: 'attach', conversationId }).entries.find((m) => m.conversationId === conversationId);
  const ids = Array.from({ length: 100 }, (_, i) => propose(web, `候选${i}`));
  assert.equal(propose(web, '候选0'), ids[0]);
  assert.throws(() => propose(ref, '项目事实'));
  assert.equal(load({ type: 'detach', conversationId }).proposals.length, 0);
  assert.equal(propose(ref, '项目事实'), load().proposals[0].id);
});

test('语义证据与词面互补，不用弱匹配补足结果', () => {
  const docs = [{ text: '数据保存在本地' }, { text: '页面使用紧凑列表' }];
  assert.deepEqual(rankMemory(docs, '断网可用吗', [0.65, 0.2]), [docs[0]]);
  assert.deepEqual(rankMemory(docs, 'Python列表推导式', [0.21, 0.29]), []);
  assert.deepEqual(rankMemory(docs, '列表', [0.22, 0.28]), [docs[1]]);
});

test('断开模型后技术文档中的通用单词不应盖过已确认的跨语言偏好', () => {
  const preference = { text: '默认使用深色主题', confirmed: true };
  const docs = [...Array.from({ length: 8 }, () => ({ text: 'server mode' })), preference];
  assert.equal(rankMemory(docs, 'dark mode')[0], preference);
});

test('工具名和中文别称在筛选候选时就能找到来源，并优先最后一条答复', (t) => {
  const { write, load, project } = setup(t);
  const id = write('antigravity', project, ['开始', '已完成接口', '继续', '正在核对打包结果']);
  const other = write('codex', project, ['反重力的进展', '我来检查']);
  const query = '反重力的进展';
  const rows = load({ query }).entries.map((m) => ({
    text: m.content, seq: m.seq, role: m.role, conversation: m.conversationId,
    source: m.conversationId === id ? 'Antigravity' : 'Codex',
  }));
  const top = rankMemory(rows, query)[0];
  assert.equal(top.conversation, id);
  assert.equal(top.seq, 3);
  assert.ok(load({ query, conversationIdFilter: other }).entries.every((m) => m.conversationId === other));
});

test('数量须有就近的主题证据，保留原文短语和缩写，避免跨协议串查', () => {
  const rows = [{ text: '上传队列最长阻塞15毫秒' }, { text: '图片缓存命中耗时2ms' }];
  assert.deepEqual(rankMemory(rows, '图片缓存命中耗时多少毫秒？', [0.71, 0.62]), [rows[1]]);
  assert.deepEqual(rankMemory(rows, '图片缓存占用多少MB？', [0.8, 0.58]), []);
  assert.deepEqual(rankMemory([{ text: '发布记录在哪里，数据库已归档' }], '数据库密码在哪里', [0.42]), []);
  const protocol = { text: '命令行支持Stdio' };
  assert.deepEqual(rankMemory([protocol], '标准输入输出'), [protocol]);
  assert.deepEqual(rankMemory([protocol], 'HTTP'), []);
  assert.equal(rankMemory([{ text: '以“流”为名' }], '为什么取“流”这个名字？').length, 1);
  const measured = { text: '有125个同分会话通过了验证' };
  assert.deepEqual(rankMemory([measured], '回归时准备了多少个分值完全相同的会话？', [0.67]), [measured]);
  assert.deepEqual(rankMemory(rows, '图片缓存命中时的峰值内存是多少？', [0.43, 0.72]), []);
});

test('询问数量时区分被计数对象、属性和计量单位，不能只看主题或引号', () => {
  const pairs = [
    ['缓存预览能存多少兆？', '预览缓存支持80张图片', '预览缓存最多使用16MiB'],
    ['图片导出的分辨率是多大？', '窗口1440×900，支持图片导出', '图片导出分辨率为800×600'],
    ['摘要分段重叠多少个字？', '摘要分成2个段落', '摘要分段重叠20字符'],
    ['阅读手势要几根手指？', '阅读时点击下一页', '阅读手势使用三指'],
    ['“历史”记录多久自动清理？', '“历史”记录支持手动清理', '“历史”记录30天后自动清理'],
    ['同步任务最多多少个进程？', '同步任务用两个工具检查进程状态', '同步任务最多用3个进程'],
    ['自动导入共多少个文件？', '上一个文件自动导入成功', '自动导入文件总数为14个'],
    ['服务失败后重试几轮？', '服务连接失败', '服务失败后重试两轮'],
  ];
  for (const [query, other, answer] of pairs) {
    const rows = [{ text: other }, { text: answer }];
    assert.deepEqual(rankMemory(rows, query, [0.85, 0.7]), [rows[1]], query);
    assert.deepEqual(rankMemory(rows, query), [rows[1]], query);
  }
});

test('属性和限定条件要求原文支持，短问题与跨语言值仍可查', () => {
  const pairs = [
    ['导入文件的绝对路径？', '可导入文件', '导入文件的绝对路径：/opt/data'],
    ['导入的文件叫什么？', '文档已导入', '导入文件名为导出记录.md'],
    ['配色？', '支持多种主题', '配色：暖橙'],
    ['默认选哪个按钮？', '打开弹窗显示按钮', '默认选取消按钮'],
    ['数据库 schema_version 字段是多少？', '数据库字段12个', '数据库 schema_version 字段为12'],
    ['用户名称最大长度是多少？', '另一个功能', '用户名称最大长度32字符'],
    ['导入支持哪些非UTF-8编码？', '导入仅支持UTF-8编码', '导入支持UTF-8和GBK编码'],
  ];
  for (const [query, other, answer] of pairs) {
    const rows = [{ text: other }, { text: answer }];
    assert.deepEqual(rankMemory(rows, query, [0.32, 0.7]), [rows[1]], query);
  }
});

test('阅读操作的直接出处优先于布局偏好，时间连接词不能触发进度加权', () => {
  const preference = { text: 'Q: 阅读区用哪种布局？\nA: 选择宽阅读区' };
  const actual = { text: '阅读区里，点击标题回到开头。' };
  const query = '阅读区对话很长，如何直接回到最上面？';
  assert.equal(rankMemory([preference, actual], query, [0.69, 0.53])[0], actual);
  const updates = [{ text: '已完成保存，之后正在验证布局' }];
  assert.deepEqual(rankMemory(updates, '泡茶之后怎样才能保持茶叶的清香？', [0.23]), []);
});
