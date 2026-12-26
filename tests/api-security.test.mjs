import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { after, before, describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';
import { unzipSync } from 'fflate';
import { createMemoDockServer, MemoDockStore } from '@memodock/core';
import { runRelay } from '../packages/core/dist/relay.js';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, '..');

const SAMPLE_PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';
const SAMPLE_PNG_DATA_URL = `data:image/png;base64,${SAMPLE_PNG_BASE64}`;
const SAMPLE_PDF_DATA_URL = `data:application/pdf;base64,${Buffer.from('%PDF-1.4\n%API-Test\n', 'utf-8').toString('base64')}`;

function getFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address();
      const port = typeof addr === 'object' && addr ? addr.port : 0;
      srv.close(() => resolve(port));
    });
  });
}

function rawHttpRequest(port, reqPath, options = {}) {
  return new Promise((resolve, reject) => {
    const req = http.request(
      {
        host: '127.0.0.1',
        port,
        path: reqPath,
        method: options.method || 'GET',
        headers: options.headers || {},
      },
      (res) => {
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => {
          resolve({
            status: res.statusCode,
            headers: res.headers,
            body: Buffer.concat(chunks).toString('utf-8'),
          });
        });
      }
    );
    req.on('error', reject);
    if (options.body) req.write(options.body);
    req.end();
  });
}

function openSseStream(port, reqPath = '/api/events', headers = {}) {
  return new Promise((resolve, reject) => {
    const events = [];
    const waiters = [];
    let buffer = '';

    const req = http.request(
      {
        host: '127.0.0.1',
        port,
        path: reqPath,
        method: 'GET',
        headers,
      },
      (res) => {
        if (res.statusCode !== 200) {
          res.resume();
          resolve({ status: res.statusCode, events, close: () => req.destroy() });
          return;
        }
        res.setEncoding('utf-8');
        res.on('data', (chunk) => {
          buffer += chunk;
          let idx;
          while ((idx = buffer.indexOf('\n\n')) !== -1) {
            const rawBlock = buffer.slice(0, idx);
            buffer = buffer.slice(idx + 2);
            let eventName = 'message';
            let dataStr = '';
            for (const line of rawBlock.split('\n')) {
              if (line.startsWith('event:')) eventName = line.slice(6).trim();
              else if (line.startsWith('data:')) dataStr += line.slice(5).trim();
            }
            if (!dataStr) continue;
            let data = dataStr;
            try {
              data = JSON.parse(dataStr);
            } catch {
              // raw string
            }
            const parsed = { event: eventName, data };
            events.push(parsed);
            for (let i = waiters.length - 1; i >= 0; i--) {
              if (waiters[i].predicate(parsed)) {
                const w = waiters.splice(i, 1)[0];
                clearTimeout(w.timer);
                w.resolve(parsed);
              }
            }
          }
        });

        resolve({
          status: res.statusCode,
          events,
          waitFor(predicate, timeoutMs = 4000) {
            const existing = events.find(predicate);
            if (existing) return Promise.resolve(existing);
            return new Promise((resW, rejW) => {
              const timer = setTimeout(() => {
                rejW(new Error(`Timed out waiting for SSE event; got ${JSON.stringify(events)}`));
              }, timeoutMs);
              waiters.push({ predicate, resolve: resW, timer });
            });
          },
          close() {
            for (const w of waiters) clearTimeout(w.timer);
            waiters.length = 0;
            res.destroy();
            req.destroy();
          },
        });
      }
    );
    req.on('error', reject);
    req.end();
  });
}

