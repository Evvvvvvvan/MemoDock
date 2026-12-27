import { build } from 'esbuild';
import fs from 'node:fs';
import path from 'node:path';

// 主进程、Stdio 和线程脚本同目录，直接使用当前源码，避免引用过期的核心包。
export async function buildBackend(outdir) {
  await build({
    absWorkingDir: import.meta.dirname,
    entryPoints: {
      backend: './main.ts',
      index: '../../packages/mcp/src/index.ts',
      'relay-worker': './relay-worker.ts',
      'recall-worker': '../../packages/core/src/recall-worker.ts',
      'dsh-reader': '../../packages/core/src/dsh-reader.ts',
      'sqlite-reader': '../../packages/core/src/collectors.ts',
    },
    alias: { '@memodock/core': '../../packages/core/src/index.ts' },
    platform: 'node',
    format: 'cjs',
    target: 'node24',
    bundle: true,
    minify: true,
    outdir,
    outExtension: { '.js': '.cjs' },
  });
  fs.chmodSync(path.join(outdir, 'index.cjs'), 0o755);
}
