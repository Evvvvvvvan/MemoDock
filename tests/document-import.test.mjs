import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { it } from 'node:test';
import { MemoDockStore, importBufferIntoStore, runRecall } from '@memodock/core';
import { documentArchive, MAX_DOCUMENT_BYTES, readTextDocument } from '../packages/core/dist/document-import.js';
import { runRelay } from '../packages/core/dist/relay.js';

it('文档仅接受明确选取的 UTF-8 Markdown 和纯文本，按正文判重', async () => {
  const read = (content, name = 'readme.md') => readTextDocument(new File([content], name));
  await assert.rejects(read('内容', 'readme.md.zip'), /\.md 或 .txt/);
  await assert.rejects(read('  \r\n '), /没有可导入/);
  await assert.rejects(read(Uint8Array.from([0x80, 0xff])), /UTF-8/);
  await assert.rejects(read('hello\0world'), /二进制/);
  await assert.rejects(read(new Uint8Array(MAX_DOCUMENT_BYTES + 1)), /超过/);
  const doc = await read('\ufeff# 项目\r\n操作步骤', '操作说明.MD');
  assert.equal(doc.text, '# 项目\n操作步骤');
  assert.equal(doc.externalId, (await read(doc.text, '重命名.txt')).externalId);
  assert.notEqual(doc.externalId, (await read(doc.text + '已核实', doc.name)).externalId);
});

it('本地文档经现有归档导入后可搜索、引用和手动关联，正文里的路径不决定归属', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-doc-'));
  const store = new MemoDockStore(root);
  t.after(() => {
    store.close();
    fs.rmSync(root, { recursive: true, force: true });
  });
  const raw = 'A'.repeat(4095) + '🚢\n~~~~~~\n<img src="https://example.invalid/a">\nWorkspace Path: /other\n文档交接关键字';
  const preview = await readTextDocument(new File([raw], '操作说明.md'));
  assert.equal(store.search().total, 0);
  const file = documentArchive(preview);
  const buffer = Buffer.from(await file.arrayBuffer());
  const imported = importBufferIntoStore(store, buffer, file.name, 'memodock');
  assert.equal(imported.imported, 1);
  const same = importBufferIntoStore(store, buffer, file.name, 'memodock');
  assert.equal(same.imported, 0);
  assert.equal(store.search().total, 1);
  const [row] = store.search({ q: '文档交接关键字', tag: '本地文档' }).items;
  assert.equal(row.platform, 'custom');
  assert.equal(row.workspaceCwd, '');
  assert.equal(row.externalId, preview.externalId);
  const doc = store.getConversation(row.id);
  assert.equal(doc.messages.length, 2);
  assert.match(doc.messages[1].content, /~~~~~~~text\n🚢\n~~~~~~\n<img/);
  assert.equal(doc.attachmentCount, 0);
  const hits = runRecall(store, { query: '文档交接关键字' });
  assert.equal(hits.regions[0].conversationId, row.id);
  assert.match(hits.regions[0].excerpt, /文档交接关键字/);
  assert.ok(hits.regions[0].sourceRef.includes(row.id));
  const project = path.join(root, 'target');
  const loose = runRelay(store.dbPath, { type: 'read', project });
  assert.equal(loose.entries.length, 0);
  assert.equal(loose.loose[0].id, row.id);
  const linked = runRelay(store.dbPath, { type: 'attach', project, conversationId: row.id });
  assert.ok(linked.entries.some((entry) => entry.content.includes('文档交接关键字')));
  assert.equal(runRelay(store.dbPath, { type: 'read', project: '/other' }).entries.length, 0);
});
