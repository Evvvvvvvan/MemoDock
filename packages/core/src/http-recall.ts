import { createHash } from 'node:crypto';
import { channel } from 'node:diagnostics_channel';
import { statSync } from 'node:fs';
import type { ServerResponse } from 'node:http';
import path from 'node:path';
import { Worker } from 'node:worker_threads';
import type { MemoDockStore } from './db.js';
import type { prepareRecall } from './recall.js';
import type { RecallRequest, RecallResponse } from './types.js';

type Prepared = ReturnType<typeof prepareRecall>;
const diagnostics = channel('memodock.recall');

function workerEntry() {
  // 桌面 CJS 包与线程脚本同目录，独立核心包由 ESM 加载。
  try {
    return new URL('./recall-worker.js', import.meta.url);
  } catch {
    return path.join(__dirname, 'recall-worker.cjs');
  }
}

// 仅保留尚未写出的页。独立 Stdio 进程也会写库，主库或 WAL 变化后必须重新读取。
function revision(dbPath: string) {
  return [dbPath, dbPath + '-wal'].map((file) => {
    const stat = statSync(file, { bigint: true, throwIfNoEntry: false });
    return stat && [stat.ino, stat.mtimeNs, stat.size].join(':');
  }).join('/');
}

export class HttpRecall {
  private worker?: Worker;
  private queue = Promise.resolve();
  private generation = 0;
  private rounds = new Map<string, { response: ServerResponse; done: Promise<void> }>();
  private retries = new Map<string, { version: string; prepared: Prepared; timer: NodeJS.Timeout }>();

  constructor(private store: MemoDockStore, private onRecorded: (callerId: string) => void) {}

  reset() {
    this.generation++;
    for (const retry of this.retries.values()) clearTimeout(retry.timer);
    this.retries.clear();
    this.rounds.clear();
    void this.worker?.terminate();
    this.worker = undefined;
  }

  async execute(response: ServerResponse, request: RecallRequest): Promise<RecallResponse> {
    const generation = this.generation;
    const checkActive = () => {
      if (generation !== this.generation || response.destroyed || response.writableEnded) {
        throw new Error('召回已取消');
      }
    };
    const processId = request.processId?.trim();
    // 同一调用方的同一轮须等前一响应结束后再读游标，其他请求只排队等待线程计算。
    if (processId) {
      const key = JSON.stringify([request.callerId, processId]);
      let previous;
      while ((previous = this.rounds.get(key))) {
        if (previous.response === response) throw new Error('同一批请求内不能并行续拉同一轮召回');
        await previous.done;
        checkActive();
      }
      checkActive();
      const done = new Promise<void>((resolve) => {
        response.once('close', () => {
          if (this.rounds.get(key)?.response === response) this.rounds.delete(key);
          resolve();
        });
      });
      this.rounds.set(key, { response, done });
    }

    const key = createHash('sha256').update(JSON.stringify(request)).digest('hex');
    const started = performance.now();
    const job = this.queue.then(async () => {
      checkActive();
      let version = revision(this.store.dbPath);
      const retry = this.retries.get(key);
      clearTimeout(retry?.timer);
      this.retries.delete(key);
      const replay = retry?.version === version;
      let prepared = replay ? retry.prepared : await this.compute(response, request);
      // 独立进程若在精排期间推进了同一轮，以最新快照重算一次。
      if (processId && version !== revision(this.store.dbPath)) {
        checkActive();
        version = revision(this.store.dbPath);
        prepared = await this.compute(response, request);
      }
      return { version, prepared, replay };
    });
    this.queue = job.then(() => undefined, () => undefined);
    const { version, prepared, replay } = await job;
    checkActive();

    // finish 表示服务端已写出。提前断开时不推进游标，重试只允许复用完全相同的请求。
    response.once('finish', () => {
      if (generation !== this.generation || response.destroyed || response.statusCode !== 200) return;
      try {
        this.store.recordRecallDelivery(prepared.delivery);
        this.onRecorded(prepared.delivery.callerId);
      } catch (error) {
        console.error('[MemoDock] 记录召回交付失败', error);
      }
    });
    response.once('close', () => {
      if (generation !== this.generation || response.writableFinished || !processId) return;
      if (this.retries.size >= 4) {
        const oldest = this.retries.keys().next().value!;
        clearTimeout(this.retries.get(oldest)?.timer);
        this.retries.delete(oldest);
      }
      const timer = setTimeout(() => this.retries.delete(key), 15000).unref();
      this.retries.set(key, { version, prepared, timer });
    });
    diagnostics.publish({ phase: 'prepared', replay, ...prepared.metrics, totalMs: performance.now() - started });
    return prepared.result;
  }

  private compute(response: ServerResponse, request: RecallRequest): Promise<Prepared> {
    // 独立文件入口不能继承调用方从标准输入启动时使用的 --input-type。
    const worker = this.worker ??= new Worker(workerEntry(), { workerData: this.store.dataDir, execArgv: [] });
    worker.unref();
    return new Promise((resolve, reject) => {
      const cleanup = () => {
        worker.off('message', completed);
        worker.off('error', failed);
        worker.off('exit', exited);
        response.off('close', abort);
      };
      const completed = (value: Prepared) => {
        cleanup();
        resolve(value);
      };
      const failed = (error: Error) => {
        cleanup();
        if (this.worker === worker) this.worker = undefined;
        reject(error);
      };
      const exited = () => failed(new Error('召回工作线程已停止'));
      const abort = () => {
        if (this.worker === worker) this.worker = undefined;
        void worker.terminate();
      };
      worker.once('message', completed);
      worker.once('error', failed);
      worker.once('exit', exited);
      response.once('close', abort);
      worker.postMessage(request);
      diagnostics.publish({ phase: 'start' });
    });
  }
}
