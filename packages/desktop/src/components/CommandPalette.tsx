import React, { useEffect, useMemo, useState } from 'react';
import {
  FolderKanban,
  Cpu,
  Download,
  HardDrive,
  Images,
  MessageSquare,
  Moon,
  Plug,
  RefreshCw,
  Search,
  Settings,
  Sun,
} from 'lucide-react';
import { searchConversations } from '../api';
import { PLATFORM_MAP, type ActiveView, type SearchResultItem, type ThemeMode } from '../types';
import { conversationPreview, formatRelativeTime } from '../utils/format';
import { PlatformIcon } from './PlatformIcon';

interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  onSelectConversation: (id: string) => void;
  onNavigate: (view: ActiveView) => void;
  onSyncAgents: () => void;
  onBackupNow: () => void;
  onChangeTheme: (theme: ThemeMode) => void;
  currentTheme: ThemeMode;
}

interface PaletteEntry {
  id: string;
  group: 'command' | 'conversation';
  title: string;
  subtitle: string;
  icon: React.ReactNode;
  run: () => void;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  open,
  onClose,
  onSelectConversation,
  onNavigate,
  onSyncAgents,
  onBackupNow,
  onChangeTheme,
  currentTheme,
}) => {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResultItem[]>([]);
  const [pending, setPending] = useState(true);
  const [activeIndex, setActiveIndex] = useState(0);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setResults([]);
      setPending(true);
      setActiveIndex(0);
      return;
    }

    let cancelled = false;
    const timer = setTimeout(() => {
      void searchConversations({ q: query.trim() || undefined, limit: query.trim() ? 8 : 4 })
        .then((res) => {
          if (!cancelled) {
            setResults(res.items);
            setActiveIndex(0);
          }
        })
        .catch(() => {
          if (!cancelled) setResults([]);
        })
        .finally(() => {
          if (!cancelled) setPending(false);
        });
    }, query.trim() ? 120 : 0);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [open, query]);

  const commands = useMemo<PaletteEntry[]>(() => {
    const nextTheme: ThemeMode = currentTheme === 'dark' ? 'light' : 'dark';
    const all: PaletteEntry[] = [
      {
        id: 'cmd-sync',
        group: 'command',
        title: '立即同步本地Agent会话',
        subtitle: '增量扫描Antigravity、Codex、Claude Code、DeepSeek Harness、Cursor等11个本地工具',
        icon: <RefreshCw size={15} />,
        run: () => {
          onSyncAgents();
          onClose();
        },
      },
      {
        id: 'cmd-theme',
        group: 'command',
        title: `切换为${nextTheme === 'dark' ? '深色' : '浅色'}外观`,
        subtitle: '随时切换浅色、深色或跟随macOS系统外观',
        icon: nextTheme === 'dark' ? <Moon size={15} /> : <Sun size={15} />,
        run: () => {
          onChangeTheme(nextTheme);
          onClose();
        },
      },
      {
        id: 'cmd-backup',
        group: 'command',
        title: '立即创建热备份快照',
        subtitle: '使用SQLite VACUUM INTO安全生成一致性本地备份',
        icon: <HardDrive size={15} />,
        run: () => {
          onBackupNow();
          onClose();
        },
      },
      {
        id: 'cmd-mcp',
        group: 'command',
        title: '前往MCP跨AI互通中心',
        subtitle: '复制Antigravity/Codex/Claude Desktop/Cursor配置并在线试跑检索',
        icon: <Plug size={15} />,
        run: () => {
          onNavigate('mcp');
          onClose();
        },
      },
      {
        id: 'cmd-import',
        group: 'command',
        title: '前往导入中心',
        subtitle: '拖入ChatGPT/Claude/DeepSeek/Gemini Takeout或MemoDock备份包',
        icon: <Download size={15} />,
        run: () => {
          onNavigate('import');
          onClose();
        },
      },
      {
        id: 'cmd-attachments',
        group: 'command',
        title: '前往附件库',
        subtitle: '检索与预览所有历史图片及文档附件',
        icon: <Images size={15} />,
        run: () => {
          onNavigate('attachments');
          onClose();
        },
      },
      {
        id: 'cmd-relay',
        group: 'command',
        title: '项目接力',
        subtitle: '查找项目记忆、查看进展与复制交接内容',
        icon: <FolderKanban size={15} />,
        run: () => {
          onNavigate('relay');
          onClose();
        },
      },
      {
        id: 'cmd-agents',
        group: 'command',
        title: '前往本地Agent同步中心',
        subtitle: '查看11个本地工具检测路径、开关与单工具同步状态',
        icon: <Cpu size={15} />,
        run: () => {
          onNavigate('agents');
          onClose();
        },
      },
      {
        id: 'cmd-settings',
        group: 'command',
        title: '前往数据安全与设置',
        subtitle: '查看存储看板、重建FTS5索引、清理孤立附件与全量导出',
        icon: <Settings size={15} />,
        run: () => {
          onNavigate('settings');
          onClose();
        },
      },
    ];

    const q = query.trim().toLowerCase();
    if (!q) return all;
    return all.filter(
      (c) => c.title.toLowerCase().includes(q) || c.subtitle.toLowerCase().includes(q)
    );
  }, [query, currentTheme, onSyncAgents, onChangeTheme, onBackupNow, onNavigate, onClose]);

  const conversationEntries = useMemo<PaletteEntry[]>(
    () =>
      results.map((item) => {
        const meta = PLATFORM_MAP[item.platform] || PLATFORM_MAP.custom;
        return {
          id: `conv-${item.id}`,
          group: 'conversation',
          title: item.title,
          subtitle: `${meta.name} · ${formatRelativeTime(item.updatedAt)} · ${conversationPreview(item, query)}`,
          icon: <PlatformIcon platform={meta.id} size={17} />,
          run: () => {
            onSelectConversation(item.id);
            onClose();
          },
        };
      }),
    [results, query, onSelectConversation, onClose]
  );

  const combined = useMemo(
    () => pending ? [] : [...conversationEntries, ...commands],
    [pending, conversationEntries, commands]
  );

  useEffect(() => {
    if (open) document.querySelector('.cmd-row.active')?.scrollIntoView({ block: 'nearest' });
  }, [open, activeIndex, pending]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing || e.defaultPrevented) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      } else if (e.key === 'ArrowDown') {
        e.preventDefault();
        setActiveIndex((i) => (combined.length === 0 ? 0 : (i + 1) % combined.length));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setActiveIndex((i) => (combined.length === 0 ? 0 : (i - 1 + combined.length) % combined.length));
      } else if (e.key === 'Enter' && !(e.target instanceof HTMLButtonElement)) {
        e.preventDefault();
        combined[activeIndex]?.run();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, combined, activeIndex, onClose]);

  if (!open) return null;

  let cursor = 0;

  return (
    <div className="cmd-backdrop" onClick={onClose}>
      <div className="cmd-panel" role="dialog" aria-label="全局搜索与命令" onClick={(e) => e.stopPropagation()}>
        <div className="cmd-input-row">
          <Search size={16} style={{ color: 'var(--text-muted)' }} />
          <input
            type="text"
            className="cmd-input"
            autoFocus
            placeholder="搜索全部对话或输入命令…"
            value={query}
            onChange={(e) => {
              setPending(true);
              setQuery(e.target.value);
              setActiveIndex(0);
            }}
          />
          <span className="kbd-badge">ESC</span>
        </div>

        <div className="cmd-list">
          {combined.length === 0 ? (
            <div style={{ padding: '28px 16px', textAlign: 'center', color: 'var(--text-muted)' }}>
              {pending ? '正在搜索…' : '未找到匹配的对话或命令'}
            </div>
          ) : (
            <>
              {['conversation', 'command'].map(
                (groupKey) => {
                  const groupItems = combined.filter((e) => e.group === groupKey);
                  if (groupItems.length === 0) return null;
                  return (
                    <div key={groupKey} style={{ marginBottom: 6 }}>
                      <div className="cmd-group-label">
                        {groupKey === 'conversation' ? (query.trim() ? '匹配对话' : '最近对话') : '快捷命令'}
                      </div>
                      {groupItems.map((entry) => {
                        const myIndex = cursor++;
                        return (
                          <button
                            key={entry.id}
                            type="button"
                            className={`cmd-row ${myIndex === activeIndex ? 'active' : ''}`}
                            onMouseMove={() => setActiveIndex(myIndex)}
                            onClick={entry.run}
                          >
                            <span style={{ display: 'inline-flex', alignItems: 'center', justifyContent: 'center', width: 20 }}>
                              {entry.icon}
                            </span>
                            <div className="cmd-row-main">
                              <div className="cmd-row-title">{entry.title}</div>
                              <div className="cmd-row-sub">{entry.subtitle}</div>
                            </div>
                            {entry.group === 'conversation' && <MessageSquare size={12} style={{ opacity: 0.45 }} />}
                          </button>
                        );
                      })}
                    </div>
                  );
                }
              )}
            </>
          )}
        </div>
        <div className="cmd-footer">
          <span><kbd>↑</kbd> <kbd>↓</kbd> 选择</span>
          <span><kbd>↵</kbd> 打开</span>
        </div>
      </div>
    </div>
  );
};