describe('HTTP REST API, Streamable HTTP MCP & Security Boundary Suite', () => {
  let tmpRoot;
  let fakeHomeDir;
  let agentFixtureRoot;
  let store;
  let handle;
  let baseUrl;

  before(async () => {
    tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'memodock-api-test-'));
    fakeHomeDir = path.join(tmpRoot, 'fake-home');
    agentFixtureRoot = path.join(tmpRoot, 'agent-roots');
    fs.mkdirSync(fakeHomeDir, { recursive: true });
    const gemChatDir = path.join(agentFixtureRoot, 'gemini', 'h1', 'chats');
    fs.mkdirSync(gemChatDir, { recursive: true });
    fs.writeFileSync(
      path.join(gemChatDir, 'session-single-sync.json'),
      JSON.stringify({
        sessionId: 'gem-single-01',
        model: 'gemini-2.5-flash',
        messages: [
          { id: '1', type: 'user', content: '单Agent定向同步验证消息' },
          { id: '2', type: 'gemini', content: '已通过POST /api/sync/agents定向同步。' },
        ],
      }),
      'utf-8'
    );

    store = new MemoDockStore(path.join(tmpRoot, 'data'));
    const port = await getFreePort();
    const mcpEntryPath = path.join(REPO_ROOT, 'packages', 'mcp', 'dist', 'index.js');
    handle = createMemoDockServer(store, {
      port,
      mcpEntryPath,
      homeDir: fakeHomeDir,
      roots: {
        antigravityBrainDir: path.join(agentFixtureRoot, 'ag'),
        codexSessionsDir: path.join(agentFixtureRoot, 'codex'),
        claudeProjectsDir: path.join(agentFixtureRoot, 'claude'),
        geminiCliDir: path.join(agentFixtureRoot, 'gemini'),
        cursorStorageDir: path.join(agentFixtureRoot, 'cursor'),
        opencodeStorageDir: path.join(agentFixtureRoot, 'opencode'),
        deepseekHarnessDir: path.join(agentFixtureRoot, 'dsh'),
        workbuddyDir: path.join(agentFixtureRoot, 'wb'),
        zcodeDbPath: path.join(agentFixtureRoot, 'zcode', 'db.sqlite'),
        hermesDbPath: path.join(agentFixtureRoot, 'hermes', 'state.db'),
        qwenWorkDir: path.join(agentFixtureRoot, 'qw'),
        grokBotDir: path.join(agentFixtureRoot, 'grok'),
      },
    });
    const actualPort = await handle.ready;
    baseUrl = `http://127.0.0.1:${actualPort}`;
  });

  after(async () => {
    try {
      await handle?.close();
    } catch {
      // ignore
    }
    try {
      store?.close();
    } catch {
      // ignore
    }
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  });

  it('writes runtime.json on startup and automatically retries next port on EADDRINUSE', async () => {
    assert.ok(fs.existsSync(handle.runtimePath), 'runtime.json should exist while server is running');
    const runtime = JSON.parse(fs.readFileSync(handle.runtimePath, 'utf-8'));
    assert.equal(runtime.port, handle.port);
    assert.equal(runtime.pid, process.pid);
    assert.equal(runtime.dataDir, store.dataDir);
    assert.ok(runtime.startedAt);

    const blocker = net.createServer();
    await new Promise((resolve, reject) => {
      blocker.once('error', reject);
      blocker.listen(0, '127.0.0.1', resolve);
    });
    const busyPort = blocker.address().port;

    const retryStore = new MemoDockStore(path.join(tmpRoot, 'retry-data'));
    const retryHandle = createMemoDockServer(retryStore, { port: busyPort });
    try {
      const boundPort = await retryHandle.ready;
      assert.ok(boundPort > busyPort && boundPort <= busyPort + 10);
      assert.ok(fs.existsSync(retryHandle.runtimePath));

      const healthRes = await fetch(`http://127.0.0.1:${boundPort}/api/health`);
      assert.equal(healthRes.status, 200);
      assert.equal((await healthRes.json()).port, boundPort);
    } finally {
      await retryHandle.close();
      assert.ok(!fs.existsSync(retryHandle.runtimePath), 'runtime.json should be cleaned up on close');
      retryStore.close();
      await new Promise((resolve) => blocker.close(resolve));
    }
  });

  it('enforces strict Host DNS Rebinding protection and Origin allowlist with 403', async () => {
    // 1. DNS Rebinding protection: malicious Host header -> 403 on BOTH /api/health and /mcp
    const rebindHealth = await rawHttpRequest(handle.port, '/api/health', {
      headers: { Host: 'evil-rebind.example.com:43127' },
    });
    assert.equal(rebindHealth.status, 403, 'malicious Host header must be rejected on /api/health');

    const rebindMcp = await rawHttpRequest(handle.port, '/mcp', {
      method: 'POST',
      headers: {
        Host: 'attacker.local.evil.com',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }),
    });
    assert.equal(rebindMcp.status, 403, 'malicious Host header must be rejected on /mcp');

    // 2. Malicious Origin headers -> 403
    for (const evilOrigin of [
      'https://evil.example.com',
      'http://localhost.evil.example.com',
      'http://127.0.0.1.evil.example.com',
      'https://phishing.site',
    ]) {
      const res = await fetch(`${baseUrl}/api/health`, {
        headers: { Origin: evilOrigin },
      });
      assert.equal(res.status, 403, `expected 403 for Origin ${evilOrigin}`);
    }

    const evilPost = await fetch(`${baseUrl}/api/conversations/upsert`, {
      method: 'POST',
      headers: {
        Origin: 'https://evil.example.com',
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({
        externalId: 'evil-1',
        platform: 'chatgpt',
        title: 'Should be blocked',
        messages: [{ role: 'user', content: 'hack' }],
      }),
    });
    assert.equal(evilPost.status, 403);

    const evilOptions = await fetch(`${baseUrl}/api/search`, {
      method: 'OPTIONS',
      headers: { Origin: 'https://phishing.site' },
    });
    assert.equal(evilOptions.status, 403);

    // 3. Allowed origins
    for (const allowedOrigin of [
      'chrome-extension://test',
      'edge-extension://test-edge',
      'http://127.0.0.1:5173',
      'http://localhost:5173',
    ]) {
      const res = await fetch(`${baseUrl}/api/health`, {
        headers: { Origin: allowedOrigin },
      });
      assert.equal(res.status, 200, `expected 200 for allowed Origin ${allowedOrigin}`);
      assert.equal(res.headers.get('access-control-allow-origin'), allowedOrigin);
      const health = await res.json();
      assert.equal(health.pairingRequired, true);
      assert.equal(health.dataDir, undefined);
    }
  });

  it('浏览器始终配对，API、SSE 和 HTTP MCP 共用校验，默认保留本机命令行访问', async () => {
    assert.equal(store.getConfig().requirePairingToken, false);
    assert.equal((await rawHttpRequest(handle.port, '/api/stats')).status, 200);
    assert.equal((await fetch(`${baseUrl}/api/stats`)).status, 200);
    for (const headers of [
      { Origin: 'chrome-extension://test' },
      { Origin: 'http://localhost:5178' },
      { Origin: 'file://' },
      { Referer: 'http://localhost:5178/' },
      { 'Sec-Fetch-Site': 'same-origin' },
      { 'Sec-Fetch-Mode': 'navigate' },
      { 'Sec-Fetch-Dest': 'empty' },
      { 'Sec-Fetch-User': '?1' },
      { 'Sec-CH-UA': 'Chromium' },
      { 'User-Agent': 'Mozilla/5.0' },
    ]) {
      const res = await rawHttpRequest(handle.port, '/api/stats', { headers });
      assert.equal(res.status, 401);
      assert.equal(JSON.parse(res.body).pairingRequired, true);
    }
    const headers = { Origin: 'chrome-extension://test' };
    const status = async (extra = {}) => (await fetch(`${baseUrl}/api/auth/status`, {
      headers: { ...headers, ...extra },
    })).json();
    const before = await status();
    assert.equal(before.pairingRequired, true);
    assert.equal(before.authenticated, false);
    assert.equal((await fetch(`${baseUrl}/api/stats`, { method: 'OPTIONS', headers })).status, 204);
    assert.equal((await openSseStream(handle.port, '/api/events', headers)).status, 401);
    for (const route of ['/api/auth/pairing-code', '/api/conversations/upsert', '/mcp', '/mcp/codex']) {
      assert.equal((await fetch(baseUrl + route, { method: 'POST', headers })).status, 401, route);
    }

    const code = await (await fetch(`${baseUrl}/api/auth/pairing-code`, {
      method: 'POST', headers: { 'X-MemoDock-Token': handle.authToken },
    })).json();
    const result = await (await fetch(`${baseUrl}/api/auth/pair`, {
      method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' },
      body: JSON.stringify({ code: code.code }),
    })).json();
    assert.equal(result.ok, true);
    const paired = { ...headers, 'X-MemoDock-Token': result.token };
    assert.equal((await status(paired)).authenticated, true);
    assert.equal((await fetch(`${baseUrl}/api/stats`, { headers: paired })).status, 200);
    const sse = await openSseStream(handle.port, `/api/events?token=${encodeURIComponent(result.token)}`, headers);
    sse.close();
    assert.equal(sse.status, 200);
    const tools = await fetch(`${baseUrl}/mcp/codex`, {
      method: 'POST',
      headers: { ...headers, 'Content-Type': 'application/json', Authorization: `Bearer ${result.token}` },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }),
    });
    assert.equal(tools.status, 200);
    assert.ok((await tools.json()).result.tools.some((tool) => tool.name === 'recall'));
  });

  it('serves health, 25+ platforms, 15 local agents, entitlements, config whitelist validation, and 8-client mcp-config', async () => {
    const health = await (await fetch(`${baseUrl}/api/health`)).json();
    assert.equal(health.ok, true);
    assert.equal(health.app, 'MemoDock');
    assert.equal(health.dataDir, store.dataDir);
    assert.equal(health.pairingRequired, false);

    const { platforms } = await (await fetch(`${baseUrl}/api/platforms`)).json();
    assert.ok(platforms.length >= 25, `expected >= 25 platforms, got ${platforms.length}`);
    for (const pid of ['chatgpt', 'google_ai_mode', 'antigravity', 'deepseek_harness', 'workbuddy', 'zcode', 'qwen_work', 'hermes', 'pi', 'omp', 'trae_cn', 'grok_bot']) {
      assert.ok(platforms.some((p) => p.id === pid), `missing platform ${pid}`);
    }

    const { stats } = await (await fetch(`${baseUrl}/api/stats`)).json();
    assert.equal(stats.totalConversations, 0);
    assert.equal(stats.dbIntegrity, 'ok');

    const { agents } = await (await fetch(`${baseUrl}/api/agents/status`)).json();
    assert.equal(agents.length, 15, 'expected 15 local agents from /api/agents/status');

    const diag = await (await fetch(`${baseUrl}/api/diagnose`)).json();
    assert.equal(diag.ok, true);
    assert.equal(diag.ftsConsistent, true);

    const ent = await (await fetch(`${baseUrl}/api/entitlements`)).json();
    assert.equal(ent.plan, 'free_all_access');
    assert.equal(ent.billingEnabled, false);
    assert.equal(ent.localOnly, true);
    assert.equal(ent.capabilities.crossSessionRecall, true);
    assert.equal(ent.capabilities.streamableHttpMcp, true);

    // Config PATCH valid + unknown key rejected with 400
    const badCfgRes = await fetch(`${baseUrl}/api/config`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ unknownEvilField: true }),
    });
    assert.equal(badCfgRes.status, 400);

    const cfgPatchRes = await fetch(`${baseUrl}/api/config`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ theme: 'dark', autoSyncAgents: false }),
    });
    assert.equal(cfgPatchRes.status, 200);
    const { config } = await cfgPatchRes.json();
    assert.equal(config.theme, 'dark');
    assert.equal(config.autoSyncAgents, false);

    // /api/mcp-config asserts Antigravity ~/.gemini/config/mcp_config.json & all 8 clients
    const mcpCfg = await (await fetch(`${baseUrl}/api/mcp-config`)).json();
    assert.ok(mcpCfg.standardJson.includes('memodock'));
    assert.ok(mcpCfg.standardJson.includes(store.dataDir));
    assert.ok(mcpCfg.codexToml.includes('[mcp_servers.memodock]'));
    assert.ok(mcpCfg.httpBaseUrl.startsWith(`http://127.0.0.1:${handle.port}/mcp`));
    assert.ok(mcpCfg.dshYaml.includes('streamable-http'));
    const agCfgPath = mcpCfg.clients.antigravity.configPath.replace(/\\/g, '/');
    assert.ok(
      agCfgPath.endsWith('/.gemini/config/mcp_config.json'),
      `expected Antigravity default path ~/.gemini/config/mcp_config.json, got ${agCfgPath}`
    );
    assert.equal(Object.keys(mcpCfg.clients).length, 8);
  });

  it('supports GET /api/events SSE push, conversation PATCH rename, single-agent sync, paginated attachments, backups/restore, and full CRUD', async () => {
    // Open SSE stream before mutations
    const sse = await openSseStream(handle.port, '/api/events');
    assert.equal(sse.status, 200);
    const connEvt = await sse.waitFor((e) => e.event === 'connected');
    assert.equal(connEvt.data.ok, true);

    try {
      // 1. Upsert two conversations (first with PNG + PDF attachments) -> triggers SSE update!
      const upsertRes = await fetch(`${baseUrl}/api/conversations/upsert`, {
        method: 'POST',
        headers: {
          Origin: 'chrome-extension://test',
          'X-MemoDock-Token': handle.authToken,
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          externalId: 'api-conv-1',
          platform: 'deepseek',
          title: 'API全链路验收对话',
          url: 'https://chat.deepseek.com/a/chat/s/api-conv-1',
          model: 'deepseek-r1',
          messages: [
            {
              role: 'user',
              content: '请审查这份Electron安全架构设计图与说明PDF',
              attachments: [
                {
                  filename: 'electron-arch.png',
                  mimeType: 'image/png',
                  dataUrl: SAMPLE_PNG_DATA_URL,
                },
                {
                  filename: 'security-checklist.pdf',
                  mimeType: 'application/pdf',
                  dataUrl: SAMPLE_PDF_DATA_URL,
                },
              ],
            },
            {
              role: 'assistant',
              thinking: '需要检查contextIsolation和Origin白名单',
              content: '建议开启contextIsolation并严格校验HTTP Origin与Host请求头。',
            },
          ],
        }),
      });
      assert.equal(upsertRes.status, 200);
      const upserted = await upsertRes.json();
      assert.equal(upserted.ok, true);
      const convId = upserted.id;

      const sseUpsert = await sse.waitFor(
        (e) => e.event === 'update' && e.data?.type === 'conversation_upserted' && e.data?.conversationId === convId
      );
      assert.equal(sseUpsert.data.platform, 'deepseek');

      // 2. PATCH /api/conversations/:id (rename title + tags + starred)
      const patchRes = await fetch(`${baseUrl}/api/conversations/${convId}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ title: 'API全链路验收对话（已重命名）', starred: true, tags: ['安全审计'] }),
      });
      assert.equal(patchRes.status, 200);
      const patchJson = await patchRes.json();
      assert.equal(patchJson.ok, true);
      assert.equal(patchJson.conversation.title, 'API全链路验收对话（已重命名）');
      assert.equal(patchJson.conversation.starred, true);
      assert.deepEqual(patchJson.conversation.tags, ['安全审计']);

      // 3. Single-agent targeted sync POST /api/sync/agents { agent: 'gemini_cli' } + invalid agent 400
      const badAgentRes = await fetch(`${baseUrl}/api/sync/agents`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ agent: 'non_existent_agent' }),
      });
      assert.equal(badAgentRes.status, 400);

      const singleSyncRes = await fetch(`${baseUrl}/api/sync/agents`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ agent: 'gemini_cli' }),
      });
      assert.equal(singleSyncRes.status, 200);
      const { summary: syncSummary } = await singleSyncRes.json();
      assert.equal(syncSummary.totalSynced, 1);
      const gemSync = syncSummary.results.find((r) => r.agent === 'gemini_cli');
      assert.equal(gemSync.synced, 1);

      const sseSync = await sse.waitFor(
        (e) => e.event === 'update' && e.data?.type === 'sync_completed' && e.data?.agent === 'gemini_cli'
      );
      assert.equal(sseSync.data.totalSynced, 1);

      // 4. Paginated + kind-filtered attachments
      const imgAtts = await (await fetch(`${baseUrl}/api/attachments?kind=image&limit=10&offset=0`)).json();
      assert.equal(imgAtts.total, 1);
      assert.equal(imgAtts.items[0].filename, 'electron-arch.png');

      const docAtts = await (await fetch(`${baseUrl}/api/attachments?kind=doc&limit=10&offset=0`)).json();
      assert.equal(docAtts.total, 1);
      assert.equal(docAtts.items[0].filename, 'security-checklist.pdf');

      const attBlobRes = await fetch(`${baseUrl}/api/attachments/${imgAtts.items[0].id}`);
      assert.equal(attBlobRes.status, 200);
      assert.equal(attBlobRes.headers.get('content-type'), 'image/png');
      assert.deepEqual(Buffer.from(await attBlobRes.arrayBuffer()), Buffer.from(SAMPLE_PNG_BASE64, 'base64'));

      // 5. Search, matches, mcp/test-search, continue-prompt, markdown, ZIP export & re-import
      const searchData = await (await fetch(`${baseUrl}/api/search?q=${encodeURIComponent('Electron 安全')}`)).json();
      assert.equal(searchData.total, 1);
      assert.equal(searchData.items[0].id, convId);

      const matchesData = await (
        await fetch(`${baseUrl}/api/conversations/${convId}/matches?q=${encodeURIComponent('contextIsolation')}`)
      ).json();
      assert.deepEqual(matchesData.seqs, [1]);

      const mcpTestData = await (
        await fetch(`${baseUrl}/api/mcp/test-search`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ query: 'Electron 安全', limit: 5 }),
        })
      ).json();
      assert.equal(mcpTestData.total, 1);

      const { prompt } = await (
        await fetch(
          `${baseUrl}/api/conversations/${convId}/continue-prompt?maxMessages=6&goal=${encodeURIComponent('补充单元测试')}`
        )
      ).json();
      assert.ok(prompt.includes('补充单元测试'));
      for (const seqs of ['', 'bad,-1', '1,']) {
        const result = await (await fetch(`${baseUrl}/api/conversations/${convId}/continue-prompt?seqs=${seqs}`)).json();
        assert.ok(!result.prompt.includes('【用户】'));
        assert.equal(result.prompt.includes('【助手】'), seqs === '1,');
      }

      const mdText = await (await fetch(`${baseUrl}/api/conversations/${convId}/markdown`)).text();
      assert.ok(mdText.includes('# API全链路验收对话（已重命名）'));

      const zipBuf = new Uint8Array(
        await (
          await fetch(`${baseUrl}/api/export/zip`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ids: [convId] }),
          })
        ).arrayBuffer()
      );
      const entries = unzipSync(zipBuf);
      assert.ok(entries['backup.json']);
      assert.equal(Object.keys(entries).filter((k) => k.startsWith('attachments/')).length, 2);

      const impJson = await (
        await fetch(`${baseUrl}/api/import`, {
          method: 'POST',
          headers: { 'X-MemoDock-Filename': 'roundtrip.zip', 'X-MemoDock-Format': 'auto' },
          body: zipBuf,
        })
      ).json();
      assert.equal(impJson.summary.detectedFormat, 'memodock');
      assert.equal(impJson.summary.updated, 1);

      // 6. Hot backup + GET /api/backups + POST /api/backups/restore full closed loop (and traversal 400)
      const { backup } = await (await fetch(`${baseUrl}/api/backup`, { method: 'POST' })).json();
      assert.ok(fs.existsSync(backup.path));
      const backupFile = path.basename(backup.path);

      const { backups } = await (await fetch(`${baseUrl}/api/backups`)).json();
      assert.ok(backups.some((b) => b.filename === backupFile));

      // Create an extra ephemeral conversation, then restore snapshot -> ephemeral disappears!
      const tempUpsert = await (
        await fetch(`${baseUrl}/api/conversations/upsert`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            externalId: 'ephemeral-before-restore',
            platform: 'kimi',
            title: '即将被备份恢复回滚的临时对话',
            messages: [{ role: 'user', content: '临时消息' }],
          }),
        })
      ).json();
      assert.equal((await fetch(`${baseUrl}/api/conversations/${tempUpsert.id}`)).status, 200);

      const badRestore = await fetch(`${baseUrl}/api/backups/restore`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ filename: '../memodock.db' }),
      });
      assert.equal(badRestore.status, 400);

      const restoreRes = await fetch(`${baseUrl}/api/backups/restore`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ filename: backupFile }),
      });
      assert.equal(restoreRes.status, 200);
      const restoreJson = await restoreRes.json();
      assert.equal(restoreJson.ok, true);
      assert.equal(restoreJson.restoredFrom, backupFile);
      assert.equal((await fetch(`${baseUrl}/api/conversations/${tempUpsert.id}`)).status, 404);

      const sseRestored = await sse.waitFor(
        (e) => e.event === 'update' && e.data?.type === 'backup_restored' && e.data?.restoredFrom === backupFile
      );
      assert.equal(sseRestored.data.restoredFrom, backupFile);
    } finally {
      sse.close();
    }
  });

  it('supports POST /api/mcp/install (dryRun + real write + .bak + Skill) and POST /api/mcp/uninstall in isolated homeDir', async () => {
    const agTargetPath = path.join(fakeHomeDir, '.gemini', 'config', 'mcp_config.json');
    fs.mkdirSync(path.dirname(agTargetPath), { recursive: true });
    fs.writeFileSync(
      agTargetPath,
      JSON.stringify({ mcpServers: { existing_srv: { url: 'http://127.0.0.1:9000/mcp' } } }, null, 2),
      'utf-8'
    );

    // 1. dryRun=true previews without writing or creating .bak
    const dryRes = await fetch(`${baseUrl}/api/mcp/install`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: 'antigravity', transport: 'http', dryRun: true, installSkill: true }),
    });
    assert.equal(dryRes.status, 200);
    const dryJson = await dryRes.json();
    assert.equal(dryJson.dryRun, true);
    assert.equal(dryJson.targetPath, agTargetPath);
    assert.ok(dryJson.content.includes('memodock'));
    assert.ok(dryJson.content.includes(`http://127.0.0.1:${handle.port}/mcp/antigravity`));
    assert.ok(!fs.existsSync(`${agTargetPath}.bak`), 'dryRun must NOT write .bak');
    assert.ok(!fs.readFileSync(agTargetPath, 'utf-8').includes('memodock'), 'dryRun must NOT modify file');

    // 2. Real install writes config, creates .bak, and installs memodock-recall Skill
    const realRes = await fetch(`${baseUrl}/api/mcp/install`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: 'antigravity', transport: 'http', dryRun: false, installSkill: true }),
    });
    assert.equal(realRes.status, 200);
    const realJson = await realRes.json();
    assert.equal(realJson.dryRun, false);
    assert.equal(realJson.targetPath, agTargetPath);
    assert.equal(realJson.backupPath, `${agTargetPath}.bak`);
    assert.equal(realJson.skillInstalled, true);
    assert.ok(realJson.skillPath && fs.existsSync(realJson.skillPath), 'SKILL.md should be installed');
    assert.ok(fs.existsSync(`${agTargetPath}.bak`));

    const installed = JSON.parse(fs.readFileSync(agTargetPath, 'utf-8'));
    assert.ok(installed.mcpServers.existing_srv, 'must preserve existing servers');
    assert.equal(installed.mcpServers.memodock.url, `http://127.0.0.1:${handle.port}/mcp/antigravity`);

    // 3. Real uninstall removes ONLY memodock & cleans Skill
    const unRes = await fetch(`${baseUrl}/api/mcp/uninstall`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: 'antigravity', removeSkill: true }),
    });
    assert.equal(unRes.status, 200);
    const unJson = await unRes.json();
    assert.equal(unJson.removed, true);
    assert.equal(unJson.skillRemoved, true);
    assert.ok(!fs.existsSync(realJson.skillPath), 'SKILL.md should be cleaned on uninstall');

    const afterUninstall = JSON.parse(fs.readFileSync(agTargetPath, 'utf-8'));
    assert.ok(afterUninstall.mcpServers.existing_srv);
    assert.equal(afterUninstall.mcpServers.memodock, undefined);
  });

  it('strictly blocks SSRF to loopback/private/metadata URLs during POST /api/conversations/upsert remote image backfill', async () => {
    let canaryHits = 0;
    const canary = http.createServer((_req, res) => {
      canaryHits += 1;
      res.writeHead(200, { 'Content-Type': 'image/png' });
      res.end(Buffer.from(SAMPLE_PNG_BASE64, 'base64'));
    });
    await new Promise((resolve) => canary.listen(0, '127.0.0.1', resolve));
    const canaryPort = canary.address().port;

    try {
      const ssrfUrls = [
        `http://127.0.0.1:${canaryPort}/secret-v4.png`,
        `http://localhost:${canaryPort}/secret-localhost.png`,
        `http://[::1]:${canaryPort}/secret-v6.png`,
        `http://[::ffff:127.0.0.1]:${canaryPort}/secret-mapped.png`,
        'http://169.254.169.254/latest/meta-data/',
        'http://10.0.0.1/internal.png',
        'http://192.168.1.1/router.png',
      ];

      const upsertRes = await fetch(`${baseUrl}/api/conversations/upsert`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          externalId: 'ssrf-guard-conv',
          platform: 'chatgpt',
          title: 'SSRF内网拦截验证',
          messages: [
            {
              role: 'user',
              content: '包含多个恶意内网图片sourceUrl的载荷',
              attachments: ssrfUrls.map((u, idx) => ({
                filename: `evil-${idx}.png`,
                mimeType: 'image/png',
                sourceUrl: u,
              })),
            },
          ],
        }),
      });
      assert.equal(upsertRes.status, 200);
      const { id } = await upsertRes.json();

      assert.equal(canaryHits, 0, 'SSRF protection MUST NOT issue any HTTP request to 127.0.0.1/localhost/::1');

      const conv = store.getConversation(id);
      for (const att of conv.messages[0].attachments) {
        assert.equal(att.localPath, '', `SSRF URL ${att.sourceUrl} must NOT be downloaded to localPath`);
        assert.equal(att.sizeBytes, 0);
      }
    } finally {
      await new Promise((resolve) => canary.close(resolve));
    }
  });

  it('serves Streamable HTTP MCP (/mcp/:clientId), POST /api/recall, and GET /api/recall/activity audit log', async () => {
    const mcpEndpoint = `${baseUrl}/mcp/deepseek-harness`;
    const mcpHeaders = {
      'Content-Type': 'application/json',
      Accept: 'application/json, text/event-stream',
    };

    // 1. initialize
    const initRes = await fetch(mcpEndpoint, {
      method: 'POST',
      headers: mcpHeaders,
      body: JSON.stringify({
        jsonrpc: '2.0',
        id: 1,
        method: 'initialize',
        params: {
          protocolVersion: '2024-11-05',
          capabilities: {},
          clientInfo: { name: 'dsh-test-client', version: '1.0.0' },
        },
      }),
    });
    assert.equal(initRes.status, 200);
    const initJson = await initRes.json();
    assert.equal(initJson.result.serverInfo.name, 'memodock');

    // 2. tools/list -> 10 tools
    const listRes = await fetch(mcpEndpoint, {
      method: 'POST',
      headers: mcpHeaders,
      body: JSON.stringify({ jsonrpc: '2.0', id: 2, method: 'tools/list', params: {} }),
    });
    assert.equal(listRes.status, 200);
    const listJson = await listRes.json();
    assert.equal(listJson.result.tools.length, 10);
    assert.ok(listJson.result.tools.some((t) => t.name === 'read_project_memory'));
    assert.ok(listJson.result.tools.some((t) => t.name === 'propose_project_memory'));
    assert.ok(listJson.result.tools.some((t) => t.name === 'recall'));
    assert.ok(listJson.result.tools.some((t) => t.name === 'list_conversations'));

    const syncResponse = await fetch(mcpEndpoint, {
      method: 'POST',
      headers: mcpHeaders,
      body: JSON.stringify({
        jsonrpc: '2.0', id: 20, method: 'tools/call',
        params: { name: 'sync_and_stats', arguments: {} },
      }),
    });
    const sync = JSON.parse((await syncResponse.json()).result.content[0].text);
    assert.equal(sync.syncSummary.results.find((r) => r.agent === 'gemini_cli').scannedFiles, 1);

    // 3. tools/call recall over Streamable HTTP -> logs callerId='deepseek-harness'
    const callRes = await fetch(mcpEndpoint, {
      method: 'POST',
      headers: mcpHeaders,
      body: JSON.stringify({
        jsonrpc: '2.0',
        id: 3,
        method: 'tools/call',
        params: {
          name: 'recall',
          arguments: { query: 'contextIsolation Origin' },
        },
      }),
    });
    assert.equal(callRes.status, 200);
    const callJson = await callRes.json();
    assert.ok(!callJson.result.isError);
    assert.ok(callJson.result.content[0].text.includes('contextIsolation'));

    // 4. Direct REST POST /api/recall
    const restRecallRes = await fetch(`${baseUrl}/api/recall`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: 'Electron', callerId: 'desktop-playground' }),
    });
    assert.equal(restRecallRes.status, 200);
    const restRecall = await restRecallRes.json();
    assert.ok(restRecall.processId);
    assert.ok(restRecall.returnedRegions >= 1);

    // 5. GET /api/recall/activity confirms both callerIds audited
    const actRes = await fetch(`${baseUrl}/api/recall/activity?limit=20`);
    assert.equal(actRes.status, 200);
    const { items } = await actRes.json();
    assert.ok(items.some((a) => a.callerId === 'deepseek-harness' && a.hitCount >= 1));
    assert.ok(items.some((a) => a.callerId === 'desktop-playground' && a.hitCount >= 1));
  });

  it('enforces 6-digit pairing token security when requirePairingToken=true for API and HTTP MCP while keeping health public', async () => {
    const authStore = new MemoDockStore(path.join(tmpRoot, 'pairing-auth-data'));
    authStore.saveConfig({ requirePairingToken: true, autoSyncAgents: false });
    const project = path.join(tmpRoot, 'paired-project');
    const { id: conversationId } = authStore.upsertConversation({
      workspaceCwd: project,
      externalId: 'secret-paired-1',
      platform: 'claude',
      title: '受配对令牌保护的私密对话',
      messages: [{ role: 'user', content: '只有配对认证通过后才能查询这条机密内容' }],
    });

    const authPort = await getFreePort();
    const authHandle = createMemoDockServer(authStore, { port: authPort });
    const boundPort = await authHandle.ready;
    const authBase = `http://127.0.0.1:${boundPort}`;

    try {
      // 1. /api/health stays accessible (no conversation data leaked) and reports pairingRequired: true
      const health = await (await fetch(`${authBase}/api/health`)).json();
      assert.equal(health.ok, true);
      assert.equal(health.pairingRequired, true);
      assert.equal(health.conversations, undefined);
      assert.equal(health.dataDir, undefined);

      // 2. Protected routes reject unauthenticated callers with 401
      const unauthSearch = await fetch(`${authBase}/api/search?q=机密`);
      assert.equal(unauthSearch.status, 401);
      const unauthCode = await fetch(`${authBase}/api/auth/pairing-code`, { method: 'POST' });
      assert.equal(unauthCode.status, 401);
      const unauthSse = await openSseStream(boundPort, '/api/events');
      assert.equal(unauthSse.status, 401);
      unauthSse.close();

      // 3. Desktop/local caller with X-MemoDock-Token generates a 6-digit one-time pairing code
      const codeRes = await fetch(`${authBase}/api/auth/pairing-code`, {
        method: 'POST',
        headers: { 'X-MemoDock-Token': authHandle.authToken },
      });
      assert.equal(codeRes.status, 200);
      const { code, ttlSec } = await codeRes.json();
      assert.match(code, /^\d{6}$/);
      assert.equal(ttlSec, 120);

      // 4. Wrong pairing code fails with 401
      const wrongCode = code === '000000' ? '111111' : '000000';
      const badPair = await fetch(`${authBase}/api/auth/pair`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: wrongCode }),
      });
      assert.equal(badPair.status, 401);

      // 5. Valid pairing code succeeds ONCE and returns local token
      const pairRes = await fetch(`${authBase}/api/auth/pair`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code }),
      });
      assert.equal(pairRes.status, 200);
      const { ok, token } = await pairRes.json();
      assert.equal(ok, true);
      assert.equal(token, authHandle.authToken);

      // Reusing the same 6-digit code MUST fail with 401 (one-time use)
      const replayPair = await fetch(`${authBase}/api/auth/pair`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code }),
      });
      assert.equal(replayPair.status, 401);

      // 6. Authenticated requests succeed via X-MemoDock-Token & SSE ?token=
      const authedSearch = await fetch(`${authBase}/api/search?q=${encodeURIComponent('机密')}`, {
        headers: { 'X-MemoDock-Token': token },
      });
      assert.equal(authedSearch.status, 200);
      assert.equal((await authedSearch.json()).total, 1);

      const authedSse = await openSseStream(boundPort, `/api/events?token=${encodeURIComponent(token)}`);
      assert.equal(authedSse.status, 200);
      await authedSse.waitFor((e) => e.event === 'connected');
      authedSse.close();

      // 7. 两种HTTP MCP路径都只接受请求头中的配对令牌。
      for (const route of ['/mcp', '/mcp/codex/']) {
        for (const method of ['GET', 'POST', 'DELETE']) {
          const denied = await fetch(authBase + route, { method });
          assert.equal(denied.status, 401);
          assert.equal((await denied.json()).pairingRequired, true);
        }
      }
      const wrong = await fetch(`${authBase}/mcp/codex`, {
        method: 'POST',
        headers: { Authorization: 'Bearer invalid' },
      });
      assert.equal(wrong.status, 401);
      const queryOnly = await fetch(`${authBase}/mcp?token=${encodeURIComponent(token)}`, { method: 'POST' });
      assert.equal(queryOnly.status, 401);
      const mcpRes = await fetch(`${authBase}/mcp/codex`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json, text/event-stream',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }),
      });
      assert.equal(mcpRes.status, 200);
      assert.equal((await mcpRes.json()).result.tools.length, 10);

      // 配对通过后仍须核对项目和原文，候选不能直接成为可读记忆。
      const call = async (name, args) => {
        const response = await fetch(`${authBase}/mcp/codex`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
          body: JSON.stringify({ jsonrpc: '2.0', id: 2, method: 'tools/call', params: { name, arguments: args } }),
        });
        assert.equal(response.status, 200);
        return (await response.json()).result;
      };
      const proposal = { project, conversationId, seq: 0, kind: 'rule', summary: '启用配对保护' };
      for (const invalid of [{ project: 'paired-project' }, { project: tmpRoot }, { seq: 1 }]) {
        const denied = await call('propose_project_memory', { ...proposal, ...invalid });
        assert.equal(denied.isError, true);
      }
      const pending = await call('propose_project_memory', proposal);
      const { status, id } = JSON.parse(pending.content[0].text);
      assert.equal(status, 'pending');
      const read = async () => JSON.parse((await call('read_project_memory', { project })).content[0].text);
      assert.deepEqual(await read(), { memories: [] });
      runRelay(authStore.dbPath, { type: 'review', project, ids: [id], approve: true });
      const result = await read();
      assert.equal(result.memories[0].summary, proposal.summary);
      assert.equal(result.memories[0].seq, 0);
      assert.doesNotMatch(JSON.stringify(result), /机密内容/);
    } finally {
      await authHandle.close();
      authStore.close();
    }
  });
});
