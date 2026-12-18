import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { request } from 'node:http';
import path from 'node:path';
import { redactSecrets } from './relay-format.js';

// 授权留在本机，不随对话导入或数据库快照恢复。只连接用户自行启动的本机模型。
const digest = (text: string) => createHash('sha256').update(text).digest('hex');
const marker = (db: string, project: string) => path.join(path.dirname(db), 'local-embedding', digest(project));
const cache = new Map<string, Float32Array>();
const connecting = new Map<string, AbortController>();

export function embeddingEnabled(db: string, project: string) {
  return !!project && existsSync(marker(db, project));
}

class BatchUnsupported extends Error {}

function localRequest(signal: AbortSignal, input?: string[]) {
  return new Promise<unknown>((resolve, reject) => {
    const req = request({
      hostname: '127.0.0.1', port: 43651, agent: false, signal,
      path: input ? '/v1/embeddings' : '/v1/models', method: input ? 'POST' : 'GET',
      headers: { 'Content-Type': 'application/json' },
    }, (res) => {
      const parts: Buffer[] = [];
      let size = 0;
      res.on('error', reject);
      res.on('data', (part: Buffer) => {
        size += part.length;
        if (size > 65536 * (input?.length || 1)) res.destroy(new Error('本机模型响应过大'));
        else parts.push(part);
      });
      res.on('end', () => {
        if (input && input.length > 1 && ([400, 413, 422].includes(res.statusCode || 0))) {
          return reject(new BatchUnsupported('本机模型不支持批量请求'));
        }
        if (res.statusCode !== 200) return reject(new Error('本机模型不可用'));
        try {
          resolve(JSON.parse(Buffer.concat(parts).toString()));
        } catch (error) {
          reject(error);
        }
      });
    });
    req.on('error', reject);
    req.setTimeout(8000, () => req.destroy(new Error('本机模型响应超时')));
    req.end(input ? JSON.stringify({ model: 'local-embed', input }) : undefined);
  });
}

async function checkModel(signal: AbortSignal) {
  const info = await localRequest(signal) as { data?: { id: string }[] };
  if (!info?.data?.some((m) => m.id === 'local-embed')) throw new Error('请检查本机模型名称');
}

function unitVector(v?: number[]) {
  if (!Array.isArray(v) || v.length !== 1024 || !v.every(Number.isFinite)) throw new Error('请检查本机模型维度');
  const norm = Math.hypot(...v);
  if (!norm || !Number.isFinite(norm)) throw new Error('本机模型向量无效');
  return Float32Array.from(v, (x) => x / norm);
}

async function encode(input: string[], signal: AbortSignal) {
  const response = await localRequest(signal, input) as { data?: { index?: number; embedding?: number[] }[] };
  const rows = response?.data;
  if (!Array.isArray(rows) || !rows.length) throw new Error('本机模型未返回向量');
  // 批量响应可能乱序。无法核对下标时按单段重试，避免向量与出处错配。
  rows.sort((a, b) => (a.index ?? 0) - (b.index ?? 0));
  if (input.length > 1 && (rows.length !== input.length || rows.some((row, i) => row.index !== i))) {
    throw new BatchUnsupported('本机模型批量下标错误');
  }
  if (rows.length !== input.length || (rows[0].index ?? 0) !== 0) throw new Error('本机模型向量下标错误');
  return rows.map((row) => unitVector(row.embedding));
}

export async function setEmbeddingEnabled(db: string, project: string, enabled: boolean) {
  const file = marker(db, project);
  connecting.get(file)?.abort();
  if (!enabled) {
    rmSync(file, { force: true });
    cache.clear();
    return;
  }
  const controller = new AbortController();
  connecting.set(file, controller);
  try {
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(3000)]);
    await checkModel(signal);
    await encode(['本地检索'], signal);
    signal.throwIfAborted();
    mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
    if (!existsSync(file)) writeFileSync(file, '', { flag: 'wx', mode: 0o600 });
  } finally {
    if (connecting.get(file) === controller) connecting.delete(file);
  }
}

// 长报告按段落切开，保留与查询最接近的一段，每条出处只占一个名次。
function passages(text: string) {
  const parts: string[] = [];
  let start = 0;
  while (start < text.length && parts.length < 16) {
    let end = Math.min(text.length, start + 480);
    if (end < text.length) {
      const split = text.lastIndexOf('\n', end);
      if (split > start + 200) end = split + 1;
    }
    const piece = text.slice(start, end).trim();
    if (piece) parts.push(piece);
    start = end;
  }
  return parts;
}

export async function similarities(query: string, texts: string[], allowed: () => boolean, cancel?: AbortSignal, budget = 8000) {
  const timeout = AbortSignal.timeout(budget);
  const signal = cancel ? AbortSignal.any([timeout, cancel]) : timeout;
  // Stdio和桌面可能分属不同进程，每次发送前都检查授权是否仍在。
  const check = () => {
    signal.throwIfAborted();
    if (!allowed()) throw new Error('本项目语义检索已关闭');
  };
  check();
  await checkModel(signal);
  const question = redactSecrets(query.slice(0, 512)).value;
  const groups: string[][] = [];
  let remaining = 400;
  for (const text of texts.slice(0, 160)) {
    const parts = passages(text).slice(0, remaining);
    groups.push(parts);
    remaining -= parts.length;
    if (!remaining) break;
  }
  // 本轮持有命中的向量，防止批量写入时淘汰尚未打分的缓存项。
  const vectors = new Map<string, Float32Array>();
  const pending: string[] = [];
  for (const part of new Set([question, ...groups.flat()])) {
    const known = cache.get(digest(part));
    if (known) vectors.set(part, known);
    else pending.push(part);
  }
  let batchSize = 4;
  for (let start = 0; start < pending.length;) {
    check();
    const batch = pending.slice(start, start + batchSize);
    let encoded: Float32Array[];
    try {
      encoded = await encode(batch, signal);
    } catch (error) {
      if (!(error instanceof BatchUnsupported)) throw error;
      batchSize = 1;
      continue;
    }
    check();
    batch.forEach((part, i) => {
      if (cache.size >= 1024) cache.delete(cache.keys().next().value!);
      cache.set(digest(part), encoded[i]);
      vectors.set(part, encoded[i]);
    });
    start += batch.length;
  }
  check();
  const q = vectors.get(question)!;
  return groups.map((parts) => {
    let best = 0;
    for (const part of parts) {
      const vector = vectors.get(part)!;
      best = Math.max(best, vector.reduce((s, n, i) => s + n * q[i], 0));
    }
    return best;
  });
}
