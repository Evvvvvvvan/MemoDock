import type { AccountProfile, EntitlementSnapshot } from './types.js';

export interface EntitlementProvider {
  getEntitlements(): EntitlementSnapshot;
  getAccount(): AccountProfile | null;
}

export function createLocalFreeEntitlementProvider(): EntitlementProvider {
  return {
    getAccount: () => null,
    getEntitlements: (): EntitlementSnapshot => ({
      account: null,
      plan: 'free_all_access',
      planLabel: '全功能解锁免费版 · 100%本地运行',
      billingEnabled: false,
      localOnly: true,
      capabilities: {
        unlimitedHistory: true,
        crossSessionRecall: true,
        streamableHttpMcp: true,
        stdioMcp: true,
        allPlatformsSync: true,
        losslessBackupExport: true,
        thinkingIndexing: true,
        pairingSecurity: true,
      },
      upgradeHint: '当前阶段全部核心功能免费开放，后期支持可选账号登录与加密云同步扩展。',
    }),
  };
}

const defaultProvider = createLocalFreeEntitlementProvider();

export function getEntitlements(): EntitlementSnapshot {
  return defaultProvider.getEntitlements();
}
