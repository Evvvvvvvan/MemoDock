import { createHash } from 'node:crypto';
import { mkdtemp, open, rm, statfs, type FileHandle } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { setImmediate } from 'node:timers/promises';
import { promisify } from 'node:util';
import { crc32, deflateRaw } from 'node:zlib';
import { Zip, ZipDeflate, ZipPassThrough, type ZipInputFile } from 'fflate';
import { MemoDockStore } from './db.js';
import { exportConversationMarkdown } from './exporter.js';
import { attachmentZipPath, markdownZipPath } from './zip-layout.js';

const compress = promisify(deflateRaw);
const CHUNK = 64 * 1024;

// 只保留对话 ID 和去重后的本地附件索引。按未压缩正文、附件及 ZIP 目录开销预估临时空间。
async function planExport(snapshot: MemoDockStore, ids: string[] | undefined, signal: AbortSignal) {
  const selected = ids?.length ? new Set(ids) : null;
  const ordered: string[] = [];
  const attachments = new Map<string, { localPath: string; sha256: string }>();
  let bytes = 1024;
  let offset = 0;
  do {
    const page = snapshot.search({ offset, limit: 200 });
    for (const item of page.items) {
      if (selected && !selected.has(item.id)) continue;
      const conv = snapshot.getConversation(item.id)!;
      ordered.push(item.id);
      bytes += Buffer.byteLength(JSON.stringify(conv)) + Buffer.byteLength(exportConversationMarkdown(conv));
      bytes += 128 + 2 * Buffer.byteLength(markdownZipPath(conv));
      for (const message of conv.messages) {
        for (const att of message.attachments) {
          if (!att.localPath) continue;
          const name = attachmentZipPath(att);
          bytes += name.length + 16;
          if (attachments.has(name)) continue;
          attachments.set(name, { localPath: att.localPath, sha256: att.sha256 });
          bytes += att.sizeBytes + 128 + 2 * name.length;
        }
      }
      if (ordered.length % 16 === 0) await setImmediate(undefined, { signal });
    }
    offset += page.items.length;
    if (offset >= page.total || selected?.size === ordered.length) break;
    await setImmediate(undefined, { signal });
  } while (true);
  return { ordered, attachments, bytes };
}

async function writeZip(file: FileHandle, dataDir: string, ids: string[] | undefined, signal: AbortSignal) {
  const pending: Uint8Array[] = [];
  const zip = new Zip((error, chunk) => {
    if (error) throw error;
    if (chunk.length) pending.push(chunk);
  });
  const flush = async () => {
    signal.throwIfAborted();
    for (const chunk of pending) await file.writeFile(chunk, { signal });
    pending.length = 0;
  };

  // 同一只读事务内分批读取，避免同步、重命名或删除造成 JSON 和 Markdown 版本不一致。
  const snapshot = new MemoDockStore(dataDir, { readOnlySnapshot: true });
  let plan: Awaited<ReturnType<typeof planExport>>;
  try {
    plan = await planExport(snapshot, ids, signal);
    const disk = await statfs(tmpdir());
    if (plan.bytes > disk.bavail * disk.bsize) {
      throw new Error(`导出临时空间不足，预计需要 ${Math.ceil(plan.bytes / 1048576)} MB，请分批导出或释放空间。`);
    }

    const metadata = {
      format: 'memodock-backup',
      version: 2,
      exportedAt: new Date().toISOString(),
      count: plan.ordered.length,
      attachmentCount: plan.attachments.size,
    };
    const backup = new ZipDeflate('backup.json', { level: 6 });
    zip.add(backup);
    backup.push(Buffer.from(JSON.stringify(metadata).slice(0, -1) + ',"conversations":['));
    for (const [index, id] of plan.ordered.entries()) {
      const conv = snapshot.getConversation(id)!;
      for (const message of conv.messages) {
        for (const att of message.attachments) {
          if (att.localPath) Object.assign(att, { zipPath: attachmentZipPath(att) });
        }
      }
      const bytes = Buffer.from((index ? ',' : '') + JSON.stringify(conv));
      for (let pos = 0; pos < bytes.length; pos += CHUNK) {
        backup.push(bytes.subarray(pos, pos + CHUNK));
        await flush();
      }
      if (index % 16 === 0) await setImmediate(undefined, { signal });
    }
    backup.push(Buffer.from(']}'), true);
    await flush();

    for (const id of plan.ordered) {
      signal.throwIfAborted();
      const conv = snapshot.getConversation(id)!;
      const bytes = Buffer.from(exportConversationMarkdown(conv));
      // ZIP 目录保留每个条目的属性，逐篇压缩可避免保留每篇文档的压缩器缓冲区。
      const entry: ZipInputFile = {
        filename: markdownZipPath(conv),
        compression: 8,
        size: bytes.length,
        crc: crc32(bytes),
      };
      zip.add(entry);
      entry.ondata!(null, await compress(bytes), true);
      await flush();
    }
  } finally {
    snapshot.close();
  }

  const buffer = Buffer.allocUnsafe(CHUNK);
  for (const [name, attachment] of plan.attachments) {
    signal.throwIfAborted();
    const entry = new ZipPassThrough(name);
    const hash = createHash('sha256');
    zip.add(entry);
    const input = await open(attachment.localPath, 'r').catch((error) => {
      throw new Error('本地附件缺失或无法读取，请检查附件后重新导出。', { cause: error });
    });
    try {
      // 附件不压缩，必须等当前块写完后才能复用同一块读缓冲。
      while (true) {
        signal.throwIfAborted();
        const { bytesRead } = await input.read(buffer);
        if (!bytesRead) break;
        const chunk = buffer.subarray(0, bytesRead);
        hash.update(chunk);
        entry.push(chunk);
        await flush();
      }
    } finally {
      await input.close();
    }
    if (hash.digest('hex') !== attachment.sha256) throw new Error('附件内容已变更，请重新同步后导出。');
    entry.push(new Uint8Array(), true);
    await flush();
  }
  zip.end();
  await flush();
}

export async function withExportZip(
  dataDir: string,
  ids: string[] | undefined,
  signal: AbortSignal,
  send: (filename: string, bytes: number) => Promise<void>
): Promise<void> {
  signal.throwIfAborted();
  const directory = await mkdtemp(path.join(tmpdir(), 'memodock-export-'));
  try {
    const filename = path.join(directory, 'archive.zip');
    const file = await open(filename, 'wx', 0o600);
    let bytes: number;
    try {
      await writeZip(file, dataDir, ids, signal);
      bytes = (await file.stat()).size;
    } finally {
      await file.close();
    }
    signal.throwIfAborted();
    await send(filename, bytes);
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOSPC') {
      throw new Error('导出临时空间不足，请分批导出或释放空间。', { cause: error });
    }
    throw error;
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
}
