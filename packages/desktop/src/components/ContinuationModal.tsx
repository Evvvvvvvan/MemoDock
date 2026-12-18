import React, { useEffect, useMemo, useState } from 'react';
import { Check, Copy, ExternalLink, Sparkles, X } from 'lucide-react';
import { copyToClipboard, openSafeExternal } from '../api';
import { PLATFORM_MAP, type ConversationDetail } from '../types';
// Sync with backend continue-prompt endpoint for canonical output
import { formatContinuation } from '../../../core/src/continuation';
import { PlatformIcon } from './PlatformIcon';

interface ContinuationModalProps {
  conversation: ConversationDetail;
  onClose: () => void;
  onNotify: (msg: string, type?: 'info' | 'success' | 'error') => void;
}

type TurnMode = 6 | 12 | 24 | 'custom';

const TARGET_DESTINATIONS = [
  { name: 'ChatGPT', url: 'https://chatgpt.com', id: 'chatgpt' },
  { name: 'Claude', url: 'https://claude.ai/new', id: 'claude' },
  { name: 'Gemini', url: 'https://gemini.google.com/app', id: 'gemini' },
  { name: 'DeepSeek', url: 'https://chat.deepseek.com', id: 'deepseek' },
] as const;

export const ContinuationModal: React.FC<ContinuationModalProps> = ({
  conversation,
  onClose,
  onNotify,
}) => {
  const [turnMode, setTurnMode] = useState<TurnMode>(12);
  const [selectedMsgIds, setSelectedMsgIds] = useState<Set<string>>(
    () => new Set(conversation.messages.slice(-6).map((m) => m.id))
  );
  const [goal, setGoal] = useState('');
  const [hideSource, setHideSource] = useState(false);
  const [draft, setDraft] = useState<string | null>(null);
  const [showDraft, setShowDraft] = useState(false);
  const [copied, setCopied] = useState(false);

  const meta = PLATFORM_MAP[conversation.platform] || PLATFORM_MAP.custom;

  const customMessages = useMemo(
    () => conversation.messages.filter((m) => selectedMsgIds.has(m.id)),
    [conversation.messages, selectedMsgIds]
  );

  // Instant local preview for zero-latency responsiveness
  const context = useMemo(
    () => formatContinuation(hideSource ? { ...conversation, url: '' } : conversation, {
      maxMessages: turnMode === 'custom' ? undefined : turnMode,
      selection: turnMode === 'custom' ? customMessages : undefined,
      workspaceCwd: hideSource ? undefined : conversation.workspaceCwd,
      userGoal: goal,
    }),
    [conversation, turnMode, goal, customMessages, hideSource]
  );
  const preview = context.prompt;
  const promptText = showDraft && draft !== null ? draft : preview;

  useEffect(() => {
    setCopied(false);
    // keep local preview
    setShowDraft(false);
  }, [context]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.isComposing) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const toggleMsgId = (id: string) => {
    setSelectedMsgIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const selectAllCustom = () => {
    setSelectedMsgIds(new Set(conversation.messages.map((m) => m.id)));
  };

  const selectRecentSixCustom = () => {
    setSelectedMsgIds(new Set(conversation.messages.slice(-6).map((m) => m.id)));
  };

  const selectKeyTurnsCustom = () => {
    // All user prompts + final assistant message for crisp problem/conclusion transfer
    const picks = new Set<string>();
    for (const m of conversation.messages) {
      if (m.role === 'user') picks.add(m.id);
    }
    const lastAssistant = [...conversation.messages].reverse().find((m) => m.role === 'assistant');
    if (lastAssistant) picks.add(lastAssistant.id);
    setSelectedMsgIds(picks);
  };

  const clearCustom = () => {
    setSelectedMsgIds(new Set());
  };

  const emptyCustomSelection = turnMode === 'custom' && customMessages.length === 0;

  const handleCopy = async (destination?: (typeof TARGET_DESTINATIONS)[number]) => {
    if (emptyCustomSelection || !promptText.trim()) return;
    if (!await copyToClipboard(promptText)) {
      onNotify('复制失败，请在预览中手动复制', 'error');
      return;
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
    if (destination) {
      onNotify(`已复制上下文，请在${destination.name}中粘贴`, 'success');
      await openSafeExternal(destination.url);
    } else {
      onNotify('已复制续聊内容', 'success');
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-panel" role="dialog" aria-modal="true" aria-label="跨AI续聊" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h2 className="modal-title">
            <Sparkles size={16} style={{ color: 'var(--accent)' }} />
            <span>跨AI续聊</span>
          </h2>
          <button type="button" className="icon-btn" onClick={onClose} title="关闭">
            <X size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
            <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>
              带上哪些消息
            </div>
            <div className="tabs-bar">
              {([6, 12, 24] as const).map((count) => (
                <button
                  key={count}
                  type="button"
                  className={`tab-btn ${turnMode === count ? 'active' : ''}`}
                  onClick={() => setTurnMode(count)}
                >
                  最近{count}条
                </button>
              ))}
              <button
                type="button"
                className={`tab-btn ${turnMode === 'custom' ? 'active' : ''}`}
                onClick={() => setTurnMode('custom')}
              >
                手动选择
              </button>
            </div>
          </div>

          {turnMode === 'custom' && (
            <div className="turn-picker">
              <div className="turn-picker-toolbar">
                <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--text-secondary)' }}>
                  已选{customMessages.length}/{conversation.messages.length}条消息
                </span>
                <div style={{ display: 'flex', alignItems: 'center', gap: 4, flexWrap: 'wrap' }}>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={selectAllCustom}>
                    全选
                  </button>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={selectKeyTurnsCustom}>
                    全部提问+末轮回答
                  </button>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={selectRecentSixCustom}>
                    最近6条
                  </button>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={clearCustom}>
                    清空
                  </button>
                </div>
              </div>

              <div className="turn-picker-list">
                {conversation.messages.map((msg, idx) => {
                  const checked = selectedMsgIds.has(msg.id);
                  const roleLabel =
                    msg.role === 'user' ? '我' : msg.role === 'system' ? '系统' : meta.name;
                  const snippet = msg.content.replace(/\s+/g, ' ').trim().slice(0, 90);
                  return (
                    <label
                      key={msg.id}
                      className={`turn-picker-row ${checked ? 'checked' : ''}`}
                    >
                      <input
                        type="checkbox"
                        className="conv-checkbox"
                        style={{ marginTop: 0 }}
                        checked={checked}
                        onChange={() => toggleMsgId(msg.id)}
                      />
                      <span className="turn-picker-seq">#{idx + 1}</span>
                      <span
                        className={`turn-picker-role ${msg.role === 'user' ? 'user' : ''}`}
                      >
                        {roleLabel}
                      </span>
                      <span className="turn-picker-snippet" title={msg.content.slice(0, 300)}>
                        {snippet || '（空内容）'}
                      </span>
                      <span className="turn-picker-len">{msg.content.length}字</span>
                    </label>
                  );
                })}
              </div>
            </div>
          )}

          <div>
            <label
              htmlFor="continue-goal-input"
              style={{ display: 'block', fontSize: 12, color: 'var(--text-secondary)', marginBottom: 6 }}
            >
              接下来想做什么（可选）
            </label>
            <input
              id="continue-goal-input"
              type="text"
              className="field-input"
              placeholder="例如：请基于上述架构结论，帮我补全错误处理与单元测试…"
              value={goal}
              onChange={(e) => setGoal(e.target.value)}
            />
          </div>

          <div>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                marginBottom: 6,
                fontSize: 12,
                color: 'var(--text-secondary)',
              }}
            >
              <span>
                {showDraft ? '手动编辑的内容' : '预览并编辑续聊内容'}
                {draft !== null && (
                  <button
                    type="button"
                    className="btn btn-sm btn-ghost"
                    onClick={() => {
                      setShowDraft((v) => !v);
                      setCopied(false);
                    }}
                  >
                    {showDraft ? '查看自动预览' : '恢复手动编辑'}
                  </button>
                )}
              </span>
              <span style={{ color: 'var(--text-muted)', fontVariantNumeric: 'tabular-nums' }}>
                {!showDraft && `带入${context.included}条 · `}
                {!showDraft && context.omitted > 0 && `省略${context.omitted}条 · `}
                {!showDraft && context.truncated > 0 && `截断${context.truncated}条 · `}
                {promptText.length.toLocaleString()}字符
              </span>
            </div>
            {(conversation.workspaceCwd || conversation.url) && !showDraft && (
              <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, marginBottom: 8 }}>
                <input
                  type="checkbox"
                  checked={hideSource}
                  onChange={(e) => setHideSource(e.target.checked)}
                />
                隐藏页眉中的工作目录和原始链接
              </label>
            )}
            <textarea
              className="field-textarea"
              rows={turnMode === 'custom' ? 8 : 11}
              style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}
              value={promptText}
              aria-label="续聊内容"
              onChange={(e) => {
                setCopied(false);
                setShowDraft(e.target.value !== preview);
                setDraft(e.target.value === preview ? null : e.target.value);
              }}
            />
          </div>
        </div>

        <div className="modal-footer">
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
            <span style={{ fontSize: 11.5, color: 'var(--text-muted)', marginRight: 2 }}>复制并打开</span>
            {TARGET_DESTINATIONS.map((dest) => (
              <button
                key={dest.name}
                type="button"
                className="btn btn-sm"
                disabled={emptyCustomSelection || !promptText.trim()}
                onClick={() => void handleCopy(dest)}
              >
                <PlatformIcon platform={dest.id} size={14} />
                <span>{dest.name}</span>
                <ExternalLink size={11} style={{ color: 'var(--text-muted)' }} />
              </button>
            ))}
          </div>

          <button
            type="button"
            className="btn btn-primary"
            disabled={emptyCustomSelection || !promptText.trim()}
            onClick={() => void handleCopy()}
          >
            {copied ? <Check size={14} /> : <Copy size={14} />}
            <span>{copied ? '已复制' : '复制内容'}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
