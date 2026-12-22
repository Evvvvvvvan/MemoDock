import React, { useEffect, useState } from 'react';
import {
  AlertCircle,
  ChevronRight,
  FolderSearch,
  PanelLeftOpen,
  RefreshCw,
} from 'lucide-react';
import { fetchAgentsStatus } from '../api';
import {
  PLATFORM_MAP,
  type AgentStatusInfo,
  type AgentSyncSummary,
  type DesktopBridge,
  type LocalAgentId,
  type MemoDockConfig,
  type StatsSummary,
} from '../types';
import { formatFullTime, formatRelativeTime } from '../utils/format';
import { PlatformIcon } from './PlatformIcon';
import '../styles/source-health.css';

type SourceHealth = Awaited<ReturnType<DesktopBridge['getSourceHealth']>>[number];

interface AgentSyncCenterProps {
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  config: MemoDockConfig;
  stats: StatsSummary | null;
  lastSync: AgentSyncSummary | null;
  syncing: boolean;
  syncingAgent: LocalAgentId | null;
  refreshTick: number;
  onUpdateConfig: (partial: Partial<MemoDockConfig>) => Promise<void>;
  onSyncNow: () => Promise<void>;
  onSyncSingleAgent: (agent: LocalAgentId) => Promise<void>;
}

const LOCAL_AGENTS: Array<{
  id: LocalAgentId;
  desc: string;
  fallbackPath: string;
}> = [
  {
    id: 'antigravity',
    desc: '自动解析本地Antigravity对话转录与深度思考链',
    fallbackPath: '~/.gemini/antigravity/brain',
  },
  {
    id: 'codex',
    desc: '增量采集Codex CLI历史会话、模型与工作目录',
    fallbackPath: '~/.codex/sessions',
  },
  {
    id: 'claude_code',
    desc: '解析Claude Code项目级JSONL会话与思维块',
    fallbackPath: '~/.claude/projects',
  },
  {
    id: 'gemini_cli',
    desc: '读取Gemini CLI本地session JSON对话归档',
    fallbackPath: '~/.gemini/tmp',
  },
  {
    id: 'cursor',
    desc: '只读解析Cursor工作区SQLite历史Composer与Chat记录',
    fallbackPath: '~/Library/Application Support/Cursor/User/workspaceStorage',
  },
  {
    id: 'opencode',
    desc: '采集OpenCode本地会话JSON记录',
    fallbackPath: '~/.local/share/opencode/storage',
  },
  {
    id: 'deepseek_harness',
    desc: '解压采集DeepSeek Harness的jsonl/zstd会话并完整保留思考链',
    fallbackPath: '~/.dsh/sessions',
  },
  {
    id: 'workbuddy',
    desc: '增量采集WorkBuddy本地项目级JSONL对话归档',
    fallbackPath: '~/.workbuddy/projects',
  },
  {
    id: 'zcode',
    desc: '只读安全解析ZCode本地SQLite历史会话库',
    fallbackPath: '~/.zcode/cli/db/db.sqlite',
  },
  {
    id: 'qwen_work',
    desc: '采集千问办公本地工作区历史对话记录',
    fallbackPath: '~/.qwenworkcn',
  },
  {
    id: 'hermes',
    desc: '读取当前Hermes配置的本地会话与项目目录',
    fallbackPath: '~/.hermes/state.db',
  },
  {
    id: 'pi',
    desc: '按当前分支同步Pi CLI会话和原文',
    fallbackPath: '~/.pi/agent/sessions',
  },
  {
    id: 'omp',
    desc: '按当前分支读取oh-my-pi会话，跳过变更日志',
    fallbackPath: '~/.omp/agent/sessions',
  },
  {
    id: 'trae_cn',
    desc: '读取主动收录的事件和手动导出的Markdown，保留受保护的原库',
    fallbackPath: '~/.trae-cn/memodock',
  },
  {
    id: 'grok_bot',
    desc: '读取本地导出的JSON对话，每个文件一段会话',
    fallbackPath: '~/.grokbot/exports',
  },
];

