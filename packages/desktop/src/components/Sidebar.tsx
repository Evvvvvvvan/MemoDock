import React, { useMemo, useState } from 'react';
import {
  FolderKanban,
  ChevronDown,
  ChevronRight,
  Command,
  Download,
  Hash,
  Images,
  MessagesSquare,
  Monitor,
  Moon,
  PanelLeftClose,
  Plug,
  RefreshCw,
  Settings,
  Star,
  Sun,
} from 'lucide-react';
import {
  PLATFORM_LIST,
  type ActiveView,
  type PlatformId,
  type StatsSummary,
  type TagCount,
  type ThemeMode,
} from '../types';
import { PlatformIcon } from './PlatformIcon';

interface SidebarProps {
  collapsed: boolean;
  inactive: boolean;
  onToggleCollapse: () => void;
  activeView: ActiveView;
  selectedPlatform: PlatformId | 'all';
  selectedTag: string;
  stats: StatsSummary | null;
  tags: TagCount[];
  serverOnline: boolean;
  theme: ThemeMode;
  onSelectView: (view: ActiveView, platform?: PlatformId | 'all') => void;
  onSelectTag: (tag: string) => void;
  onOpenCommandPalette: () => void;
  onChangeTheme: (theme: ThemeMode) => void;
}

export const Sidebar: React.FC<SidebarProps> = ({
  collapsed,
  inactive,
  onToggleCollapse,
  activeView,
  selectedPlatform,
  selectedTag,
  stats,
  tags,
  serverOnline,
  theme,
  onSelectView,
  onSelectTag,
  onOpenCommandPalette,
  onChangeTheme,
}) => {
  const [expandAgents, setExpandAgents] = useState(false);
  const [expandWeb, setExpandWeb] = useState(false);
  const [expandTags, setExpandTags] = useState(false);

  const byPlatform = stats?.byPlatform || {};

  const { activeAgents, idleAgents, activeWeb, idleWeb } = useMemo(() => {
    const agents = PLATFORM_LIST.filter((p) => p.category === 'agent');
    const webs = PLATFORM_LIST.filter((p) => p.category === 'web');

    const sortByCount = (list: typeof PLATFORM_LIST) =>
      [...list].sort((a, b) => (byPlatform[b.id] || 0) - (byPlatform[a.id] || 0));

    const sortedAgents = sortByCount(agents);
    const sortedWeb = sortByCount(webs);

    const active = (list: typeof PLATFORM_LIST, fallbackCount: number) => {
      const hasData = list.some((p) => byPlatform[p.id] > 0);
      return list.filter((p, index) =>
        (hasData ? byPlatform[p.id] > 0 : index < fallbackCount) || selectedPlatform === p.id
      );
    };
    const activeAgents = active(sortedAgents, 3);
    const activeWeb = active(sortedWeb, 4);
    return {
      activeAgents,
      idleAgents: sortedAgents.filter((p) => !activeAgents.includes(p)),
      activeWeb,
      idleWeb: sortedWeb.filter((p) => !activeWeb.includes(p)),
    };
  }, [byPlatform, selectedPlatform]);

  const visibleTags = expandTags ? tags : tags.filter((item, index) => index < 8 || item.tag === selectedTag);

  const renderPlatformItem = (p: (typeof PLATFORM_LIST)[number]) => {
    const count = byPlatform[p.id] || 0;
    const isActive = activeView === 'conversations' && selectedPlatform === p.id && !selectedTag;
    return (
      <button
        key={p.id}
        type="button"
        title={p.name}
        className={`nav-item ${isActive ? 'active' : ''} ${count > 0 ? 'has-data' : ''}`}
        onClick={() => onSelectView('conversations', p.id)}
      >
        <PlatformIcon platform={p.id} />
        <span className="nav-item-label">{p.name}</span>
        {count > 0 && <span className="nav-badge">{count}</span>}
      </button>
    );
  };

  return (
    <aside className={`sidebar ${collapsed ? 'collapsed' : ''}`} aria-label="主导航" inert={collapsed || inactive}>
      <div className="sidebar-titlebar drag-region">
        <button type="button" className="icon-btn" title="收起侧栏" onClick={onToggleCollapse}>
          <PanelLeftClose size={17} />
        </button>
      </div>

      <div className="brand-row">
        <div className="brand-lockup">
          <span className="brand-mark" aria-hidden="true">
            <svg width="19" height="19" viewBox="0 0 16 16" fill="none">
              <rect x="3.5" y="2.2" width="9" height="5.4" rx="2" fill="currentColor" opacity="0.95" />
              <path
                d="M2.5 7.2V10.2C2.5 12.1 4.0 13.6 5.9 13.6H10.1C12.0 13.6 13.5 12.1 13.5 10.2V7.2"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
              />
            </svg>
          </span>
          <span className="brand-name">MemoDock</span>
        </div>
        <button type="button" className="cmd-trigger" title="全局搜索与命令 (⌘K)" onClick={onOpenCommandPalette}>
          <Command size={12} />K
        </button>
      </div>

      <div className="sidebar-scroll">
        <div className="nav-section">
          <button
            type="button"
            className={`nav-item ${
              activeView === 'conversations' && selectedPlatform === 'all' && !selectedTag ? 'active' : ''
            } has-data`}
            onClick={() => onSelectView('conversations', 'all')}
          >
            <MessagesSquare size={17} />
            <span className="nav-item-label">全部对话</span>
            <span className="nav-badge">{stats?.totalConversations ?? 0}</span>
          </button>
          <button
            type="button"
            className={`nav-item has-data ${activeView === 'relay' ? 'active' : ''}`}
            onClick={() => onSelectView('relay')}
          >
            <FolderKanban size={17} />
            <span className="nav-item-label">项目接力</span>
          </button>
          <button
            type="button"
            className={`nav-item ${activeView === 'starred' ? 'active' : ''} ${
              (stats?.starredCount || 0) > 0 ? 'has-data' : ''
            }`}
            onClick={() => onSelectView('starred', 'all')}
          >
            <Star size={17} fill="var(--star)" color="var(--star)" />
            <span className="nav-item-label">已星标</span>
            {(stats?.starredCount || 0) > 0 && (
              <span className="nav-badge">{stats?.starredCount}</span>
            )}
          </button>
          <button
            type="button"
            className={`nav-item ${activeView === 'attachments' ? 'active' : ''} ${
              (stats?.totalAttachments || 0) > 0 ? 'has-data' : ''
            }`}
            onClick={() => onSelectView('attachments')}
          >
            <Images size={17} />
            <span className="nav-item-label">附件库</span>
            {(stats?.totalAttachments || 0) > 0 && (
              <span className="nav-badge">{stats?.totalAttachments}</span>
            )}
          </button>
        </div>

        <details className="nav-section" open>
          <summary className="nav-section-header">
            <span>本地Agent</span>
            <ChevronDown size={12} />
          </summary>
          {activeAgents.map(renderPlatformItem)}
          {expandAgents && idleAgents.map(renderPlatformItem)}
          {idleAgents.length > 0 && (
            <button
              type="button"
              className="nav-expand-btn"
              onClick={() => setExpandAgents((v) => !v)}
            >
              {expandAgents ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              <span>{expandAgents ? '收起其他工具' : `其他工具 (${idleAgents.length})`}</span>
            </button>
          )}
        </details>

        <details className="nav-section" open>
          <summary className="nav-section-header">
            <span>网页AI</span>
            <ChevronDown size={12} />
          </summary>
          {activeWeb.map(renderPlatformItem)}
          {expandWeb && idleWeb.map(renderPlatformItem)}
          {idleWeb.length > 0 && (
            <button
              type="button"
              className="nav-expand-btn"
              onClick={() => setExpandWeb((v) => !v)}
            >
              {expandWeb ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              <span>{expandWeb ? '收起其他平台' : `其他平台 (${idleWeb.length})`}</span>
            </button>
          )}
        </details>

        {tags.length > 0 && (
          <details className="nav-section" open>
            <summary className="nav-section-header">
              <span>常用标签</span>
              <ChevronDown size={12} />
            </summary>
            {visibleTags.map((item) => (
              <button
                key={item.tag}
                type="button"
                className={`nav-item ${
                  activeView === 'conversations' && selectedTag === item.tag ? 'active' : ''
                } has-data`}
                onClick={() => onSelectTag(item.tag)}
              >
                <Hash size={13} />
                <span className="nav-item-label">{item.tag}</span>
                <span className="nav-badge">{item.count}</span>
              </button>
            ))}
            {tags.length > 8 && (
              <button type="button" className="nav-expand-btn" onClick={() => setExpandTags((v) => !v)}>
                {expandTags ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                <span>{expandTags ? '收起标签' : `全部标签 (${tags.length})`}</span>
              </button>
            )}
          </details>
        )}
      </div>

      <div className="sidebar-footer">
        <button
          type="button"
          className={`nav-item ${activeView === 'agents' ? 'active' : ''}`}
          onClick={() => onSelectView('agents')}
        >
          <RefreshCw size={15} />
          <span className="nav-item-label">同步管理</span>
        </button>
        <button
          type="button"
          className={`nav-item ${activeView === 'import' ? 'active' : ''}`}
          onClick={() => onSelectView('import')}
        >
          <Download size={15} />
          <span className="nav-item-label">导入中心</span>
        </button>
        <button
          type="button"
          className={`nav-item ${activeView === 'mcp' ? 'active' : ''}`}
          onClick={() => onSelectView('mcp')}
        >
          <Plug size={15} />
          <span className="nav-item-label">MCP连接</span>
        </button>
        <button
          type="button"
          className={`nav-item ${activeView === 'settings' ? 'active' : ''}`}
          onClick={() => onSelectView('settings')}
        >
          <Settings size={15} />
          <span className="nav-item-label">数据与设置</span>
        </button>

        <div className="sidebar-status-bar">
          <span className="status-pill" title={serverOnline ? '本地记忆服务在线' : '本地记忆服务连接中断'}>
            <span className={`status-dot ${serverOnline ? '' : 'offline'}`} />
            <span>{serverOnline ? '本地服务在线' : '服务未连接'}</span>
          </span>
          <div className="theme-toggle-group" role="radiogroup" aria-label="主题切换">
            <button
              type="button"
              className={`theme-pill-btn ${theme === 'system' ? 'active' : ''}`}
              title="跟随系统"
              onClick={() => onChangeTheme('system')}
            >
              <Monitor size={12} />
            </button>
            <button
              type="button"
              className={`theme-pill-btn ${theme === 'light' ? 'active' : ''}`}
              title="浅色外观"
              onClick={() => onChangeTheme('light')}
            >
              <Sun size={12} />
            </button>
            <button
              type="button"
              className={`theme-pill-btn ${theme === 'dark' ? 'active' : ''}`}
              title="深色外观"
              onClick={() => onChangeTheme('dark')}
            >
              <Moon size={12} />
            </button>
          </div>
        </div>
      </div>
    </aside>
  );
};
