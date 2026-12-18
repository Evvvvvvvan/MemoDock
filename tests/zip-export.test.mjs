import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';
import { setTimeout as delay } from 'node:timers/promises';
import { unzipSync } from 'fflate';
import { MemoDockStore, createMemoDockServer, exportConversationsZip } from '@memodock/core';
import { withExportZip } from '../packages/core/dist/zip-export.js';
import { exportZipBlob, setApiBaseUrl } from '../packages/desktop/src/api.ts';

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-zip-test-'));
  const prev = process.env.TMPDIR;
  process.env.TMPDIR = dir;
  const store = new MemoDockStore(path.join(dir, 'data'));
  store.saveConfig({ autoSyncAgents: false });
  const staged = () => fs.readdirSync(dir).filter((file) => file.startsWith('memodock-export-'));
  t.after(() => {
    if (prev === undefined) delete process.env.TMPDIR;
    else process.env.TMPDIR = prev;
    store.close();
    fs.rmSync(dir, { recursive: true, force: true });
  });
  return { store, dir, staged };
}

function seed(store, count) {
  const att = { filename: '样本.bin', dataUrl: 'data:application/octet-stream;base64,' + randomBytes(524288).toString('base64') };
  return Array.from({ length: count }, (_, i) => store.upsertConversation({
    platform: 'antigravity',
    title: '接力 / ' + i,
    externalId: 'conversation-' + i,
    messages: [{
      role: 'user',
      content: i === 0 ? '跨分块文本'.repeat(13000) : '接力 ' + i,
      attachments: i < 2 ? [att] : [],
    }],
  }).id);
}

async function waitFor(predicate) {
  const deadline = Date.now() + 4000;
  while (!predicate()) {
    if (Date.now() >= deadline) assert.fail('等待导出状态超时');
    await delay(2);
  }
}

test('分页导出使用同一快照，保留全部对话、去重附件和原 Markdown 文件名', async (t) => {
  const { store, dir, staged } = fixture(t);
  const ids = seed(store, 211);
  const expected = unzipSync(exportConversationsZip(store.getAllConversations()));
  const writing = withExportZip(store.dataDir, undefined, new AbortController().signal, async (filename, size) => {
    const bytes = fs.readFileSync(filename);
    assert.equal(size, bytes.length);
    const entries = unzipSync(bytes);
    assert.deepEqual(Object.keys(entries).sort(), Object.keys(expected).sort());
    const payload = JSON.parse(Buffer.from(entries['backup.json']).toString());
    const previous = JSON.parse(Buffer.from(expected['backup.json']).toString());
    assert.equal(payload.attachmentCount, 1);
    assert.equal(payload.count, 211);
    assert.deepEqual(payload, { ...previous, exportedAt: payload.exportedAt });
    for (const name of Object.keys(entries)) {
      if (name !== 'backup.json') assert.deepEqual(entries[name], expected[name]);
    }
  });
  await waitFor(() => staged().some((name) => fs.statSync(path.join(dir, name, 'archive.zip'), { throwIfNoEntry: false })?.size));
  store.updateConversation(ids[0], { title: '并发重命名' });
  store.deleteConversation(ids.at(-1));
  await writing;
  assert.deepEqual(staged(), []);
});

test('预估空间不足或附件已被改写时不发送残包，也不会遗留临时文件', async (t) => {
  const { store, staged } = fixture(t);
  const [id] = seed(store, 1);
  const { localPath } = store.getConversation(id).messages[0].attachments[0];
  const run = () => withExportZip(store.dataDir, [id], new AbortController().signal, async () => assert.fail('发送了残包'));
  const db = new DatabaseSync(store.dbPath);
  try {
    db.exec('UPDATE attachments SET size_bytes = 9007199254740991');
    await assert.rejects(run(), /空间不足/);
    db.exec('UPDATE attachments SET size_bytes = 524288');
  } finally {
    db.close();
  }
  fs.writeFileSync(localPath, '不匹配的内容');
  await assert.rejects(run(), /附件内容已变更/);
  fs.unlinkSync(localPath);
  await assert.rejects(run(), /本地附件缺失/);
  assert.deepEqual(staged(), []);
});

test('HTTP 导出取消后清理暂存文件，服务仍可导出所选对话', async (t) => {
  const { store, dir, staged } = fixture(t);
  const ids = seed(store, 110);
  const handle = createMemoDockServer(store, { port: 0, homeDir: dir });
  try {
    const url = `http://127.0.0.1:${await handle.ready}/api/export/zip`;
    const request = (body, signal) => fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal,
    });
    const controller = new AbortController();
    const cancelled = assert.rejects(request({}, controller.signal), { name: 'AbortError' });
    await waitFor(() => staged().length);
    controller.abort();
    await cancelled;
    await waitFor(() => !staged().length);

    const res = await request({ ids: [ids[0], ids[0], 'missing'] });
    assert.equal(res.status, 200);
    assert.equal(res.headers.get('content-type'), 'application/zip');
    const bytes = new Uint8Array(await res.arrayBuffer());
    assert.equal(Number(res.headers.get('content-length')), bytes.length);
    const payload = JSON.parse(Buffer.from(unzipSync(bytes)['backup.json']).toString());
    assert.deepEqual(payload.conversations.map((item) => item.id), [ids[0]]);
    await waitFor(() => !staged().length);
    setApiBaseUrl(new URL(url).origin);
    fs.unlinkSync(store.getConversation(ids[0]).messages[0].attachments[0].localPath);
    await assert.rejects(exportZipBlob([ids[0]]), /本地附件缺失/);
    assert.deepEqual(staged(), []);
  } finally {
    await handle.close();
  }
});
