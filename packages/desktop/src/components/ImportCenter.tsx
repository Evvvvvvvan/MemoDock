import React, { useRef, useState } from 'react';
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  FileArchive,
  PanelLeftOpen,
  Upload,
} from 'lucide-react';
import { documentArchive, isTextDocument, readTextDocument, type DocumentPreview } from '../../../core/src/document-import';
import { importArchiveFile, searchConversations } from '../api';
import type { ImportFormatHint, ImportSummary } from '../types';
import { formatBytes } from '../utils/format';
import { PlatformIcon } from './PlatformIcon';
import '../styles/document-import.css';

interface ImportCenterProps {
  sidebarCollapsed: boolean;
  onExpandSidebar: () => void;
  onImportSuccess: () => Promise<void>;
  onGoToConversations: () => void;
  onNotify: (msg: string, type?: 'info' | 'success' | 'error') => void;
}

const FORMAT_GUIDES = [
  {
    title: 'ChatGPT官方导出',
    ext: 'ZIP / conversations.json',
    platform: 'chatgpt',
    step: '在ChatGPT设置 → 数据控制 → 导出数据，下载官方ZIP压缩包后直接拖入，完整还原分支对话树、内嵌图片附件与时间戳。',
  },
  {
    title: 'Claude官方导出',
    ext: 'conversations.json / ZIP',
    platform: 'claude',
    step: '在Claude设置 → 隐私 → 导出数据，下载官方导出包后拖入conversations.json或ZIP，完整保留思考过程与多轮回答。',
  },
  {
    title: 'DeepSeek官方导出',
    ext: 'conversations.json / ZIP',
    platform: 'deepseek',
    step: '在DeepSeek网页端设置 → 数据管理 → 导出数据，精准沿活跃分支还原R1深度思考过程（THINK）与最终回答。',
  },
  {
    title: 'Gemini Takeout',
    ext: 'Google Takeout JSON',
    platform: 'gemini',
    step: '通过Google Takeout选择Gemini应用活动导出JSON格式文件，兼容中英文提示前缀并保留代码块与表格。',
  },
  {
    title: 'Alma',
    ext: 'ZIP / JSON',
    platform: 'alma',
    step: '选择单线程 JSON、线程数组或仅含一份 threads.json 的 ZIP（可在子目录）。只导入用户和助手正文。',
  },
  {
    title: 'MemoDock备份包',
    ext: 'memodock-export-*.zip',
    platform: 'memodock',
    step: '导入 MemoDock 对话 ZIP（含附件和 backup.json）。要继续更新迁移的 Alma 对话，请切换到「Alma 关联」并选择原始 Alma 导出。',
  },
  {
    title: '本地文档',
    ext: 'UTF-8 · MD / TXT',
    platform: 'custom',
    step: '导入项目说明、操作手册或代码笔记。预览确认后可搜索原文，在项目接力中手动关联并引用。文档内的图片、链接和代码仅以文字显示。',
  },
] as const;

