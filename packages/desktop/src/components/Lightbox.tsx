import React, { useEffect } from 'react';
import { ArrowUpRight, ExternalLink, X } from 'lucide-react';
import { openSafeExternal } from '../api';
import type { AttachmentRecord } from '../types';
import { formatBytes } from '../utils/format';
import { AttachmentImage } from './AttachmentImage';

interface LightboxProps {
  item: {
    attachment: AttachmentRecord;
    conversationTitle: string;
    conversationId: string;
  } | null;
  onClose: () => void;
  onJumpToConversation?: (conversationId: string) => void;
}

export const Lightbox: React.FC<LightboxProps> = ({ item, onClose, onJumpToConversation }) => {
  useEffect(() => {
    if (!item) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [item, onClose]);

  if (!item) return null;

  return (
    <div className="lightbox-backdrop" onClick={onClose}>
      <button
        type="button"
        className="icon-btn"
        style={{
          position: 'fixed',
          top: 20,
          right: 22,
          color: '#ffffff',
          background: 'rgba(255,255,255,0.12)',
        }}
        title="关闭预览"
        onClick={onClose}
      >
        <X size={18} />
      </button>

      <AttachmentImage
        attachment={item.attachment}
        className="lightbox-img"
        variant="lightbox"
        onClick={(e) => e.stopPropagation()}
      />

      <div className="lightbox-bar" onClick={(e) => e.stopPropagation()}>
        <span>{item.attachment.filename}</span>
        <span style={{ opacity: 0.6 }}>·</span>
        <span style={{ opacity: 0.75 }}>{formatBytes(item.attachment.sizeBytes)}</span>
        {/^https?:\/\//i.test(item.attachment.sourceUrl || '') && (
          <button
            type="button"
            className="btn btn-sm"
            style={{ background: 'rgba(255,255,255,0.12)', borderColor: 'rgba(255,255,255,0.2)', color: '#fff' }}
            onClick={() => void openSafeExternal(item.attachment.sourceUrl)}
          >
            <ExternalLink size={12} />
            <span>原图外链</span>
          </button>
        )}
        {onJumpToConversation && (
          <button
            type="button"
            className="btn btn-sm"
            style={{ background: 'rgba(255,255,255,0.14)', borderColor: 'rgba(255,255,255,0.2)', color: '#fff' }}
            onClick={() => {
              onJumpToConversation(item.conversationId);
              onClose();
            }}
          >
            <span>查看所属对话</span>
            <ArrowUpRight size={13} />
          </button>
        )}
      </div>
    </div>
  );
};
