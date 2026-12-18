import { PlatformId } from '../../shared/types';
import { aistudioAdapter } from './aistudio';
import { chatglmAdapter } from './chatglm';
import { chatgptAdapter } from './chatgpt';
import { claudeAdapter } from './claude';
import { cozeAdapter } from './coze';
import { deepseekAdapter } from './deepseek';
import { doubaoAdapter } from './doubao';
import { geminiAdapter } from './gemini';
import { googleAiModeAdapter } from './google-ai-mode';
import { grokAdapter } from './grok';
import { kimiAdapter } from './kimi';
import { perplexityAdapter } from './perplexity';
import { poeAdapter } from './poe';
import { qwenAdapter } from './qwen';
import { PlatformAdapter } from './types';
import { yuanbaoAdapter } from './yuanbao';

export type { PlatformAdapter } from './types';

export const ADAPTERS: PlatformAdapter[] = [
  chatgptAdapter,
  claudeAdapter,
  geminiAdapter,
  deepseekAdapter,
  kimiAdapter,
  doubaoAdapter,
  qwenAdapter,
  yuanbaoAdapter,
  grokAdapter,
  perplexityAdapter,
  aistudioAdapter,
  poeAdapter,
  cozeAdapter,
  chatglmAdapter,
  googleAiModeAdapter,
];

export function findAdapterForUrl(rawUrl: string | URL): PlatformAdapter | null {
  try {
    const url = typeof rawUrl === 'string' ? new URL(rawUrl) : rawUrl;
    for (const adapter of ADAPTERS) {
      if (adapter.match(url)) {
        return adapter;
      }
    }
    return null;
  } catch {
    return null;
  }
}

export function findAdapterForPage(rawUrl: string | URL, doc?: Document): PlatformAdapter | null {
  const byUrl = findAdapterForUrl(rawUrl);
  if (byUrl) return byUrl;
  if (!doc) return null;
  try {
    const url = typeof rawUrl === 'string' ? new URL(rawUrl) : rawUrl;
    for (const adapter of ADAPTERS) {
      if (typeof adapter.matchDom === 'function' && adapter.matchDom(url, doc)) {
        return adapter;
      }
    }
    return null;
  } catch {
    return null;
  }
}

export function getSupportedWebPlatforms(): PlatformId[] {
  return ADAPTERS.map((a) => a.platform);
}
