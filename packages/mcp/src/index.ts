#!/usr/bin/env node
import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js';
import { createMemoDockMcpServer, MemoDockStore } from '@memodock/core';

const store = new MemoDockStore();
const server = createMemoDockMcpServer(store, {
  callerId: process.env.MEMODOCK_CALLER_ID || 'stdio',
});

async function main() {
  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  console.error('[MemoDock MCP] Fatal error:', err);
  process.exit(1);
});
