import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { after, before, describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';
import { zstdCompressSync } from 'node:zlib';
import { runRelay } from '../packages/core/dist/relay.js';
import {
  buildDshYamlBlock,
  buildMcpConfig,
  installMcpConfig,
  mergeDshYaml,
  removeDshYamlEntry,
  uninstallMcpConfig,
  MemoDockStore,
} from '@memodock/core';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, '..');
const MCP_ENTRY = path.join(REPO_ROOT, 'packages', 'mcp', 'dist', 'index.js');
const INSTALL_SCRIPT = path.join(REPO_ROOT, 'scripts', 'install-mcp.mjs');

const SAMPLE_PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

class StdioMcpClient {
  constructor(child) {
    this.child = child;
    this.nextId = 1;
    this.pending = new Map();
    this.buffer = '';
    this.stderrChunks = [];

    child.stdout.setEncoding('utf-8');
    child.stdout.on('data', (chunk) => {
      this.buffer += chunk;
      let idx;
      while ((idx = this.buffer.indexOf('\n')) !== -1) {
        const line = this.buffer.slice(0, idx).trim();
        this.buffer = this.buffer.slice(idx + 1);
        if (!line) continue;
        let msg;
        try {
          msg = JSON.parse(line);
        } catch {
          continue;
        }
        if (msg.id !== undefined && this.pending.has(msg.id)) {
          const { resolve, reject, timer } = this.pending.get(msg.id);
          clearTimeout(timer);
          this.pending.delete(msg.id);
          if (msg.error) {
            reject(new Error(`JSON-RPC error ${msg.error.code}: ${msg.error.message}`));
          } else {
            resolve(msg.result);
          }
        }
      }
    });

    child.stderr.setEncoding('utf-8');
    child.stderr.on('data', (chunk) => {
      this.stderrChunks.push(chunk);
    });
  }

  request(method, params = {}, timeoutMs = 8000) {
    const id = this.nextId++;
    const payload = JSON.stringify({ jsonrpc: '2.0', id, method, params });
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(
          new Error(
            `MCP request "${method}" timed out after ${timeoutMs}ms. stderr: ${this.stderrChunks.join('')}`
          )
        );
      }, timeoutMs);
      this.pending.set(id, { resolve, reject, timer });
      this.child.stdin.write(`${payload}\n`);
    });
  }

  notify(method, params = {}) {
    const payload = JSON.stringify({ jsonrpc: '2.0', method, params });
    this.child.stdin.write(`${payload}\n`);
  }

  async close() {
    for (const [, entry] of this.pending) {
      clearTimeout(entry.timer);
    }
    this.pending.clear();
    if (!this.child.killed) {
      this.child.stdin.end();
      await new Promise((resolve) => {
        const forceTimer = setTimeout(() => {
          try {
            this.child.kill('SIGTERM');
          } catch {
            // ignore
          }
          resolve();
        }, 1500);
        this.child.once('exit', () => {
          clearTimeout(forceTimer);
          resolve();
        });
      });
    }
  }
}

const desktopEntry = path.join(REPO_ROOT, 'packages', 'desktop', 'dist', 'MemoDock');

