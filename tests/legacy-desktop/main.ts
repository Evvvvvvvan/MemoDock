import { Console } from 'node:console';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { Worker } from 'node:worker_threads';
import { MemoDockStore } from '../../packages/core/src/db';
import type { RelayRequest, RelayBoard } from '../../packages/core/src/relay';
import { embeddingEnabled, setEmbeddingEnabled, similarities } from '../../packages/core/src/local-embedding';
import { rankMemory } from '../../packages/core/src/memory-search';
import { label, privacyDefault, scrub } from '../../packages/core/src/relay-format';
import { PLATFORM_META, type AgentSyncSummary } from '../../packages/core/src/types';
import { documentArchive, readTextDocument } from '../../packages/core/src/document-import';
import { readerAction } from './render';
import { decorateRelayBoard, relayNative } from './relay-native';
import { version } from '../../packages/desktop/package.json';

// 标准输出由宿主独占，依赖库的普通日志不能混进按行分隔的消息。
globalThis.console = new Console(process.stderr);

function send(message: object) {
  if (!process.stdout.destroyed) process.stdout.write(JSON.stringify(message) + '\n');
}

async function searchRelay(dbPath: string, request: RelayRequest, board: RelayBoard, signal: AbortSignal,
  preview?: (result: RelayBoard) => void) {
  if (request.type === 'embedding') {
    if (request.project !== board.project || !board.conversations.length) throw new Error('请重新选择项目');
    try {
      await setEmbeddingEnabled(dbPath, board.project, request.enabled);
      board.embedding = request.enabled;
    } catch (error) {
      if (!request.enabled) throw error;
      throw new Error('连接失败，请在本机43651端口启动1024维的local-embed模型后重试');
    }
  }
  signal.throwIfAborted();
  const query = request.query?.trim();
  if (!query) return board;
  const docs = board.entries.filter((m) => !request.conversationIdFilter || m.conversationId === request.conversationIdFilter)
    .flatMap((m) => {
      const category = `${PLATFORM_META[m.source.platform]?.name || ''} ${m.source.title} ${m.source.tags} ${label[m.kind]}`;
      // 摘要和原文各自检索，避免长原文稀释已确认的短结论。
      const original = {
        entry: m, text: m.content, category, source: PLATFORM_META[m.source.platform]?.name,
        conversation: m.conversationId, role: m.role, seq: m.seq,
      };
      return m.summary ? [{ ...original, text: m.summary, confirmed: !m.retiredBy }, original] : [original];
    });
  const order = (scores?: number[]) => [...new Set(rankMemory(docs, query, scores).map((doc) => doc.entry.stamp))];
  let fallback = false;
  let scores: number[] | undefined;
  let initial: string[] | undefined;
  if (board.embedding && docs.length && request.type === 'read') {
    // 热查询只返回一次。冷查询复用同一批候选，先展示关键词命中，避免等完整个项目的向量计算。
    const timer = preview && setTimeout(() => {
      if (signal.aborted) return;
      initial = order();
      preview({ ...board, search: { query, order: initial, fallback: false } });
    }, 90);
    try {
      scores = await similarities(query, docs.slice(0, 160).map(({ entry, text }) =>
        entry.retiredBy ? '' : scrub(text, privacyDefault, board.project, entry.files).value),
        () => embeddingEnabled(dbPath, board.project), signal, preview ? 30000 : 8000);
    } catch {
      if (signal.aborted) return board;
      fallback = true;
    } finally {
      clearTimeout(timer);
    }
  }
  board.search = { query, order: fallback && initial ? initial : order(scores), fallback };
  return board;
}

function readBoard(dbPath: string, request: RelayRequest, signal: AbortSignal) {
  return new Promise<RelayBoard>((resolve, reject) => {
    const worker = new Worker(path.join(__dirname, 'relay-worker.cjs'), {
      workerData: { dbPath, request },
    });
    const cancel = () => {
      void worker.terminate();
      reject(new Error('检索已取消'));
    };
    signal.addEventListener('abort', cancel, { once: true });
    worker.once('message', resolve);
    worker.once('error', reject);
    worker.once('exit', () => {
      signal.removeEventListener('abort', cancel);
      reject(new Error('项目接力读取中断'));
    });
  });
}

// 首屏只读同一份快照，不提前初始化表或跳过主库完整性检查。
async function firstPage(limit: number) {
  let snapshot: MemoDockStore | undefined;
  let line: string;
  try {
    snapshot = new MemoDockStore(undefined, { readOnlySnapshot: true, busyTimeoutMs: 60 });
    const list = snapshot.search({ limit });
    const first = list.items[0];
    if (!first) return;
    const conversation = snapshot.getConversation(first.id);
    if (!conversation) return;
    const { theme, autoSyncAgents } = snapshot.getConfig();
    line = JSON.stringify({ event: 'initial', data: {
      ...list, conversation, stats: snapshot.getStats(), theme, autoSyncAgents,
    } });
  } catch {
    // 首次建库、迁移或读取锁冲突时，交给常规启动流程处理。
    return;
  } finally {
    snapshot?.close();
  }
  // 大会话需等管道排空，不能让随后的同步校验阻塞正文送达。
  await new Promise<void>((resolve, reject) => {
    process.stdout.write(line + '\n', (err) => err ? reject(err) : resolve());
  });
}

