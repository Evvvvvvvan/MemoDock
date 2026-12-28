import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';
import { MemoDockStore, resolveDefaultDataDir } from '@memodock/core';

test('本机MCP跟随已迁移的资料库，保留显式独立目录并拒绝失效盘符', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-location-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const previous = path.join(root, '.memodock');
  const directory = path.join(root, '资料 2');
  for (const key of ['HOME', 'USERPROFILE', 'MEMODOCK_DATA_DIR']) {
    const old = process.env[key];
    t.after(() => {
      if (old === undefined) delete process.env[key];
      else process.env[key] = old;
    });
  }
  process.env.HOME = root;
  process.env.USERPROFILE = root;
  delete process.env.MEMODOCK_DATA_DIR;
  assert.equal(resolveDefaultDataDir(), previous);
  const id = '1234abcd'.repeat(4);
  fs.mkdirSync(directory);
  fs.writeFileSync(path.join(directory, 'memodock.db'), 'fixture');
  fs.writeFileSync(path.join(directory, '.memodock-volume'), id);
  fs.writeFileSync(path.join(root, '.memodock-location.json'), JSON.stringify({ directory, id, previous: [previous] }));
  assert.equal(resolveDefaultDataDir(), directory);
  process.env.MEMODOCK_DATA_DIR = previous;
  assert.equal(resolveDefaultDataDir(), directory);
  fs.writeFileSync(path.join(directory, '.memodock-volume'), 'missing-volume');
  assert.throws(() => resolveDefaultDataDir());
  const retired = path.join(root, '已清理的旧目录');
  fs.writeFileSync(path.join(root, '.memodock-location.json'), JSON.stringify({ directory, id, previous: [retired, previous] }));
  assert.throws(() => new MemoDockStore(retired), /磁盘|目录/);
  assert.equal(fs.existsSync(retired), false);
  process.env.MEMODOCK_DATA_DIR = path.join(root, 'independent');
  assert.equal(resolveDefaultDataDir(), process.env.MEMODOCK_DATA_DIR);
});

test('运行中的Node客户端阻止移动，恢复旧快照后只读新位置的附件', t => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-move-'));
  t.after(() => fs.rmSync(home, { recursive: true, force: true }));
  for (const key of ['HOME', 'USERPROFILE', 'MEMODOCK_DATA_DIR']) {
    const value = process.env[key];
    t.after(() => {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    });
  }
  process.env.HOME = process.env.USERPROFILE = home;
  delete process.env.MEMODOCK_DATA_DIR;
  const current = new MemoDockStore();
  const guard = new DatabaseSync(path.join(home, '.memodock-location.lock'));
  const old = current.dataDir;
  let cid, filename;
  try {
    cid = current.upsertConversation({
      platform: 'codex', externalId: 'map', title: 'Atlas',
      messages: [{ role: 'user', content: 'Trail', attachments: [{ filename: 'route.txt', dataUrl: 'data:text/plain;base64,Ymx1ZQ==' }] }],
    }).id;
    filename = path.basename(current.createSnapshotBackup().path);
    assert.throws(() => guard.exec('BEGIN EXCLUSIVE'), /locked|busy/i);
  } finally {
    current.close();
  }
  const directory = path.join(home, '新位置');
  try {
    guard.exec('BEGIN EXCLUSIVE');
    assert.throws(() => new MemoDockStore(), /locked|busy|使用|迁移/i);
    fs.renameSync(old, directory);
    const id = 'abcdef12'.repeat(4);
    fs.writeFileSync(path.join(directory, '.memodock-volume'), id);
    fs.writeFileSync(path.join(home, '.memodock-location.json'), JSON.stringify({ directory, id, previous: [old] }));
  } finally {
    guard.close();
  }
  process.env.MEMODOCK_DATA_DIR = old;
  const reopened = new MemoDockStore();
  try {
    assert.equal(reopened.dataDir, directory);
    reopened.restoreBackup(filename);
    const file = reopened.getConversation(cid).messages[0].attachments[0];
    assert.equal(path.dirname(file.localPath), path.join(directory, 'attachments'));
    assert.equal(fs.readFileSync(file.localPath, 'utf8'), 'blue');
    assert.equal(fs.existsSync(old), false);
    const retired = path.join(home, '更早的资料库');
    const pointer = path.join(home, '.memodock-location.json');
    const location = JSON.parse(fs.readFileSync(pointer, 'utf8'));
    fs.writeFileSync(pointer, JSON.stringify({ ...location, previous: [old, retired] }));
    const client = new MemoDockStore(retired);
    try {
      assert.equal(client.dataDir, directory);
      assert.equal(fs.existsSync(retired), false);
    } finally {
      client.close();
    }
  } finally {
    reopened.close();
  }
});
