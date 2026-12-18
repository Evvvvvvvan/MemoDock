import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Activity,
  ArrowUpRight,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  FileCheck2,
  Layers,
  PanelLeftOpen,
  Play,
  Plug,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Terminal,
  Trash2,
  Wand2,
} from 'lucide-react';
import {
  copyToClipboard,
  fetchMcpConfig,
  fetchRecallActivity,
  getApiBaseUrl,
  installMcpConfig,
  runRecallSearch,
  testMcpSearch,
  uninstallMcpConfig,
} from '../api';
import {
  PLATFORM_LIST,
  PLATFORM_MAP,
  type McpClientId,
  type McpConfigResponse,
  type McpInstallResult,
  type McpTransportMode,
  type McpUninstallResult,
  type PlatformId,
  type RecallActivityEvidence,
  type RecallActivityItem,
  type RecallResult,
} from '../types';
import { formatFullTime, formatRelativeTime } from '../utils/format';
import { evidenceLabel, type EvidenceTarget } from '../evidence';
import { PlatformIcon } from './PlatformIcon';

interface McpHubProps {
  hidden?: boolean;
  pairingRequired: boolean;
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  refreshTick: number;
  onJumpToConversation: (target: EvidenceTarget) => void;
  onNotify: (msg: string, type?: 'info' | 'success' | 'error') => void;
}

