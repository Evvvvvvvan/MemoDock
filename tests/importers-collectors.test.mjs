import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { after, before, describe, it } from 'node:test';
import zlib from 'node:zlib';
import { strFromU8, strToU8, unzipSync, zipSync } from 'fflate';
import {
  detectLocalAgents,
  exportConversationMarkdown,
  exportConversationsZip,
  importBufferIntoStore,
  MemoDockStore,
  syncLocalAgents,
} from '@memodock/core';

const SAMPLE_PNG_BYTES = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64'
);
const SAMPLE_PNG_DATA_URL = `data:image/png;base64,${SAMPLE_PNG_BYTES.toString('base64')}`;
const SAMPLE_PDF_BYTES = Buffer.from('%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n', 'utf-8');
const SAMPLE_PDF_DATA_URL = `data:application/pdf;base64,${SAMPLE_PDF_BYTES.toString('base64')}`;

describe('Importers, Exporters & Local Agent Collectors Suite', () => {
  let tmpRoot;

  before(() => {
    tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-imp-test-'));
  });

  after(() => {
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  });

  it('imports ChatGPT official JSON and ZIP with active-branch traversal and lossless image_asset_pointer extraction', () => {
    const chatgptExport = [
      {
        id: 'cgpt-tree-001',
        title: 'TypeScript泛型体操实战',
        create_time: 1734000000,
        update_time: 1734000600,
        current_node: 'node-a2',
        mapping: {
          'node-root': { id: 'node-root', parent: null, message: null },
          'node-u1': {
            id: 'node-u1',
            parent: 'node-root',
            message: {
              id: 'm-u1',
              author: { role: 'user' },
              create_time: 1734000010,
              content: {
                parts: [
                  '请解释DeepReadonly的实现原理',
                  { content_type: 'image_asset_pointer', asset_pointer: 'file-service://file-img1' },
                ],
              },
            },
          },
          'node-a1-abandoned': {
            id: 'node-a1-abandoned',
            parent: 'node-u1',
            message: {
              id: 'm-a1-old',
              author: { role: 'assistant' },
              create_time: 1734000020,
              metadata: { model_slug: 'gpt-3.5' },
              content: { parts: ['这是被弃用的旧分支回答，不应该被导入'] },
            },
          },
          'node-a1': {
            id: 'node-a1',
            parent: 'node-u1',
            message: {
              id: 'm-a1',
              author: { role: 'assistant' },
              create_time: 1734000030,
              metadata: { model_slug: 'gpt-4o' },
              content: { parts: ['DeepReadonly通过条件类型递归为属性添加readonly修饰符。'] },
            },
          },
          'node-u2': {
            id: 'node-u2',
            parent: 'node-a1',
            message: {
              id: 'm-u2',
              author: { role: 'user' },
              create_time: 1734000100,
              content: { parts: ['那函数类型怎么避免被错误展开？'] },
            },
          },
          'node-a2': {
            id: 'node-a2',
            parent: 'node-u2',
            message: {
              id: 'm-a2',
              author: { role: 'assistant' },
              create_time: 1734000150,
              metadata: { model_slug: 'gpt-4o' },
              content: { parts: ['在递归前先判断 T extends (...args: any[]) => any ? T : ...'] },
            },
          },
        },
      },
    ];

    const store = new MemoDockStore(path.join(tmpRoot, 'chatgpt-store'));
    try {
      // 1. Bare JSON import (no binary file -> placeholder)
      const jsonBuf = Buffer.from(JSON.stringify(chatgptExport), 'utf-8');
      const resJson = importBufferIntoStore(store, jsonBuf, 'conversations.json', 'auto');
      assert.equal(resJson.detectedFormat, 'chatgpt');
      assert.equal(resJson.imported, 1);
      assert.equal(resJson.errors.length, 0);

      const list = store.search({ platform: 'chatgpt' });
      assert.equal(list.total, 1);
      const conv = store.getConversation(list.items[0].id);
      assert.ok(conv);
      assert.equal(conv.title, 'TypeScript泛型体操实战');
      assert.equal(conv.model, 'gpt-4o');
      assert.equal(conv.url, 'https://chatgpt.com/c/cgpt-tree-001');
      assert.equal(conv.messages.length, 4);
      assert.ok(conv.messages[0].content.includes('[图片附件]'));
      assert.ok(
        !conv.messages.some((m) => m.content.includes('被弃用的旧分支')),
        'abandoned mapping branch must not be included'
      );

      // 2. ChatGPT ZIP import with embedded PNG matching image_asset_pointer -> lossless local attachment!
      const zipBytes = zipSync({
        'conversations.json': strToU8(JSON.stringify(chatgptExport)),
        'user.json': strToU8('{"id":"u1"}'),
        'file-img1-diagram.png': new Uint8Array(SAMPLE_PNG_BYTES),
      });
      const resZip = importBufferIntoStore(store, Buffer.from(zipBytes), 'chatgpt-export.zip', 'auto');
      assert.equal(resZip.detectedFormat, 'chatgpt');
      assert.equal(resZip.imported, 0);
      assert.equal(resZip.updated, 1);
      assert.equal(resZip.errors.length, 0);

      const afterZip = store.getConversation(list.items[0].id);
      assert.equal(afterZip.attachmentCount, 1);
      const imgAtt = afterZip.messages[0].attachments[0];
      assert.ok(imgAtt, 'image_asset_pointer should resolve to a local attachment');
      assert.equal(imgAtt.filename, 'file-img1-diagram.png');
      assert.equal(imgAtt.mimeType, 'image/png');
      assert.ok(fs.existsSync(imgAtt.localPath));
      assert.deepEqual(
        fs.readFileSync(imgAtt.localPath),
        SAMPLE_PNG_BYTES,
        'extracted ChatGPT ZIP image bytes must be 100% identical'
      );
    } finally {
      store.close();
    }
  });

  it('reads every numbered ChatGPT shard with shared files and rejects an invalid last shard before writing', () => {
    const store = new MemoDockStore(path.join(tmpRoot, 'chatgpt-shards'));
    const shard = (id) => strToU8(JSON.stringify([{
      id, current_node: 'n',
      mapping: { n: { id: 'n', message: {
        author: { role: 'user' },
        content: { parts: [id, { asset_pointer: 'file-service://file_1' }] },
        metadata: { attachments: [{ id: 'file_1' }, { id: 'file-doc', name: 'map.pdf' }, { id: 'file-table', name: 'table.json' }] },
      } } },
    }]));
    const entries = {
      'profile.json': strToU8('{}'),
      'preferences-backup.json': strToU8('{}'),
      'data/__MACOSX/conversations-000.json': strToU8('ignored'),
      'data/conversations-010.json': shard('last'),
      'data/conversations-002.json': shard('first'),
      'files/file-10-image.png': SAMPLE_PNG_BYTES,
      'files/file_doc-map.pdf': SAMPLE_PDF_BYTES,
      'files/file_table-table.json': strToU8('{"id":42}'),
    };
    const read = (data) => importBufferIntoStore(store, Buffer.from(zipSync(data)), 'export.zip', 'auto');
    try {
      const failure = read({ ...entries, 'data/conversations-010.json': strToU8('[') });
      assert.equal(failure.imported, 0);
      assert.equal(failure.errors.length, 1);
      assert.equal(store.search({}).total, 0);
      assert.equal(read(entries).imported, 2);
      assert.equal(read(entries).updated, 2);
      const items = store.search({ platform: 'chatgpt' }).items;
      assert.equal(items.length, 2);
      for (const { id } of items) {
        const files = store.getConversation(id).messages[0].attachments;
        assert.equal(files.length, 2);
        assert.equal(files[0].filename, 'map.pdf');
        assert.deepEqual(fs.readFileSync(files[0].localPath), SAMPLE_PDF_BYTES);
        assert.equal(fs.readFileSync(files[1].localPath, 'utf8'), '{"id":42}');
      }
    } finally {
      store.close();
    }
  });

  it('imports Claude official conversations.json export with thinking blocks and attachments', () => {
    const claudeExport = [
      {
        uuid: 'claude-conv-991',
        name: 'Rust异步生命周期架构评审',
        model: 'claude-sonnet-4',
        created_at: '2026-12-13T09:00:00.000Z',
        updated_at: '2026-12-13T09:10:00.000Z',
        chat_messages: [
          {
            uuid: 'cm-u1',
            sender: 'human',
            text: '请评审附件中的Tokio任务取消代码',
            created_at: '2026-12-13T09:00:05.000Z',
            attachments: [
              {
                file_name: 'cancel_token.rs',
                file_type: 'text/plain',
                extracted_content: 'pub async fn shutdown(token: CancellationToken) { token.cancelled().await; }',
              },
            ],
          },
          {
            uuid: 'cm-a1',
            sender: 'assistant',
            created_at: '2026-12-13T09:01:00.000Z',
            content: [
              {
                type: 'thinking',
                thinking: '需要确保select!分支取消安全性，避免在持有MutexGuard时跨await点。',
              },
              {
                type: 'text',
                text: '推荐使用tokio_util::sync::CancellationToken配合TaskTracker实现优雅停机。',
              },
            ],
          },
        ],
      },
    ];

    const store = new MemoDockStore(path.join(tmpRoot, 'claude-export-store'));
    try {
      const res = importBufferIntoStore(
        store,
        Buffer.from(JSON.stringify(claudeExport), 'utf-8'),
        'conversations.json',
        'auto'
      );
      assert.equal(res.detectedFormat, 'claude');
      assert.equal(res.imported, 1);
      assert.equal(res.errors.length, 0);

      const found = store.search({ platform: 'claude' });
      assert.equal(found.total, 1);
      const conv = store.getConversation(found.items[0].id);
      assert.equal(conv.title, 'Rust异步生命周期架构评审');
      assert.equal(conv.messages.length, 2);
      assert.equal(conv.messages[0].role, 'user');
      assert.equal(conv.messages[0].attachments.length, 1);
      assert.equal(conv.messages[0].attachments[0].filename, 'cancel_token.rs');
      assert.equal(
        fs.readFileSync(conv.messages[0].attachments[0].localPath, 'utf-8'),
        'pub async fn shutdown(token: CancellationToken) { token.cancelled().await; }'
      );
      assert.equal(conv.messages[1].role, 'assistant');
      assert.ok(conv.messages[1].thinking.includes('MutexGuard'));
      assert.ok(conv.messages[1].content.includes('TaskTracker'));
      // Thinking content is indexed in FTS5
      assert.equal(store.search({ q: 'MutexGuard' }).total, 1);
    } finally {
      store.close();
    }
  });

  it('imports DeepSeek multi-branch mapping keeping ONLY active branch without duplicate branches', () => {
    const deepseekExport = [
      {
        id: 'ds-session-01',
        title: '动态规划状态压缩推导',
        model: 'deepseek-r1',
        inserted_at: '2026-12-12T08:00:00.000Z',
        updated_at: '2026-12-12T08:15:00.000Z',
        mapping: {
          root: { id: 'root', parent: null, children: ['n1'], message: null },
          n1: {
            id: 'n1',
            parent: 'root',
            children: ['n2-old', 'n2-active'],
            message: {
              inserted_at: '2026-12-12T08:00:10.000Z',
              fragments: [
                { type: 'REQUEST', content: '旅行商问题TSP如何用状压DP求解？' },
                { type: 'THINK', content: '先分析状态定义dp[mask][u]，转移复杂度O(n^2 * 2^n)。' },
                { type: 'RESPONSE', content: '使用位掩码mask表示已访问城市集合，状态转移方程如下：...' },
              ],
            },
          },
          'n2-old': {
            id: 'n2-old',
            parent: 'n1',
            children: [],
            message: {
              inserted_at: '2026-12-12T08:02:00.000Z',
              fragments: [
                { type: 'REQUEST', content: '弃用分支问题不应该出现' },
                { type: 'RESPONSE', content: '弃用分支旧回答不应该出现' },
              ],
            },
          },
          'n2-active': {
            id: 'n2-active',
            parent: 'n1',
            children: [],
            message: {
              inserted_at: '2026-12-12T08:10:00.000Z',
              fragments: [
                { type: 'REQUEST', content: '空间复杂度能否滚动压缩？' },
                { type: 'THINK', content: '按popcount(mask)分层迭代可释放无用状态。' },
                { type: 'RESPONSE', content: '按已访问城市数量popcount分层滚动即可显著降低内存峰值。' },
              ],
            },
          },
        },
      },
    ];

    const store = new MemoDockStore(path.join(tmpRoot, 'deepseek-store'));
    try {
      const res = importBufferIntoStore(
        store,
        Buffer.from(JSON.stringify(deepseekExport), 'utf-8'),
        'deepseek-conversations.json',
        'auto'
      );
      assert.equal(res.detectedFormat, 'deepseek');
      assert.equal(res.imported, 1);
      assert.equal(res.errors.length, 0);

      const list = store.search({ platform: 'deepseek' });
      assert.equal(list.total, 1);
      const conv = store.getConversation(list.items[0].id);
      assert.equal(conv.messages.length, 4, 'only active branch (2 turns = 4 messages) should be retained');
      assert.equal(conv.messages[0].role, 'user');
      assert.equal(conv.messages[1].role, 'assistant');
      assert.ok(conv.messages[1].thinking.includes('dp[mask][u]'));
      assert.ok(conv.messages[3].content.includes('popcount'));
      assert.ok(
        !conv.messages.some((m) => m.content.includes('弃用分支')),
        'abandoned sibling branch must not be duplicated into conversation'
      );
      assert.equal(store.search({ q: '转移复杂度' }).total, 1);
    } finally {
      store.close();
    }
  });

  it('imports Gemini Takeout JSON stripping both English and Chinese prefixes while preserving Markdown code/tables/links', () => {
    const geminiTakeout = [
      {
        header: 'Gemini Apps',
        title: 'Prompted 如何编写高性能Rust异步爬虫',
        time: '2026-12-14T11:22:33.000Z',
        safeHtmlItem: [
          {
            html:
              '<p>推荐使用 <b>tokio</b> 与 <a href="https://docs.rs/reqwest">reqwest文档</a>。</p>' +
              '<pre><code class="language-rust">async fn fetch() {}</code></pre>' +
              '<table><tr><th>Crate</th><th>用途</th></tr><tr><td>tokio</td><td>异步运行时</td></tr></table>',
          },
        ],
      },
      {
        header: 'Gemini 应用',
        title: '提示了 对比PostgreSQL与MySQL的MVCC机制',
        time: '2026-12-14T12:00:00.000Z',
        safeHtmlItem: [{ html: '<p>PostgreSQL采用多版本元组，MySQL InnoDB采用Undo Log版本链。</p>' }],
      },
      {
        header: 'Gemini 应用',
        title: '向 Gemini 提问：如何排查Electron内存泄漏',
        time: '2026-12-14T12:30:00.000Z',
        safeHtmlItem: [{ html: '<p>建议使用Chrome DevTools Heap Snapshot对比Retained Size。</p>' }],
      },
    ];

    const store = new MemoDockStore(path.join(tmpRoot, 'gemini-store'));
    try {
      const res = importBufferIntoStore(
        store,
        Buffer.from(JSON.stringify(geminiTakeout), 'utf-8'),
        'MyActivity.json',
        'auto'
      );
      assert.equal(res.detectedFormat, 'gemini');
      assert.equal(res.imported, 3);
      assert.equal(res.errors.length, 0);

      const list = store.search({ platform: 'gemini', limit: 10 });
      assert.equal(list.total, 3);

      const enConv = store.getConversation(list.items.find((i) => i.title.includes('Rust')).id);
      assert.equal(enConv.title, '如何编写高性能Rust异步爬虫');
      assert.equal(enConv.messages[0].content, '如何编写高性能Rust异步爬虫');
      assert.ok(enConv.messages[1].content.includes('```rust'));
      assert.ok(enConv.messages[1].content.includes('[reqwest文档](https://docs.rs/reqwest)'));
      assert.ok(enConv.messages[1].content.includes('| Crate | 用途 |'));
      assert.ok(!enConv.messages[1].content.includes('<p>'));

      const cnConv1 = store.getConversation(list.items.find((i) => i.title.includes('MVCC')).id);
      assert.equal(cnConv1.title, '对比PostgreSQL与MySQL的MVCC机制');
      assert.equal(cnConv1.messages[0].content, '对比PostgreSQL与MySQL的MVCC机制');

      const cnConv2 = store.getConversation(list.items.find((i) => i.title.includes('Electron')).id);
      assert.equal(cnConv2.title, '如何排查Electron内存泄漏');
      assert.equal(cnConv2.messages[0].content, '如何排查Electron内存泄漏');
    } finally {
      store.close();
    }
  });

  it('缺少会话编号时按内容去重，前一条跳过、顺序变化或分文件导入不会覆盖别的记录', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'missing-id'));
    try {
      const row = (content) => ({ title: '同名', messages: [{ role: 'user', content }] });
      const load = (...conversations) => importBufferIntoStore(db, Buffer.from(JSON.stringify({ conversations })), 'backup.json');
      const first = row('第一段');
      const second = row('第二段');
      assert.equal(load(first, second).imported, 2);
      const id = db.search({ q: '第一段' }).items[0].id;
      db.updateConversation(id, { starred: true });
      assert.equal(load(row('  '), second).skipped, 1);
      assert.equal(db.getConversation(id).messages[0].content, '第一段');
      assert.equal(load(second, { messages: first.messages, title: first.title }).updated, 2);
      assert.equal(load(row('第三段')).imported, 1);
      assert.equal(db.search({ starred: true }).items[0].preview, '第一段');
      assert.equal(load({ ...row('编号零'), externalId: 0 }).imported, 1);
      assert.equal(db.search({ q: '编号零' }).items[0].externalId, '0');
    } finally {
      db.close();
    }
  });

  it('重导自定义备份时保留旧版同一记录的本机标题和新改名', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'custom-title'));
    try {
      const data = { externalId: 'known', title: '原题', messages: [{ role: 'user', content: '起点' }] };
      const { id } = db.upsertConversation({ ...data, platform: 'custom', title: '旧版改名', updatedAt: '2025-10-01T00:00:00Z' });
      const load = item => importBufferIntoStore(db, Buffer.from(JSON.stringify({ conversations: [item] })), 'sample.json');
      assert.equal(load(data).updated, 1);
      assert.equal(db.getConversation(id).title, '旧版改名');
      const newer = { ...data, updatedAt: '2025-10-02T00:00:00Z', title: '来源更新' };
      assert.equal(load(newer).updated, 1);
      assert.equal(db.getConversation(id).title, newer.title);
      db.updateConversation(id, { title: '个人题目' });
      assert.equal(load({ ...data, messages: [{ role: 'user', content: '新正文' }] }).updated, 1);
      const restored = db.getConversation(id);
      assert.equal(restored.title, '个人题目');
      assert.equal(restored.messages[0].content, '新正文');
    } finally {
      db.close();
    }
  });

  it('旧版顺序编号仅在原文和附件唯一对应时沿用，不能覆盖另一份同名记录', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'legacy-identity'));
    try {
      const row = (data, text = '同一句话') => ({
        title: '网页标题', messages: [{ role: 'user', content: text, attachments: [
          { filename: 'note.txt', dataUrl: 'data:text/plain;base64,' + data },
        ] }],
      });
      const old = (key, item) => db.upsertConversation({ ...item, platform: 'custom', externalId: key }).id;
      const load = (...conversations) => importBufferIntoStore(db, Buffer.from(JSON.stringify({ conversations })), 'backup.json');
      const original = row('YWJj');
      const id = old('backup-7', original);
      db.updateConversation(id, { title: '手动名', starred: true });
      const prior = db.getConversation(id);
      const different = row('ZGVm');
      const imported = load(different, original);
      assert.deepEqual([imported.imported, imported.updated], [1, 1]);
      assert.equal(load(original, different).updated, 2);
      const current = db.getConversation(id);
      assert.deepEqual({ ...current, syncedAt: prior.syncedAt }, prior);
      const file = prior.messages[0].attachments[0];
      const local = file.localPath;
      fs.writeFileSync(local, 'bad');
      assert.equal(load(original).updated, 1);
      assert.equal(fs.readFileSync(local, 'utf8'), 'abc');
      fs.unlinkSync(local);
      const reference = row('YWJj');
      reference.messages[0].attachments = [{ filename: 'note.txt', sha256: file.sha256, zipPath: 'attachments/note.txt' }];
      assert.equal(load(reference).skipped, 1);
      assert.equal(db.getConversation(id).messages[0].attachments[0].sha256, file.sha256);
      assert.equal(load(original).updated, 1);
      assert.equal(fs.readFileSync(local, 'utf8'), 'abc');
      assert.equal(db.getConversation(id).title, '手动名');
      assert.equal(db.getConversation(id).starred, true);
      assert.equal(load({ ...original, url: 'https://example.invalid/other' }).imported, 1);
      assert.equal(load({ ...original, externalId: 'provided' }).imported, 1);
      assert.equal(load({ ...original, createdAt: '2020-01-01T00:00:00Z' }).imported, 1);
      const uncertain = row('YWJj', '无法唯一定位');
      old('backup-3', uncertain);
      old('backup-5', uncertain);
      assert.equal(load(uncertain).imported, 1);
      assert.equal(load(uncertain).updated, 1);
      assert.equal(db.search({ q: '无法唯一定位' }).total, 3);
    } finally {
      db.close();
    }
  });

  it('重复导入时缺件或空白记录不能覆盖原对话，同包的完整记录照常导入', () => {
    const store = new MemoDockStore(path.join(tmpRoot, 'reimport-preserve'));
    try {
      const row = {
        id: 'archive', title: '网页标题', current_node: 'q',
        mapping: { q: { id: 'q', message: {
          id: 'turn', author: { role: 'user' }, content: { parts: ['正文'] },
          metadata: { attachments: [{ id: 'file-one', name: 'one.txt' }, { id: 'file-two', name: 'two.txt' }] },
        } } },
      };
      const json = strToU8(JSON.stringify([row]));
      const files = { 'conversations.json': json, 'file-one.txt': strToU8('one'), 'file-two.txt': strToU8('two') };
      const load = (data, name) => importBufferIntoStore(store, Buffer.from(data), name);
      assert.equal(load(zipSync(files), 'all.zip').imported, 1);
      const id = store.getAllConversations()[0].id;
      store.updateConversation(id, { title: '个人标题', tags: ['收藏夹'], starred: true });
      const saved = store.getConversation(id);
      for (const [data, name] of [
        [json, 'conversations.json'],
        [zipSync({ 'conversations.json': json, 'file-one.txt': files['file-one.txt'] }), 'part.zip'],
      ]) {
        const result = load(data, name);
        assert.equal(result.updated, 0);
        assert.equal(result.skipped, 1);
        assert.match(result.errors[0], /完整ZIP/);
        assert.deepEqual(store.getConversation(id), saved);
      }

      const good = { platform: 'chatgpt', externalId: 'other', messages: [{ role: 'user', content: '可导入' }] };
      const empty = { ...good, externalId: 'archive', messages: [{ role: 'user', content: '  ' }] };
      const read = (...conversations) => load(strToU8(JSON.stringify({ conversations })), 'backup.json');
      const mixed = read(empty, good);
      assert.deepEqual([mixed.imported, mixed.updated, mixed.skipped], [1, 0, 1]);
      assert.deepEqual(store.getConversation(id), saved);

      const meta = JSON.parse(strFromU8(unzipSync(exportConversationsZip([saved]))['backup.json'])).conversations[0];
      delete meta.tags;
      delete meta.starred;
      meta.title = '导出标题';
      meta.messages[0].content = '更新后的正文';
      for (const file of meta.messages[0].attachments) file.localPath = 'ignore-this-path';
      assert.equal(read(meta).updated, 1);
      const updated = store.getConversation(id);
      assert.deepEqual([updated.title, updated.tags, updated.starred], ['个人标题', ['收藏夹'], true]);
      assert.equal(updated.messages[0].content, '更新后的正文');
      assert.deepEqual(updated.messages[0].attachments.map((a) => fs.readFileSync(a.localPath, 'utf8')).sort(), ['one', 'two']);
      meta.messages[0].attachments[0].sha256 = 'a'.repeat(64);
      assert.equal(read(meta).skipped, 1);
      assert.deepEqual(store.getConversation(id), updated);
      assert.equal(load(zipSync(files), 'all.zip').updated, 1);
      assert.equal(store.getConversation(id).title, '个人标题');
    } finally {
      store.close();
    }
  });

  it('备份ZIP缺件或原件与摘要不符时保留已有对话，完整备份可恢复本机损坏的文件', () => {
    const db = new MemoDockStore(path.join(tmpRoot, 'verified-archive'));
    try {
      const { id } = db.upsertConversation({
        platform: 'custom', externalId: 'archive', title: '原始内容',
        messages: [{ role: 'user', content: '原文', attachments: [{ filename: 'sample.txt', dataUrl: 'data:text/plain,original' }] }],
      });
      const original = Buffer.from(exportConversationsZip(db.getAllConversations()));
      const unpacked = unzipSync(original);
      const key = Object.keys(unpacked).find((name) => name.startsWith('attachments/'));
      assert.ok(key);
      db.updateConversation(id, { title: '导入前' });
      for (const replacement of [null, strToU8('modified')]) {
        const files = { ...unpacked };
        if (replacement) files[key] = replacement;
        else delete files[key];
        const result = importBufferIntoStore(db, Buffer.from(zipSync(files)), 'archive.zip');
        assert.equal(result.updated, 0);
        assert.equal(result.skipped, 1);
        assert.match(result.errors[0], /sample\.txt/);
        assert.equal(db.getConversation(id).title, '导入前');
      }
      const local = db.getConversation(id).messages[0].attachments[0].localPath;
      fs.writeFileSync(local, 'modified');
      const restored = importBufferIntoStore(db, original, 'archive.zip');
      assert.equal(restored.updated, 1);
      assert.deepEqual(restored.errors, []);
      assert.equal(fs.readFileSync(local, 'utf8'), 'original');
      assert.deepEqual(unzipSync(exportConversationsZip(db.getAllConversations()))[key], unpacked[key]);
    } finally {
      db.close();
    }
  });

  it('completes 100% byte-identical lossless MemoDock ZIP export & re-import round-trip including binary attachments', () => {
    const srcStore = new MemoDockStore(path.join(tmpRoot, 'roundtrip-src'));
    const dstStore = new MemoDockStore(path.join(tmpRoot, 'roundtrip-dst'));

    try {
      const id1 = srcStore.upsertConversation({
        externalId: 'rt-1',
        platform: 'deepseek',
        title: 'K8s滚动升级零停机实践',
        url: 'https://chat.deepseek.com/a/chat/s/rt-1',
        model: 'deepseek-r1',
        workspaceCwd: '/Users/dev/k8s-ops',
        tags: ['运维', 'K8s'],
        starred: true,
        createdAt: '2026-12-10T01:00:00.000Z',
        updatedAt: '2026-12-10T01:30:00.000Z',
        messages: [
          {
            role: 'user',
            content: '如何配置readinessProbe和preStop避免502？附拓扑图与规范PDF',
            attachments: [
              {
                filename: 'k8s-topology.png',
                mimeType: 'image/png',
                dataUrl: SAMPLE_PNG_DATA_URL,
              },
              {
                filename: 'rollout-policy.pdf',
                mimeType: 'application/pdf',
                dataUrl: SAMPLE_PDF_DATA_URL,
              },
            ],
          },
          {
            role: 'assistant',
            thinking: '需要结合Endpoints摘除异步延迟，建议preStop sleep 5秒。',
            content: '配置`preStop`钩子等待流量摘除，同时设置`maxUnavailable: 0`。',
          },
        ],
      }).id;

      const id2 = srcStore.upsertConversation({
        externalId: 'rt-2',
        platform: 'antigravity',
        title: 'GEO前后端联调清单',
        model: 'gemini-2.5-pro',
        tags: ['GEO'],
        starred: false,
        messages: [
          { role: 'user', content: '整理本次4.2版本前后端联调要点' },
          { role: 'assistant', content: '1. 接口字段对齐\n2. 权限拦截校验' },
        ],
      }).id;

      const allConvs = srcStore.getAllConversations();
      assert.equal(allConvs.length, 2);

      // Export Markdown check
      const md = exportConversationMarkdown(srcStore.getConversation(id1));
      assert.ok(md.includes('title: "K8s滚动升级零停机实践"'));
      assert.ok(md.includes('<details><summary>思考过程</summary>'));

      // Export ZIP & verify binary attachments are packaged under attachments/
      const zipUint8 = exportConversationsZip(allConvs);
      const unzipped = unzipSync(zipUint8);
      const fileNames = Object.keys(unzipped);
      assert.ok(fileNames.includes('backup.json'));
      assert.equal(fileNames.filter((n) => n.startsWith('markdown/') && n.endsWith('.md')).length, 2);
      const zipAttachments = fileNames.filter((n) => n.startsWith('attachments/'));
      assert.equal(zipAttachments.length, 2, 'ZIP export must bundle both binary attachments');

      const backupJson = JSON.parse(strFromU8(unzipped['backup.json']));
      assert.equal(backupJson.format, 'memodock-backup');
      assert.equal(backupJson.count, 2);

      // Re-import into fresh empty store -> assert 100% byte-identical binary restoration
      const impRes = importBufferIntoStore(dstStore, Buffer.from(zipUint8), 'memodock-export.zip', 'auto');
      assert.equal(impRes.detectedFormat, 'memodock');
      assert.equal(impRes.imported, 2);
      assert.equal(impRes.errors.length, 0);

      const restored1 = dstStore.getConversation(id1);
      const restored2 = dstStore.getConversation(id2);
      assert.ok(restored1 && restored2);
      assert.equal(restored1.title, 'K8s滚动升级零停机实践');
      assert.equal(restored1.starred, true);
      assert.deepEqual(restored1.tags, ['运维', 'K8s']);
      assert.equal(restored1.workspaceCwd, '/Users/dev/k8s-ops');
      assert.equal(restored1.attachmentCount, 2);
      assert.equal(restored1.messages[1].thinking, '需要结合Endpoints摘除异步延迟，建议preStop sleep 5秒。');

      const restoredPng = restored1.messages[0].attachments.find((a) => a.filename === 'k8s-topology.png');
      const restoredPdf = restored1.messages[0].attachments.find((a) => a.filename === 'rollout-policy.pdf');
      assert.ok(restoredPng && restoredPdf);
      assert.ok(restoredPng.localPath.startsWith(dstStore.attachmentsDir));
      assert.ok(restoredPdf.localPath.startsWith(dstStore.attachmentsDir));
      assert.deepEqual(
        fs.readFileSync(restoredPng.localPath),
        SAMPLE_PNG_BYTES,
        'PNG attachment must be 100% byte-identical after ZIP round-trip'
      );
      assert.deepEqual(
        fs.readFileSync(restoredPdf.localPath),
        SAMPLE_PDF_BYTES,
        'PDF attachment must be 100% byte-identical after ZIP round-trip'
      );
      assert.equal(
        restoredPng.sha256,
        crypto.createHash('sha256').update(SAMPLE_PNG_BYTES).digest('hex')
      );
      assert.equal(
        restoredPdf.sha256,
        crypto.createHash('sha256').update(SAMPLE_PDF_BYTES).digest('hex')
      );

      assert.equal(restored2.platform, 'antigravity');
      assert.equal(restored2.messages[1].content, '1. 接口字段对齐\n2. 权限拦截校验');
    } finally {
      srcStore.close();
      dstStore.close();
    }
  });

  it('recovers cached ZCode sessions and WorkBuddy titles without replacing chat text', () => {
    const zcodeDbPath = path.join(tmpRoot, 'parts.sqlite');
    const workbuddyDir = path.join(tmpRoot, 'wb-titles');
    const roots = { zcodeDbPath, workbuddyDir };
    const store = new MemoDockStore(path.join(tmpRoot, 'repair'));
    const db = new DatabaseSync(zcodeDbPath);
    try {
      db.exec(`
        CREATE TABLE session(id TEXT PRIMARY KEY,title TEXT,directory TEXT,time_created INTEGER,time_updated INTEGER,time_deleted INTEGER);
        CREATE TABLE message(id TEXT PRIMARY KEY,session_id TEXT,time_created INTEGER,data TEXT,sequence INTEGER);
        CREATE TABLE part(id TEXT PRIMARY KEY,session_id TEXT,message_id TEXT,data TEXT,sequence INTEGER);
        INSERT INTO session VALUES('A','Atlas','/atlas',10,14,NULL),('B','Broken','/other',10,14,NULL);
        INSERT INTO message VALUES('a1','A',11,'{"role":"user"}',1),('a2','A',12,'{"role":"assistant"}',2),('b','B',10,'{"role":"user"}',1);
        INSERT INTO part VALUES('p0','A','a1','{"type":"text","text":"hidden","synthetic":true}',0),
          ('p1','A','a1','{"type":"text","text":"offline?"}',1),('p2','A','a2','{"type":"reasoning","text":"why"}',1),
          ('p3','A','a2','{"type":"text","text":"second"}',3),('p4','A','a2','{"type":"text","text":"first"}',2),
          ('p5','B','b','{',1);
      `);
      fs.mkdirSync(workbuddyDir);
      const raw = '<system-reminder data-role="system">fixture</system-reminder>\n<user_query>\n要离线地图\n</user_query>';
      const file = path.join(workbuddyDir, 'example.jsonl');
      fs.writeFileSync(file, JSON.stringify({ sessionId: 'demo', role: 'user', content: raw }) + '\n');
      store.setSourceScanMtime(zcodeDbPath, fs.statSync(zcodeDbPath).mtimeMs, 'empty');
      const sync = () => syncLocalAgents(store, { roots, only: ['zcode', 'workbuddy'] });
      const result = sync();
      assert.equal(result.totalSynced, 2);
      assert.equal(store.getSourceScanRecord(zcodeDbPath)?.status, 'partial');
      const z = store.getConversation(store.search({ platform: 'zcode' }).items[0].id);
      assert.deepEqual(z.messages.map(m => m.content), ['offline?', 'first\nsecond']);
      assert.equal(z.messages[1].thinking, 'why');
      const chat = store.search({ platform: 'workbuddy' }).items[0];
      assert.equal(chat.title, '要离线地图');
      assert.equal(chat.preview, '要离线地图');
      store.updateConversation(chat.id, { title: '<user_query> 要离线地图 </user_query>' });
      sync();
      assert.equal(store.getConversation(chat.id).title, '要离线地图');
      store.updateConversation(chat.id, { title: '<query>手动命名</query>' });
      sync();
      assert.equal(store.getConversation(chat.id).title, '<query>手动命名</query>');
      store.updateConversation(chat.id, { title: '<system-reminder data-role="system">fixture' });
      fs.renameSync(file, file + '.bak');
      db.exec(`UPDATE part SET data='{"type":"text","text":"recovered"}' WHERE id='p5'`);
      assert.equal(sync().totalSynced, 1);
      assert.equal(store.getConversation(z.id).syncedAt, z.syncedAt);
      assert.equal(store.getConversation(chat.id).title, '要离线地图');
      assert.equal(store.getConversation(chat.id).messages[0].content, raw);
      assert.equal(store.search({ platform: 'zcode' }).total, 2);
      assert.equal(sync().totalSynced, 0);
    } finally {
      db.close();
      store.close();
    }
  });

  it('reassembles archived Codex volumes, respects the exact cutoff and preserves the old chat on a broken link', () => {
    const codexSessionsDir = fs.mkdtempSync(path.join(tmpRoot, 'codex-parts-'));
    const store = new MemoDockStore(path.join(tmpRoot, 'codex-parts-db'));
    const id = crypto.randomUUID(), thread = crypto.randomUUID();
    const name = (n, suffix) => path.join(codexSessionsDir, 'rollout-2026-12-21T10-00-0' + n + '-' + id + suffix + '.jsonl');
    const head = (ordinal, parent, size) => JSON.stringify({
      type: 'session_meta', ordinal, payload: { session_id: id, cwd: '/atlas',
        history_base: parent ? { thread_id: parent, end_byte_offset: size, end_ordinal_exclusive: ordinal } : null },
    }) + '\n';
    const msg = (ordinal, text) => JSON.stringify({ type: 'response_item', ordinal,
      payload: { type: 'message', role: 'user', content: [{ type: 'input_text', text }] } }) + '\n';
    const first = head(0) + msg(1, '第一问');
    const second = head(2, id, Buffer.byteLength(first)) + msg(3, '接着说');
    const leaf = name(3, '_' + crypto.randomUUID());
    const sync = () => syncLocalAgents(store, { roots: { codexSessionsDir }, only: ['codex'] });
    try {
      fs.writeFileSync(name(1, '') + '.zst', zlib.zstdCompressSync(first + msg(2, 'withdrawn')));
      fs.writeFileSync(name(2, '_' + thread) + '.zst', zlib.zstdCompressSync(second + msg(4, 'withdrawn')));
      fs.writeFileSync(leaf, head(4, thread, Buffer.byteLength(second)) + msg(5, '最后一问'));
      fs.writeFileSync(path.join(codexSessionsDir, 'sub.jsonl.zst'), zlib.zstdCompressSync(JSON.stringify({
        type: 'session_meta', payload: { id: 'child', session_id: id, source: { subagent: {} } },
      }) + '\n' + msg(1, 'subagent')));
      assert.equal(sync().totalSynced, 1);
      assert.equal(sync().totalSynced, 0);
      const chat = () => store.getConversation(store.search({ platform: 'codex' }).items[0].id);
      assert.deepEqual(chat().messages.map(m => m.content), ['第一问', '接着说', '最后一问']);
      fs.writeFileSync(leaf, head(4, thread, Buffer.byteLength(second) - 1) + msg(5, 'conflict'));
      fs.utimesSync(leaf, new Date(5000), new Date(5000));
      assert.equal(sync().results.find(r => r.agent === 'codex').errors.length, 1);
      assert.deepEqual(chat().messages.map(m => m.content), ['第一问', '接着说', '最后一问']);
    } finally {
      store.close();
    }
  });

  it('detects & collects all 15 local agents (incl. Antigravity transcript_full merge, DSH multi-frame zstd, WorkBuddy, ZCode, Qwen Work) with source_scan_cache empty-file skip', () => {
    const fixtureRoot = path.join(tmpRoot, 'agent-fixtures');
    const agDir1 = path.join(fixtureRoot, 'ag', 'conv-ag-1234', '.system_generated', 'logs');
    const agEmptyDir = path.join(fixtureRoot, 'ag', 'conv-ag-empty', '.system_generated', 'logs');
    const codexDir = path.join(fixtureRoot, 'codex', '2026', '12', '17');
    const claudeDir = path.join(fixtureRoot, 'claude', 'proj-demo');
    const geminiDir = path.join(fixtureRoot, 'gemini', 'hash-abc', 'chats');
    const cursorDir1 = path.join(fixtureRoot, 'cursor', 'ws-001');
    const cursorDir2 = path.join(fixtureRoot, 'cursor', 'ws-002');
    const opencodeDir = path.join(fixtureRoot, 'opencode', 'session');
    const dshDir1 = path.join(fixtureRoot, 'dsh', 'ses-dsh-main');
    const dshSubDir = path.join(fixtureRoot, 'dsh', 'ses-dsh-subagent');
    const workbuddyDir = path.join(fixtureRoot, 'workbuddy', 'proj-wb');
    const zcodeDir = path.join(fixtureRoot, 'zcode', 'db');
    const qwenWorkDir = path.join(fixtureRoot, 'qwenwork', 'sessions');

    for (const d of [
      agDir1,
      agEmptyDir,
      codexDir,
      claudeDir,
      geminiDir,
      cursorDir1,
      cursorDir2,
      opencodeDir,
      dshDir1,
      dshSubDir,
      workbuddyDir,
      zcodeDir,
      qwenWorkDir,
    ]) {
      fs.mkdirSync(d, { recursive: true });
    }

    // 1a. Antigravity transcript.jsonl (with <truncated) + sibling transcript_full.jsonl (complete untruncated!)
    const agFile = path.join(agDir1, 'transcript.jsonl');
    const agFullFile = path.join(agDir1, 'transcript_full.jsonl');
    const fullAssistantAnswer =
      '已定位到同步扫描目录深度过大导致的启动延迟，并完整输出300字架构整改方案：' +
      '核心改造点包括引入source_scan_cache缓存空文件与子Agent会话、启用WAL并发忙等重试。';

    fs.writeFileSync(
      agFile,
      [
        JSON.stringify({
          step_index: 0,
          type: 'USER_INPUT',
          source: 'SYSTEM_INTERNAL',
          content: 'internal noise should be ignored',
          created_at: '2026-12-17T01:00:00.000Z',
        }),
        JSON.stringify({
          step_index: 1,
          type: 'USER_INPUT',
          source: 'USER_EXPLICIT',
          content: '<USER_REQUEST>帮我排查Antigravity插件加载慢的问题</USER_REQUEST>',
          created_at: '2026-12-17T01:00:01.000Z',
        }),
        JSON.stringify({
          step_index: 2,
          type: 'PLANNER_RESPONSE',
          source: 'MODEL',
          model: 'gemini-2.5-pro',
          thinking: '先检查启动耗时钩子',
          content: '已定位到同步扫描目录深度过大... <truncated 200 chars>',
          truncated_fields: ['content'],
          created_at: '2026-12-17T01:00:10.000Z',
        }),
      ].join('\n'),
      'utf-8'
    );
    fs.writeFileSync(
      agFullFile,
      [
        JSON.stringify({
          step_index: 0,
          type: 'USER_INPUT',
          source: 'SYSTEM_INTERNAL',
          content: 'internal noise should be ignored',
          created_at: '2026-12-17T01:00:00.000Z',
        }),
        JSON.stringify({
          step_index: 1,
          type: 'USER_INPUT',
          source: 'USER_EXPLICIT',
          content: '<USER_REQUEST>帮我排查Antigravity插件加载慢的问题</USER_REQUEST>',
          created_at: '2026-12-17T01:00:01.000Z',
        }),
        JSON.stringify({
          step_index: 2,
          type: 'PLANNER_RESPONSE',
          source: 'MODEL',
          model: 'gemini-2.5-pro',
          thinking: '先检查启动耗时钩子',
          content: fullAssistantAnswer,
          created_at: '2026-12-17T01:00:10.000Z',
        }),
      ].join('\n'),
      'utf-8'
    );

    // 1b. Antigravity system-only (no USER_EXPLICIT) transcript -> cached as 'empty' & skipped on 2nd sync
    const agEmptyFile = path.join(agEmptyDir, 'transcript.jsonl');
    fs.writeFileSync(
      agEmptyFile,
      JSON.stringify({
        step_index: 0,
        type: 'USER_INPUT',
        source: 'SYSTEM_INTERNAL',
        content: 'pure subagent internal prompt',
        created_at: '2026-12-17T01:05:00.000Z',
      }),
      'utf-8'
    );

    // 2. Codex rollout jsonl
    const codexFile = path.join(codexDir, 'rollout-2026-12-17.jsonl');
    fs.writeFileSync(
      codexFile,
      [
        JSON.stringify({
          timestamp: '2026-12-17T02:00:00.000Z',
          type: 'session_meta',
          payload: { session_id: 'codex-ses-888', cwd: '/Users/dev/backend-api' },
        }),
        JSON.stringify({
          timestamp: '2026-12-17T02:00:01.000Z',
          type: 'turn_context',
          payload: { model: 'o3-mini', cwd: '/Users/dev/backend-api' },
        }),
        JSON.stringify({
          timestamp: '2026-12-17T02:00:02.000Z',
          type: 'response_item',
          ordinal: 1,
          payload: {
            type: 'message',
            role: 'user',
            content: [
              { type: 'input_text', text: '<environment_context><cwd>/Users/dev</cwd></environment_context>' },
              { type: 'input_text', text: '# AGENTS.md instructions for repo' },
              { type: 'input_text', text: '给订单查询接口加上索引优化和缓存' },
            ],
          },
        }),
        JSON.stringify({
          timestamp: '2026-12-17T02:00:15.000Z',
          type: 'response_item',
          ordinal: 2,
          payload: {
            type: 'message',
            role: 'assistant',
            content: [{ type: 'output_text', text: '已为orders表添加(user_id, created_at)联合索引。' }],
          },
        }),
      ].join('\n'),
      'utf-8'
    );

    // 3. Claude Code project jsonl + agent subfile (ignored)
    const claudeFile = path.join(claudeDir, 'claude-ses-001.jsonl');
    fs.writeFileSync(
      claudeFile,
      [
        JSON.stringify({ type: 'custom-title', customTitle: 'Claude重构认证中间件', sessionId: 'claude-ses-001' }),
        JSON.stringify({
          type: 'user',
          isMeta: true,
          sessionId: 'claude-ses-001',
          message: { content: 'meta message must be skipped' },
        }),
        JSON.stringify({
          type: 'user',
          sessionId: 'claude-ses-001',
          cwd: '/Users/dev/auth-svc',
          timestamp: '2026-12-17T03:00:00.000Z',
          uuid: 'u-1',
          message: { content: '把JWT校验重构为支持JWKS轮换' },
        }),
        JSON.stringify({
          type: 'assistant',
          sessionId: 'claude-ses-001',
          timestamp: '2026-12-17T03:00:12.000Z',
          uuid: 'a-1',
          message: {
            model: 'claude-sonnet-4',
            content: [
              { type: 'thinking', thinking: '需要使用kid匹配公钥并加TTL缓存' },
              { type: 'text', text: '已完成JWKS客户端封装与密钥热轮换支持。' },
            ],
          },
        }),
      ].join('\n'),
      'utf-8'
    );
    fs.writeFileSync(
      path.join(claudeDir, 'agent-sidecar.jsonl'),
      JSON.stringify({ type: 'user', message: { content: 'subagent file should be skipped' } }),
      'utf-8'
    );

    // 4. Gemini CLI json
    const geminiFile = path.join(geminiDir, 'session-2026-12-17.json');
    fs.writeFileSync(
      geminiFile,
      JSON.stringify({
        sessionId: 'gem-cli-777',
        model: 'gemini-2.5-flash',
        startTime: '2026-12-17T04:00:00.000Z',
        lastUpdated: '2026-12-17T04:05:00.000Z',
        messages: [
          { id: '1', type: 'user', content: '用Shell脚本统计Nginx 5xx错误占比', timestamp: '2026-12-17T04:00:00.000Z' },
          { id: '2', type: 'gemini', content: '可以使用awk按状态码聚合统计。', timestamp: '2026-12-17T04:01:00.000Z' },
        ],
      }),
      'utf-8'
    );

    // 5a. Cursor ItemTable chatdata
    const cursorDbPath1 = path.join(cursorDir1, 'state.vscdb');
    const cdb1 = new DatabaseSync(cursorDbPath1);
    try {
      cdb1.exec('CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)');
      cdb1.prepare('INSERT INTO ItemTable (key, value) VALUES (?, ?)').run(
        'workbench.panel.aichat.view.aichat.chatdata',
        JSON.stringify({
          tabs: [
            {
              tabId: 'cursor-tab-1',
              isArchived: false,
              chatTitle: 'Cursor调试Vite构建产物',
              bubbles: [
                { id: 'b1', type: 'user', text: 'Vite打包后chunk体积太大怎么拆分？' },
                { id: 'b2', type: 'ai', text: '可以通过rollupOptions.output.manualChunks拆分vendor。' },
              ],
            },
          ],
        })
      );
    } finally {
      cdb1.close();
    }

    // 5b. Cursor cursorDiskKV composerData
    const cursorDbPath2 = path.join(cursorDir2, 'state.vscdb');
    const cdb2 = new DatabaseSync(cursorDbPath2);
    try {
      cdb2.exec('CREATE TABLE cursorDiskKV (key TEXT PRIMARY KEY, value TEXT)');
      cdb2.prepare('INSERT INTO cursorDiskKV (key, value) VALUES (?, ?)').run(
        'composerData:comp-99',
        JSON.stringify({
          composerId: 'comp-99',
          isArchived: true,
          name: 'Cursor Composer重构',
          fullConversationHeadersOnly: [
            { bubbleId: 'bub-u1', type: 1 },
            { bubbleId: 'bub-a1', type: 2 },
          ],
        })
      );
      cdb2.prepare('INSERT INTO cursorDiskKV (key, value) VALUES (?, ?)').run(
        'bubbleId:comp-99:bub-u1',
        JSON.stringify({ type: 1, text: '帮我把组件拆分成独立hooks' })
      );
      cdb2.prepare('INSERT INTO cursorDiskKV (key, value) VALUES (?, ?)').run(
        'bubbleId:comp-99:bub-a1',
        JSON.stringify({ type: 2, text: '已抽离useConversationList自定义Hook。' })
      );
    } finally {
      cdb2.close();
    }

    // 6. OpenCode session json
    const opencodeFile = path.join(opencodeDir, 'ses-open-1.json');
    fs.writeFileSync(
      opencodeFile,
      JSON.stringify({
        id: 'oc-ses-1',
        time: { archived: 1797500000000 },
        title: 'OpenCode终端测试会话',
        messages: [
          { id: '1', role: 'user', content: '帮我写一个Makefile构建目标' },
          { id: '2', role: 'assistant', content: '已添加build、test与clean伪目标。' },
        ],
      }),
      'utf-8'
    );

    // 7a. DeepSeek Harness multi-frame concatenated .jsonl.zstd
    const dshFrame1 = [
      JSON.stringify({
        type: 'session',
        id: 'dsh-main-001',
        cwd: '/Users/dev/dsh-app',
        delegationDepth: 0,
        createdAt: '2026-12-17T05:00:00.000Z',
      }),
      JSON.stringify({
        type: 'session/title',
        data: { title: 'DeepSeek Harness流式协议联调', source: { kind: 'provider' } },
      }),
      JSON.stringify({
        type: 'user/message',
        seq: 1,
        time: '2026-12-17T05:00:01.000Z',
        data: { source: { kind: 'agent-instructions' }, content: 'internal prompt must be filtered' },
      }),
      JSON.stringify({
        type: 'user/message',
        seq: 2,
        time: '2026-12-17T05:00:02.000Z',
        data: { source: { kind: 'user' }, content: [{ type: 'text', text: '验证Streamable HTTP MCP多帧Zstd解析' }] },
      }),
    ].join('\n') + '\n';

    const dshFrame2 =
      JSON.stringify({
        type: 'assistant/message',
        seq: 3,
        time: '2026-12-17T05:00:08.000Z',
        data: {
          message: {
            id: 'dsh-msg-a1',
            source: { model: 'deepseek-reasoner' },
            content: [
              { type: 'reasoning', text: '多帧concatenated zstd需要按0x28B52FFD帧头边界分段解压。' },
              { type: 'text', text: '已完成DeepSeek Harness多帧Zstd流式解压器与MCP接入验证。' },
            ],
          },
        },
      }) + '\n';

    const dshZstdFile = path.join(dshDir1, 'session.v4.jsonl.zstd');
    fs.writeFileSync(
      dshZstdFile,
      Buffer.concat([
        zlib.zstdCompressSync(Buffer.from(dshFrame1, 'utf-8')),
        zlib.zstdCompressSync(Buffer.from(dshFrame2, 'utf-8')),
      ])
    );

    // 7b. DeepSeek Harness delegated subagent session (delegationDepth: 1 -> must be skipped & cached as empty!)
    const dshSubFile = path.join(dshSubDir, 'session.v4.jsonl');
    fs.writeFileSync(
      dshSubFile,
      [
        JSON.stringify({ type: 'session', id: 'dsh-sub-999', delegationDepth: 1, parentSessionId: 'dsh-main-001' }),
        JSON.stringify({ type: 'user/message', data: { source: { kind: 'user' }, content: '子代理任务应跳过' } }),
      ].join('\n'),
      'utf-8'
    );

    // 8. WorkBuddy JSONL session
    const wbFile = path.join(workbuddyDir, 'wb-ses-01.jsonl');
    fs.writeFileSync(
      wbFile,
      [
        JSON.stringify({
          sessionId: 'wb-ses-01',
          title: 'WorkBuddy周报自动聚合',
          cwd: '/Users/dev/workbuddy',
          model: 'hunyuan-turbo',
          role: 'user',
          content: '帮我整理本周GEO项目交付清单',
          timestamp: '2026-12-17T06:00:00.000Z',
        }),
        JSON.stringify({
          sessionId: 'wb-ses-01',
          role: 'assistant',
          content: '已汇总前后端联调、性能优化与回归验证三项核心交付。',
          timestamp: '2026-12-17T06:01:00.000Z',
        }),
      ].join('\n'),
      'utf-8'
    );

    // 9. ZCode SQLite db.sqlite
    const zcodeDbPath = path.join(zcodeDir, 'db.sqlite');
    const zdb = new DatabaseSync(zcodeDbPath);
    try {
      zdb.exec(`
        CREATE TABLE sessions (
          id TEXT PRIMARY KEY,
          title TEXT,
          cwd TEXT,
          model TEXT,
          created_at TEXT,
          updated_at TEXT
        );
        CREATE TABLE messages (
          id INTEGER PRIMARY KEY,
          session_id TEXT,
          role TEXT,
          content TEXT,
          thinking TEXT,
          created_at TEXT
        );
      `);
      zdb
        .prepare('INSERT INTO sessions (id, title, cwd, model, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)')
        .run('zc-01', 'ZCode脚本重构', '/Users/dev/zcode-repo', 'glm-4.5', '2026-12-17T07:00:00.000Z', '2026-12-17T07:05:00.000Z');
      zdb
        .prepare('INSERT INTO messages (id, session_id, role, content, thinking, created_at) VALUES (?, ?, ?, ?, ?, ?)')
        .run(1, 'zc-01', 'user', '用Python重构数据清洗脚本', '', '2026-12-17T07:00:05.000Z');
      zdb
        .prepare('INSERT INTO messages (id, session_id, role, content, thinking, created_at) VALUES (?, ?, ?, ?, ?, ?)')
        .run(2, 'zc-01', 'assistant', '已替换为流式生成器实现，内存占用下降80%。', '考虑大文件OOM风险', '2026-12-17T07:01:00.000Z');
    } finally {
      zdb.close();
    }

    // 10. Qwen Work session json (+ settings.json ignored)
    const qwenFile = path.join(qwenWorkDir, 'qwen-ses-01.json');
    fs.writeFileSync(
      qwenFile,
      JSON.stringify({
        sessionId: 'qwen-work-01',
        title: '千问办公合同要点提取',
        model: 'qwen3-max',
        cwd: '/Users/dev/docs',
        messages: [
          { id: '1', role: 'user', content: '提取这份SLA协议中的违约赔付条款' },
          { id: '2', role: 'assistant', content: '可用性低于99.9%时按月服务费10%抵扣。' },
        ],
      }),
      'utf-8'
    );
    fs.writeFileSync(path.join(qwenWorkDir, 'settings.json'), '{"theme":"light"}', 'utf-8');

    const hermesDbPath = path.join(fixtureRoot, 'state.db');
    const hermes = new DatabaseSync(hermesDbPath);
    hermes.exec(`CREATE TABLE sessions(id TEXT PRIMARY KEY, source TEXT, title TEXT, cwd TEXT, model TEXT, started_at REAL, hidden INTEGER);
      CREATE TABLE messages(id INTEGER PRIMARY KEY, session_id TEXT, role TEXT, content TEXT, timestamp REAL, active INTEGER, compacted INTEGER, display_order INTEGER, display_kind TEXT, display_metadata TEXT, _compressed_summary INTEGER DEFAULT 0);
      INSERT INTO sessions VALUES ('h1','cli','Hermes Atlas','/atlas','local',1765000000,0), ('h2','cli','Hidden','/atlas','local',1765000000,1);`);
    const add = hermes.prepare('INSERT INTO messages(session_id,role,content,timestamp,active,compacted,display_order,display_kind,display_metadata) VALUES(?,?,?,1765000001,?,?,?,?,?)');
    add.run('h1', 'user', 'Before compression', 0, 1, 1, null, null);
    add.run('h1', 'assistant', 'Previous draft', 0, 1, 2, null, null);
    add.run('h1', 'assistant', 'Atlas response', 1, 0, 2, null, null);
    add.run('h1', 'tool', 'Tool output', 1, 0, 3, null, null);
    add.run('h1', 'user', 'Superseded private text', 0, 1, 4, null, null);
    add.run('h1', 'user', 'Private instruction', 1, 0, 4, 'hidden', null);
    add.run('h1', 'user', 'Model only', 1, 0, 5, null, '{"model_only":true}');
    add.run('h1', 'user', '\0json:[{"type":"text","text":"Atlas next"}]', 1, 0, 6, null, null);
    add.run('h2', 'user', 'Hidden question', 1, 0, 1, null, null);
    hermes.close();

    const grokBotDir = path.join(fixtureRoot, 'grok-export');
    fs.mkdirSync(grokBotDir);
    fs.writeFileSync(path.join(grokBotDir, 'chat.json'), JSON.stringify({
      conversationId: 'grok-local',
      responses: [
        { sender: 'human', message: '查看归档' },
        { response: { sender: 'grok', message: '已打开本地归档' } },
      ],
    }));
    const piSessionsDir = path.join(fixtureRoot, 'pi');
    const ompSessionsDir = path.join(fixtureRoot, 'omp');
    fs.mkdirSync(ompSessionsDir);
    fs.writeFileSync(path.join(ompSessionsDir, 'changes.jsonl'), '{}');
    fs.writeFileSync(path.join(ompSessionsDir, 'branch.jsonl'), [
      { type: 'title', title: '地图', v: 1 },
      { type: 'session', version: 3, id: 'p1', cwd: '/atlas' },
      { type: 'message', id: 'a', parentId: null, message: { role: 'user', content: '离线时怎么办' } },
      { type: 'message', id: 'b', parentId: 'a', message: { role: 'assistant', content: '旧方案' } },
      { type: 'model_change', id: 'c', parentId: 'a', model: 'local/model' },
      { type: 'message', id: 'd', parentId: 'c', message: { role: 'assistant', content: '显示离线地图' } },
      { type: 'title_change', id: 'e', parentId: 'd', title: '离线地图' },
    ].map(row => JSON.stringify(row)).join('\n'));
    const traeCnDir = path.join(fixtureRoot, 'trae-cn');
    fs.mkdirSync(piSessionsDir);
    fs.mkdirSync(traeCnDir);
    fs.writeFileSync(path.join(piSessionsDir, 'branch.jsonl'), [
      { type: 'session', version: 3, id: 'p1', cwd: '/atlas' },
      { type: 'message', id: 'a', parentId: null, message: { role: 'user', content: '地图离线加载' } },
      { type: 'message', id: 'b', parentId: 'a', message: { role: 'assistant', content: '旧分支' } },
      { type: 'message', id: 'c', parentId: 'a', message: { role: 'assistant', content: [{ type: 'text', text: '加载本地地图' }] } },
      { type: 'session_info', id: 'd', parentId: 'c', name: '地图设计' },
    ].map(row => JSON.stringify(row)).join('\n'));
    fs.writeFileSync(path.join(traeCnDir, 'example.md'), '# Atlas\n## 用户\n怎样离线？\n## Trae CN\n保存瓦片。\n');
    const roots = {
      piSessionsDir,
      ompSessionsDir,
      traeCnDir,
      grokBotDir,
      antigravityBrainDir: path.join(fixtureRoot, 'ag'),
      codexSessionsDir: path.join(fixtureRoot, 'codex'),
      claudeProjectsDir: path.join(fixtureRoot, 'claude'),
      geminiCliDir: path.join(fixtureRoot, 'gemini'),
      cursorStorageDir: path.join(fixtureRoot, 'cursor'),
      opencodeStorageDir: path.join(fixtureRoot, 'opencode'),
      deepseekHarnessDir: path.join(fixtureRoot, 'dsh'),
      workbuddyDir: path.join(fixtureRoot, 'workbuddy'),
      zcodeDbPath,
      hermesDbPath,
      qwenWorkDir: path.join(fixtureRoot, 'qwenwork'),
    };

    const store = new MemoDockStore(path.join(tmpRoot, 'collectors-store'));
    try {
      // Pre-sync detection covers ALL 15 local agents
      const preDetect = detectLocalAgents(store, { roots });
      assert.equal(preDetect.length, 15, 'detectLocalAgents must return all 15 local agents');
      for (const status of preDetect) {
        assert.equal(status.exists, true, `${status.agent} root should exist`);
        assert.ok(status.detectedFiles >= 1, `${status.agent} should detect files`);
        assert.equal(status.syncedConversations, 0);
      }

      // First sync: 14 single-conv agents + 2 Cursor DBs = 16 synced conversations
      const first = syncLocalAgents(store, { roots });
      assert.equal(first.totalSynced, 16);
      const pi = store.getConversation(store.search({ platform: 'pi' }).items[0].id);
      assert.equal(pi.title, '地图设计');
      assert.deepEqual(pi.messages.map(m => m.content), ['地图离线加载', '加载本地地图']);
      const omp = store.getConversation(store.search({ platform: 'omp' }).items[0].id);
      assert.equal(omp.title, '离线地图');
      assert.equal(omp.model, 'local/model');
      assert.deepEqual(omp.messages.map(m => m.content), ['离线时怎么办', '显示离线地图']);
      assert.equal(preDetect.find(s => s.agent === 'omp').detectedFiles, 1);
      const trae = store.getConversation(store.search({ platform: 'trae_cn' }).items[0].id);
      assert.deepEqual(trae.messages.map(m => m.content), ['怎样离线？', '保存瓦片。']);
      const fromHermes = store.search({ platform: 'hermes' });
      assert.equal(fromHermes.total, 1);
      const imported = store.getConversation(fromHermes.items[0].id);
      assert.equal(imported.workspaceCwd, '/atlas');
      assert.deepEqual(imported.messages.map(m => m.content), ['Before compression', 'Atlas response', 'Atlas next']);
      for (const item of first.results) {
        assert.equal(item.errors.length, 0, `${item.agent} had errors: ${item.errors.join('; ')}`);
        const expected = item.agent === 'cursor' ? 2 : 1;
        assert.equal(item.synced, expected, `${item.agent} expected ${expected} synced`);
        assert.equal(item.recognizedSessions, expected, item.agent);
        assert.equal(item.matchedSessions, expected, item.agent);
        assert.ok(item.scanCheckedAt);
        const unknown = ['codex', 'cursor', 'opencode'].includes(item.agent) ? 0 : expected;
        assert.equal(store.search({ platform: item.agent, sourceArchive: 'unknown' }).total, unknown, item.agent);
        assert.equal(item.skippedUnchanged, 0);
      }
      assert.equal(store.search({ platform: 'cursor', sourceArchive: 'archived' }).total, 1);
      assert.equal(store.search({ platform: 'cursor', sourceArchive: 'active' }).total, 1);
      assert.equal(store.search({ platform: 'opencode', sourceArchive: 'archived' }).total, 1);
      assert.equal(store.search({ platform: 'codex', sourceArchive: 'active' }).total, 1);

      // Verify empty / subagent files were recorded in source_scan_cache as 'empty'
      assert.equal(store.getSourceScanRecord(agEmptyFile)?.status, 'empty');
      assert.equal(store.getSourceScanRecord(dshSubFile)?.status, 'empty');

      // Verify Antigravity merged transcript_full.jsonl completely without <truncated
      const agSearch = store.search({ platform: 'antigravity' });
      assert.equal(agSearch.total, 1);
      const agConv = store.getConversation(agSearch.items[0].id);
      assert.equal(agConv.title, '帮我排查Antigravity插件加载慢的问题');
      assert.equal(agConv.messages.length, 2);
      assert.equal(agConv.messages[1].thinking, '先检查启动耗时钩子');
      assert.equal(agConv.messages[1].content, fullAssistantAnswer);
      assert.ok(!agConv.messages[1].content.includes('<truncated'), 'must NOT contain truncated placeholder');

      // Verify DeepSeek Harness multi-frame zstd, reasoning->thinking, and agent-instructions filtering
      const dshSearch = store.search({ platform: 'deepseek_harness' });
      assert.equal(dshSearch.total, 1);
      const dshConv = store.getConversation(dshSearch.items[0].id);
      assert.equal(dshConv.title, 'DeepSeek Harness流式协议联调');
      assert.equal(dshConv.model, 'deepseek-reasoner');
      assert.equal(dshConv.workspaceCwd, '/Users/dev/dsh-app');
      assert.equal(dshConv.messages.length, 2);
      assert.equal(dshConv.messages[0].content, '验证Streamable HTTP MCP多帧Zstd解析');
      assert.ok(!dshConv.messages[0].content.includes('internal prompt'));
      assert.ok(dshConv.messages[1].thinking.includes('0x28B52FFD'));
      assert.ok(dshConv.messages[1].content.includes('多帧Zstd流式解压器'));

      // Verify WorkBuddy, ZCode, Qwen Work
      assert.equal(store.search({ platform: 'workbuddy' }).total, 1);
      const zcSearch = store.search({ platform: 'zcode' });
      assert.equal(zcSearch.total, 1);
      assert.ok(store.getConversation(zcSearch.items[0].id).messages[1].thinking.includes('OOM'));
      assert.equal(store.search({ platform: 'qwen_work' }).total, 1);
      const grok = store.search({ platform: 'grok_bot' });
      assert.equal(grok.total, 1);
      assert.equal(store.getConversation(grok.items[0].id).messages[1].content, '已打开本地归档');

      // Second sync with unchanged files: ALL files (including empty/subagent files!) skipped via source_scan_cache
      const second = syncLocalAgents(store, { roots });
      assert.equal(second.totalSynced, 0);
      for (const item of second.results) {
        assert.equal(item.synced, 0);
        assert.equal(item.recognizedSessions, item.agent === 'cursor' ? 2 : 1);
        assert.equal(item.matchedSessions, item.recognizedSessions);
        assert.equal(
          item.skippedUnchanged,
          item.scannedFiles,
          `${item.agent} should skip ALL ${item.scannedFiles} scanned files (incl. cached empty files) on 2nd sync`
        );
      }

      // Update Gemini CLI file mtime & content -> third sync updates ONLY gemini_cli
      const gemSearch = store.search({ platform: 'gemini_cli' });
      const updatedGem = JSON.parse(fs.readFileSync(geminiFile, 'utf-8'));
      updatedGem.messages.push({
        id: '3',
        type: 'user',
        content: '再补充一个按分钟统计的命令',
        timestamp: '2026-12-17T04:06:00.000Z',
      });
      fs.writeFileSync(geminiFile, JSON.stringify(updatedGem), 'utf-8');
      const future = new Date(Date.now() + 5000);
      fs.utimesSync(geminiFile, future, future);

      const third = syncLocalAgents(store, { roots });
      assert.equal(third.totalSynced, 1);
      const gemResult = third.results.find((r) => r.agent === 'gemini_cli');
      assert.equal(gemResult.synced, 1);
      assert.equal(gemResult.skippedUnchanged, 0);
      assert.equal(store.getConversation(gemSearch.items[0].id).messages.length, 3);

      // 仅保留完整日志时仍应识别同一会话，并沿用增量缓存。
      fs.unlinkSync(agFile);
      const fullOnly = syncLocalAgents(store, { roots, only: ['antigravity'] });
      assert.equal(fullOnly.totalSynced, 1);
      assert.equal(store.search({ platform: 'antigravity' }).total, 1);
      assert.equal(store.getConversation(agConv.id).messages[1].content, fullAssistantAnswer);
      assert.equal(store.getSourceScanRecord(agFullFile)?.status, 'synced');
      const unchanged = syncLocalAgents(store, { roots, only: ['antigravity'] });
      assert.equal(unchanged.totalSynced, 0);
    } finally {
      store.close();
    }
  });
});
