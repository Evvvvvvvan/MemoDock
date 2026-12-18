import { parseDeepSeekHarnessSession } from './collectors.js';

// 只在独立 Node 进程解析当前文件，归档、缓存与原文版本检查仍由主进程负责。
function read(file: string) {
  try {
    return { data: parseDeepSeekHarnessSession(file) };
  } catch (error) {
    const gap = error instanceof Error && error.name === 'LogGapError';
    return { gap, error: gap ? error.message : 'DSH文件读取失败，已保留原归档' };
  }
}

if (process.send) {
  process.once('disconnect', () => process.exit(0));
  process.on('message', (file: string) => {
    const response = read(file);
    if (process.connected) process.send!(response);
  });
} else {
  process.stdout.write(JSON.stringify(read(process.argv[2])));
}
