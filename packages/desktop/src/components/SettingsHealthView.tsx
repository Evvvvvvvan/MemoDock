import React, { useCallback, useEffect, useState } from 'react';
import {
  Archive,
  Check,
  CheckCircle2,
  Copy,
  Database,
  FolderOpen,
  HardDrive,
  History,
  KeyRound,
  Lock,
  Monitor,
  Moon,
  PanelLeftOpen,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Sun,
  Trash2,
  Wrench,
} from 'lucide-react';
import {
  cleanupOrphanAttachments,
  copyToClipboard,
  createPairingCode,
  createSnapshotBackup,
  exportZipBlob,
  fetchAuthStatus,
  fetchBackups,
  fetchDiagnose,
  fetchEntitlements,
  getApiBaseUrl,
  rebuildSearchIndex,
  restoreBackup,
  triggerBrowserDownload,
} from '../api';
import type {
  AuthStatusInfo,
  BackupFileInfo,
  DiagnoseReport,
  EntitlementsInfo,
  MemoDockConfig,
  PairingCodeResult,
  StatsSummary,
  ThemeMode,
} from '../types';
import { formatBytes, formatFullTime } from '../utils/format';

interface SettingsHealthViewProps {
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  stats: StatsSummary | null;
  config: MemoDockConfig;
  refreshTick: number;
  onUpdateConfig: (partial: Partial<MemoDockConfig>) => Promise<void>;
  onChangeTheme: (theme: ThemeMode) => void;
  onRefreshAll: () => Promise<void>;
  onNotify: (msg: string, type?: 'info' | 'success' | 'error') => void;
}

const CAPABILITY_LABELS: Record<string, string> = {
  unlimitedHistory: '无限本地历史归档',
  unlimitedConversations: '无限对话归档',
  crossSessionRecall: '跨会话Recall预算召回',
  streamableHttpMcp: 'Streamable HTTP MCP',
  stdioMcp: 'Stdio本地MCP',
  allPlatformsSync: '26个平台全量同步',
  losslessBackupExport: '无损含附件ZIP与热备份恢复',
  thinkingIndexing: '深度思考链保留与检索',
  pairingSecurity: 'Host防重绑定与6位配对鉴权',
  localAgents: '11个本地Agent采集',
  webPlatforms: '15大网页AI采集',
  losslessZipExport: '无损含附件ZIP导出',
  hotBackupRestore: '热备份与一键恢复',
  pairingAuth: '扩展安全配对鉴权',
  fullTextSearch: 'CJK全文与思考链检索',
};

const DEFAULT_ENTITLEMENTS: EntitlementsInfo = {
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
};

function formatCapabilityLabel(key: string): string {
  if (CAPABILITY_LABELS[key]) return CAPABILITY_LABELS[key];
  const normalized = key.replace(/[_-]+/g, ' ').trim();
  if (/recall/i.test(key)) return '跨会话Recall召回';
  if (/mcp/i.test(key)) return 'MCP跨AI互通';
  if (/backup/i.test(key)) return '热备份与恢复';
  if (/export|zip/i.test(key)) return '无损ZIP导出';
  if (/agent/i.test(key)) return '11个本地Agent同步';
  if (/search|fts/i.test(key)) return '全文与思考链检索';
  if (/attach/i.test(key)) return '本地附件归档';
  if (/sync/i.test(key)) return '多端实时同步';
  if (/pair|auth/i.test(key)) return '扩展安全配对';
  return normalized;
}

function backupKindLabel(kind: string): { text: string; tone: 'neutral' | 'accent' | 'warning' } {
  const k = kind.toLowerCase();
  if (k.includes('pre-restore') || k.includes('pre_restore')) {
    return { text: '恢复前保护', tone: 'accent' };
  }
  if (k.includes('corrupt')) {
    return { text: '异常归档', tone: 'warning' };
  }
  if (k.includes('auto')) {
    return { text: '自动快照', tone: 'neutral' };
  }
  return { text: '热备份快照', tone: 'neutral' };
}