export const ImportCenter: React.FC<ImportCenterProps> = ({
  sidebarCollapsed,
  onExpandSidebar,
  onImportSuccess,
  onGoToConversations,
  onNotify,
}) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [format, setFormat] = useState<ImportFormatHint>('auto');
  const [dragging, setDragging] = useState(false);
  const [importing, setImporting] = useState(false);
  const [lastFilename, setLastFilename] = useState('');
  const [summary, setSummary] = useState<ImportSummary | null>(null);
  const [preview, setPreview] = useState<DocumentPreview | null>(null);

  const linking = format === 'alma-link';
  const almaOnly = format === 'alma' || linking;
  const handleFile = async (file: File) => {
    if (importing || preview) return;
    if (almaOnly && !/\.(zip|json)$/i.test(file.name)) {
      onNotify('请选择 Alma ZIP 或 JSON 文件', 'error');
      return;
    }
    if (linking && !window.confirm(
      `确认用「${file.name}」关联迁移的 Alma 对话？\n仅关联原有消息逐条匹配的对话，并追加新消息。其他对话将跳过。`
    )) return;
    setImporting(true);
    setLastFilename(file.name);
    setSummary(null);
    try {
      if (isTextDocument(file.name)) {
        setPreview(await readTextDocument(file));
        return;
      }
      if (!/\.(zip|json)$/i.test(file.name)) throw new Error('请选择 ZIP、JSON、MD 或 TXT 文件');
      const res = await importArchiveFile(file, format);
      setSummary(res);
      if (res.imported || res.updated) await onImportSuccess();
      if (res.errors.length) {
        onNotify(res.errors[0], res.imported || res.updated ? 'info' : 'error');
      } else {
        onNotify(`导入完成：新增${res.imported}条，更新${res.updated}条`, 'success');
      }
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '导入失败', 'error');
    } finally {
      setImporting(false);
    }
  };

  const confirmDocument = async () => {
    if (!preview || importing) return;
    setImporting(true);
    try {
      // 备份导入会替换同标识记录。先核对已有文档，保留用户后来设置的标题、星标和标签。
      let offset = 0;
      while (true) {
        const page = await searchConversations({ platform: 'custom', limit: 200, offset });
        const existing = page.items.find((item) => item.externalId === preview.externalId);
        if (existing) {
          setPreview(null);
          setSummary({ detectedFormat: preview.format, imported: 0, updated: 0, skipped: 1, errors: [] });
          onNotify(`已收录相同正文，保留原有文档「${existing.title}」`, 'info');
          return;
        }
        offset += page.items.length;
        if (!page.items.length || offset >= page.total) break;
      }
      const res = await importArchiveFile(documentArchive(preview), 'memodock');
      if (!res.imported && !res.updated) throw new Error(res.errors[0] || '未能保存文档');
      setSummary({ ...res, detectedFormat: preview.format });
      setPreview(null);
      await onImportSuccess();
      onNotify('文档已收录，可在项目接力中关联', 'success');
    } catch (err) {
      onNotify(err instanceof Error ? err.message : '文档导入失败', 'error');
    } finally {
      setImporting(false);
    }
  };

  return (
    <div className="center-pane">
      <header className={`center-header drag-region ${sidebarCollapsed ? 'sidebar-collapsed' : ''}`}>
        <div className="list-title-wrap">
          {sidebarCollapsed && (
            <button type="button" className="icon-btn" title="展开侧栏" onClick={onExpandSidebar}>
              <PanelLeftOpen size={15} />
            </button>
          )}
          <span className="list-title">导入中心</span>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <span style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>归档格式</span>
          <select
            className="filter-select"
            style={{ width: 168, height: 28, fontSize: 12 }}
            value={format}
            disabled={importing || !!preview}
            onChange={(e) => setFormat(e.target.value as ImportFormatHint)}
          >
            <option value="auto">自动识别（推荐）</option>
            <option value="chatgpt">ChatGPT ZIP/JSON</option>
            <option value="claude">Claude官方JSON/ZIP</option>
            <option value="deepseek">DeepSeek JSON</option>
            <option value="gemini">Gemini Takeout JSON</option>
            <option value="alma">Alma ZIP/JSON</option>
            <option value="alma-link">Alma 关联（迁移后）</option>
            <option value="memodock">MemoDock备份包</option>
          </select>
        </div>
      </header>

      <div className="center-scroll">
        <div className="center-container">
          <div className="hero-banner">
            <div>
              <h1 className="hero-title">导入对话与本地文档</h1>
              <p className="hero-desc">
                {linking ? '请选择原始 Alma 导出，不要选 MemoDock 备份。仅关联从对话 ZIP 迁移且历史完全匹配的对话，不新增对话。' :
                  '选择对话归档，或预览并确认一份项目文档。文件在本地处理，只读取你选择的文件。'}
              </p>
            </div>
          </div>

          {preview ? (
            <section className="card-panel document-import" onDragOver={(e) => e.preventDefault()} onDrop={(e) => e.preventDefault()}>
              <h2>{preview.name}</h2>
              <p>{preview.format} · UTF-8 · {formatBytes(preview.size)} · 纯文本预览</p>
              <pre tabIndex={0} aria-label="文档原文">{preview.text}</pre>
              <p>确认后，原文可被本地搜索和已接入的 AI 工具召回。请先检查敏感内容。文档默认不关联任何项目。</p>
              <footer>
                <button type="button" className="btn" disabled={importing} onClick={() => setPreview(null)}>取消</button>
                <button type="button" className="btn btn-primary" disabled={importing} onClick={() => void confirmDocument()}>
                  {importing ? '正在导入…' : '确认导入文档'}
                </button>
              </footer>
            </section>
          ) : (
            <div
              className={`dropzone ${dragging ? 'dragging' : ''}`}
              role="button"
              tabIndex={importing ? -1 : 0}
              aria-disabled={importing}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  inputRef.current?.click();
                }
              }}
              onClick={() => inputRef.current?.click()}
              onDragOver={(e) => {
                e.preventDefault();
                setDragging(true);
              }}
              onDragLeave={() => setDragging(false)}
              onDrop={(e) => {
                e.preventDefault();
                setDragging(false);
                if (e.dataTransfer.files.length > 1) {
                  onNotify('请每次选择一个文件', 'info');
                  return;
                }
                const f = e.dataTransfer.files?.[0];
                if (f) void handleFile(f);
              }}
            >
              <input
                ref={inputRef}
                type="file"
                accept={almaOnly ? '.zip,.json' : '.zip,.json,.md,.txt'}
                disabled={importing}
                style={{ display: 'none' }}
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) void handleFile(f);
                  e.target.value = '';
                }}
              />
              <div className="empty-icon-ring" style={{ margin: '0 auto 12px', background: 'var(--bg-elevated)' }}>
                {importing ? <FileArchive size={22} className="spin" /> : <Upload size={22} />}
              </div>
              <div style={{ fontSize: 15, fontWeight: 650, color: 'var(--text-primary)', marginBottom: 5 }}>
                {importing ? `正在解析${lastFilename}…` : '拖入文件，或点击选择'}
              </div>
              <div style={{ fontSize: 12.5, color: 'var(--text-tertiary)' }}>
                {almaOnly ? 'Alma ZIP / JSON（最大 200 MB）' : '对话归档 ZIP / JSON（最大 200 MB） · UTF-8 文档 MD / TXT（最大 2 MiB）'}
              </div>
            </div>
          )}

          {summary && (
            <div className="card-panel" style={{ borderColor: summary.errors.length ? 'var(--warning)' : 'var(--success)' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 12, marginBottom: 14 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  {summary.errors.length ? <AlertTriangle size={18} style={{ color: 'var(--warning)' }} /> :
                    <CheckCircle2 size={18} style={{ color: 'var(--success)' }} />}
                  <div>
                    <div style={{ fontWeight: 650, fontSize: 14 }}>
                      {summary.errors.length && !summary.imported && !summary.updated ? '未导入' :
                        isTextDocument(lastFilename) && summary.skipped ? '正文已收录，跳过重复文档' : '导入完成'} · {lastFilename}
                    </div>
                    <div style={{ fontSize: 12, color: 'var(--text-tertiary)' }}>
                      识别格式：{summary.detectedFormat}
                      {isTextDocument(lastFilename) && ' · 可在「项目接力 → 关联对话」中手动选择文档'}
                    </div>
                  </div>
                </div>
                <button type="button" className="btn btn-primary btn-sm" onClick={onGoToConversations}>
                  <span>{isTextDocument(lastFilename) ? '前往全部对话' : '查看导入对话'}</span>
                  <ArrowRight size={13} />
                </button>
              </div>

              <div className="grid-3">
                <div className="stat-tile">
                  <div className="stat-label">新增入库</div>
                  <div className="stat-value" style={{ color: 'var(--success)' }}>
                    {summary.imported}
                  </div>
                </div>
                <div className="stat-tile">
                  <div className="stat-label">增量更新</div>
                  <div className="stat-value" style={{ color: 'var(--accent-text)' }}>
                    {summary.updated}
                  </div>
                </div>
                <div className="stat-tile">
                  <div className="stat-label">跳过条数</div>
                  <div className="stat-value">{summary.skipped}</div>
                </div>
              </div>

              {summary.errors.length > 0 && (
                <div style={{ marginTop: 12, padding: 10, borderRadius: 8, background: 'var(--warning-soft)', fontSize: 12 }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontWeight: 600, marginBottom: 4 }}>
                    <AlertTriangle size={13} />
                    <span>部分条目存在警告 ({summary.errors.length})</span>
                  </div>
                  <div style={{ maxHeight: 180, overflowY: 'auto', overflowWrap: 'anywhere' }}>
                    {summary.errors.map((e, i) => (
                      <div key={i} style={{ color: 'var(--text-secondary)' }}>• {e}</div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="grid-2">
            {FORMAT_GUIDES.map((g) => (
              <div key={g.title} className="card-panel">
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 8, gap: 8 }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontWeight: 650, fontSize: 13.5 }}>
                    {g.platform === 'memodock' ? <FileArchive size={16} /> : <PlatformIcon platform={g.platform} size={16} />}
                    {g.title}
                  </span>
                  <span className="badge badge-neutral" style={{ fontFamily: 'var(--font-mono)' }}>
                    {g.ext}
                  </span>
                </div>
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.6 }}>
                  {g.step}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
};