async function main() {
  const pageSize = Number(process.argv[3]);
  if (process.argv[2] === '--initial' && Number.isInteger(pageSize) && pageSize > 0 && pageSize <= 200) {
    await firstPage(pageSize);
  }
  // 首屏数据发出后再装载HTTP、MCP及采集器，避免这些模块阻塞原文绘制。
  const { createMemoDockServer } = await import('../../packages/core/src/server');
  const store = new MemoDockStore();
  const handle = createMemoDockServer(store, { mcpEntryPath: path.join(__dirname, 'index.cjs') });
  try {
    await handle.ready;
  } catch (error) {
    await handle.close();
    store.close();
    throw error;
  }

  const runtime = () => {
    const { theme, autoSyncAgents } = store.getConfig();
    return {
      apiBaseUrl: `http://127.0.0.1:${handle.port}`,
      port: handle.port,
      authToken: handle.authToken,
      version,
      dataDir: store.dataDir,
      platform: process.platform,
      isPackaged: path.basename(path.dirname(__dirname)) === 'Resources',
      autoSyncAgents,
      theme,
    };
  };

  let syncing: Promise<AgentSyncSummary> | undefined;
  function sync() {
    return syncing ??= handle.triggerAgentSyncAsync().then((summary) => {
      send({ event: 'syncCompleted', data: summary });
      return summary;
    }).finally(() => { syncing = undefined; });
  }

  let search: { id: number; controller: AbortController } | undefined;
  async function relay(id: number, request: RelayRequest) {
    if (!request || typeof request.type !== 'string') throw new Error('缺少项目接力请求');
    search?.controller.abort();
    const controller = new AbortController();
    search = request.type === 'read' ? { id, controller } : undefined;
    const { signal } = controller;
    try {
      const board = await readBoard(store.dbPath, request, signal);
      const preview = request.type === 'read' ? (result: RelayBoard) => send({ id, preview: decorateRelayBoard(result) }) : undefined;
      const result = await searchRelay(store.dbPath, request, board, signal, preview);
      if (signal.aborted) throw new Error('检索已取消');
      return decorateRelayBoard(result);
    } finally {
      if (search?.controller === controller) search = undefined;
    }
  }

  async function invoke(id: number, method: string, args: unknown[]) {
    switch (method) {
      case 'documentPreview': {
        const [name, encoded] = args;
        if (typeof name !== 'string' || typeof encoded !== 'string') throw new Error('缺少文档');
        const doc = await readTextDocument(new File([Buffer.from(encoded, 'base64')], name));
        let offset = 0;
        while (true) {
          const { items, total } = store.search({ platform: 'custom', limit: 200, offset });
          const prior = items.find((item) => item.externalId === doc.externalId);
          if (prior) return { existing: prior.id, title: prior.title };
          offset += items.length;
          if (!items.length || offset >= total) break;
        }
        return { text: doc.text, format: doc.format, archive: JSON.parse(await documentArchive(doc).text()) };
      }
      case 'getRuntime': return runtime();
      case 'relayNative': return relayNative(args[0]);
      case 'readerContinuation':
      case 'readerMath': return readerAction(store, method, args);
      case 'getSourceHealth': return store.getSourceHealth();
      case 'relay': return relay(id, args[0] as RelayRequest);
      case 'cancelRelaySearch':
        if (!search || search.id !== args[0]) return false;
        search.controller.abort();
        return true;
      case 'triggerSyncFromTray': return sync();
      case 'setAutoSync': {
        const [autoSyncAgents] = args;
        if (typeof autoSyncAgents !== 'boolean') throw new Error('请指定自动同步开关');
        const config = store.saveConfig({ autoSyncAgents });
        handle.resetAutoSyncTimer();
        send({ event: 'configChanged', data: config });
        return config;
      }
      default: throw new Error('未知的桌面请求');
    }
  }

  const input = createInterface({ input: process.stdin, crlfDelay: Infinity });
  const pending = new Set<Promise<void>>();
  let closing = false;
  const bootTimer = setTimeout(() => {
    if (store.getConfig().autoSyncAgents) {
      void sync().catch(() => console.error('启动同步失败'));
    }
  }, 1200);
  bootTimer.unref();

  // 停止新请求，取消只读搜索，等已提交的写入结束后再关闭数据库。
  async function shutdown(id?: number) {
    if (closing) return;
    closing = true;
    clearTimeout(bootTimer);
    input.close();
    process.stdin.destroy();
    search?.controller.abort();
    try {
      const closed = handle.close();
      await Promise.allSettled([...pending, syncing]);
      await closed;
      store.close();
      if (id !== undefined) send({ id, result: true });
    } catch {
      if (id !== undefined) send({ id, error: '后台服务关闭失败' });
      process.exitCode = 1;
    }
  }

  input.on('line', (line) => {
    if (closing) return;
    let request;
    try {
      request = JSON.parse(line);
    } catch {
      return;
    }
    if (!Number.isSafeInteger(request?.id)) return;
    const { id, method, args } = request;
    if (typeof method !== 'string' || !Array.isArray(args)) {
      send({ id, error: '桌面请求格式无效' });
      return;
    }
    if (method === 'shutdown') {
      void shutdown(id);
      return;
    }
    const task = invoke(id, method, args).then(
      (result) => send({ id, result }),
      (error) => send({ id, error: error instanceof Error ? error.message : '后台请求失败' }),
    ).finally(() => pending.delete(task));
    pending.add(task);
  });
  const stop = () => void shutdown();
  input.on('close', stop);
  input.on('error', stop);
  process.stdout.on('error', stop);
  process.once('SIGINT', stop);
  process.once('SIGTERM', stop);
  send({ event: 'ready', data: runtime() });
}

void main().catch(() => {
  console.error('MemoDock 后台服务启动失败');
  process.exitCode = 1;
});