export const SettingsHealthView: React.FC<SettingsHealthViewProps> = ({
  sidebarCollapsed,
  onExpandSidebar,
  stats,
  config,
  refreshTick,
  onUpdateConfig,
  onChangeTheme,
  onRefreshAll,
  onNotify,
}) => {
  const [diagnose, setDiagnose] = useState<DiagnoseReport | null>(null);
  const [backups, setBackups] = useState<BackupFileInfo[]>([]);
  const [confirmRestoreFilename, setConfirmRestoreFilename] = useState<string | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [portInput, setPortInput] = useState(String(config.port));
  const [openAtLogin, setOpenAtLogin] = useState(false);
  const [loginItemSupported, setLoginItemSupported] = useState(false);

  // Pairing & Entitlements state
  const [authStatus, setAuthStatus] = useState<AuthStatusInfo | null>(null);
  const [pairingCode, setPairingCode] = useState<PairingCodeResult | null>(null);
  const [pairingSecondsLeft, setPairingSecondsLeft] = useState(0);
  const [copiedCode, setCopiedCode] = useState(false);
  const [entitlements, setEntitlements] = useState<EntitlementsInfo>(DEFAULT_ENTITLEMENTS);

  useEffect(() => {
    setPortInput(String(config.port));
  }, [config.port]);

  const loadDiagnoseAndBackups = useCallback(async () => {
    const [rep, list, auth, ent] = await Promise.all([
      fetchDiagnose(),
      fetchBackups(),
      fetchAuthStatus(),
      fetchEntitlements(),
    ]);
    setDiagnose(rep);
    setBackups(list);
    if (auth) setAuthStatus(auth);
    if (ent) setEntitlements(ent);
  }, []);

  useEffect(() => {
    void loadDiagnoseAndBackups();
  }, [stats?.totalConversations, stats?.lastBackupAt, refreshTick, loadDiagnoseAndBackups]);

  // Countdown timer for active 6-digit pairing code
  useEffect(() => {
    if (!pairingCode) {
      setPairingSecondsLeft(0);
      return undefined;
    }
    const calcRemaining = () => {
      const expMs = Date.parse(pairingCode.expiresAt);
      if (Number.isFinite(expMs)) {
        return Math.max(0, Math.ceil((expMs - Date.now()) / 1000));
      }
      return Math.max(0, pairingSecondsLeft - 1);
    };
    setPairingSecondsLeft(calcRemaining());
    let active = true;
    let checking = false;
    const timer = setInterval(() => {
      const next = calcRemaining();
      setPairingSecondsLeft(next);
      if (next <= 0) {
        clearInterval(timer);
      } else if (!checking && next % 3 === 0) {
        // 配对码可能由扩展提前使用或被重新生成，倒计时不能单独证明它仍可用。
        checking = true;
        void fetchAuthStatus().then((status) => {
          checking = false;
          if (!active || !status) return;
          if (!status.hasActivePairingCode || status.pairingCodeExpiresAt !== pairingCode.expiresAt) {
            clearInterval(timer);
            setPairingCode(null);
            onNotify('配对码已使用或失效，需要连接其他设备时请重新生成', 'info');
          }
        });
      }
    }, 1000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [pairingCode]);

  // 登录时启动的状态与桌面宿主及托盘保持同步。
  useEffect(() => {
    const bridge = window.memodockDesktop;
    if (!bridge?.getLoginItem) {
      setLoginItemSupported(false);
      return undefined;
    }
    let mounted = true;
    void bridge
      .getLoginItem()
      .then((res) => {
        if (!mounted) return;
        setOpenAtLogin(Boolean(res.openAtLogin));
        setLoginItemSupported(Boolean(res.supported));
      })
      .catch(() => {
        if (mounted) setLoginItemSupported(false);
      });

    const offChanged = bridge.onLoginItemChanged?.((enabled) => {
      setOpenAtLogin(Boolean(enabled));
    });

    return () => {
      mounted = false;
      offChanged?.();
    };
  }, []);

  const runAction = async (key: string, fn: () => Promise<void>) => {
    setBusyAction(key);
    try {
      await fn();
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '操作失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleBackup = () =>
    runAction('backup', async () => {
      const b = await createSnapshotBackup();
      await onRefreshAll();
      await loadDiagnoseAndBackups();
      onNotify(`热备份已创建（${formatBytes(b.sizeBytes)}）`, 'success');
    });

  const handleRestoreBackup = (filename: string) =>
    runAction(`restore:${filename}`, async () => {
      const res = await restoreBackup(filename);
      setConfirmRestoreFilename(null);
      await onRefreshAll();
      await loadDiagnoseAndBackups();
      const preNote = res.preRestoreBackup ? '（恢复前已自动备份当前库）' : '';
      onNotify(`已从${res.restoredFrom || filename}恢复数据库${preNote}`, 'success');
    });

  const handleRebuildFts = () =>
    runAction('fts', async () => {
      const res = await rebuildSearchIndex();
      await loadDiagnoseAndBackups();
      onNotify(`已重建${res.indexedConversations}条对话的FTS5全文索引`, 'success');
    });

  const handleCleanupOrphans = () =>
    runAction('orphans', async () => {
      const res = await cleanupOrphanAttachments();
      await onRefreshAll();
      await loadDiagnoseAndBackups();
      onNotify(`已清理${res.removedFiles}个孤立附件，释放${formatBytes(res.freedBytes)}`, 'success');
    });

  const handleExportAllZip = () =>
    runAction('export', async () => {
      const blob = await exportZipBlob();
      const dateStr = new Date().toISOString().slice(0, 10);
      triggerBrowserDownload(blob, `memodock-full-backup-${dateStr}.zip`);
      onNotify('全量ZIP归档（含附件）已导出', 'success');
    });

  const handleGeneratePairingCode = () =>
    runAction('pairing', async () => {
      const res = await createPairingCode();
      setPairingCode(res);
      setPairingSecondsLeft(res.ttlSec || 120);
      setCopiedCode(false);
      onNotify('已生成6位一次性配对码（120秒内有效）', 'success');
    });

  const handleCopyPairingCode = async () => {
    if (!pairingCode?.code) return;
    await copyToClipboard(pairingCode.code);
    setCopiedCode(true);
    onNotify('已复制6位配对码到剪贴板', 'success');
    setTimeout(() => setCopiedCode(false), 1600);
  };

  const handleToggleStrictPairing = async (enabled: boolean) => {
    await onUpdateConfig({ requirePairingToken: enabled });
    setAuthStatus((prev) =>
      prev
        ? { ...prev, requirePairingToken: enabled, pairingRequired: enabled }
        : { requirePairingToken: enabled, pairingRequired: enabled, tokenConfigured: true }
    );
    onNotify(
      enabled
        ? '本机命令行和 HTTP MCP 也需提供令牌'
        : '已关闭严格模式，浏览器和扩展仍需配对',
      'success'
    );
  };

  const handleToggleOpenAtLogin = async (checked: boolean) => {
    const bridge = window.memodockDesktop;
    if (!bridge?.setLoginItem) return;
    try {
      const res = await bridge.setLoginItem(checked);
      setOpenAtLogin(Boolean(res.openAtLogin));
      onNotify(res.openAtLogin ? '已开启开机自动启动' : '已关闭开机自动启动', 'success');
    } catch {
      onNotify('更新开机自动启动设置失败', 'error');
    }
  };

  const handleSavePort = async () => {
    const parsed = Number(portInput);
    if (!Number.isInteger(parsed) || parsed < 1024 || parsed > 65535) {
      onNotify('请输入1024~65535之间的有效端口号', 'error');
      return;
    }
    await onUpdateConfig({ port: parsed });
    onNotify('端口配置已保存，重启MemoDock后生效', 'success');
  };

  const integrityOk = (diagnose?.quickCheck || stats?.dbIntegrity || 'ok') === 'ok';
  const mainDbBytes = stats?.dbSizeBytes || 0;
  const walBytes = diagnose?.walSizeBytes || 0;
  const totalDbBytes = mainDbBytes + walBytes;
  const requirePairing = Boolean(
    config.requirePairingToken ?? authStatus?.requirePairingToken ?? false
  );
  const unlockedCapabilities = Object.entries(entitlements.capabilities || {}).filter(
    ([, enabled]) => Boolean(enabled)
  );
  const formattedCode =
    pairingCode?.code && pairingCode.code.length === 6
      ? `${pairingCode.code.slice(0, 3)} ${pairingCode.code.slice(3)}`
      : pairingCode?.code || '';

  return (
    <div className="center-pane">
      <header className={`center-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button type="button" className="icon-btn" title="展开侧栏" onClick={onExpandSidebar}>
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title">数据安全与设置</span>
        </div>

        <span className="badge badge-success">
          <ShieldCheck size={12} />
          100%本地存储 · 零云端上传
        </span>
      </header>

      <div className="center-scroll">
        <div className="center-container">
          <div className="hero-banner">
            <div>
              <h1 className="hero-title">本地存储看板与自愈中心</h1>
              <p className="hero-desc">
                所有对话、思考过程与图片附件均安全保存在本机SQLite WAL数据库与本地目录中，支持热快照备份、一键回滚恢复与扩展安全配对鉴权。
              </p>
            </div>
            {window.memodockDesktop && (
              <button
                type="button"
                className="btn"
                onClick={() => void window.memodockDesktop?.openDataDir()}
              >
                <FolderOpen size={14} />
                <span>打开数据目录</span>
              </button>
            )}
          </div>

          <div className="grid-4">
            <div className="stat-tile">
              <div className="stat-label">SQLite数据库体积</div>
              <div className="stat-value">{formatBytes(totalDbBytes)}</div>
              <div className="stat-sub">
                WAL:{formatBytes(walBytes)} · {stats?.totalConversations ?? 0}对话/{stats?.totalMessages ?? 0}消息
              </div>
            </div>
            <div className="stat-tile">
              <div className="stat-label">本地附件库体积</div>
              <div className="stat-value">{formatBytes(stats?.attachmentsSizeBytes || 0)}</div>
              <div className="stat-sub">共{stats?.totalAttachments ?? 0}个去重文件</div>
            </div>
            <div className="stat-tile">
              <div className="stat-label">数据库完整性</div>
              <div
                className="stat-value"
                style={{ color: integrityOk ? 'var(--success)' : 'var(--warning)' }}
              >
                {diagnose?.quickCheck || stats?.dbIntegrity || 'ok'}
              </div>
              <div className="stat-sub">
                模式：{String(diagnose?.journalMode || 'wal').toUpperCase()}
              </div>
            </div>
            <div className="stat-tile">
              <div className="stat-label">最近热备份快照</div>
              <div className="stat-value" style={{ fontSize: 15, paddingTop: 4 }}>
                {stats?.lastBackupAt ? formatFullTime(stats.lastBackupAt) : '尚未备份'}
              </div>
              <div className="stat-sub">共{backups.length}份可用热备份</div>
            </div>
          </div>

          {/* Browser Extension Security Pairing Card */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, marginBottom: 4 }}>
              <h3 className="card-panel-title" style={{ margin: 0 }}>
                <KeyRound size={15} style={{ color: 'var(--accent)' }} />
                <span>浏览器与 HTTP MCP 配对</span>
                <span className="badge badge-success">
                  <Lock size={11} />
                  {requirePairing ? '严格鉴权已开启' : '浏览器需配对'}
                </span>
              </h3>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={busyAction !== null}
                onClick={() => void handleGeneratePairingCode()}
              >
                <KeyRound size={13} />
                <span>{busyAction === 'pairing' ? '生成中…' : '生成6位一次性配对码'}</span>
              </button>
            </div>
            <p className="card-panel-sub">
              浏览器和扩展访问本机数据前都需配对。生成一次性配对码，在扩展侧栏或开发页面输入即可。桌面应用自动连接。
            </p>

            {pairingCode && (
              <div className="pairing-code-box">
                <div style={{ display: 'flex', alignItems: 'center', gap: 14, flexWrap: 'wrap' }}>
                  <div>
                    <div style={{ fontSize: 11.5, color: 'var(--text-tertiary)', marginBottom: 2 }}>
                      一次性配对码（供浏览器或扩展绑定）
                    </div>
                    <div className={`pairing-code-digits ${pairingSecondsLeft <= 0 ? 'expired' : ''}`}>
                      {formattedCode}
                    </div>
                  </div>
                  <span className={`badge ${pairingSecondsLeft > 0 ? 'badge-accent' : 'badge-warning'}`}>
                    {pairingSecondsLeft > 0 ? `剩余${pairingSecondsLeft}秒有效` : '配对码已过期，请重新生成'}
                  </span>
                </div>

                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={pairingSecondsLeft <= 0}
                  onClick={() => void handleCopyPairingCode()}
                >
                  {copiedCode ? <Check size={13} /> : <Copy size={13} />}
                  <span>{copiedCode ? '已复制' : '一键复制配对码'}</span>
                </button>
              </div>
            )}

            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 12,
                paddingTop: pairingCode ? 12 : 4,
                borderTop: pairingCode ? '1px solid var(--border-hairline)' : 'none',
              }}
            >
              <div>
                <div style={{ fontWeight: 600 }}>严格配对鉴权模式</div>
                <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                  开启后，不带浏览器来源的本机命令行和 HTTP MCP 客户端也需配置令牌。Stdio 不受影响。
                </div>
              </div>
              <label className="switch" aria-label="开关严格配对鉴权模式">
                <input
                  type="checkbox"
                  checked={requirePairing}
                  onChange={(e) => void handleToggleStrictPairing(e.target.checked)}
                />
                <span className="switch-track" />
              </label>
            </div>
          </div>

          {/* Data Directory & Health Diagnostics */}
          <div className="card-panel">
            <h3 className="card-panel-title">
              <Database size={15} style={{ color: 'var(--accent)' }} />
              <span>数据目录与健康诊断</span>
            </h3>
            <p className="card-panel-sub">
              本地路径：<code style={{ fontFamily: 'var(--font-mono)' }}>{stats?.dataDir || '~/.memodock'}</code>
            </p>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, marginBottom: 16 }}>
              <span className={`badge ${integrityOk ? 'badge-success' : 'badge-warning'}`}>
                <CheckCircle2 size={12} />
                quick_check: {diagnose?.quickCheck || stats?.dbIntegrity || 'ok'}
              </span>
              {diagnose && (
                <>
                  <span className={`badge ${diagnose.ftsConsistent ? 'badge-success' : 'badge-warning'}`}>
                    FTS5索引一致性：{diagnose.ftsCount}/{diagnose.conversationsCount}
                  </span>
                  <span className={`badge ${diagnose.orphanAttachments === 0 ? 'badge-neutral' : 'badge-warning'}`}>
                    孤立附件：{diagnose.orphanAttachments}个（{formatBytes(diagnose.orphanBytes)}）
                  </span>
                </>
              )}
              <span className="badge badge-neutral">本地API：{getApiBaseUrl()}</span>
            </div>

            <div className="grid-2">
              <button
                type="button"
                className="btn"
                style={{ height: 42, justifyContent: 'flex-start', padding: '0 14px' }}
                disabled={busyAction !== null}
                onClick={() => void handleBackup()}
              >
                <HardDrive size={15} style={{ color: 'var(--accent)' }} />
                <span>{busyAction === 'backup' ? '正在创建快照…' : '一键创建热备份快照'}</span>
              </button>

              <button
                type="button"
                className="btn"
                style={{ height: 42, justifyContent: 'flex-start', padding: '0 14px' }}
                disabled={busyAction !== null}
                onClick={() => void handleRebuildFts()}
              >
                <Wrench size={15} style={{ color: 'var(--accent)' }} />
                <span>{busyAction === 'fts' ? '正在重建索引…' : '一键重建FTS5全文索引'}</span>
              </button>

              <button
                type="button"
                className="btn"
                style={{ height: 42, justifyContent: 'flex-start', padding: '0 14px' }}
                disabled={busyAction !== null}
                onClick={() => void handleCleanupOrphans()}
              >
                <Trash2 size={15} style={{ color: 'var(--warning)' }} />
                <span>{busyAction === 'orphans' ? '正在清理附件…' : '一键清理孤立附件'}</span>
              </button>

              <button
                type="button"
                className="btn"
                style={{ height: 42, justifyContent: 'flex-start', padding: '0 14px' }}
                disabled={busyAction !== null}
                onClick={() => void handleExportAllZip()}
              >
                <Archive size={15} style={{ color: 'var(--success)' }} />
                <span>{busyAction === 'export' ? '正在打包导出…' : '全量导出ZIP归档（含Markdown与附件）'}</span>
              </button>
            </div>
          </div>

          {/* Hot Backup History & Restore */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4, gap: 10 }}>
              <h3 className="card-panel-title" style={{ margin: 0 }}>
                <History size={15} style={{ color: 'var(--accent)' }} />
                <span>热备份历史与一键恢复</span>
                <span className="badge badge-neutral">{backups.length}</span>
              </h3>
              <button
                type="button"
                className="icon-btn"
                title="刷新备份列表"
                onClick={() => void loadDiagnoseAndBackups()}
              >
                <RefreshCw size={13} />
              </button>
            </div>
            <p className="card-panel-sub">
              恢复前会自动校验目标备份完整性并为当前数据库生成保护性pre-restore快照，避免误操作丢数。
            </p>

            {backups.length === 0 ? (
              <div className="backup-empty">
                暂无热备份快照，点击上方「一键创建热备份快照」即可立即留存一致性副本。
              </div>
            ) : (
              <div className="backup-list">
                {backups.map((b) => {
                  const tag = backupKindLabel(b.kind);
                  const isConfirming = confirmRestoreFilename === b.filename;
                  const isRestoringThis = busyAction === `restore:${b.filename}`;
                  return (
                    <div key={b.filename} className="backup-row">
                      <div className="backup-row-main">
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                          <span className="backup-filename" title={b.path}>
                            {b.filename}
                          </span>
                          <span className={`badge badge-${tag.tone}`}>{tag.text}</span>
                        </div>
                        <div className="backup-meta">
                          <span>{formatFullTime(b.createdAt)}</span>
                          <span>·</span>
                          <span>{formatBytes(b.sizeBytes)}</span>
                        </div>
                      </div>

                      <div className="backup-row-actions">
                        {isConfirming ? (
                          <>
                            <span style={{ fontSize: 11.5, color: 'var(--warning)' }}>
                              将先备份当前库
                            </span>
                            <button
                              type="button"
                              className="btn btn-sm btn-danger"
                              disabled={busyAction !== null}
                              onClick={() => void handleRestoreBackup(b.filename)}
                            >
                              {isRestoringThis ? '恢复中…' : '确认恢复'}
                            </button>
                            <button
                              type="button"
                              className="btn btn-sm"
                              disabled={busyAction !== null}
                              onClick={() => setConfirmRestoreFilename(null)}
                            >
                              取消
                            </button>
                          </>
                        ) : (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={busyAction !== null}
                            onClick={() => setConfirmRestoreFilename(b.filename)}
                          >
                            <RotateCcw size={12} />
                            <span>一键恢复</span>
                          </button>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Appearance, Startup & Local Service */}
          <div className="card-panel">
            <h3 className="card-panel-title">外观、启动与本地服务配置</h3>
            <p className="card-panel-sub">自定义外观主题、开机自启与浏览器扩展通信端口（仅监听127.0.0.1本地回环）</p>

            <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12 }}>
                <div>
                  <div style={{ fontWeight: 600 }}>外观主题</div>
                  <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                    支持跟随macOS系统自动切换浅色与深色模式
                  </div>
                </div>
                <div className="tabs-bar">
                  {(
                    [
                      { id: 'system', label: '跟随系统', icon: <Monitor size={13} /> },
                      { id: 'light', label: '浅色', icon: <Sun size={13} /> },
                      { id: 'dark', label: '深色', icon: <Moon size={13} /> },
                    ] as const
                  ).map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      className={`tab-btn ${config.theme === opt.id ? 'active' : ''}`}
                      style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}
                      onClick={() => onChangeTheme(opt.id)}
                    >
                      {opt.icon}
                      <span>{opt.label}</span>
                    </button>
                  ))}
                </div>
              </div>

              <div
                style={{
                  borderTop: '1px solid var(--border-hairline)',
                  paddingTop: 14,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  flexWrap: 'wrap',
                  gap: 12,
                }}
              >
                <div>
                  <div style={{ fontWeight: 600 }}>开机自动启动</div>
                  <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                    {loginItemSupported
                      ? '登录系统后自动启动MemoDock，持续后台归档本地Agent与浏览器AI对话（与托盘菜单联动）'
                      : '仅在macOS/Windows桌面客户端环境中生效'}
                  </div>
                </div>
                <label className="switch" aria-label="开关开机自动启动">
                  <input
                    type="checkbox"
                    checked={openAtLogin}
                    disabled={!loginItemSupported}
                    onChange={(e) => void handleToggleOpenAtLogin(e.target.checked)}
                  />
                  <span className="switch-track" />
                </label>
              </div>

              <div
                style={{
                  borderTop: '1px solid var(--border-hairline)',
                  paddingTop: 14,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  flexWrap: 'wrap',
                  gap: 12,
                }}
              >
                <div>
                  <div style={{ fontWeight: 600 }}>本地HTTP服务端口</div>
                  <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                    默认43127，供浏览器扩展实时归档使用（冲突时自动探测43127~43137相邻端口）
                  </div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <input
                    type="number"
                    className="field-input"
                    style={{ width: 110, height: 32, fontFamily: 'var(--font-mono)' }}
                    value={portInput}
                    onChange={(e) => setPortInput(e.target.value)}
                  />
                  <button type="button" className="btn" style={{ height: 32 }} onClick={() => void handleSavePort()}>
                    保存端口
                  </button>
                  <button
                    type="button"
                    className="icon-btn"
                    title="刷新健康诊断"
                    onClick={() => void loadDiagnoseAndBackups()}
                  >
                    <RefreshCw size={14} />
                  </button>
                </div>
              </div>
            </div>
          </div>

          {/* Account & Feature Entitlements Card */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, marginBottom: 4 }}>
              <h3 className="card-panel-title" style={{ margin: 0 }}>
                <Sparkles size={15} style={{ color: 'var(--accent)' }} />
                <span>账户与功能授权</span>
              </h3>
              <span className="badge badge-success">
                <CheckCircle2 size={12} />
                {entitlements.planLabel || '全功能解锁免费版 · 100%本地运行'}
              </span>
            </div>
            <p className="card-panel-sub">
              {entitlements.upgradeHint ||
                '当前处于免费全功能解锁模式，零账号门槛、零云端上传与遥测；架构已预留后期可选账号登录与云同步扩展位。'}
            </p>

            <div className="entitlement-caps">
              {(unlockedCapabilities.length > 0
                ? unlockedCapabilities
                : Object.entries(DEFAULT_ENTITLEMENTS.capabilities)
              ).map(([key]) => (
                <span key={key} className="badge badge-neutral" style={{ padding: '4px 10px' }}>
                  <Check size={11} style={{ color: 'var(--success)' }} />
                  <span>{formatCapabilityLabel(key)}</span>
                </span>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