it('桌面Stdio并发同步共享扫描，跨批解压后跳过已归档文件，损坏帧恢复后可重试', {
  skip: !fs.existsSync(desktopEntry) && '需先构建桌面端',
}, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-stdio-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const child = spawn(desktopEntry, ['--stdio'], {
    env: {
      PATH: process.env.PATH, HOME: root, USERPROFILE: root,
      MEMODOCK_DATA_DIR: path.join(root, 'store'),
    },
  });
  const client = new StdioMcpClient(child);
  t.after(() => client.close());
  await client.request('initialize', {
    protocolVersion: '2024-11-05', capabilities: {}, clientInfo: { name: 'dsh-test', version: '1' },
  });
  client.notify('notifications/initialized');
  const sync = async () => {
    const result = await client.request('tools/call', { name: 'sync_and_stats', arguments: {} }, 30000);
    assert.ok(!result.isError);
    const { syncSummary } = JSON.parse(result.content[0].text);
    return syncSummary.results.find((r) => r.agent === 'deepseek_harness');
  };
  const blank = zstdCompressSync('\n');
  const padding = Buffer.concat(Array(2200).fill(blank));
  const event = { type: 'user/message', seq: 0, surfaceOp: 'append', data: { source: { kind: 'user' }, content: '测试' } };
  let file;
  for (let i = 0; i < 24; i++) {
    const dir = path.join(root, '.dsh', 'sessions', 'session-' + i);
    fs.mkdirSync(dir, { recursive: true });
    file = path.join(dir, 'session.v4.jsonl.zstd');
    const header = { type: 'session', version: 4, id: String(i), cwd: '/work/test' };
    const frame = zstdCompressSync([header, event].map((row) => JSON.stringify(row)).join('\n'));
    fs.writeFileSync(file, Buffer.concat([frame, padding]));
  }
  const [a, b] = await Promise.all([sync(), sync()]);
  assert.equal(a.synced, 24);
  assert.deepEqual(a.errors, []);
  assert.deepEqual(a, b);
  assert.equal((await sync()).skippedUnchanged, 24);
  const intact = fs.readFileSync(file);
  const stamp = new Date('2025-02-01T00:00:00Z');
  fs.writeFileSync(file, intact.subarray(0, 4));
  fs.utimesSync(file, stamp, stamp);
  assert.match((await sync()).errors[0], /压缩帧/);
  fs.writeFileSync(file, intact);
  fs.utimesSync(file, stamp, stamp);
  assert.equal((await sync()).synced, 1);
});

