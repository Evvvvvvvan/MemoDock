import { connectProject } from '@memodock/mcp/dist/project.js';

const options = process.env.MEMODOCK_PROJECT_KEY
  ? { projectKey: process.env.MEMODOCK_PROJECT_KEY, port: Number(process.env.MEMODOCK_PORT || 43127) }
  : { executable: process.env.MEMODOCK_BIN, cwd: process.cwd(), dataDir: process.env.MEMODOCK_DATA_DIR };

// 两个调用方独立连接同一项目。只传递可见记忆与游标，身份凭据由各自的运行环境提供。
const first = await connectProject(options);
let snapshot;
try {
  snapshot = await first.context();
} finally {
  await first.close();
}

const next = await connectProject(options);
try {
  const current = new Map(snapshot.items.map(item => [item.id, item]));
  const delta = await next.changes(snapshot.cursor);
  for (const id of delta.removed) current.delete(id);
  for (const item of delta.items) current.set(item.id, item);
  // 在自己的工作流中使用 current，并在成功处理后保存 delta.cursor。
  console.log({ messages: delta.messages, visible: current.size, changed: delta.changed, review: delta.reviewCount });
} finally {
  await next.close();
}
