import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import { once } from 'node:events';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { after, before, describe, it } from 'node:test';
import { Worker } from 'node:worker_threads';
import {
  buildContinuationPrompt,
  estimateTokens,
  extractHighlightSnippet,
  MemoDockStore,
  runRecall,
  tokenizeForFts,
} from '@memodock/core';

const SAMPLE_PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';
const SAMPLE_PNG_DATA_URL = `data:image/png;base64,${SAMPLE_PNG_BASE64}`;
const SAMPLE_PNG_ALT_DATA_URL =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';
const SAMPLE_PDF_DATA_URL = `data:application/pdf;base64,${Buffer.from('%PDF-1.4\n%MemoDockTest\n', 'utf-8').toString('base64')}`;

describe('MemoDockStore Core Suite', () => {
  let tmpRoot;
  let store;

  before(() => {
    tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-core-test-'));
    store = new MemoDockStore(path.join(tmpRoot, 'data'));
  });

  after(() => {
    try {
      store?.close();
    } catch {
      // ignore
    }
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  });

  it('supports idempotent upsert while preserving starred and tags', () => {
    const first = store.upsertConversation({
      externalId: 'chat-idempotent-1',
      platform: 'chatgpt',
      title: '初始标题',
      url: 'https://chatgpt.com/c/chat-idempotent-1',
      model: 'gpt-4o',
      workspaceCwd: '/Users/dev/project-a',
      tags: ['架构', '数据库', '架构'],
      starred: true,
      createdAt: '2026-12-01T10:00:00.000Z',
      updatedAt: '2026-12-01T10:05:00.000Z',
      messages: [
        { role: 'user', content: '请设计一个高可用的限流方案' },
        { role: 'assistant', content: '推荐采用令牌桶结合Redis Lua脚本实现分布式限流。' },
      ],
    });

    assert.equal(first.created, true);
    assert.ok(first.id.length === 24);

    // Second upsert without tags/starred/url/model should preserve them and update messages
    const second = store.upsertConversation({
      externalId: 'chat-idempotent-1',
      platform: 'chatgpt',
      title: '分布式限流方案设计',
      updatedAt: '2026-12-01T10:15:00.000Z',
      messages: [
        { role: 'user', content: '请设计一个高可用的限流方案' },
        { role: 'assistant', content: '推荐采用令牌桶结合Redis Lua脚本实现分布式限流。' },
        { role: 'user', content: '如何避免Redis单点故障？' },
        { role: 'assistant', content: '可以开启Redis Cluster并增加本地降级限流器。' },
      ],
    });

    assert.equal(second.created, false);
    assert.equal(second.id, first.id);

    const detail = store.getConversation(first.id);
    assert.ok(detail);
    assert.equal(detail.title, '分布式限流方案设计');
    assert.equal(detail.url, 'https://chatgpt.com/c/chat-idempotent-1');
    assert.equal(detail.model, 'gpt-4o');
    assert.equal(detail.workspaceCwd, '/Users/dev/project-a');
    assert.equal(detail.starred, true);
    assert.deepEqual(detail.tags, ['架构', '数据库']);
    assert.equal(detail.messageCount, 4);
    assert.equal(detail.messages.length, 4);
    assert.equal(detail.messages[3].seq, 3);
  });

  it('recalls literal names, symbols and long identifiers without unrelated C records', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'recall-literal'));
    try {
      const longId = 'z'.repeat(72);
      const ids = new Map();
      for (const content of ['C', 'C++', 'C#', '🎯', longId, 'RÉSUMÉ', 'ray summary', 'ДоК']) {
        const row = db.upsertConversation({
          platform: 'codex', externalId: content, title: '笔记', messages: [{ role: 'user', content }],
        });
        ids.set(content, row.id);
      }
      ids.set('résumé', ids.get('RÉSUMÉ'));
      ids.set('док', ids.get('ДоК'));
      for (const q of ['C++', 'C#', '🎯', longId, 'résumé', 'док']) {
        assert.deepEqual(db.search({ q }).items.map((row) => row.id), [ids.get(q)], q);
        assert.deepEqual(runRecall(db, { query: q }).regions.map((r) => r.conversationId), [ids.get(q)], q);
      }
    } finally {
      db.close();
    }
  });

  it('摘要优先展示完整短语、同一条消息中的全部词或完整附件名', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'snippet'));
    try {
      db.upsertConversation({
        platform: 'codex', externalId: 'atlas', title: '离线地图',
        messages: [
          { role: 'user', content: 'Atlas的步骤见txt文件' },
          { role: 'assistant', content: 'Atlas支持断网后重连和离线地图' },
          { role: 'user', content: 'Atlas 重连回归', attachments: [{ filename: 'route-test.txt' }] },
          { role: 'assistant', content: 'C 编译' },
          { role: 'user', content: '试了 C++ 编译结果' },
        ],
      });
      for (const [q, text] of [
        ['Atlas 重连', 'Atlas 重连回归'], ['atlas 离线', '断网后重连和离线地图'],
        ['route-test.txt', '附件命中：route-test.txt'], ['步骤 回归', '步骤见txt文件'], ['C++ 编译', 'C++ 编译结果'],
      ]) {
        assert.ok(db.search({ q }).items[0].snippet.includes(text), q);
      }
    } finally {
      db.close();
    }
  });

  it('组合搜索保留语言名称、重音和符号条件', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'mixed-symbols'));
    try {
      const expected = 'C++ 编译 🎯 café hello👋';
      for (const content of [expected, 'C# 编译 50% cafeteria hello', 'C++ 说明']) {
        db.upsertConversation({ externalId: content, platform: 'codex', title: '方案', messages: [{ role: 'user', content }] });
      }
      for (const q of ['C++ 编译', '编译 🎯', 'CAFÉ 编译', 'hello👋', 'C++ 🎯']) {
        assert.deepEqual(db.search({ q }).items.map((row) => row.externalId), [expected], q);
      }
    } finally {
      db.close();
    }
  });

  it('keeps symbol searches literal across results, snippets and message positions', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'literal'));
    try {
      const filename = 'manual-' + 'a'.repeat(72) + '.txt';
      const main = db.upsertConversation({
        externalId: 'literal',
        platform: 'codex',
        title: '计划🏖',
        tags: ['💡'],
        messages: [
          { role: 'user', content: 'Codex 🚀' },
          { role: 'assistant', content: 'C++ 70% 🚀 🎯 CAFÉ *?[', thinking: 'テスト_ ДоК' },
          { role: 'user', content: '文件', attachments: [{ filename: '📎.txt' }, { filename }, { filename: 'route-test.txt' }] },
        ],
      });
      const other = db.upsertConversation({
        externalId: 'other',
        platform: 'claude',
        title: 'C#',
        messages: [
          { role: 'user', content: 'Codex 🚀 cafeteria', attachments: [{ filename: 'route-testing.txt' }] },
          { role: 'assistant', content: '🎯' },
        ],
      });
      for (const [q, field, seqs] of [
        ['🏖', 'title', []], ['💡', 'none', []], ['%', 'content', [1]], ['_', 'content', [1]],
        ['🚀 🎯', 'content', [1]], ['テスト', 'content', [1]], ['📎', 'attachment', [2]],
        ['c++', 'content', [1]], [filename, 'attachment', [2]],
        ['ROUTE-test.txt', 'attachment', [2]], [filename.slice(0, -4), 'attachment', [2]],
        ['café', 'content', [1]], ['док', 'content', [1]], ['*?[', 'content', [1]],
      ]) {
        const { total, items } = db.search({ q });
        assert.equal(total, 1, q);
        assert.equal(items[0].id, main.id, q);
        assert.equal(items[0].matchedField, field, q);
        if (field !== 'none') assert.ok(items[0].snippet.toLowerCase().includes(q.toLowerCase()), q);
        assert.deepEqual(db.findMatchingMessages(main.id, q), seqs, q);
      }
      assert.deepEqual(db.search({ q: 'C#' }).items.map((row) => row.id), [other.id]);
      assert.deepEqual(db.findMatchingMessages(other.id, 'C++'), []);
      assert.equal(db.search({ q: filename + ' 计划' }).total, 1);
      assert.equal(db.search({ q: filename + ' 其他' }).total, 0);
      assert.equal(db.search({ q: 'route test' }).total, 2);
      assert.equal(db.search({ q: 'route-test.txt 计划' }).total, 1);
      assert.equal(db.search({ q: 'route-test.txt 其他' }).total, 0);
      assert.equal(db.search({ q: '[]' }).total, 0);
      assert.equal(db.search({ q: '🚀', platform: 'claude' }).total, 1);
      assert.equal(db.search({ q: '🚀', limit: 1, offset: 1 }).items.length, 1);
      assert.equal(db.search({ q: '  ' }).total, 2);
    } finally {
      db.close();
    }
  });

  it('supports Chinese single-char, multi-word, and mixed CJK/English FTS5 search with BM25 ranking, snippets & findMatchingMessages', () => {
    const bodyOnly = store.upsertConversation({
      externalId: 'bm25-body-only',
      platform: 'claude',
      title: '日常技术讨论记录',
      updatedAt: '2026-12-02T12:00:00.000Z',
      messages: [
        {
          role: 'user',
          content:
            '这是一段很长的背景说明文字，前面包含很多无关的上下文描述以便测试摘要截取效果。我们今天在生产环境遇到了PostgreSQL慢查询与死锁排查问题，另外还有一部分缓存穿透的日志。',
        },
        {
          role: 'assistant',
          content: '建议先通过EXPLAIN ANALYZE定位索引失效点，同时检查事务加锁顺序。',
        },
        {
          role: 'user',
          content: '好的，晚点我补充一下线上锁等待统计。',
        },
      ],
    });

    const titleHit = store.upsertConversation({
      externalId: 'bm25-title-hit',
      platform: 'deepseek',
      title: 'PostgreSQL慢查询索引优化指南',
      updatedAt: '2026-12-01T08:00:00.000Z',
      messages: [
        { role: 'user', content: '慢SQL如何优化？' },
        { role: 'assistant', content: '为高频过滤字段建立复合索引，避免全表扫描。' },
      ],
    });

    const shortSingleChar = store.upsertConversation({
      externalId: 'cjk-single-char',
      platform: 'kimi',
      title: '猫猫喂养',
      updatedAt: '2026-12-03T08:00:00.000Z',
      messages: [
        { role: 'user', content: '小猫每天吃多少粮？' },
        { role: 'assistant', content: '成年猫建议按体重控制每日干粮摄入量。' },
      ],
    });

    const mixedRes = store.search({ q: 'PostgreSQL 慢查询' });
    assert.equal(mixedRes.total, 2);
    assert.equal(mixedRes.items[0].id, titleHit.id, 'title match should rank ahead of body-only match via BM25');
    assert.equal(mixedRes.items[1].id, bodyOnly.id);
    assert.equal(mixedRes.items[1].matchedField, 'content');
    assert.ok(mixedRes.items[1].snippet.includes('PostgreSQL'));

    const multiCn = store.search({ q: '复合索引 全表扫描' });
    assert.equal(multiCn.total, 1);
    assert.equal(multiCn.items[0].id, titleHit.id);

    const singleShort = store.search({ q: '猫' });
    assert.ok(singleShort.items.some((it) => it.id === shortSingleChar.id));

    const singleLong = store.search({ q: '锁' });
    assert.ok(
      singleLong.items.some((it) => it.id === bodyOnly.id),
      'single CJK character query should also match inside long Chinese sentences (>6 chars)'
    );

    const matchedSeqs = store.findMatchingMessages(bodyOnly.id, 'EXPLAIN');
    assert.deepEqual(matchedSeqs, [1]);
    const multiSeqs = store.findMatchingMessages(bodyOnly.id, '锁');
    assert.deepEqual(multiSeqs, [0, 1, 2]);

    const longText = `${'前置背景描述'.repeat(20)}核心关键词PostgreSQL命中位置${'后续补充说明'.repeat(20)}`;
    const snippet = extractHighlightSnippet(longText, 'PostgreSQL', 100);
    assert.ok(snippet.includes('PostgreSQL'));
    assert.ok(snippet.startsWith('…'));
    assert.ok(snippet.endsWith('…'));

    const tokens = tokenizeForFts('React19 性能优化与长句死锁排查');
    assert.ok(tokens.includes('react19'));
    assert.ok(tokens.includes('性能'));
    assert.ok(tokens.includes('锁'));
  });

  it('supports title rename, wildcard-safe tag filtering (%/_), star toggle, listTags ranking, and transactional batch operations', () => {
    const c1 = store.upsertConversation({
      externalId: 'batch-conv-1',
      platform: 'gemini',
      title: '批量测试会话一',
      tags: ['热门标签', '100%_达标'],
      updatedAt: '2026-12-10T09:00:00.000Z',
      messages: [{ role: 'user', content: '批量操作验证一' }],
    });

    const c2 = store.upsertConversation({
      externalId: 'batch-conv-2',
      platform: 'gemini',
      title: '批量测试会话二',
      tags: ['热门标签', '小众标签', '1000X达标'],
      updatedAt: '2026-12-10T09:10:00.000Z',
      messages: [{ role: 'user', content: '批量操作验证二' }],
    });

    const c3 = store.upsertConversation({
      externalId: 'batch-conv-3',
      platform: 'gemini',
      title: '批量测试会话三',
      tags: ['100%A达标'],
      updatedAt: '2026-12-10T09:20:00.000Z',
      messages: [{ role: 'user', content: '批量操作验证三' }],
    });

    // Tag filter with SQL LIKE wildcards (% and _) must match literally without false positives!
    const exactWildcard = store.search({ tag: '100%_达标' });
    assert.equal(exactWildcard.total, 1, 'tag filter containing % and _ must not wildcard-match other tags');
    assert.equal(exactWildcard.items[0].id, c1.id);

    const barePercent = store.search({ tag: '%' });
    assert.equal(barePercent.total, 0, 'tag="%" must not match arbitrary tags');

    // Conversation title rename & combined metadata update via updateConversation
    const renamed = store.updateConversation(c1.id, {
      title: '  已重命名的核心架构复盘  ',
      starred: true,
    });
    assert.ok(renamed);
    assert.equal(renamed.title, '已重命名的核心架构复盘');
    assert.equal(renamed.starred, true);
    assert.equal(store.search({ q: '核心架构复盘' }).items[0]?.id, c1.id);
    assert.equal(store.updateConversation('non-existent-id', { title: 'x' }), null);

    // Toggle star
    assert.equal(store.toggleStar(c1.id), false);
    assert.equal(store.toggleStar(c1.id), true);
    assert.equal(store.toggleStar('non-existent-id'), null);

    // Update tags (dedup & trim)
    const tags = store.updateTags(c1.id, ['  季度复盘 ', '热门标签', '热门标签', '']);
    assert.deepEqual(tags, ['季度复盘', '热门标签']);
    assert.equal(store.updateTags('non-existent-id', ['x']), null);

    // batchAddTag + listTags ranking
    const addedCount = store.batchAddTag([c1.id, c2.id, c3.id], '批量归档');
    assert.equal(addedCount, 3);
    assert.equal(store.search({ q: '批量归档' }).total, 3);

    const tagCounts = store.listTags();
    assert.ok(tagCounts.length >= 3);
    const batchTag = tagCounts.find((t) => t.tag === '批量归档');
    const hotTag = tagCounts.find((t) => t.tag === '热门标签');
    assert.equal(batchTag?.count, 3);
    assert.equal(hotTag?.count, 2);
    for (let i = 1; i < tagCounts.length; i++) {
      assert.ok(tagCounts[i - 1].count >= tagCounts[i].count, 'listTags should be sorted descending by count');
    }

    // batchStar true & false
    assert.equal(store.batchStar([c1.id, c2.id], true), 2);
    assert.equal(store.getConversation(c1.id).starred, true);
    assert.equal(store.getConversation(c2.id).starred, true);
    assert.equal(store.batchStar([c2.id], false), 1);
    assert.equal(store.getConversation(c2.id).starred, false);

    // Platform + starred + date range filter
    const filtered = store.search({
      platform: 'gemini',
      starred: true,
      from: '2026-12-09T00:00:00.000Z',
      to: '2026-12-11T00:00:00.000Z',
    });
    assert.equal(filtered.total, 1);
    assert.equal(filtered.items[0].id, c1.id);

    // batchDelete removes from both DB and FTS
    assert.equal(store.batchDelete([c1.id, c2.id, c3.id]), 3);
    assert.equal(store.getConversation(c1.id), null);
    assert.equal(store.getConversation(c3.id), null);
    assert.equal(store.search({ q: '批量归档' }).total, 0);
  });

  it('重同步等待其他连接提交后读取最新星标和标签', async () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'edit-lock'));
    const input = {
      platform: 'chatgpt', sourceKind: 'web_dom', externalId: 'live', title: '原题',
      messages: [{ role: 'user', content: '原文' }],
    };
    const { id } = db.upsertConversation(input);
    const writer = new Worker(`
      const { parentPort, workerData } = require('node:worker_threads');
      const { DatabaseSync } = require('node:sqlite');
      const db = new DatabaseSync(workerData.path);
      db.exec('BEGIN IMMEDIATE');
      db.prepare('UPDATE conversations SET starred=1,tags_json=? WHERE id=?').run(JSON.stringify(['保留']), workerData.id);
      parentPort.postMessage('writing');
      setTimeout(() => {
        db.exec('COMMIT');
        db.close();
      }, 150);
    `, { eval: true, workerData: { path: db.dbPath, id } });
    try {
      await once(writer, 'message');
      db.upsertConversation({ ...input, title: '网页新题' });
      const saved = db.getConversation(id);
      assert.equal(saved.title, '网页新题');
      assert.equal(saved.starred, true);
      assert.deepEqual(saved.tags, ['保留']);
    } finally {
      await writer.terminate();
      db.close();
    }
  });

  it('孤立附件清理等待正在写入的原件，写入回滚后仍可清理', () => {
    const dir = path.join(tmpRoot, 'attachment-lock');
    const db = new MemoDockStore(dir, { busyTimeoutMs: 60 });
    const writer = new DatabaseSync(db.dbPath);
    const file = path.join(db.attachmentsDir, 'pending.txt');
    try {
      writer.exec('BEGIN IMMEDIATE');
      fs.writeFileSync(file, 'pending');
      assert.throws(() => db.cleanupOrphanAttachments(), /busy|locked/i);
      assert.equal(fs.readFileSync(file, 'utf8'), 'pending');
      writer.exec('ROLLBACK');
      assert.equal(db.cleanupOrphanAttachments().removedFiles, 1);
      assert.equal(fs.existsSync(file), false);
    } finally {
      writer.close();
      db.close();
    }
  });

  it('persists DataURL attachments with SHA-256 dedup, safe extensions, paginated+kind queryAttachments, diagnose, and orphan cleanup', () => {
    const expectedBuf = Buffer.from(SAMPLE_PNG_BASE64, 'base64');
    const expectedSha = crypto.createHash('sha256').update(expectedBuf).digest('hex');

    const c1 = store.upsertConversation({
      externalId: 'att-conv-1',
      platform: 'chatgpt',
      title: '架构图评审',
      messages: [
        {
          role: 'user',
          content: '请帮我分析这张微服务拓扑图与规格书',
          attachments: [
            {
              filename: 'architecture_topology',
              mimeType: 'image/png',
              dataUrl: SAMPLE_PNG_DATA_URL,
            },
            {
              filename: 'design-spec.pdf',
              mimeType: 'application/pdf',
              dataUrl: SAMPLE_PDF_DATA_URL,
            },
          ],
        },
      ],
    });

    const c2 = store.upsertConversation({
      externalId: 'att-conv-2',
      platform: 'claude',
      title: '重复图片去重验证',
      messages: [
        {
          role: 'user',
          content: '同一张图片在另一个平台继续讨论',
          attachments: [
            {
              filename: 'topology_copy.png',
              mimeType: 'image/png',
              dataUrl: SAMPLE_PNG_DATA_URL,
            },
          ],
        },
      ],
    });

    const cOrphan = store.upsertConversation({
      externalId: 'att-conv-orphan',
      platform: 'deepseek',
      title: '待删除孤立附件会话',
      messages: [
        {
          role: 'user',
          content: '上传一张稍后将被删除的临时图，同时测试畸形扩展名安全净化',
          attachments: [
            {
              filename: 'temp_diagram.png',
              mimeType: 'image/png',
              dataUrl: SAMPLE_PNG_ALT_DATA_URL,
            },
            {
              filename: 'payload.../../evil',
              mimeType: 'application/octet-stream',
              dataUrl: `data:application/octet-stream;base64,${Buffer.from('safe-bytes').toString('base64')}`,
            },
          ],
        },
      ],
    });

    const d1 = store.getConversation(c1.id);
    const d2 = store.getConversation(c2.id);
    const dOrphan = store.getConversation(cOrphan.id);
    assert.equal(d1.attachmentCount, 2);
    assert.equal(d2.attachmentCount, 1);

    const att1 = d1.messages[0].attachments.find((a) => a.filename.includes('architecture_topology'));
    const attPdf = d1.messages[0].attachments.find((a) => a.filename === 'design-spec.pdf');
    const att2 = d2.messages[0].attachments[0];
    const attOrphanImg = dOrphan.messages[0].attachments[0];
    const attEvilExt = dOrphan.messages[0].attachments[1];

    assert.equal(att1.filename, 'architecture_topology.png');
    assert.equal(att1.sha256, expectedSha);
    assert.equal(att2.sha256, expectedSha);
    assert.equal(att1.localPath, att2.localPath, 'identical DataURL should deduplicate to one disk file');
    assert.equal(att1.sizeBytes, expectedBuf.length);
    assert.ok(fs.existsSync(att1.localPath));
    assert.deepEqual(fs.readFileSync(att1.localPath), expectedBuf);
    assert.ok(attPdf && attPdf.mimeType === 'application/pdf');

    // Extension sanitization keeps localPath strictly inside attachmentsDir
    assert.ok(
      path.resolve(attEvilExt.localPath).startsWith(`${path.resolve(store.attachmentsDir)}${path.sep}`),
      'sanitized attachment path must remain inside attachmentsDir'
    );

    // queryAttachments pagination + kind filter
    const allAtts = store.queryAttachments({ kind: 'all', limit: 2, offset: 0 });
    assert.equal(allAtts.total, 5);
    assert.equal(allAtts.items.length, 2);

    const page2 = store.queryAttachments({ kind: 'all', limit: 2, offset: 2 });
    assert.equal(page2.total, 5);
    assert.equal(page2.items.length, 2);
    assert.notEqual(page2.items[0].id, allAtts.items[0].id);

    const onlyImages = store.queryAttachments({ kind: 'image', limit: 20, offset: 0 });
    assert.equal(onlyImages.total, 3);
    assert.ok(onlyImages.items.every((a) => a.mimeType.startsWith('image/')));

    const onlyDocs = store.queryAttachments({ kind: 'doc', limit: 20, offset: 0 });
    assert.equal(onlyDocs.total, 2);
    assert.ok(onlyDocs.items.every((a) => !a.mimeType.startsWith('image/')));
    assert.ok(onlyDocs.items.some((a) => a.filename === 'design-spec.pdf'));

    // Main FTS search matches attachment filename
    const ftsAtt = store.search({ q: 'architecture_topology' });
    assert.equal(ftsAtt.total, 1);
    assert.equal(ftsAtt.items[0].id, c1.id);
    assert.equal(ftsAtt.items[0].matchedField, 'attachment');

    // Delete cOrphan -> its 2 disk files become orphans
    assert.equal(store.deleteConversation(cOrphan.id), true);
    assert.ok(fs.existsSync(attOrphanImg.localPath));
    assert.ok(fs.existsSync(attEvilExt.localPath));

    const strayFile = path.join(store.attachmentsDir, 'stray-orphan-file.png');
    fs.writeFileSync(strayFile, Buffer.from('stray-bytes'));

    const diagBefore = store.diagnose();
    assert.equal(diagBefore.ok, true);
    assert.equal(diagBefore.journalMode, 'wal');
    assert.equal(diagBefore.quickCheck, 'ok');
    assert.equal(diagBefore.ftsConsistent, true);
    assert.equal(diagBefore.orphanAttachmentCount, 3);

    const cleanup = store.cleanupOrphanAttachments();
    assert.equal(cleanup.removedFiles, 3);
    assert.ok(cleanup.freedBytes > 0);
    assert.equal(cleanup.errors.length, 0);
    assert.ok(!fs.existsSync(attOrphanImg.localPath));
    assert.ok(!fs.existsSync(attEvilExt.localPath));
    assert.ok(!fs.existsSync(strayFile));
    assert.ok(fs.existsSync(att1.localPath));

    assert.equal(store.diagnose().orphanAttachmentCount, 0);
  });

  it('网页同步保留本机改名和未加载的附件，不能按顺序借用其他文件的原件', () => {
    const file = (name, local = false) => ({
      filename: name + '.txt',
      sourceUrl: 'https://files.invalid/' + name,
      dataUrl: local ? 'data:text/plain,' + name : undefined,
    });
    const sync = (externalId, previousExternalId, title, content, attachments) => {
      const { id } = store.upsertConversation({
        platform: 'chatgpt', sourceKind: 'web_dom', externalId, previousExternalId, title,
        messages: [{ role: 'user', content, attachments }],
      });
      return store.getConversation(id);
    };
    const draft = sync('web-draft', '', '初稿', '讨论', [file('red', true), file('blue', true)]);
    store.updateConversation(draft.id, { title: '自定标题', starred: true, tags: ['重要'] });
    const check = (row) => {
      assert.equal(row.title, '自定标题');
      assert.equal(row.starred, true);
      assert.deepEqual(row.tags, ['重要']);
      assert.equal(row.messages.length, 1);
      assert.equal(row.messages[0].content, '讨论');
      assert.equal(row.attachmentCount, 3);
      const contents = Object.fromEntries(row.messages[0].attachments.map((a) =>
        [a.filename, a.localPath ? fs.readFileSync(a.localPath, 'utf8') : '']
      ));
      assert.deepEqual(contents, { 'red.txt': 'red', 'blue.txt': 'blue', 'green.txt': '' });
    };
    check(sync('web-final', 'web-draft', '网页标题', '讨论', [file('green'), file('red')]));
    check(sync('web-final', '', '又一标题', '讨论', [file('blue')]));
    check(sync('web-final', '', '空白', '  '));
    sync('web-repeat', '', '照片', '讨论', [file('red', true)]);
    const fresh = { ...file('red', true), sourceUrl: 'https://files.invalid/red?v=2' };
    const sameName = { ...file('blue', true), filename: 'red.txt' };
    const repeat = sync('web-repeat', '', '照片', '讨论', [fresh, fresh, sameName]);
    assert.equal(repeat.attachmentCount, 2);
    assert.deepEqual(repeat.messages[0].attachments.map((a) => fs.readFileSync(a.localPath, 'utf8')).sort(), ['blue', 'red']);
    delete fresh.sourceUrl;
    delete sameName.sourceUrl;
    sync('web-local', '', '照片', '讨论', [fresh, sameName]);
    const partial = sync('web-local', '', '照片', '讨论', [sameName]);
    assert.deepEqual(partial.messages[0].attachments.map((a) => fs.readFileSync(a.localPath, 'utf8')).sort(), ['blue', 'red']);
    sync('web-auto', '', '初稿', '原文');
    assert.equal(sync('web-auto', '', '新标题', '原文').title, '新标题');
  });

  it('附件列表按原名和小写都能找到带重音字符的文件，通配符按字面匹配', () => {
    const filename = 'RÉSUMÉ_50%[A]*.PDF';
    store.upsertConversation({
      platform: 'chatgpt', externalId: 'accented-files', title: '附件归档',
      messages: [{ role: 'user', content: '证明文件', attachments: [
        { filename, mimeType: 'application/pdf' },
        { filename: 'RÉSUMÉX50BAx.PDF', mimeType: 'application/pdf' },
      ] }],
    });
    for (const q of [filename, filename.toLowerCase()]) {
      const result = store.queryAttachments({ q, kind: 'doc' });
      assert.deepEqual(result.items.map((a) => a.filename), [filename]);
      assert.equal(store.queryAttachments({ q, kind: 'image' }).total, 0);
    }
  });

  it('Gemini旧标题需核对，并在后续同步和临时编号迁移时保留手动改名', () => {
    const sync = (externalId, title, previousWebTitle, previousExternalId) => {
      const { id } = store.upsertConversation({
        platform: 'gemini', sourceKind: 'web_dom', externalId, title, previousWebTitle, previousExternalId,
        messages: [{ role: 'user', content: 'Which route?' }],
      });
      return store.getConversation(id);
    };
    const draft = 'gemini-unassigned';
    assert.equal(sync(draft, 'Wrong').title, 'Wrong');
    assert.equal(sync(draft, 'Second').title, 'Wrong');
    assert.equal(sync(draft, 'Second', 'Another').title, 'Wrong');
    const corrected = sync(draft, 'Second', 'Wrong');
    assert.equal(corrected.title, 'Second');
    assert.equal(store.search({ q: 'Second', platform: 'gemini' }).items[0].id, corrected.id);
    store.updateConversation(corrected.id, { title: 'MapleDrive' });
    assert.equal(sync(draft, 'New', 'Second').title, 'MapleDrive');
    const migrated = sync('gemini-permanent', 'Changed', 'MapleDrive', draft);
    assert.equal(migrated.title, 'MapleDrive');
    assert.equal(sync('gemini-permanent', 'Final', 'MapleDrive').title, 'MapleDrive');
    assert.equal(store.getConversation(corrected.id), null);
    assert.deepEqual(store.search({ q: 'MapleDrive' }).items.map((x) => x.id), [migrated.id]);
  });

  it('网页同步保留向上滚动前的尾部、重复提问和重叠消息的附件', () => {
    const contents = ['继续', '第一答', '继续', '第二答', '收尾', '第三答', '新问题', '第四答'];
    for (const ids of [true, false]) {
      const messages = contents.map((content, i) => ({
        role: i % 2 ? 'assistant' : 'user', content, externalId: ids ? 'turn-' + i : undefined,
      }));
      const sync = (visible, forceReplace = false) => {
        const { id } = store.upsertConversation({
          externalId: 'web-back-' + ids, platform: 'chatgpt', sourceKind: 'web_dom', title: '长对话',
          messages: visible, forceReplace,
        });
        return store.getConversation(id).messages;
      };
      const middle = structuredClone(messages.slice(2, 6));
      middle[0].attachments = [{ filename: 'proof.txt', mimeType: 'text/plain', dataUrl: 'data:text/plain;base64,YWJj' }];
      middle[1].thinking = '第二答的依据';
      const old = sync(middle);
      const top = sync(messages.slice(0, 4));
      assert.deepEqual(top.map((m) => m.content), contents.slice(0, 6));
      assert.deepEqual(top.slice(2).map((m) => m.id), old.map((m) => m.id));
      assert.equal(fs.readFileSync(top[2].attachments[0].localPath, 'utf8'), 'abc');
      assert.equal(top[3].thinking, middle[1].thinking);
      for (const visible of [messages.slice(2), messages.slice(0, 4), messages]) {
        const saved = sync(visible);
        assert.deepEqual(saved.map((m) => m.content), contents);
        assert.equal(saved[2].attachments.length, 1);
        assert.equal(saved[3].thinking, middle[1].thinking);
      }
      const edited = [messages[0], { ...messages[1], content: '重新回答' }];
      assert.deepEqual(sync(edited).map((m) => m.content), ['继续', '重新回答']);
      assert.equal(sync(messages.slice(0, 1), true).length, 1);
    }
  });

  it('网页同步保留无编号但两侧唯一的单条长原话，不按重复短句借用原件', () => {
    const sync = (externalId, messages) => store.getConversation(store.upsertConversation({
      platform: 'gemini', externalId, title: '向上翻页', sourceKind: 'web_dom', messages,
    }).id).messages;
    for (const content of ['请核对第三次试验记录中归档的日期和结论，再列出待确认事项。', '继续']) {
      const turn = { role: 'user', content };
      const id = 'overlap-' + content.length;
      sync(id, [{ ...turn, attachments: [{ filename: 'memo.txt' }] }, { role: 'assistant', content: '旧答复' }]);
      const saved = sync(id, [{ role: 'assistant', content: '更早的原话' }, turn]);
      const unique = content !== '继续';
      assert.equal(saved.length, unique ? 3 : 2);
      assert.equal(saved[1].attachments.length, unique ? 1 : 0);
    }
    const question = { role: 'user', content: '第一个问题' };
    const answer = { role: 'assistant', content: '这是一条仍然正在流式生成、内容足以分辨的比较长的回复。' };
    sync('stream-overlap', [question, answer]);
    const done = { ...answer, content: answer.content + '最后一段' };
    const next = { role: 'user', content: '下一个问题' };
    const stream = sync('stream-overlap', [done, next]);
    assert.deepEqual(stream.map((m) => m.content), [question.content, done.content, next.content]);
  });

  it('网页同步保留编号不同的相同问答，单条重叠需核对原文编号', () => {
    const messages = Array.from({ length: 6 }, (_, i) => ({
      externalId: 'turn-' + i, role: i % 2 ? 'assistant' : 'user', content: i % 2 ? '好的' : '继续',
    }));
    const sync = (visible) => {
      const { id } = store.upsertConversation({
        platform: 'chatgpt', externalId: 'same-turns', title: '重复问答', sourceKind: 'web_dom', messages: visible,
      });
      return store.getConversation(id).messages;
    };
    sync([{ ...messages[2], thinking: '第三条独有' }, messages[3]]);
    sync(messages.slice(0, 3));
    const saved = sync(messages.slice(2));
    assert.deepEqual(saved.map((m) => m.externalId), messages.map((m) => m.externalId));
    assert.deepEqual(saved.map((m) => m.thinking), ['', '', '第三条独有', '', '', '']);
    const other = sync(messages.slice(0, 4).map((m) => ({ ...m, externalId: 'new-' + m.externalId })));
    assert.equal(other.length, 4);
    assert.ok(other.every((m) => !m.thinking));
  });

  it('preserves early history on web_dom virtual-scroll partial upserts, migrates previousExternalId metadata, and guards agent_collector truncation', () => {
    const baseMsgs = Array.from({ length: 8 }, (_, idx) => ({
      role: idx % 2 === 0 ? 'user' : 'assistant',
      content: `长对话第${idx}条消息内容-唯一标记M${idx}`,
      ...(idx === 1 ? { thinking: '早期思考链需要完整保留' } : {}),
      ...(idx === 6
        ? {
            attachments: [
              {
                filename: 'overlap-img.png',
                mimeType: 'image/png',
                dataUrl: SAMPLE_PNG_DATA_URL,
                sourceUrl: 'https://cdn.example.com/overlap-img.png',
              },
            ],
          }
        : {}),
    }));

    const init = store.upsertConversation({
      externalId: 'web-vscroll-draft',
      platform: 'chatgpt',
      title: '虚拟滚动长会话',
      sourceKind: 'web_dom',
      tags: ['虚拟滚动'],
      starred: true,
      messages: baseMsgs,
    });

    // 1. Simulate ChatGPT virtual scroll window showing only tail messages 6..7 plus new messages 8..9
    //    AND migrating externalId from draft -> real route ID via previousExternalId
    const migrated = store.upsertConversation({
      externalId: 'web-vscroll-real-123',
      previousExternalId: 'web-vscroll-draft',
      platform: 'chatgpt',
      title: '虚拟滚动长会话',
      sourceKind: 'web_dom',
      messages: [
        { role: 'user', content: '长对话第6条消息内容-唯一标记M6' },
        { role: 'assistant', content: '长对话第7条消息内容-唯一标记M7' },
        { role: 'user', content: '长对话第8条消息内容-唯一标记M8' },
        { role: 'assistant', content: '长对话第9条消息内容-唯一标记M9' },
      ],
    });

    const afterTail = store.getConversation(migrated.id);
    assert.ok(afterTail);
    assert.equal(afterTail.starred, true, 'starred must migrate from previousExternalId');
    assert.deepEqual(afterTail.tags, ['虚拟滚动'], 'tags must migrate from previousExternalId');
    assert.equal(afterTail.messages.length, 10, 'early messages 0..5 must NOT be wiped by partial tail window');
    assert.equal(afterTail.messages[0].content, '长对话第0条消息内容-唯一标记M0');
    assert.equal(afterTail.messages[1].thinking, '早期思考链需要完整保留');
    assert.equal(afterTail.messages[6].attachments.length, 1, 'overlapped message attachment must be preserved');
    assert.equal(afterTail.messages[9].content, '长对话第9条消息内容-唯一标记M9');
    assert.equal(store.getConversation(init.id), null, 'migrated draft shell should be removed');

    // 2. Simulate scrolling back to top: DOM only sees messages 0..3 -> tail 4..9 must survive!
    store.upsertConversation({
      externalId: 'web-vscroll-real-123',
      platform: 'chatgpt',
      title: '虚拟滚动长会话',
      sourceKind: 'web_dom',
      messages: [
        { role: 'user', content: '长对话第0条消息内容-唯一标记M0' },
        { role: 'assistant', content: '长对话第1条消息内容-唯一标记M1' },
        { role: 'user', content: '长对话第2条消息内容-唯一标记M2' },
        { role: 'assistant', content: '长对话第3条消息内容-唯一标记M3' },
      ],
    });
    const afterTop = store.getConversation(migrated.id);
    assert.equal(afterTop.messages.length, 10, 'tail messages 4..9 must survive top-window upsert');
    assert.equal(afterTop.messages[1].thinking, '早期思考链需要完整保留');
    assert.equal(afterTop.messages[9].content, '长对话第9条消息内容-唯一标记M9');

    // 3. Simulate K >= M full refresh where incoming omits already-persisted thinking/attachment on matching messages
    const fullRefreshMsgs = afterTop.messages.map((m) => ({
      role: m.role,
      content: m.content,
    }));
    fullRefreshMsgs.push({ role: 'user', content: '长对话第10条消息内容-唯一标记M10' });
    store.upsertConversation({
      externalId: 'web-vscroll-real-123',
      platform: 'chatgpt',
      title: '虚拟滚动长会话',
      sourceKind: 'web_dom',
      messages: fullRefreshMsgs,
    });
    const afterFull = store.getConversation(migrated.id);
    assert.equal(afterFull.messages.length, 11);
    assert.equal(afterFull.messages[1].thinking, '早期思考链需要完整保留');
    assert.equal(afterFull.messages[6].attachments.length, 1, 'K>=M refresh must retain existing attachments');

    // 4. Non-destructive agent_collector guard: shorter corrupted/partial parse must not truncate full history
    const agentConv = store.upsertConversation({
      externalId: 'agent-guard-1',
      platform: 'codex',
      title: 'Codex完整历史会话',
      sourceKind: 'agent_collector',
      messages: [
        { role: 'user', content: '步骤1' },
        { role: 'assistant', content: '回复1' },
        { role: 'user', content: '步骤2' },
        { role: 'assistant', content: '回复2' },
      ],
    });
    store.upsertConversation({
      externalId: 'agent-guard-1',
      platform: 'codex',
      title: 'Codex完整历史会话',
      sourceKind: 'agent_collector',
      parseHadBadLines: true,
      messages: [{ role: 'user', content: '步骤1' }],
    });
    const guarded = store.getConversation(agentConv.id);
    assert.equal(guarded.messages.length, 4, 'agent_collector must not overwrite complete history with truncated parse');
  });

  it('retains missing agent messages and indexes new replies after a damaged middle record', () => {
    const input = { platform: 'claude_code', externalId: 'gap-qa', title: '日志恢复', sourceKind: 'agent_collector' };
    const messages = ['甲', '中间记录', '丙', '新回复'].map((content, i) => ({
      role: i % 2 ? 'assistant' : 'user', externalId: 'msg-' + i, content,
    }));
    const { id } = store.upsertConversation({ ...input, messages: messages.slice(0, 3) });
    store.upsertConversation({ ...input, parseHadBadLines: true, messages: [messages[0], ...messages.slice(2)] });
    const read = () => store.getConversation(id).messages.map((m) => m.content);
    assert.deepEqual(read(), messages.map((m) => m.content));
    assert.ok(store.search({ q: '中间记录' }).items.some((item) => item.id === id));
    store.upsertConversation({ ...input, parseHadBadLines: true, messages: messages.slice().reverse() });
    assert.deepEqual(read(), messages.map((m) => m.content));
    store.upsertConversation({ ...input, messages });
    assert.equal(read().length, 4);
  });

  it('persists source_scan_cache records for skipping empty/unchanged files', () => {
    const fakeFile = '/tmp/empty-subagent-transcript.jsonl';
    assert.equal(store.getSourceScanMtime(fakeFile), null);
    assert.equal(store.getSourceScanRecord(fakeFile), null);

    store.setSourceScanMtime(fakeFile, 1734400000123, 'empty');
    assert.equal(store.getSourceScanMtime(fakeFile), 1734400000123);
    const rec = store.getSourceScanRecord(fakeFile);
    assert.equal(rec?.status, 'empty');
    assert.equal(rec?.mtimeMs, 1734400000123);

    store.setSourceScanMtime(fakeFile, 1734400099999, 'synced');
    assert.equal(store.getSourceScanRecord(fakeFile)?.status, 'synced');
    assert.equal(store.getSourceScanMtime(fakeFile), 1734400099999);
  });

  it('续聊先遮盖再截断，只带已选消息，不修改原文', () => {
    const body = '开头 password=' + 'example'.repeat(900) + ' 结尾';
    const conv = {
      platform: 'chatgpt', title: 'token=example', model: 'secret=example', updatedAt: '2026-12-26',
      workspaceCwd: 'password=example', url: 'https://test.invalid/?token=example',
      messages: [{ seq: 0, role: 'user', content: body }, { seq: 1, role: 'assistant', content: '不带走' }],
    };
    const prompt = buildContinuationPrompt(conv, { selectedSeqs: [0], userGoal: '密码：example' });
    assert.doesNotMatch(prompt, /example|不带走/);
    assert.ok(prompt.includes('开头 〔已遮盖〕 结尾'));
    assert.equal(conv.messages[0].content, body);
    const empty = buildContinuationPrompt(conv, { selectedSeqs: [] });
    assert.ok(empty.includes('自选0条'));
    assert.doesNotMatch(empty, /开头|不带走/);
  });

  it('续聊在预算内保留最新结论、角色、自选顺序及真实条数', () => {
    const messages = Array.from({ length: 12 }, (_, seq) => ({
      seq,
      role: seq === 0 ? 'system' : seq % 2 ? 'assistant' : 'user',
      content: `开始[${seq}]${'👩中文'.repeat(820)}结论[${seq}]`,
    }));
    const conv = { platform: 'codex', title: '交接', updatedAt: '2026-12-18', messages };
    const prompt = buildContinuationPrompt(conv);
    const excerpt = prompt.split('### 历史对话摘录\n\n')[1].split('\n\n### 接下来')[0];
    assert.ok(excerpt.length <= 16000);
    assert.ok(excerpt.startsWith('【系统】'));
    assert.ok(excerpt.endsWith('结论[11]'));
    assert.equal(excerpt.match(/结论\[/g).length, 12);
    assert.equal(excerpt.isWellFormed(), true);
    assert.ok(prompt.includes('12条已截断'));

    const selected = buildContinuationPrompt(conv, { selectedSeqs: [11, 2], userGoal: '复核' });
    assert.ok(selected.indexOf('开始[2]') < selected.indexOf('开始[11]'));
    assert.ok(!selected.includes('开始[10]'));
    assert.ok(selected.includes('自选2条'));
    assert.ok(selected.endsWith('复核\n'));

    const limited = buildContinuationPrompt(conv, { maxMessages: 5, maxChars: 400 });
    const limitedBody = limited.split('### 历史对话摘录\n\n')[1].split('\n\n### 接下来')[0];
    assert.ok(limitedBody.length <= 400);

    const small = buildContinuationPrompt(conv, { maxChars: 120 });
    assert.ok(small.includes('最近1条'));
    assert.ok(small.includes('11条较早消息因长度限制省略'));
    assert.ok(small.includes('结论[11]'));
    assert.ok(!small.includes('开始[0]'));
  });

  it('中英文密度不均时按实际召回文本控制预算并保留关键词和出处', () => {
    const recallStore = new MemoDockStore(path.join(tmpRoot, 'mixed-recall'));
    try {
      const { id } = recallStore.upsertConversation({
        platform: 'gemini',
        externalId: 'mixed-recall',
        title: '混排'.repeat(80),
        messages: [{ role: 'user', content: 'a '.repeat(13000) + '关键词定位' + '交付中文'.repeat(600) }],
      });
      const result = runRecall(recallStore, {
        query: '关键词定位',
        globalBudget: 400,
        regionSoftBudget: 200,
        regionHardBudget: 300,
      });
      assert.equal(result.returnedRegions, 1);
      assert.ok(result.regions[0].tokens <= 300);
      assert.ok(result.regions[0].truncated);
      assert.ok(result.formattedText.includes('关键词定位'));
      assert.ok(result.regions[0].excerpt.includes('关键词定位'));
      assert.ok(result.formattedText.includes(id));
      assert.equal(estimateTokens(result.formattedText), result.deliveredTokens);
      assert.ok(result.deliveredTokens <= 400);
    } finally {
      recallStore.close();
    }
  });

  it('通过附件名召回原消息，仅返回命中的文件名', () => {
    const recallStore = new MemoDockStore(path.join(tmpRoot, 'attachment-recall'));
    try {
      const { id } = recallStore.upsertConversation({
        platform: 'chatgpt',
        externalId: 'with-file',
        title: '交接表格',
        messages: [{
          role: 'user',
          content: '讨论表格',
          attachments: [
            { filename: 'private/BudgetPlan42.pdf', sourceUrl: 'https://example.invalid/location' },
            { filename: 'other.pdf' },
          ],
        }],
      });
      const result = runRecall(recallStore, { query: 'budgetplan42' });
      assert.equal(result.returnedRegions, 1);
      assert.equal(result.regions[0].conversationId, id);
      assert.match(result.regions[0].excerpt, /讨论表格\n【附件名】BudgetPlan42.pdf/);
      assert.doesNotMatch(result.formattedText, /private|other.pdf|example.invalid/);
      const byText = runRecall(recallStore, { query: '讨论表格' });
      assert.doesNotMatch(byText.formattedText, /\.pdf/);
    } finally {
      recallStore.close();
    }
  });

  it('召回分批处理超过120个同分会话，跨页去重且不跳过尾批', () => {
    const dir = path.join(tmpRoot, 'paged-recall');
    const recallStore = new MemoDockStore(dir);
    try {
      const query = 'handofftracker';
      for (let i = 0; i < 125; i++) {
        recallStore.upsertConversation({
          platform: i % 2 ? 'codex' : 'gemini',
          externalId: `page-${i}`,
          title: '交接核对',
          updatedAt: '2026-12-18T00:00:00Z',
          messages: [{ role: 'user', content: query }],
        });
      }

      const first = runRecall(recallStore, { query, globalBudget: 400 });
      assert.ok(first.hasMore && first.returnedRegions > 0 && first.returnedRegions < 60);
      const ids = new Set(first.regions.map((r) => r.conversationId));
      let page = first;
      for (let i = 0; i < 4 && page.hasMore; i++) {
        page = runRecall(recallStore, { query, processId: first.processId });
        assert.ok(page.totalCandidates <= 60);
        for (const { conversationId } of page.regions) {
          assert.ok(!ids.has(conversationId));
          ids.add(conversationId);
        }
      }
      assert.equal(page.hasMore, false);
      assert.equal(ids.size, 125);
      assert.equal(runRecall(recallStore, { query, processId: first.processId }).returnedRegions, 0);
      assert.equal(runRecall(recallStore, { query, platforms: ['codex'] }).totalCandidates, 60);
    } finally {
      recallStore.close();
    }
  });

  it('supports cross-session budgeted runRecall, processId dedup pagination, zero-hit safety, and listConversationsForDiscovery', () => {
    const recallDir = path.join(tmpRoot, 'recall-suite');
    const rStore = new MemoDockStore(recallDir);
    try {
      const cA = rStore.upsertConversation({
        externalId: 'rc-a',
        platform: 'claude_code',
        title: 'Kafka消费组重平衡与位点提交优化',
        updatedAt: '2026-12-15T10:00:00.000Z',
        messages: [
          { role: 'user', content: '线上Kafka消费组频繁触发Rebalance导致消息积压怎么排查？' },
          {
            role: 'assistant',
            thinking: '重点检查max.poll.interval.ms与心跳线程超时参数，同时考虑CooperativeStickyAssignor。',
            content:
              '建议将分区分配策略切换为CooperativeStickyAssignor，并调大max.poll.interval.ms，同时把单批max.poll.records降到50以内，避免消费耗时超过会话超时阈值。' +
              ' 补充细节说明需要包含消费位移异步提交与重平衡监听器的完整处理逻辑。'.repeat(16),
          },
          { role: 'user', content: '另外猫和狗的模型训练数据怎么切分？' },
          { role: 'assistant', content: '猫与狗分类数据集建议按分层抽样切分训练集和验证集。' },
        ],
      });

      const cB = rStore.upsertConversation({
        externalId: 'rc-b',
        platform: 'deepseek_harness',
        title: 'ClickHouse物化视图与Kafka引擎接入',
        updatedAt: '2026-12-16T10:00:00.000Z',
        messages: [
          { role: 'user', content: 'ClickHouse消费Kafka主题时如何避免重复写入？' },
          {
            role: 'assistant',
            content:
              '可以在ReplacingMergeTree中结合kafka_offset做幂等去重，同时控制kafka_max_block_size避免Rebalance期间重复拉取。' +
              ' 详细配置参数与分区幂等校验落盘方案需要结合物化视图逐批核对。'.repeat(16),
          },
        ],
      });

      // 1. Cross-session recall with alternatives & tight globalBudget -> triggers pagination (hasMore=true)
      const page1 = runRecall(rStore, {
        query: 'Kafka Rebalance 积压',
        alternatives: ['CooperativeStickyAssignor', 'ReplacingMergeTree'],
        callerId: 'qa-recall-test',
        globalBudget: 400,
        regionSoftBudget: 260,
        regionHardBudget: 350,
      });
      assert.ok(page1.processId);
      assert.equal(page1.returnedRegions, 1);
      assert.equal(page1.hasMore, true, 'tight budget should leave remaining region for next page');
      assert.ok(page1.regions[0].sourceRef.includes('#'));
      assert.ok(page1.formattedText.includes(page1.processId));

      // 2. Paginate with same processId -> gets second conversation without repeating first
      const page2 = runRecall(rStore, {
        query: 'Kafka Rebalance 积压',
        alternatives: ['CooperativeStickyAssignor', 'ReplacingMergeTree'],
        processId: page1.processId,
        callerId: 'qa-recall-test',
        globalBudget: 400,
        regionSoftBudget: 260,
        regionHardBudget: 350,
      });
      assert.equal(page2.processId, page1.processId);
      assert.equal(page2.returnedRegions, 1);
      assert.notEqual(
        page2.regions[0].conversationId,
        page1.regions[0].conversationId,
        'processId dedup must return unseen region'
      );
      const seenConvIds = new Set([page1.regions[0].conversationId, page2.regions[0].conversationId]);
      assert.ok(seenConvIds.has(cA.id) && seenConvIds.has(cB.id));

      // 3. Third call with same processId -> exhausted, 0 regions
      const page3 = runRecall(rStore, {
        query: 'Kafka Rebalance 积压',
        alternatives: ['CooperativeStickyAssignor', 'ReplacingMergeTree'],
        processId: page1.processId,
        callerId: 'qa-recall-test',
        globalBudget: 500,
      });
      assert.equal(page3.returnedRegions, 0);
      assert.equal(page3.hasMore, false);

      // 4. Single-char Chinese OR fallback ("猫 狗") works accurately
      const singleCjkOr = runRecall(rStore, { query: '猫 狗', callerId: 'qa-cjk-or' });
      assert.ok(singleCjkOr.returnedRegions >= 1);
      assert.equal(singleCjkOr.regions[0].conversationId, cA.id);

      // 5. Non-empty gibberish / pure punctuation query returns 0 hits (never falls back to unrelated conversations)
      const punctMiss = runRecall(rStore, { query: '???', callerId: 'qa-miss' });
      assert.equal(punctMiss.returnedRegions, 0);
      assert.equal(punctMiss.totalCandidates, 0);

      const kwMiss = runRecall(rStore, { query: '完全不存在的关键词XYZ999', callerId: 'qa-miss' });
      assert.equal(kwMiss.returnedRegions, 0);
      assert.equal(kwMiss.totalCandidates, 0);

      // 6. Audit activity log recorded all recall deliveries with callerId & evidence
      const activity = rStore.listRecallActivity(20);
      assert.ok(activity.length >= 4);
      assert.ok(activity.some((a) => a.callerId === 'qa-recall-test' && a.evidence.length > 0));
      assert.ok(activity.some((a) => a.callerId === 'qa-recall-test' && a.status === 'exhausted'));

      // 7. Discovery API with platforms filter & maxBytes cap
      const discovered = rStore.listConversationsForDiscovery({
        platforms: ['deepseek_harness'],
        maxBytes: 4096,
      });
      assert.equal(discovered.returned, 1);
      assert.equal(discovered.items[0].id, cB.id);
      assert.equal(discovered.items[0].platform, 'deepseek_harness');
    } finally {
      rStore.close();
    }
  });

  it('备份恢复保留WAL中已提交的会话，原文件与恢复前副本都可复核', () => {
    const source = new MemoDockStore(path.join(tmpRoot, 'backup-source'));
    const target = new MemoDockStore(path.join(tmpRoot, 'backup-target'));
    const write = (db, id) => db.upsertConversation({
      platform: 'codex', externalId: id, title: id, messages: [{ role: 'user', content: id }],
    });
    try {
      write(source, 'first');
      const checkpoint = new DatabaseSync(source.dbPath);
      try {
        checkpoint.exec('PRAGMA wal_checkpoint(TRUNCATE)');
      } finally {
        checkpoint.close();
      }
      write(source, 'newest');
      write(target, 'existing');
      const filename = '备份 #1%.db';
      const files = ['', '-wal', '-shm'].map(suffix => {
        const file = path.join(target.backupsDir, filename + suffix);
        const bytes = fs.readFileSync(source.dbPath + suffix);
        assert.ok(bytes.length > 0);
        fs.writeFileSync(file, bytes);
        return { file, bytes };
      });
      const result = target.restoreBackup(filename);
      assert.equal(result.stats.totalConversations, 2);
      assert.equal(target.search({ q: 'newest' }).items[0].title, 'newest');
      assert.equal(target.diagnose().ok, true);
      for (const { file, bytes } of files) assert.ok(fs.readFileSync(file).equals(bytes));
      target.restoreBackup(path.basename(result.preRestoreBackup));
      assert.equal(target.search({}).items[0].title, 'existing');
      assert.equal(target.getStats().totalConversations, 1);
      assert.ok(!fs.readdirSync(target.dataDir).some(name => name.startsWith('.restore-')));
    } finally {
      target.close();
      source.close();
    }
  });

  it('备份恢复拒绝缺字段的文件后，当前库仍可检索和追加', () => {
    const target = new MemoDockStore(path.join(tmpRoot, 'backup-incomplete'));
    try {
      const backup = target.createSnapshotBackup();
      const incoming = new DatabaseSync(backup.path);
      try {
        incoming.exec('ALTER TABLE conversations RENAME COLUMN preview TO old_preview');
      } finally {
        incoming.close();
      }
      const add = id => target.upsertConversation({
        platform: 'codex', externalId: id, title: id, messages: [{ role: 'user', content: id }],
      });
      add('retained');
      assert.throws(() => target.restoreBackup(path.basename(backup.path)));
      assert.equal(target.search({ q: 'retained' }).items[0].title, 'retained');
      const invalid = new DatabaseSync(path.join(target.backupsDir, 'invalid.db'));
      try {
        invalid.exec('CREATE TABLE conversations(id TEXT); CREATE TABLE messages(id TEXT); CREATE TABLE attachments(id TEXT)');
      } finally {
        invalid.close();
      }
      assert.throws(() => target.restoreBackup('invalid.db'));
      for (const sql of [
        'ALTER TABLE source_inventory RENAME COLUMN archive_state TO old_state',
        'ALTER TABLE source_inventory RENAME COLUMN source_path TO old_path',
        'ALTER TABLE search_fts RENAME TO old_fts; CREATE TABLE search_fts(conversation_id TEXT); INSERT INTO search_fts SELECT id FROM conversations',
      ]) {
        const copy = target.createSnapshotBackup();
        const broken = new DatabaseSync(copy.path);
        try {
          broken.exec(sql);
        } finally {
          broken.close();
        }
        assert.throws(() => target.restoreBackup(path.basename(copy.path)));
        assert.equal(target.search({ q: 'retained' }).total, 1);
      }
      add('later');
      assert.equal(target.getStats().totalConversations, 2);
      assert.equal(target.diagnose().ok, true);
      assert.ok(!target.listBackups().some(entry => entry.kind === 'pre-restore'));
      assert.ok(!fs.readdirSync(target.dataDir).some(name => name.startsWith('.restore-')));
    } finally {
      target.close();
    }
  });

  it('备份恢复遇到其他连接占用时保留原库，释放后可重试', () => {
    const target = new MemoDockStore(path.join(tmpRoot, 'backup-reader'));
    try {
      const backup = path.basename(target.createSnapshotBackup().path);
      target.upsertConversation({
        platform: 'codex', externalId: 'later', title: 'later', messages: [{ role: 'user', content: 'later' }],
      });
      const reader = new MemoDockStore(target.dataDir, { readOnlySnapshot: true });
      try {
        assert.equal(reader.search({}).total, 1);
        assert.throws(() => target.restoreBackup(backup));
        assert.equal(reader.search({}).total, 1);
        assert.equal(target.search({}).total, 1);
      } finally {
        reader.close();
      }
      assert.equal(target.restoreBackup(backup).stats.totalConversations, 0);
      assert.equal(target.diagnose().ok, true);
    } finally {
      target.close();
    }
  });

  it('prevents SQLITE_BUSY from triggering false self-heal, completes backup/restore round-trip, and salvages rows from partially corrupted DB', () => {
    // 1. Hot snapshot backup, listBackups, and full restoreBackup closed loop
    const beforeCount = store.getStats().totalConversations;
    const backup = store.createSnapshotBackup();
    assert.ok(fs.existsSync(backup.path));
    assert.ok(backup.sizeBytes > 0);
    assert.ok(store.getStats().lastBackupAt !== null);

    const backupFilename = path.basename(backup.path);
    const listed = store.listBackups();
    assert.ok(listed.some((b) => b.filename === backupFilename && b.kind === 'snapshot'));

    // Verify snapshot is a clean readable SQLite DB
    const backupDb = new DatabaseSync(backup.path, { readOnly: true });
    try {
      const check = backupDb.prepare('PRAGMA quick_check(1)').get();
      assert.equal(check.quick_check, 'ok');
      const countRow = backupDb.prepare('SELECT COUNT(*) AS cnt FROM conversations').get();
      assert.equal(Number(countRow.cnt), beforeCount);
    } finally {
      backupDb.close();
    }

    // Mutate DB after snapshot, then restore snapshot -> mutation rolled back + pre-restore safety backup created!
    const ephemeral = store.upsertConversation({
      externalId: 'post-backup-ephemeral',
      platform: 'qwen',
      title: '备份后新增应被恢复回滚',
      messages: [{ role: 'user', content: '这条对话在恢复快照后应该消失' }],
    });
    assert.equal(store.getStats().totalConversations, beforeCount + 1);

    // Reject path traversal & non-existent filenames
    assert.throws(() => store.restoreBackup('../memodock.db'), /非法/);
    assert.throws(() => store.restoreBackup('does-not-exist.db'), /未找到备份文件/);

    const restoreRes = store.restoreBackup(backupFilename);
    assert.equal(restoreRes.ok, true);
    assert.equal(restoreRes.restoredFrom, backupFilename);
    const preRestoreFilename = path.basename(restoreRes.preRestoreBackup);
    assert.ok(preRestoreFilename.startsWith('pre-restore-'));
    assert.ok(fs.existsSync(restoreRes.preRestoreBackup));
    assert.equal(restoreRes.stats.totalConversations, beforeCount);
    assert.equal(store.getConversation(ephemeral.id), null, 'post-backup mutation must be reverted');
    assert.equal(store.getStats().totalConversations, beforeCount);
    assert.ok(
      store.listBackups().some((b) => b.filename === preRestoreFilename && b.kind === 'pre-restore'),
      'pre-restore safety backup must be listed'
    );

    // 2. Rebuild FTS search index & config persistence
    const indexed = store.rebuildSearchIndex();
    assert.equal(indexed, store.getStats().totalConversations);
    assert.ok(store.search({ q: '分布式限流' }).total >= 1);

    const savedCfg = store.saveConfig({ theme: 'dark', enabledAgents: { cursor: false } });
    assert.equal(savedCfg.theme, 'dark');
    assert.equal(savedCfg.enabledAgents.cursor, false);
    assert.equal(savedCfg.enabledAgents.antigravity, true);

    // 3. SQLITE_BUSY / locked DB MUST NOT trigger self-heal, delete -wal, or rename main DB!
    const busyDir = path.join(tmpRoot, 'busy-lock-case');
    const initBusy = new MemoDockStore(busyDir);
    const busyConv = initBusy.upsertConversation({
      externalId: 'busy-survivor-1',
      platform: 'antigravity',
      title: '并发锁库保护验证',
      messages: [{ role: 'user', content: '锁库期间严禁误判损坏并删除WAL' }],
    });
    const busyDbPath = initBusy.dbPath;
    const busyBackupsDir = initBusy.backupsDir;
    initBusy.close();

    const locker = new DatabaseSync(busyDbPath);
    try {
      locker.exec('PRAGMA journal_mode = WAL;');
      locker.exec('PRAGMA locking_mode = EXCLUSIVE;');
      locker.exec('BEGIN EXCLUSIVE;');
      locker.prepare('UPDATE conversations SET starred = 1 WHERE id = ?').run(busyConv.id);

      assert.throws(
        () => new MemoDockStore(busyDir, { busyTimeoutMs: 60 }),
        /locked|busy/i,
        'locked DB should throw SQLITE_BUSY/LOCKED rather than self-healing'
      );

      // Crucial assertions: DB & WAL untouched, 0 corrupt-* backups created
      assert.ok(fs.existsSync(busyDbPath), 'main DB must NOT be renamed on SQLITE_BUSY');
      assert.ok(fs.existsSync(`${busyDbPath}-wal`), '-wal sidecar must NOT be deleted on SQLITE_BUSY');
      const corruptFiles = fs
        .readdirSync(busyBackupsDir)
        .filter((f) => f.startsWith('corrupt-'));
      assert.equal(corruptFiles.length, 0, 'SQLITE_BUSY must NEVER trigger corrupt-* quarantine');
      locker.exec('COMMIT;');
      locker.exec('PRAGMA locking_mode = NORMAL;');
    } finally {
      locker.close();
    }

    const reopenedBusy = new MemoDockStore(busyDir);
    try {
      assert.equal(reopenedBusy.getStats().dbIntegrity, 'ok');
      const survived = reopenedBusy.getConversation(busyConv.id);
      assert.ok(survived);
      assert.equal(survived.starred, true, 'committed WAL change must survive lock contention');
    } finally {
      reopenedBusy.close();
    }

    // 4. Completely unreadable corrupt DB self-heal
    const corruptDir = path.join(tmpRoot, 'corrupt-case');
    fs.mkdirSync(corruptDir, { recursive: true });
    fs.writeFileSync(path.join(corruptDir, 'memodock.db'), 'CORRUPTED_SQLITE_BINARY_PAYLOAD_1234567890');

    const healedStore = new MemoDockStore(corruptDir);
    try {
      const stats = healedStore.getStats();
      assert.ok(
        stats.dbIntegrity.startsWith('recovered'),
        `expected recovered status, got: ${stats.dbIntegrity}`
      );
      const corruptBackups = fs
        .readdirSync(healedStore.backupsDir)
        .filter((f) => f.startsWith('corrupt-') && f.endsWith('.db'));
      assert.equal(corruptBackups.length, 1, 'corrupted DB should be preserved under backups/');

      const inserted = healedStore.upsertConversation({
        externalId: 'post-heal-1',
        platform: 'antigravity',
        title: '自愈后新建对话',
        messages: [{ role: 'user', content: '验证损坏恢复后读写检索完全正常' }],
      });
      assert.equal(inserted.created, true);
      assert.equal(healedStore.search({ q: '损坏恢复' }).total, 1);
    } finally {
      healedStore.close();
    }

    // 5. Partial page corruption -> salvage surviving conversations/messages + reconcile counts + rebuild FTS
    const salvageDir = path.join(tmpRoot, 'salvage-case');
    const seedSalvage = new MemoDockStore(salvageDir);
    const s1 = seedSalvage.upsertConversation({
      externalId: 'salvage-conv-1',
      platform: 'claude',
      title: '损坏打捞核心架构对话',
      tags: ['打捞测试'],
      starred: true,
      messages: [
        { role: 'user', content: '请保留这段重要的PostgreSQL主从复制排障记录' },
        { role: 'assistant', content: '已记录流复制槽与WAL归档配置方案。' },
      ],
    });
    const s2 = seedSalvage.upsertConversation({
      externalId: 'salvage-conv-2',
      platform: 'deepseek',
      title: '第二条待打捞记录',
      messages: [{ role: 'user', content: '验证多条对话均可完整打捞并重建FTS5索引' }],
    });
    const salvageDbPath = seedSalvage.dbPath;
    seedSalvage.close();

    // Checkpoint WAL into main DB and surgically corrupt an index/FTS page so quick_check fails while table pages remain readable
    const inspectDb = new DatabaseSync(salvageDbPath);
    let pageSize = 4096;
    let targetRootPage = 0;
    try {
      inspectDb.exec('PRAGMA wal_checkpoint(TRUNCATE);');
      pageSize = Number(inspectDb.prepare('PRAGMA page_size').get().page_size);
      const ftsRow = inspectDb
        .prepare("SELECT rootpage FROM sqlite_master WHERE name = 'search_fts_content'")
        .get();
      targetRootPage = Number(ftsRow?.rootpage || 0);
    } finally {
      inspectDb.close();
    }
    assert.ok(targetRootPage > 1, 'expected valid rootpage for search_fts_content');

    const rawBytes = fs.readFileSync(salvageDbPath);
    const offset = (targetRootPage - 1) * pageSize;
    rawBytes.fill(0xff, offset, Math.min(offset + pageSize, rawBytes.length));
    fs.writeFileSync(salvageDbPath, rawBytes);

    const salvagedStore = new MemoDockStore(salvageDir);
    try {
      const sStats = salvagedStore.getStats();
      assert.ok(
        sStats.dbIntegrity.includes('salvaged 2 conversations'),
        `expected salvage summary in integrityStatus, got: ${sStats.dbIntegrity}`
      );
      assert.equal(sStats.totalConversations, 2);
      const rec1 = salvagedStore.getConversation(s1.id);
      const rec2 = salvagedStore.getConversation(s2.id);
      assert.ok(rec1 && rec2);
      assert.equal(rec1.messageCount, 2);
      assert.equal(rec1.messages.length, 2);
      assert.equal(rec1.starred, true);
      assert.deepEqual(rec1.tags, ['打捞测试']);
      assert.equal(rec2.messageCount, 1);
      // FTS5 rebuilt cleanly after salvage
      assert.equal(salvagedStore.search({ q: '流复制槽' }).total, 1);
      assert.equal(salvagedStore.diagnose().ok, true);
    } finally {
      salvagedStore.close();
    }
  });
});