describe('MCP Stdio JSON-RPC 2.0 & Install Script E2E Suite', () => {
  let tmpRoot;
  let dataDir;
  let convId;
  let convId2;
  let client;

  before(() => {
    assert.ok(fs.existsSync(MCP_ENTRY), `MCP dist entry must exist at ${MCP_ENTRY}`);
    const entryHead = fs.readFileSync(MCP_ENTRY, 'utf-8').slice(0, 64);
    assert.ok(entryHead.startsWith('#!/usr/bin/env node'), 'MCP dist entry must include node shebang');
    if (process.platform !== 'win32') {
      const mode = fs.statSync(MCP_ENTRY).mode;
      assert.ok((mode & 0o111) !== 0, 'MCP dist entry must have executable permission');
    }

    tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-mcp-test-'));
    dataDir = path.join(tmpRoot, 'data');

    // Seed isolated temp store
    const store = new MemoDockStore(dataDir);
    try {
      const c1 = store.upsertConversation({
        externalId: 'mcp-seed-1',
        platform: 'claude',
        title: '高并发秒杀系统扣减库存设计',
        url: 'https://claude.ai/chat/mcp-seed-1',
        model: 'claude-sonnet-4',
        workspaceCwd: '/Users/dev/flash-sale',
        tags: ['高并发', 'Redis'],
        starred: true,
        messages: [
          {
            role: 'user',
            content: '秒杀场景如何防止超卖同时保证低延迟？',
            attachments: [
              {
                filename: 'seckill-flow.png',
                mimeType: 'image/png',
                dataUrl: `data:image/png;base64,${SAMPLE_PNG_BASE64}`,
              },
            ],
          },
          {
            role: 'assistant',
            thinking: '考虑Redis Lua原子预扣减+MQ异步落库方案',
            content: '推荐在Redis中通过Lua脚本原子校验并扣减库存，再异步写入MySQL订单表。',
          },
        ],
      });
      convId = c1.id;

      const c2 = store.upsertConversation({
        externalId: 'mcp-seed-2',
        platform: 'antigravity',
        title: 'Antigravity自动化部署脚本',
        messages: [
          { role: 'user', content: '整理macOS构建签名流水线以及Redis缓存预热任务' },
          { role: 'assistant', content: '已完成electron-builder构建脚本配置并增加了Redis预热步骤。' },
        ],
      });
      convId2 = c2.id;
    } finally {
      store.close();
    }

    const child = spawn(process.execPath, [MCP_ENTRY], {
      env: { ...process.env, MEMODOCK_DATA_DIR: dataDir },
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    client = new StdioMcpClient(child);
  });

  after(async () => {
    try {
      await client?.close();
    } catch {
      // ignore
    }
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  });

  it('completes JSON-RPC initialize handshake and lists all 10 tools, prompt, and resource', async () => {
    const initResult = await client.request('initialize', {
      protocolVersion: '2024-11-05',
      capabilities: {},
      clientInfo: { name: 'memodock-qa', version: '1.0.0' },
    });
    assert.equal(initResult.serverInfo.name, 'memodock');
    assert.ok(initResult.capabilities?.tools);
    assert.ok(initResult.capabilities?.prompts);
    assert.ok(initResult.capabilities?.resources);

    client.notify('notifications/initialized');

    const toolsList = await client.request('tools/list', {});
    const contract = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, 'packages/desktop/viva/backend/mcp.json'), 'utf8'));
    assert.deepEqual(toolsList.tools, contract['tools/list'].tools, 'TypeScript与桌面端MCP工具定义必须一致');
    const toolNames = toolsList.tools.map((t) => t.name);
    assert.equal(toolNames.length, 10, `expected 10 MCP tools, got ${toolNames.join(', ')}`);
    for (const requiredTool of [
      'recall',
      'list_conversations',
      'search_conversations',
      'get_conversation',
      'list_recent_conversations',
      'get_continuation_context',
      'search_attachments',
      'sync_and_stats',
      'read_project_memory',
      'propose_project_memory',
    ]) {
      assert.ok(toolNames.includes(requiredTool), `missing MCP tool: ${requiredTool}`);
    }

    const promptsList = await client.request('prompts/list', {});
    assert.ok(
      promptsList.prompts.some((p) => p.name === 'continue_from_memory'),
      'missing MCP prompt continue_from_memory'
    );

    const resourcesList = await client.request('resources/list', {});
    assert.ok(
      resourcesList.resources.some((r) => r.uri === 'memodock://stats'),
      'missing MCP resource memodock://stats'
    );
  });

  it('MCP参数校验保留数量上限、整数约束和默认值', async () => {
    const call = (name, args) => client.request('tools/call', { name, arguments: args });
    for (const [name, args] of [
      ['recall', { query: 'Redis', alternatives: Array(9).fill('库存') }],
      ['list_conversations', { offset: -1 }],
      ['get_conversation', { conversationId: convId, startIndex: 0.5 }],
      ['search_conversations', { limit: 51 }],
    ]) {
      assert.equal((await call(name, args)).isError, true, name);
    }
    const result = await call('get_conversation', { conversationId: convId });
    const original = JSON.parse(result.content[0].text);
    assert.equal(original.messages.length, original.totalMessages);
    assert.ok(original.messages.every((m) => !m.thinking));
  });

  it('Stdio 项目记忆须经桌面审核，只返回核定摘要和出处', async () => {
    const project = '/Users/dev/flash-sale';
    const call = (name, args) => client.request('tools/call', { name, arguments: args });
    const proposal = { project, conversationId: convId, seq: 1, kind: 'decision', summary: '预扣减方案' };
    const pending = await call('propose_project_memory', proposal);
    const { id, status } = JSON.parse(pending.content[0].text);
    assert.equal(status, 'pending');
    assert.ok(id);
    const read = async (args = {}) => {
      const result = await call('read_project_memory', { project, ...args });
      return JSON.parse(result.content[0].text).memories;
    };
    assert.deepEqual(await read(), []);
    const summary = 'Redis 预扣减库存';
    runRelay(path.join(dataDir, 'memodock.db'), { type: 'review', project, ids: [id], approve: true, summary });
    const memories = await read({ query: 'Redis', limit: 1 });
    assert.equal(memories.length, 1);
    assert.ok(memories[0].changedAt);
    assert.deepEqual(memories[0], {
      summary, kind: 'decision', conversationId: convId, seq: 1, platform: 'claude', changedAt: memories[0].changedAt,
    });
    assert.deepEqual(await read({ query: '不相关内容' }), []);
    assert.deepEqual(await read({ project: '/Users/dev/other' }), []);
  });

  it('executes recall (with processId dedup), list_conversations, legacy tools, prompt, and resource over stdio', async () => {
    // 1. recall (cross-session budgeted verbatim recall + processId dedup)
    const recall1 = await client.request('tools/call', {
      name: 'recall',
      arguments: {
        query: 'Redis 超卖 扣减库存',
        alternatives: ['Redis预热'],
        includeThinking: true,
        globalBudget: 600,
      },
    });
    assert.ok(!recall1.isError);
    const recallText1 = recall1.content[0].text;
    assert.ok(recallText1.includes('高并发秒杀系统扣减库存设计'));
    assert.ok(recallText1.includes('Lua脚本原子校验'));
    const pidMatch = /\*\*processId\*\*:\s*`([^`]+)`/.exec(recallText1);
    assert.ok(pidMatch?.[1], 'recall output must return a reusable processId');

    // Re-calling recall with same processId avoids repeating already-delivered regions
    const recall2 = await client.request('tools/call', {
      name: 'recall',
      arguments: {
        query: 'Redis 超卖 扣减库存',
        alternatives: ['Redis预热'],
        processId: pidMatch[1],
        globalBudget: 600,
      },
    });
    assert.ok(!recall2.isError);
    assert.ok(!recall2.content[0].text.includes('高并发秒杀系统扣减库存设计'));

    // 2. list_conversations (time/platform discovery)
    const listRes = await client.request('tools/call', {
      name: 'list_conversations',
      arguments: { platforms: ['antigravity'], maxBytes: 4096 },
    });
    assert.ok(!listRes.isError);
    const listJson = JSON.parse(listRes.content[0].text);
    assert.equal(listJson.returned, 1);
    assert.equal(listJson.items[0].id, convId2);

    // 3. search_conversations
    const searchRes = await client.request('tools/call', {
      name: 'search_conversations',
      arguments: { query: 'Redis Lua 超卖', limit: 5, syncFirst: false },
    });
    assert.ok(!searchRes.isError);
    const searchJson = JSON.parse(searchRes.content[0].text);
    assert.equal(searchJson.total, 1);
    assert.equal(searchJson.items[0].id, convId);
    assert.equal(searchJson.items[0].platformId, 'claude');

    // 4. get_conversation (with thinking & attachments)
    const convRes = await client.request('tools/call', {
      name: 'get_conversation',
      arguments: { conversationId: convId, includeThinking: true },
    });
    assert.ok(!convRes.isError);
    const convJson = JSON.parse(convRes.content[0].text);
    assert.equal(convJson.id, convId);
    assert.equal(convJson.totalMessages, 2);
    assert.equal(convJson.messages[0].attachments[0].filename, 'seckill-flow.png');
    assert.ok(convJson.messages[1].thinking.includes('MQ异步落库'));

    // 5. get_continuation_context
    const contRes = await client.request('tools/call', {
      name: 'get_continuation_context',
      arguments: {
        conversationId: convId,
        maxMessages: 10,
        userGoal: '请继续补充库存回滚补偿机制',
      },
    });
    assert.ok(!contRes.isError);
    const contText = contRes.content[0].text;
    assert.ok(contText.includes('高并发秒杀系统扣减库存设计'));
    assert.ok(contText.includes('请继续补充库存回滚补偿机制'));

    // 6. search_attachments
    const attRes = await client.request('tools/call', {
      name: 'search_attachments',
      arguments: { query: 'seckill' },
    });
    assert.ok(!attRes.isError);
    const attJson = JSON.parse(attRes.content[0].text);
    assert.equal(attJson.count, 1);
    assert.equal(attJson.items[0].filename, 'seckill-flow.png');

    // 7. sync_and_stats (runSync: false)
    const statsRes = await client.request('tools/call', {
      name: 'sync_and_stats',
      arguments: { runSync: false },
    });
    assert.ok(!statsRes.isError);
    const statsJson = JSON.parse(statsRes.content[0].text);
    assert.equal(statsJson.syncSummary, null);
    assert.equal(statsJson.stats.totalConversations, 2);
    assert.equal(statsJson.stats.starredCount, 1);
    assert.equal(statsJson.stats.dataDir, dataDir);
    assert.equal(statsJson.stats.dbIntegrity, 'ok');

    // 8. MCP Prompt: continue_from_memory
    const promptRes = await client.request('prompts/get', {
      name: 'continue_from_memory',
      arguments: { query: '秒杀', userGoal: '继续压测方案评审' },
    });
    assert.ok(Array.isArray(promptRes.messages) && promptRes.messages.length >= 1);
    const promptText = promptRes.messages[0].content.text;
    assert.ok(promptText.includes('高并发秒杀系统扣减库存设计'));
    assert.ok(promptText.includes('继续压测方案评审'));

    // 9. MCP Resource: memodock://stats
    const resRead = await client.request('resources/read', { uri: 'memodock://stats' });
    assert.ok(Array.isArray(resRead.contents) && resRead.contents.length === 1);
    const resStats = JSON.parse(resRead.contents[0].text);
    assert.equal(resStats.stats.totalConversations, 2);
    assert.equal(resStats.stats.dataDir, dataDir);
  });

  it('在用户明确重新安装时识别旧版原文召回模板，预览不改动旧技能', () => {
    const homeDir = path.join(tmpRoot, 'legacy-skill-home');
    const mcpConfig = buildMcpConfig({ homeDir, dataDir: tmpRoot, mcpEntryPath: MCP_ENTRY });
    const options = { mcpConfig, target: 'codex' };
    const { skillPath } = installMcpConfig(options);
    const updated = fs.readFileSync(skillPath, 'utf8');
    const legacy = updated.replace(/## 跨工具接手项目[\s\S]*?(?=## 推荐调用策略)/, '');
    assert.notEqual(legacy, updated);
    fs.writeFileSync(skillPath, legacy);
    installMcpConfig({ ...options, dryRun: true });
    assert.equal(fs.readFileSync(skillPath, 'utf8'), legacy);
    installMcpConfig(options);
    assert.equal(fs.readFileSync(skillPath, 'utf8'), updated);
  });

  it('retains shared skills and unrelated files when removing a client', () => {
    const homeDir = path.join(tmpRoot, 'shared-skill-home');
    const mcpConfig = buildMcpConfig({ homeDir, dataDir: tmpRoot, mcpEntryPath: MCP_ENTRY });
    const { skillPath } = installMcpConfig({ mcpConfig, target: 'claude_code' });
    const other = path.join(path.dirname(skillPath), 'notes.md');
    fs.writeFileSync(other, 'keep');
    installMcpConfig({ mcpConfig, target: 'claude' });
    uninstallMcpConfig({ mcpConfig, target: 'claude_code', removeSkill: true });
    assert.ok(fs.existsSync(skillPath));
    uninstallMcpConfig({ mcpConfig, target: 'claude', removeSkill: true });
    assert.ok(!fs.existsSync(skillPath));
    assert.equal(fs.readFileSync(other, 'utf-8'), 'keep');
    fs.writeFileSync(skillPath, 'custom');
    assert.throws(() => installMcpConfig({ mcpConfig, target: 'claude' }), /同名Skill/);
    assert.equal(fs.readFileSync(skillPath, 'utf-8'), 'custom');
  });

  it('keeps an empty DSH patch list valid after uninstall and reinstall', () => {
    const block = buildDshYamlBlock('http', 'http://127.0.0.1:43127/mcp/test', {});
    const initial = '# 用户备注\n[]\n';
    const merged = mergeDshYaml(initial, block);
    assert.ok(!merged.includes('[]'));
    assert.equal(removeDshYamlEntry(merged).content, initial);
    assert.throws(() => mergeDshYaml('# >>> memodock-mcp-start >>>\n- id: keep', block));
  });

  it('install-mcp.mjs outputs ~/.gemini/config/mcp_config.json for Antigravity, rejects Node <22.14.0, and safely merges/uninstalls JSON, TOML (preserving [[projects]]), and DSH YAML (preserving !!js)', () => {
    assert.ok(fs.existsSync(INSTALL_SCRIPT), `install-mcp.mjs must exist at ${INSTALL_SCRIPT}`);

    // 1. --print --json verifies all 8 clients & exact Antigravity path ~/.gemini/config/mcp_config.json
    const printOut = execFileSync(process.execPath, [INSTALL_SCRIPT, '--print', '--json', '--data-dir', dataDir], {
      encoding: 'utf-8',
    });
    const parsed = JSON.parse(printOut);
    assert.equal(parsed.entryExists, true);
    assert.equal(parsed.dataDir, dataDir);
    for (const cid of [
      'antigravity',
      'codex',
      'claude_code',
      'claude',
      'cursor',
      'deepseek_harness',
      'workbuddy',
      'zcode',
    ]) {
      assert.ok(parsed.clients[cid], `missing client "${cid}" in install-mcp --print --json`);
    }
    const agPath = parsed.clients.antigravity.configPath.replace(/\\/g, '/');
    assert.ok(
      agPath.endsWith('/.gemini/config/mcp_config.json'),
      `Antigravity configPath must be ~/.gemini/config/mcp_config.json, got: ${agPath}`
    );
    assert.ok(!agPath.includes('/.gemini/antigravity/mcp_config.json'));

    // 2. Rejects low-version Node (< 22.14.0) with clear diagnostic error
    const fakeOldNode = path.join(tmpRoot, 'fake-node-v20.sh');
    fs.writeFileSync(fakeOldNode, '#!/bin/sh\necho "v20.20.2"\n', 'utf-8');
    fs.chmodSync(fakeOldNode, 0o755);

    const lowNodeRun = spawnSync(
      process.execPath,
      [INSTALL_SCRIPT, '--print', '--node', fakeOldNode, '--data-dir', dataDir],
      { encoding: 'utf-8' }
    );
    assert.notEqual(lowNodeRun.status, 0, 'install-mcp.mjs must reject Node v20.20.2');
    assert.match(
      `${lowNodeRun.stderr}\n${lowNodeRun.stdout}`,
      /22\.14|20\.20\.2|版本过低/,
      `expected clear version error, got: ${lowNodeRun.stderr}`
    );

    // 3. Safe merge + --uninstall into Claude JSON config with .bak backup
    const claudeCfgPath = path.join(tmpRoot, 'claude_desktop_config.json');
    fs.writeFileSync(
      claudeCfgPath,
      JSON.stringify({ mcpServers: { existing: { command: 'echo', args: ['hi'] } } }, null, 2),
      'utf-8'
    );
    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--target', 'claude', '--config-path', claudeCfgPath, '--data-dir', dataDir],
      { encoding: 'utf-8' }
    );
    assert.ok(fs.existsSync(`${claudeCfgPath}.bak`), 'expected .bak backup for existing Claude config');
    const mergedClaude = JSON.parse(fs.readFileSync(claudeCfgPath, 'utf-8'));
    assert.ok(mergedClaude.mcpServers.existing, 'must preserve existing MCP servers');
    assert.equal(mergedClaude.mcpServers.memodock.env.MEMODOCK_DATA_DIR, dataDir);

    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--uninstall', '--target', 'claude', '--config-path', claudeCfgPath, '--data-dir', dataDir],
      { encoding: 'utf-8' }
    );
    const uninstalledClaude = JSON.parse(fs.readFileSync(claudeCfgPath, 'utf-8'));
    assert.ok(uninstalledClaude.mcpServers.existing, 'uninstall must preserve existing servers');
    assert.equal(uninstalledClaude.mcpServers.memodock, undefined, 'uninstall must remove memodock');

    // 4. Safe merge + --uninstall into Codex TOML config preserving [[projects]] array-of-tables
    const codexCfgPath = path.join(tmpRoot, 'config.toml');
    const originalCodex = [
      'model = "o3"',
      '',
      '[mcp_servers.other]',
      'command = "echo"',
      '',
      '[mcp_servers.memodock]',
      'command = "old-node"',
      '',
      '[[projects]]',
      'path = "/Users/dev/important-repo"',
      'trust_level = "trusted"',
      '',
    ].join('\n');
    fs.writeFileSync(codexCfgPath, originalCodex, 'utf-8');

    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--target', 'codex', '--config-path', codexCfgPath, '--data-dir', dataDir],
      { encoding: 'utf-8' }
    );
    assert.ok(fs.existsSync(`${codexCfgPath}.bak`), 'expected .bak backup for existing Codex config');
    const mergedCodex = fs.readFileSync(codexCfgPath, 'utf-8');
    assert.ok(mergedCodex.includes('[mcp_servers.other]'), 'must preserve existing Codex servers');
    assert.ok(mergedCodex.includes('[[projects]]'), 'must NOT swallow [[projects]] array-of-tables after memodock');
    assert.ok(mergedCodex.includes('/Users/dev/important-repo'), 'must preserve [[projects]] fields');
    assert.ok(mergedCodex.includes('[mcp_servers.memodock]'));
    assert.ok(!mergedCodex.includes('old-node'), 'old memodock section should be replaced');
    assert.ok(mergedCodex.includes(dataDir));

    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--uninstall', '--target', 'codex', '--config-path', codexCfgPath, '--data-dir', dataDir],
      { encoding: 'utf-8' }
    );
    const uninstalledCodex = fs.readFileSync(codexCfgPath, 'utf-8');
    assert.ok(uninstalledCodex.includes('[mcp_servers.other]'));
    assert.ok(uninstalledCodex.includes('[[projects]]'));
    assert.ok(uninstalledCodex.includes('/Users/dev/important-repo'));
    assert.ok(!uninstalledCodex.includes('[mcp_servers.memodock]'));

    // 5. Safe merge + --uninstall into DeepSeek Harness cordis.patch.yml preserving !!js tags & other plugins
    const dshYamlPath = path.join(tmpRoot, 'cordis.patch.yml');
    const originalDsh = [
      '- id: other-server',
      '  name: "@deepseek-ai/dsh-mcp-client"',
      '  config:',
      '    customHook: !!js/function >',
      '      function() { return true; }',
      '    transport:',
      '      type: streamable-http',
      '      url: http://127.0.0.1:9999/mcp',
      '',
    ].join('\n');
    fs.writeFileSync(dshYamlPath, originalDsh, 'utf-8');

    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--target', 'deepseek_harness', '--config-path', dshYamlPath, '--port', '43127'],
      { encoding: 'utf-8' }
    );
    const mergedDsh = fs.readFileSync(dshYamlPath, 'utf-8');
    assert.ok(mergedDsh.includes('!!js/function'), 'DSH YAML merge must preserve !!js custom tags');
    assert.ok(mergedDsh.includes('- id: other-server'), 'DSH YAML merge must preserve existing entries');
    assert.ok(mergedDsh.includes('- id: memodock'), 'DSH YAML merge must add memodock entry');
    assert.ok(mergedDsh.includes('- insert:\n    - id: memodock'));
    assert.ok(mergedDsh.includes('serverName: memodock\n        transport: streamable-http'));
    assert.ok(mergedDsh.includes('http://127.0.0.1:43127/mcp/deepseek-harness'));

    execFileSync(
      process.execPath,
      [INSTALL_SCRIPT, '--uninstall', '--target', 'deepseek_harness', '--config-path', dshYamlPath],
      { encoding: 'utf-8' }
    );
    const uninstalledDsh = fs.readFileSync(dshYamlPath, 'utf-8');
    assert.ok(uninstalledDsh.includes('!!js/function'));
    assert.ok(uninstalledDsh.includes('- id: other-server'));
    assert.ok(!uninstalledDsh.includes('- id: memodock'));
  });
});
