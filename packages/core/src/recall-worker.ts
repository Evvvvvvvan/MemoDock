import { parentPort, workerData } from 'node:worker_threads';
import { MemoDockStore } from './db.js';
import { prepareRecall } from './recall.js';
import type { RecallRequest } from './types.js';

const port = parentPort!;
port.on('message', (request: RecallRequest) => {
  const store = new MemoDockStore(workerData, { readOnlySnapshot: true });
  let prepared;
  try {
    prepared = prepareRecall(store, request);
  } finally {
    store.close();
  }
  port.postMessage(prepared);
});