export const AgentSyncCenter: React.FC<AgentSyncCenterProps> = ({
  sidebarCollapsed,
  onExpandSidebar,
  config,
  stats,
  lastSync,
  syncing,
  syncingAgent,
  refreshTick,
  onUpdateConfig,
  onSyncNow,
  onSyncSingleAgent,
}) => {
  const [agentStatuses, setAgentStatuses] = useState<Record<string, AgentStatusInfo> | null>(null);
  const [sourceHealth, setSourceHealth] = useState<Record<string, SourceHealth>>({});
  const [healthError, setHealthError] = useState(false);

  useEffect(() => {
    let active = true;
    void fetchAgentsStatus().then((list) => {
      if (active) setAgentStatuses(Object.fromEntries(list.map((item) => [item.agent, item])));
    });
    if (window.memodockDesktop?.getSourceHealth) {
      void window.memodockDesktop.getSourceHealth().then((list) => {
        if (!active) return;
        setSourceHealth(Object.fromEntries(list.map((item) => [item.agent, item])));
        setHealthError(false);
      }).catch(() => {
        if (!active) return;
        setSourceHealth({});
        setHealthError(true);
      });
    }
    return () => {
      active = false;
    };
  }, [lastSync?.finishedAt, refreshTick]);

  const toggleAgent = async (id: LocalAgentId, enabled: boolean) => {
    await onUpdateConfig({
      enabledAgents: {
        ...config.enabledAgents,
        [id]: enabled,
      },
    });
  };

  const anyBusy = syncing || syncingAgent !== null;

  return (
    <div className="center-pane sync-view">
      <header className={`center-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button type="button" className="icon-btn" title="展开侧栏" onClick={onExpandSidebar}>
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title">同步管理</span>
        </div>

        <button
          type="button"
          className="btn btn-primary"
          disabled={anyBusy}
          onClick={() => void onSyncNow()}
        >
          <RefreshCw size={14} className={syncing ? 'spin' : ''} />
          <span>{syncing ? '正在增量同步…' : '同步已启用的来源'}</span>
        </button>
      </header>

      <div className="center-scroll">
        <div className="center-container">
          <div className="card-panel">
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 16 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                <label className="switch" aria-label="开启后台自动定时同步">
                  <input
                    type="checkbox"
                    checked={config.autoSyncAgents}
                    onChange={(e) => void onUpdateConfig({ autoSyncAgents: e.target.checked })}
                  />
                  <span className="switch-track" />
                </label>
                <div>
                  <div style={{ fontWeight: 600, fontSize: 13.5 }}>后台自动同步</div>
                  <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                    只读取有变化的文件。关闭窗口后，MemoDock仍可在菜单栏运行。
                  </div>
                </div>
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <span style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>同步间隔</span>
                <select
                  className="filter-select"
                  aria-label="后台同步间隔"
                  style={{ width: 120, height: 30, fontSize: 12.5 }}
                  value={config.syncIntervalSec}
                  onChange={(e) => void onUpdateConfig({ syncIntervalSec: Number(e.target.value) })}
                >
                  <option value={30}>每30秒</option>
                  <option value={60}>每1分钟</option>
                  <option value={180}>每3分钟</option>
                  <option value={300}>每5分钟</option>
                  <option value={900}>每15分钟</option>
                </select>
              </div>
            </div>
          </div>

          <div>
            <h2 className="sync-section-title">本地来源</h2>
            {healthError && <p role="status" className="card-panel-sub">暂时无法读取同步历史，仅显示本次结果。</p>}
            <div className="card-panel sync-sources">
              <div className="source-row source-head">
                <span>工具与目录</span>
                <span title="最近一次扫描到文件且没有异常的时间">最近成功</span>
                <span>本机记录</span>
                <span>已归档</span>
                <span>单次操作</span>
                <span title="开启后参与后台自动同步和全部来源同步">参与同步</span>
              </div>
              {LOCAL_AGENTS.map((agent) => {
                const meta = PLATFORM_MAP[agent.id];
                const status = agentStatuses?.[agent.id];
                const lastItem = lastSync?.results.find((r) => r.agent === agent.id && (r.scannedFiles || r.errors.length));
                const health = sourceHealth[agent.id];
                const lastSuccess = health?.lastSuccessAt || (lastItem && !lastItem.errors.length && lastSync?.finishedAt);
                const skipped = health?.skippedUnchanged ?? lastItem?.skippedUnchanged;
                const gaps = health?.suspectedGaps ?? 0;
                const failed = health?.failedFiles ?? lastItem?.errors.length ?? 0;
                const retry = gaps + failed > 0;
                const count = stats?.byPlatform?.[agent.id] ?? status?.syncedConversations ?? 0;
                const busy = syncingAgent === agent.id;
                const enabled = config.enabledAgents[agent.id] ?? true;
                return (
                  <div key={agent.id} className="source-row">
                    <details>
                      <summary title="查看采集说明和目录">
                        <ChevronRight size={13} />
                        <PlatformIcon platform={agent.id} size={17} />
                        <span>{meta.name}</span>
                      </summary>
                      <div className="source-info">
                        <div>{agent.desc}</div>
                        <code><FolderSearch size={12} /> {status?.path || agent.fallbackPath}</code>
                        {health && <div>上次检查于 {formatFullTime(health.checkedAt)}</div>}
                        {gaps > 0 && <div>部分记录可能缺行或仍在写入。原归档已保留，写入完成后可单独重试。</div>}
                        {lastItem?.errors[0] && <div>{lastItem.errors[0]}</div>}
                      </div>
                    </details>
                    <div className="source-last-check">
                      <span title={lastSuccess ? formatFullTime(lastSuccess) : undefined}>
                        {lastSuccess ? formatRelativeTime(lastSuccess) : '—'}
                      </span>
                      {!!skipped && <small title="上次检查因文件无变化而跳过的数量">跳过 {skipped} 个</small>}
                    </div>
                    <div className="source-status">
                      {status?.exists ? (
                        <span>{status.detectedFiles}个文件</span>
                      ) : (
                        <span>{!agentStatuses ? '检测中…' : status ? '未找到记录' : '检测失败'}</span>
                      )}
                      {gaps > 0 && (
                        <span className="source-error" title="日志缺行、序号不连续或尾帧未写完，展开来源可查看说明">
                          <AlertCircle size={12} /> 疑似缺口 {gaps}
                        </span>
                      )}
                      {failed > 0 && (
                        <span className="source-error" title={lastItem?.errors[0]}>
                          <AlertCircle size={12} /> 异常 {failed}
                        </span>
                      )}
                    </div>
                    <span title="记忆库中已保存的对话数">{count.toLocaleString()}条</span>
                    <button
                      type="button"
                      className="btn btn-sm"
                      title={`${retry ? '单独重试' : '仅同步'}${meta.name}`}
                      aria-label={`${retry ? '重试' : '同步'}${meta.name}`}
                      disabled={anyBusy}
                      onClick={() => void onSyncSingleAgent(agent.id)}
                    >
                      <RefreshCw size={12} className={busy ? 'spin' : ''} />
                      {busy ? '同步中' : retry ? '重试' : '同步'}
                    </button>
                    <label className="switch" title="参与后台自动同步和全部来源同步">
                      <input
                        type="checkbox"
                        aria-label={`开关${meta.name}同步`}
                        checked={enabled}
                        onChange={(e) => void toggleAgent(agent.id, e.target.checked)}
                      />
                      <span className="switch-track" />
                    </label>
                  </div>
                );
              })}
            </div>
          </div>

          {lastSync && (
            <div className="card-panel">
              <h3 className="card-panel-title">最近一次同步明细</h3>
              <p className="card-panel-sub">
                完成于{formatFullTime(lastSync.finishedAt)} · 共新增或更新{lastSync.totalSynced}条会话
              </p>
              <div className="md-table-wrap" style={{ margin: 0 }}>
                <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12.5 }}>
                  <thead>
                    <tr style={{ background: 'var(--bg-subtle)' }}>
                      <th style={{ padding: '8px 12px', textAlign: 'left' }}>工具</th>
                      <th style={{ padding: '8px 12px', textAlign: 'right' }}>扫描文件</th>
                      <th style={{ padding: '8px 12px', textAlign: 'right' }}>新增/更新</th>
                      <th style={{ padding: '8px 12px', textAlign: 'right' }}>增量跳过</th>
                      <th style={{ padding: '8px 12px', textAlign: 'left' }}>状态</th>
                    </tr>
                  </thead>
                  <tbody>
                    {lastSync.results.filter((r) => r.scannedFiles || r.errors.length).map((r) => (
                      <tr key={r.agent} style={{ borderTop: '1px solid var(--border-hairline)' }}>
                        <td style={{ padding: '8px 12px', fontWeight: 550 }}>
                          {PLATFORM_MAP[r.agent]?.name || r.agent}
                        </td>
                        <td style={{ padding: '8px 12px', textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>
                          {r.scannedFiles}
                        </td>
                        <td style={{ padding: '8px 12px', textAlign: 'right', fontVariantNumeric: 'tabular-nums', color: r.synced > 0 ? 'var(--accent-text)' : undefined }}>
                          {r.synced}
                        </td>
                        <td style={{ padding: '8px 12px', textAlign: 'right', fontVariantNumeric: 'tabular-nums', color: 'var(--text-tertiary)' }}>
                          {r.skippedUnchanged}
                        </td>
                        <td style={{ padding: '8px 12px' }}>
                          {r.errors.length > 0 ? (
                            <span style={{ color: 'var(--danger)', overflowWrap: 'anywhere' }}>{r.errors[0]}</span>
                          ) : (
                            <span style={{ color: 'var(--success)' }}>正常</span>
                          )}
                        </td>
                      </tr>
                    ))}
                    {!lastSync.results.some((r) => r.scannedFiles || r.errors.length) && (
                      <tr><td colSpan={5} className="source-empty">本次没有扫描到可用文件</td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