const CLIENT_TABS: Array<{
  id: McpClientId;
  label: string;
  slug: string;
  defaultPathHint: string;
  defaultSkillHint: string;
  format: 'json' | 'toml' | 'yaml';
  httpOnly?: boolean;
}> = [
  {
    id: 'antigravity',
    label: 'Antigravity',
    slug: 'antigravity',
    defaultPathHint: '~/.gemini/config/mcp_config.json',
    defaultSkillHint: '~/.gemini/config/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
  {
    id: 'codex',
    label: 'Codex',
    slug: 'codex',
    defaultPathHint: '~/.codex/config.toml',
    defaultSkillHint: '~/.codex/skills/memodock-recall/SKILL.md',
    format: 'toml',
  },
  {
    id: 'claude_code',
    label: 'Claude Code',
    slug: 'claude-code',
    defaultPathHint: '~/.claude.json',
    defaultSkillHint: '~/.claude/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
  {
    id: 'claude',
    label: 'Claude Desktop',
    slug: 'claude-desktop',
    defaultPathHint: '~/Library/Application Support/Claude/claude_desktop_config.json',
    defaultSkillHint: '~/.claude/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
  {
    id: 'cursor',
    label: 'Cursor',
    slug: 'cursor',
    defaultPathHint: '~/.cursor/mcp.json',
    defaultSkillHint: '~/.cursor/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
  {
    id: 'deepseek_harness',
    label: 'DeepSeek Harness',
    slug: 'deepseek-harness',
    defaultPathHint: '~/.dsh/cordis.patch.yml',
    defaultSkillHint: '~/.dsh/skills/memodock-recall/SKILL.md',
    format: 'yaml',
  },
  {
    id: 'workbuddy',
    label: 'WorkBuddy',
    slug: 'workbuddy',
    defaultPathHint: '~/.workbuddy/mcp.json',
    defaultSkillHint: '~/.workbuddy/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
  {
    id: 'zcode',
    label: 'ZCode',
    slug: 'zcode',
    defaultPathHint: '~/.agents/mcp.json',
    defaultSkillHint: '~/.agents/skills/memodock-recall/SKILL.md',
    format: 'json',
  },
];

function buildFallbackSnippet(
  tabMeta: (typeof CLIENT_TABS)[number],
  transport: McpTransportMode,
  mcpConfig: McpConfigResponse | null
): string {
  const mcpRoot = (mcpConfig?.httpBaseUrl || `${getApiBaseUrl()}/mcp`).replace(/\/+$/, '');
  const httpUrl = `${mcpRoot}/${tabMeta.slug}`;

  if (tabMeta.format === 'yaml') {
    return '正在读取DeepSeek Harness配置…';
  }

  if (transport === 'http') {
    if (tabMeta.format === 'toml') {
      return [
        '[mcp_servers.memodock]',
        `url = "${httpUrl}"`,
      ].join('\n');
    }
    if (tabMeta.id === 'claude_code') {
      return JSON.stringify(
        {
          mcpServers: {
            memodock: {
              type: 'http',
              url: httpUrl,
            },
          },
        },
        null,
        2
      );
    }
    return JSON.stringify(
      {
        mcpServers: {
          memodock: {
            url: httpUrl,
          },
        },
      },
      null,
      2
    );
  }

  if (!mcpConfig) return '正在读取本机MCP服务路径…';
  return tabMeta.format === 'toml' ? mcpConfig.codexToml : mcpConfig.standardJson;
}

function serializeConfigField(val: unknown): string | null {
  if (typeof val === 'string' && val.trim()) return val;
  if (val && typeof val === 'object') {
    return JSON.stringify(val, null, 2);
  }
  return null;
}

export const McpHub: React.FC<McpHubProps> = ({
  hidden = false,
  pairingRequired,
  sidebarCollapsed,
  onExpandSidebar,
  refreshTick,
  onJumpToConversation,
  onNotify,
}) => {
  const [tab, setTab] = useState<McpClientId>('antigravity');
  const [transport, setTransport] = useState<McpTransportMode | null>(null);
  const [installSkill, setInstallSkill] = useState(true);
  const [mcpConfig, setMcpConfig] = useState<McpConfigResponse | null>(null);
  const [copied, setCopied] = useState(false);

  const [pendingInstallPath, setPendingInstallPath] = useState<string | null>(null);
  const [pendingSkillPath, setPendingSkillPath] = useState<string | null>(null);
  const [confirmUninstall, setConfirmUninstall] = useState(false);
  const [preparingInstall, setPreparingInstall] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [uninstalling, setUninstalling] = useState(false);
  const [installResult, setInstallResult] = useState<McpInstallResult | null>(null);
  const [uninstallResult, setUninstallResult] = useState<McpUninstallResult | null>(null);

  // Dual-mode playground state
  const [playgroundMode, setPlaygroundMode] = useState<'recall' | 'search'>('recall');

  // Recall mode state
  const [recallQuery, setRecallQuery] = useState('');
  const [recallAlts, setRecallAlts] = useState('');
  const [recallPlatform, setRecallPlatform] = useState<PlatformId | 'all'>('all');
  const [recallBudget, setRecallBudget] = useState<number>(9600);
  const [recalling, setRecalling] = useState(false);
  const [recallPage, setRecallPage] = useState<{
    scope: string;
    result: RecallResult;
    round: number;
    capturedAt: string;
  } | null>(null);
  const recallScope = JSON.stringify([recallQuery.trim(), recallAlts.trim(), recallPlatform]);
  const recallResult = recallPage?.scope === recallScope ? recallPage.result : null;
  const [showRawFormatted, setShowRawFormatted] = useState(false);

  // Basic search mode state
  const [testQuery, setTestQuery] = useState('');
  const [testPlatform, setTestPlatform] = useState<PlatformId | 'all'>('all');
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<string>('');

  // AI Recall Activity Audit state
  const [activities, setActivities] = useState<RecallActivityItem[]>([]);
  const [loadingActivity, setLoadingActivity] = useState(false);
  const [expandedActivity, setExpandedActivity] = useState<string | null>(null);
  const sourceButton = useRef<HTMLButtonElement | null>(null);

  const openEvidence = (
    button: HTMLButtonElement,
    source: RecallActivityEvidence,
    capturedAt?: string,
    updatedAt?: string
  ) => {
    sourceButton.current = button;
    onJumpToConversation({
      origin: 'mcp',
      conversationId: source.conversationId,
      seqStart: source.seqStart,
      seqEnd: source.seqEnd,
      capturedAt,
      updatedAt,
    });
  };

  const loadMcpConfig = useCallback(async () => {
    try {
      const res = await fetchMcpConfig();
      setMcpConfig(res);
    } catch {
      setMcpConfig(null);
    }
  }, []);

  const loadActivity = useCallback(async () => {
    setLoadingActivity(true);
    try {
      const list = await fetchRecallActivity(50);
      setActivities(list);
    } finally {
      setLoadingActivity(false);
    }
  }, []);

  useEffect(() => {
    if (hidden) return;
    if (sourceButton.current?.isConnected) {
      sourceButton.current.focus({ preventScroll: true });
      sourceButton.current.scrollIntoView({ block: 'nearest' });
    }
    sourceButton.current = null;
    void loadMcpConfig();
    void loadActivity();
  }, [hidden, loadMcpConfig, loadActivity, refreshTick]);

  const currentTabMeta = CLIENT_TABS.find((t) => t.id === tab) || CLIENT_TABS[0];
  const effectiveTransport: McpTransportMode = currentTabMeta.httpOnly
    ? 'http'
    : transport ?? (pairingRequired || tab === 'claude' ? 'stdio' : 'http');
  const clientInfo = mcpConfig?.clients?.[tab];
  const targetConfigPath = clientInfo?.configPath || currentTabMeta.defaultPathHint;
  const targetSkillPath = clientInfo?.skillPath || currentTabMeta.defaultSkillHint;

  const snippet = (() => {
    if (clientInfo) {
      if (effectiveTransport === 'http') {
        const fromClient =
          serializeConfigField(clientInfo.httpSnippet) ||
          serializeConfigField(clientInfo.httpConfig);
        if (fromClient) return fromClient;
      } else {
        const fromClient =
          serializeConfigField(clientInfo.stdioSnippet) ||
          serializeConfigField(clientInfo.stdioConfig) ||
          serializeConfigField(clientInfo.config);
        if (fromClient) return fromClient;
      }
      const generic =
        serializeConfigField(clientInfo.snippet) || serializeConfigField(clientInfo.content);
      if (generic && effectiveTransport === 'stdio') return generic;
    }
    return buildFallbackSnippet(currentTabMeta, effectiveTransport, mcpConfig);
  })();

  const handleSelectTab = (nextTab: McpClientId) => {
    setTab(nextTab);
    setCopied(false);
    setPendingInstallPath(null);
    setPendingSkillPath(null);
    setConfirmUninstall(false);
    setInstallResult(null);
    setUninstallResult(null);
  };

  const handleCopySnippet = async () => {
    await copyToClipboard(snippet);
    setCopied(true);
    onNotify(`已复制${currentTabMeta.label}的MCP配置代码`, 'success');
    setTimeout(() => setCopied(false), 1600);
  };

  const handlePrepareInstall = async () => {
    if (preparingInstall || installing || uninstalling) return;
    setConfirmUninstall(false);
    setInstallResult(null);
    setUninstallResult(null);
    setPreparingInstall(true);
    try {
      const preview = await installMcpConfig(tab, {
        dryRun: true,
        transport: effectiveTransport,
        installSkill,
      });
      setPendingInstallPath(preview.targetPath || targetConfigPath);
      setPendingSkillPath(preview.skillPath || (installSkill ? targetSkillPath : null));
    } catch (err) {
      setPendingInstallPath(null);
      setPendingSkillPath(null);
      onNotify(err instanceof Error ? err.message : '配置预览失败，未写入客户端', 'error');
    } finally {
      setPreparingInstall(false);
    }
  };

  const handleConfirmInstall = async () => {
    if (installing) return;
    setInstalling(true);
    try {
      const res = await installMcpConfig(tab, {
        dryRun: false,
        transport: effectiveTransport,
        installSkill,
      });
      setInstallResult(res);
      setPendingInstallPath(null);
      setPendingSkillPath(null);
      void loadMcpConfig();
      const bakNote = res.backupPath ? `（已留存.bak备份）` : '';
      const skillNote = res.skillPath ? '并已安装memodock-recall Skill' : '';
      onNotify(`已写入${currentTabMeta.label}配置${skillNote}${bakNote}`, 'success');
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '写入MCP配置失败', 'error');
    } finally {
      setInstalling(false);
    }
  };

  const handleConfirmUninstall = async () => {
    if (uninstalling) return;
    setUninstalling(true);
    try {
      const res = await uninstallMcpConfig(tab, { removeSkill: installSkill });
      setUninstallResult(res);
      setConfirmUninstall(false);
      setInstallResult(null);
      void loadMcpConfig();
      onNotify(`已从${currentTabMeta.label}安全卸载MemoDock条目`, 'success');
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '卸载MCP配置失败', 'error');
    } finally {
      setUninstalling(false);
    }
  };

  const parseAlternatives = (raw: string): string[] =>
    raw
      .split(/[,，\n]/)
      .map((s) => s.trim())
      .filter(Boolean)
      .slice(0, 8);

  const handleRunRecall = async (reuseProcessId = false) => {
    const cleanQuery = recallQuery.trim();
    if (!cleanQuery) {
      onNotify('请输入Recall主检索词', 'info');
      return;
    }
    setRecalling(true);
    try {
      const capturedAt = new Date().toISOString();
      const res = await runRecallSearch({
        query: cleanQuery,
        alternatives: parseAlternatives(recallAlts),
        processId: reuseProcessId ? recallResult?.processId : undefined,
        platforms: recallPlatform === 'all' ? undefined : [recallPlatform],
        globalBudget: recallBudget,
        callerId: 'desktop-playground',
      });
      setRecallPage({
        scope: recallScope,
        result: res,
        capturedAt,
        round: reuseProcessId && recallPage ? recallPage.round + 1 : 1,
      });
      void loadActivity();
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Recall预算召回失败', 'error');
    } finally {
      setRecalling(false);
    }
  };

  const handleRunBasicSearch = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!testQuery.trim()) {
      onNotify('请输入要检索的关键词', 'info');
      return;
    }
    setTesting(true);
    try {
      const data = await testMcpSearch(testQuery.trim(), testPlatform, 6);
      setTestResult(JSON.stringify(data, null, 2));
    } catch (err) {
      setTestResult(
        JSON.stringify({ error: err instanceof Error ? err.message : '试跑失败' }, null, 2)
      );
    } finally {
      setTesting(false);
    }
  };

  return (
    <div className="center-pane" hidden={hidden} style={hidden ? { display: 'none' } : undefined}>
      <header className={`center-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button type="button" className="icon-btn" title="展开侧栏" onClick={onExpandSidebar}>
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title">MCP跨AI互通中心</span>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <span className="badge badge-accent">
            <ShieldCheck size={12} />
            {effectiveTransport === 'http'
              ? 'Streamable HTTP · 零Node依赖'
              : 'Stdio本地通道'}
          </span>
          {mcpConfig && (
            <span className={`badge ${mcpConfig.exists ? 'badge-success' : 'badge-warning'}`}>
              <CheckCircle2 size={12} />
              {mcpConfig.exists ? 'MCP服务就绪' : '需构建MCP入口'}
            </span>
          )}
        </div>
      </header>

      <div className="center-scroll">
        <div className="center-container">
          <div className="hero-banner">
            <div>
              <h1 className="hero-title">连接AI客户端</h1>
              <p className="hero-desc">
                选择客户端和连接方式，预览配置后安装。在下方测试召回并查看访问记录。
              </p>
            </div>
            <div className="tabs-bar" role="tablist" aria-label="传输协议切换">
              <button
                type="button"
                className={`tab-btn ${effectiveTransport === 'http' ? 'active' : ''}`}
                onClick={() => {
                  setTransport('http');
                  setPendingInstallPath(null);
                  setInstallResult(null);
                }}
              >
                Streamable HTTP{pairingRequired ? '（需鉴权）' : ''}
              </button>
              <button
                type="button"
                className={`tab-btn ${effectiveTransport === 'stdio' ? 'active' : ''}`}
                disabled={Boolean(currentTabMeta.httpOnly)}
                title={currentTabMeta.httpOnly ? `${currentTabMeta.label}仅使用Streamable HTTP` : undefined}
                onClick={() => {
                  setTransport('stdio');
                  setPendingInstallPath(null);
                  setInstallResult(null);
                }}
              >
                Stdio
              </button>
            </div>
          </div>

          {effectiveTransport === 'http' && (
            <p className="hero-desc">
              {pairingRequired ? '严格配对已开启，所有 HTTP 客户端均需令牌。' : '带浏览器来源的 HTTP 请求始终需要令牌。'}
              HTTP 配置不含密钥。需要鉴权时请在可信客户端单独设置 Authorization 请求头（Bearer 加空格和数据目录中 auth-token 文件的内容）。不支持自定义请求头时请选择 Stdio。
            </p>
          )}

          {/* Client Configuration & One-Click Install / Uninstall */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, marginBottom: 12 }}>
              <div className="tabs-bar mcp-client-tabs">
                {CLIENT_TABS.map((t) => {
                  const installed = Boolean(mcpConfig?.clients?.[t.id]?.installed);
                  return (
                    <button
                      key={t.id}
                      type="button"
                      className={`tab-btn ${tab === t.id ? 'active' : ''}`}
                      style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}
                      onClick={() => handleSelectTab(t.id)}
                    >
                      {installed && (
                        <span
                          style={{
                            width: 6,
                            height: 6,
                            borderRadius: '50%',
                            background: 'var(--success)',
                            flexShrink: 0,
                          }}
                          title="已配置MemoDock"
                        />
                      )}
                      <PlatformIcon platform={t.id} size={15} />
                      <span>{t.label}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="mcp-action-strip">
              <div style={{ display: 'flex', flexDirection: 'column', gap: 4, minWidth: 0 }}>
                <div style={{ fontSize: 12, color: 'var(--text-tertiary)', wordBreak: 'break-all' }}>
                  目标配置：<code style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-secondary)' }}>{targetConfigPath}</code>
                </div>
                <label className="mcp-skill-checkbox">
                  <input
                    type="checkbox"
                    checked={installSkill}
                    onChange={(e) => setInstallSkill(e.target.checked)}
                  />
                  <span>同时安装memodock-recall Skill，帮助AI检索历史对话</span>
                </label>
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: 7, flexWrap: 'wrap', flexShrink: 0 }}>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => void handleCopySnippet()}
                >
                  {copied ? <Check size={13} /> : <Copy size={13} />}
                  <span>{copied ? '已复制' : '复制配置'}</span>
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={preparingInstall || installing || uninstalling}
                  onClick={() => void handlePrepareInstall()}
                >
                  <Wand2 size={13} />
                  <span>
                    {preparingInstall
                      ? '检测路径…'
                      : installSkill
                        ? '一键写入配置+安装Skill'
                        : '一键写入配置'}
                  </span>
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={preparingInstall || installing || uninstalling}
                  onClick={() => {
                    setPendingInstallPath(null);
                    setInstallResult(null);
                    setUninstallResult(null);
                    setConfirmUninstall((v) => !v);
                  }}
                >
                  <Trash2 size={13} />
                  <span>卸载配置</span>
                </button>
              </div>
            </div>

            {pendingInstallPath && (
              <div className="mcp-install-panel">
                <div style={{ display: 'flex', flexDirection: 'column', gap: 4, minWidth: 0 }}>
                  <div style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text-primary)' }}>
                    即将为{currentTabMeta.label}安全合并写入MemoDock（{effectiveTransport === 'http' ? 'Streamable HTTP' : 'Stdio'}）
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                    配置文件：<code style={{ fontFamily: 'var(--font-mono)' }}>{pendingInstallPath}</code>
                    （自动留存.bak备份，不覆盖其他MCP服务）
                  </div>
                  {pendingSkillPath && (
                    <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                      Skill路径：<code style={{ fontFamily: 'var(--font-mono)' }}>{pendingSkillPath}</code>
                    </div>
                  )}
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexShrink: 0 }}>
                  <button
                    type="button"
                    className="btn btn-primary btn-sm"
                    disabled={installing}
                    onClick={() => void handleConfirmInstall()}
                  >
                    <Check size={13} />
                    <span>{installing ? '写入中…' : '确认写入'}</span>
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={installing}
                    onClick={() => {
                      setPendingInstallPath(null);
                      setPendingSkillPath(null);
                    }}
                  >
                    取消
                  </button>
                </div>
              </div>
            )}

            {confirmUninstall && (
              <div className="mcp-install-panel" style={{ borderColor: 'var(--danger)', background: 'var(--danger-soft)' }}>
                <div style={{ display: 'flex', flexDirection: 'column', gap: 3, minWidth: 0 }}>
                  <div style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text-primary)' }}>
                    确认从{currentTabMeta.label}卸载MemoDock配置？
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                    仅移除<code style={{ fontFamily: 'var(--font-mono)' }}>{targetConfigPath}</code>中的memodock条目{installSkill ? '及memodock-recall Skill' : ''}，保留其他MCP配置与.bak备份。
                  </div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexShrink: 0 }}>
                  <button
                    type="button"
                    className="btn btn-danger btn-sm"
                    disabled={uninstalling}
                    onClick={() => void handleConfirmUninstall()}
                  >
                    {uninstalling ? '卸载中…' : '确认卸载'}
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={uninstalling}
                    onClick={() => setConfirmUninstall(false)}
                  >
                    取消
                  </button>
                </div>
              </div>
            )}

            {installResult && (
              <div className="mcp-install-success">
                <FileCheck2 size={16} style={{ color: 'var(--success)', flexShrink: 0, marginTop: 1 }} />
                <div style={{ display: 'flex', flexDirection: 'column', gap: 3, minWidth: 0 }}>
                  <div style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text-primary)' }}>
                    已成功写入{currentTabMeta.label}配置（重启对应AI客户端后生效）
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                    配置文件：<code style={{ fontFamily: 'var(--font-mono)' }}>{installResult.targetPath}</code>
                  </div>
                  {installResult.skillPath && (
                    <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                      已装Skill：<code style={{ fontFamily: 'var(--font-mono)' }}>{installResult.skillPath}</code>
                    </div>
                  )}
                  {installResult.backupPath && (
                    <div style={{ fontSize: 11.5, color: 'var(--text-tertiary)', wordBreak: 'break-all' }}>
                      自动备份：<code style={{ fontFamily: 'var(--font-mono)' }}>{installResult.backupPath}</code>
                    </div>
                  )}
                </div>
              </div>
            )}

            {uninstallResult && (
              <div className="mcp-install-success" style={{ borderColor: 'var(--border-strong)', background: 'var(--bg-subtle)' }}>
                <CheckCircle2 size={16} style={{ color: 'var(--text-secondary)', flexShrink: 0, marginTop: 1 }} />
                <div style={{ display: 'flex', flexDirection: 'column', gap: 3, minWidth: 0 }}>
                  <div style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text-primary)' }}>
                    已清理{currentTabMeta.label}中的MemoDock配置
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', wordBreak: 'break-all' }}>
                    目标文件：<code style={{ fontFamily: 'var(--font-mono)' }}>{uninstallResult.targetPath}</code>
                    {uninstallResult.backupPath ? ` · 备份：${uninstallResult.backupPath}` : ''}
                  </div>
                </div>
              </div>
            )}

            <div className="snippet-box">
              <div className="snippet-header">
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                  <Plug size={12} />
                  <span>
                    {currentTabMeta.label} · {effectiveTransport === 'http' ? 'Streamable HTTP' : 'Stdio'} · {currentTabMeta.format.toUpperCase()}
                  </span>
                </span>
                <span style={{ fontFamily: 'var(--font-mono)', fontSize: 11 }}>
                  {effectiveTransport === 'http'
                    ? clientInfo?.httpUrl ||
                      `${(mcpConfig?.httpBaseUrl || `${getApiBaseUrl()}/mcp`).replace(/\/+$/, '')}/${currentTabMeta.slug}`
                    : mcpConfig?.mcpEntryPath || ''}
                </span>
              </div>
              <pre className="snippet-pre">{snippet}</pre>
            </div>
          </div>

          {/* Dual-Mode Playground: Budgeted Cross-Session Recall + Basic Keyword Search */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, marginBottom: 8 }}>
              <h3 className="card-panel-title" style={{ margin: 0 }}>
                <Sparkles size={15} style={{ color: 'var(--accent)' }} />
                <span>在线MCP记忆召回试跑器</span>
              </h3>

              <div className="tabs-bar">
                <button
                  type="button"
                  className={`tab-btn ${playgroundMode === 'recall' ? 'active' : ''}`}
                  onClick={() => setPlaygroundMode('recall')}
                >
                  跨对话找原文
                </button>
                <button
                  type="button"
                  className={`tab-btn ${playgroundMode === 'search' ? 'active' : ''}`}
                  onClick={() => setPlaygroundMode('search')}
                >
                  基础关键词检索
                </button>
              </div>
            </div>

            {playgroundMode === 'recall' ? (
              <>
                <p className="card-panel-sub">
                  输入关键词，按相关性查找对话片段和出处。可补充别名或英文缩写，再限定来源和返回长度。
                </p>

                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    void handleRunRecall(false);
                  }}
                  style={{ display: 'flex', flexDirection: 'column', gap: 8, marginBottom: 14 }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <input
                      type="text"
                      className="field-input"
                      style={{ flex: 2, minWidth: 220 }}
                      placeholder="搜索原文，如SQLite锁库"
                      value={recallQuery}
                      onChange={(e) => setRecallQuery(e.target.value)}
                    />
                    <select
                      className="filter-select"
                      style={{ width: 142, height: 35, fontSize: 12.5 }}
                      value={recallPlatform}
                      onChange={(e) => setRecallPlatform(e.target.value as PlatformId | 'all')}
                    >
                      <option value="all">全部来源</option>
                      {PLATFORM_LIST.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                    <select
                      className="filter-select"
                      style={{ width: 124, height: 35, fontSize: 12.5 }}
                      value={recallBudget}
                      onChange={(e) => setRecallBudget(Number(e.target.value))}
                      title="单次返回Token预算上限"
                    >
                      <option value={4800}>预算4800 Tok</option>
                      <option value={9600}>预算9600 Tok</option>
                      <option value={16000}>预算16000 Tok</option>
                    </select>
                  </div>

                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <input
                      type="text"
                      className="field-input"
                      style={{ flex: 1, minWidth: 240 }}
                      placeholder="别名或相关词，用逗号分隔（可选）"
                      value={recallAlts}
                      onChange={(e) => setRecallAlts(e.target.value)}
                    />
                    <button type="submit" className="btn btn-primary" disabled={recalling} style={{ height: 35 }}>
                      <Play size={13} />
                      <span>{recalling ? '搜索中…' : '查找原文'}</span>
                    </button>
                    {recallResult?.processId && recallResult.hasMore && (
                      <button
                        type="button"
                        className="btn"
                        disabled={recalling}
                        style={{ height: 35, borderColor: 'var(--accent)', color: 'var(--accent-text)' }}
                        onClick={() => void handleRunRecall(true)}
                      >
                        <Layers size={13} />
                        <span>查看下一批</span>
                      </button>
                    )}
                  </div>
                </form>

                {recallResult ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      <span className="badge badge-accent" style={{ fontFamily: 'var(--font-mono)' }}>
                        process_id:{recallResult.processId.slice(0, 14)}
                      </span>
                      <span className="badge badge-neutral">第{recallPage?.round}批</span>
                      <span className="badge badge-neutral">本批候选{recallResult.totalCandidates}个对话</span>
                      <span className="badge badge-success">
                        返回{recallResult.returnedRegions}段 · 约{recallResult.deliveredTokens} tokens
                      </span>
                      <span className={`badge ${recallResult.hasMore ? 'badge-warning' : 'badge-neutral'}`}>
                        {recallResult.hasMore ? '还有下一批' : '已到末尾'}
                      </span>
                    </div>

                    {recallResult.regions.length === 0 ? (
                      <div className="backup-empty">
                        {recallResult.hasMore ? '这批没有新的片段，可查看下一批。' : '没有更多片段，试试切换平台或补充相关词。'}
                      </div>
                    ) : (
                      <div className="recall-region-list">
                        {recallResult.regions.map((region, idx) => {
                          const meta = PLATFORM_MAP[region.platform] || PLATFORM_MAP.custom;
                          return (
                            <div key={`${region.sourceRef}-${idx}`} className="recall-region-card">
                              <div className="recall-region-head">
                                <div style={{ display: 'flex', alignItems: 'center', gap: 7, minWidth: 0, flexWrap: 'wrap' }}>
                                  <PlatformIcon platform={meta.id} size={14} />
                                  <span style={{ fontWeight: 620, fontSize: 13, color: 'var(--text-primary)' }}>
                                    {region.title}
                                  </span>
                                  <span className="badge badge-neutral" title={region.sourceRef}>
                                    {evidenceLabel(region.seqStart, region.seqEnd)}
                                  </span>
                                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                                    {meta.name} · {region.tokens}Tok · score {region.score.toFixed(2)}
                                  </span>
                                </div>
                                <button
                                  type="button"
                                  className="btn btn-sm"
                                  onClick={(event) => openEvidence(event.currentTarget, region, recallPage?.capturedAt, region.updatedAt)}
                                >
                                  <span>定位原文</span>
                                  <ArrowUpRight size={12} />
                                </button>
                              </div>
                              <pre className="recall-region-excerpt">{region.excerpt}</pre>
                            </div>
                          );
                        })}
                      </div>
                    )}

                    <div>
                      <button
                        type="button"
                        className="btn btn-sm btn-ghost"
                        onClick={() => setShowRawFormatted((v) => !v)}
                      >
                        {showRawFormatted ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                        <span>查看返回给AI的完整文本</span>
                      </button>
                      {showRawFormatted && (
                        <div className="snippet-box" style={{ marginTop: 8 }}>
                          <div className="snippet-header">
                            <span>Recall Formatted Context</span>
                            <span>{recallResult.formattedText.length}字符</span>
                          </div>
                          <pre className="snippet-pre" style={{ maxHeight: 280, overflowY: 'auto', whiteSpace: 'pre-wrap' }}>
                            {recallResult.formattedText}
                          </pre>
                        </div>
                      )}
                    </div>
                  </div>
                ) : (
                  <div className="backup-empty">
                    找到的片段会显示在这里。点开出处可以查看原对话。
                  </div>
                )}
              </>
            ) : (
              <>
                <p className="card-panel-sub">
                  直接模拟外部AI客户端调用<code style={{ fontFamily: 'var(--font-mono)' }}>search_conversations</code>工具，实时预览返回的JSON记忆片段。
                </p>

                <form
                  onSubmit={(e) => void handleRunBasicSearch(e)}
                  style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', marginBottom: 14 }}
                >
                  <input
                    type="text"
                    className="field-input"
                    style={{ flex: 1, minWidth: 220 }}
                    placeholder="输入检索词，例如：SQLite FTS5 / 性能优化 / React…"
                    value={testQuery}
                    onChange={(e) => setTestQuery(e.target.value)}
                  />
                  <select
                    className="filter-select"
                    style={{ width: 146, height: 35, fontSize: 12.5 }}
                    value={testPlatform}
                    onChange={(e) => setTestPlatform(e.target.value as PlatformId | 'all')}
                  >
                    <option value="all">全部平台</option>
                    {PLATFORM_LIST.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                  </select>
                  <button type="submit" className="btn btn-primary" disabled={testing} style={{ height: 35 }}>
                    <Terminal size={13} />
                    <span>{testing ? '执行中…' : '试跑关键词检索'}</span>
                  </button>
                </form>

                <div className="snippet-box">
                  <div className="snippet-header">
                    <span>MCP Tool Response · JSON</span>
                    <span>{testResult ? `${testResult.length}字符` : '等待执行'}</span>
                  </div>
                  <pre className="snippet-pre" style={{ maxHeight: 280, overflowY: 'auto' }}>
                    {testResult ||
                      `// 输入关键词并点击「试跑关键词检索」，查看AI通过MCP看到的真实JSON结构\n// 全部10个MCP工具：recall · read_project_memory · propose_project_memory · list_conversations · search_conversations · get_conversation · get_continuation_context · list_recent_conversations · search_attachments · sync_and_stats`}
                  </pre>
                </div>
              </>
            )}
          </div>

          {/* AI Memory Recall Activity Audit */}
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4, gap: 10 }}>
              <h3 className="card-panel-title" style={{ margin: 0 }}>
                <Activity size={15} style={{ color: 'var(--accent)' }} />
                <span>AI记忆取用活动审计</span>
                <span className="badge badge-neutral">{activities.length}</span>
              </h3>
              <button
                type="button"
                className="icon-btn"
                title="刷新取用记录"
                onClick={() => void loadActivity()}
              >
                <RefreshCw size={13} className={loadingActivity ? 'spin' : ''} />
              </button>
            </div>
            <p className="card-panel-sub">
              记录本机服务返回的召回结果，不代表客户端已读取。点击下方出处可定位原消息。
            </p>

            {activities.length === 0 ? (
              <div className="backup-empty">
                暂无AI取用记录。外部AI调用MCP或在上方运行一次Recall试跑后，调用方、检索词、命中证据与Token消耗将实时呈现在此处。
              </div>
            ) : (
              <div className="activity-list">
                {activities.map((act) => (
                  <div key={act.id} className="activity-row">
                    <div className="activity-row-top">
                      <div style={{ display: 'flex', alignItems: 'center', gap: 7, flexWrap: 'wrap', minWidth: 0 }}>
                        <span className="badge badge-accent">{act.callerId}</span>
                        <span style={{ fontWeight: 600, fontSize: 13, color: 'var(--text-primary)' }}>
                          {act.query}
                        </span>
                        {act.alternatives.length > 0 && (
                          <span style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                            +{act.alternatives.slice(0, 3).join(' / ')}
                          </span>
                        )}
                      </div>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 11.5, color: 'var(--text-tertiary)', flexShrink: 0 }}>
                        <span>命中{act.hitCount}段</span>
                        <span>·</span>
                        <span>{act.deliveredTokens} Tok</span>
                        <span>·</span>
                        <span title={formatFullTime(act.createdAt)}>
                          {formatRelativeTime(act.createdAt)}
                        </span>
                      </div>
                    </div>

                    {act.evidence.length > 0 && (
                      <div className="activity-evidence-chips">
                        {act.evidence.slice(0, expandedActivity === act.id ? undefined : 6).map((ev, idx) => {
                          const meta = ev.platform ? PLATFORM_MAP[ev.platform] || PLATFORM_MAP.custom : null;
                          return (
                            <button
                              key={`${ev.conversationId}-${ev.seqStart ?? idx}-${idx}`}
                              type="button"
                              className="chip chip-clickable"
                              title={`查看原文：${ev.title || ev.conversationId}`}
                              onClick={(event) => openEvidence(event.currentTarget, ev, act.createdAt)}
                            >
                              {meta && <PlatformIcon platform={meta.id} size={14} />}
                              <span style={{ maxWidth: 200, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                {ev.title || ev.conversationId}
                              </span>
                              {ev.seqStart !== undefined && ev.seqEnd !== undefined && (
                                <span style={{ color: 'var(--text-muted)', fontFamily: 'var(--font-mono)', fontSize: 10.5 }}>
                                  {evidenceLabel(ev.seqStart, ev.seqEnd)}
                                </span>
                              )}
                              <ArrowUpRight size={11} />
                            </button>
                          );
                        })}
                        {act.evidence.length > 6 && (
                          <button
                            type="button"
                            className="btn btn-sm btn-ghost"
                            aria-expanded={expandedActivity === act.id}
                            onClick={() => setExpandedActivity(expandedActivity === act.id ? null : act.id)}
                          >
                            {expandedActivity === act.id ? '收起' : `另有 ${act.evidence.length - 6} 条出处`}
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
