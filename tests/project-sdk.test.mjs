import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mkdtempSync, realpathSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { MemoDockStore } from '@memodock/core';
import { connectProject } from '@memodock/mcp/dist/project.js';
import { runRelay } from '../packages/core/dist/relay.js';

test('SDK rejects a library key and relative paths before connecting', async () => {
  await assert.rejects(connectProject({ projectKey: 'library' }), /project key/);
  await assert.rejects(connectProject({ executable: 'MemoDock', cwd: '.' }), /absolute paths/);
});

const executable = process.env.MEMODOCK_PROJECT_BIN;
test('two project clients exchange only approved changes and track removal', { skip: !executable }, async t => {
  const root = realpathSync.native(mkdtempSync(join(tmpdir(), 'memodock-sdk-')));
  const dataDir = join(root, 'data');
  const cwd = join(root, 'one', 'same');
  const other = join(root, 'two', 'same');
  mkdirSync(cwd, { recursive: true });
  mkdirSync(other, { recursive: true });
  const store = new MemoDockStore(dataDir);
  const clients = [];
  t.after(async () => {
    await Promise.all(clients.map(client => client.close()));
    store.close();
    rmSync(root, { recursive: true, force: true });
  });
  for (const project of [cwd, other]) {
    store.upsertConversation({
      platform: 'codex', workspaceCwd: project, externalId: project, title: 'Atlas',
      messages: [
        { role: 'user', content: project === cwd ? 'I prefer English.' : 'The project uses VioletLake.' },
        { role: 'assistant', content: 'Route detail', thinking: 'Internal reasoning' },
      ],
    });
  }
  for (const project of [cwd, cwd, other]) {
    clients.push(await connectProject({ executable, dataDir, cwd: project }));
  }
  const [author, reader, neighbour] = clients;
  const before = await reader.context();
  assert.equal(before.items.length, 1);
  assert.equal(before.items[0].level, 'automatic');
  assert.match((await author.source(before.items[0].id)).excerpt, /English/);
  assert.deepEqual((await author.search('VioletLake')).items, []);
  assert.deepEqual((await author.search('Internal reasoning')).items, []);
  await assert.rejects(neighbour.changes(before.cursor));
  await assert.rejects(neighbour.source(before.items[0].id));
  assert.equal((await reader.changes(before.cursor)).changed, false);
  const [source] = (await author.search('Route')).items;
  const candidate = { conversationId: source.conversationId, seq: source.seq, kind: 'decision', summary: 'Show accessible routes first' };
  await assert.rejects(neighbour.propose(candidate));
  const pending = await author.propose(candidate);
  assert.deepEqual(await author.propose(candidate), pending);
  assert.equal((await reader.confirmed()).memories.length, 0);
  const held = await reader.changes(before.cursor);
  assert.equal(held.proposals, 1);
  assert.deepEqual(held.items, []);
  const board = runRelay(store.dbPath, { type: 'review', project: cwd, ids: [pending.id], approve: true });
  const added = await reader.changes(held.cursor);
  assert.deepEqual(added.items.map(item => item.summary), [candidate.summary]);
  assert.equal(added.items[0].level, 'confirmed');
  assert.equal((await author.confirmed()).memories.length, 1);
  const ref = board.entries.find(e => e.seq === source.seq);
  runRelay(store.dbPath, { type: 'mark', project: cwd, ref, kind: 'decision', summary: '' });
  const removed = await reader.changes(added.cursor);
  assert.deepEqual(removed.removed, [added.items[0].id]);
  assert.deepEqual(removed.items, []);
  assert.deepEqual((await reader.confirmed()).memories, []);
});
