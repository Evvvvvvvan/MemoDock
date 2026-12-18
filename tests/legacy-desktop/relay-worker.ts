import { parentPort, workerData } from 'node:worker_threads';
import { runRelay } from '../../packages/core/src/relay';

parentPort!.postMessage(runRelay(workerData.dbPath, workerData.request));
