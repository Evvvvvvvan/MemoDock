import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { resolveDefaultDataDir } from '@memodock/core';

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
  process.env.MEMODOCK_DATA_DIR = path.join(root, 'independent');
  assert.equal(resolveDefaultDataDir(), process.env.MEMODOCK_DATA_DIR);
});
