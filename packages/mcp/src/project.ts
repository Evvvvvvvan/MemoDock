import { isAbsolute } from 'node:path';
import { Client } from '@modelcontextprotocol/sdk/client/index.js';
import { StdioClientTransport } from '@modelcontextprotocol/sdk/client/stdio.js';
import { StreamableHTTPClientTransport } from '@modelcontextprotocol/sdk/client/streamableHttp.js';
import { z } from 'zod';

const id = z.string().regex(/^[a-f0-9]{24}$/);
const origin = z.object({ conversationId: id, seq: z.number().int().nonnegative() });
const kind = z.enum(['fact', 'rule', 'decision', 'verified', 'next', 'pending', 'skill']);
const item = z.object({
  id, level: z.enum(['confirmed', 'personal', 'automatic', 'background', 'request', 'report']),
  kind, summary: z.string(), at: z.string(), platform: z.string().optional(),
  conversationId: id.optional(), seq: z.number().int(), shared: z.boolean().optional(),
});
const snapshot = z.object({
  goal: z.object({ summary: z.string(), at: z.string() }).nullable(),
  projectId: id, cursor: z.string().min(1), items: z.array(item), removed: z.array(id),
  changed: z.boolean(), automatic: z.boolean(), personal: z.boolean(), limited: z.boolean(),
  conversations: z.number(), messages: z.number(), proposals: z.number(), reviewCount: z.number(),
});
const excerpt = origin.extend({ platform: z.string(), excerpt: z.string() });
const proposal = origin.extend({ kind, summary: z.string().trim().min(1).max(2000) });

export type ProjectItem = z.infer<typeof item>;
export type ProjectContext = z.infer<typeof snapshot>;
export type ProjectProposal = z.infer<typeof proposal>;
export type ProjectConnection =
  | { executable: string; cwd: string; dataDir?: string }
  | { projectKey: string; port?: number };

function transportFor(options: ProjectConnection) {
  if ('projectKey' in options) {
    const { projectKey, port = 43127 } = options;
    if (!/^mdp1\.[a-f0-9]{24}\.[a-f0-9]{64}$/.test(projectKey) ||
        !Number.isInteger(port) || port < 1024 || port > 65535) {
      throw new Error('Expected a MemoDock project key and a local port.');
    }
    const url = new URL(`http://127.0.0.1:${port}/mcp/v1/project`);
    return new StreamableHTTPClientTransport(url, {
      requestInit: { headers: { Authorization: `Bearer ${projectKey}` }, redirect: 'error' },
    });
  }
  const { executable, cwd, dataDir } = options;
  if (!isAbsolute(executable) || !isAbsolute(cwd) || (dataDir !== undefined && !isAbsolute(dataDir))) {
    throw new Error('Use absolute paths for MemoDock and its directories.');
  }
  return new StdioClientTransport({
    command: executable, args: ['--project', '.', 'stdio'], cwd,
    env: dataDir ? { MEMODOCK_DATA_DIR: dataDir } : undefined,
  });
}

// 每个客户端只保留一个绑定项目。调用方自己保存游标，避免不同工作流互相跳过更新。
export async function connectProject(options: ProjectConnection) {
  const client = new Client({ name: 'memodock-project', version: '1.0.0' });
  const transport = transportFor(options);
  try {
    await client.connect(transport);
  } catch (error) {
    await client.close();
    throw error;
  }
  async function call<T>(schema: z.ZodType<T>, name: string, args: Record<string, unknown> = {}) {
    const result = await client.callTool({ name, arguments: args });
    const block = Array.isArray(result.content) ? result.content[0] : undefined;
    if (block?.type !== 'text') throw new Error('Expected a MemoDock JSON result.');
    if (result.isError) throw new Error(block.text);
    return schema.parse(JSON.parse(block.text));
  }
  return {
    context: () => call(snapshot, 'get_project_context'),
    changes: (cursor: string) => call(snapshot, 'get_project_changes', { cursor }),
    source: (id: string) => call(excerpt, 'get_project_source', { id }),
    search: (query: string, limit = 5) => call(z.object({
      items: z.array(excerpt.extend({ role: z.string(), createdAt: z.string() })),
    }), 'search_project_evidence', { query, limit }),
    confirmed: (query = '', limit = 12) => call(z.object({
      memories: z.array(origin.extend({ summary: z.string(), kind, platform: z.string(), changedAt: z.string() })),
    }), 'read_project_memory', { query, limit }),
    propose: (input: ProjectProposal) => call(z.object({ status: z.literal('pending'), id: z.string() }),
      'propose_project_memory', proposal.strict().parse(input)),
    close: () => client.close(),
  };
}
