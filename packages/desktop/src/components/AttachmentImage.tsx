import React, { useEffect, useState } from 'react';
import { ExternalLink, ImageOff } from 'lucide-react';
import {
  fetchAttachmentBlobUrl,
  getApiAuthToken,
  getAttachmentUrl,
  openSafeExternal,
} from '../api';
import type { AttachmentRecord } from '../types';

interface AttachmentImageProps {
  attachment: AttachmentRecord;
  className?: string;
  variant?: 'thumb' | 'lightbox';
  onClick?: (e: React.MouseEvent) => void;
}

export const AttachmentImage: React.FC<AttachmentImageProps> = ({
  attachment,
  className,
  variant = 'thumb',
  onClick,
}) => {
  const hasSafeRemote = /^https?:\/\//i.test(attachment.sourceUrl || '');
  const hasToken = Boolean(getApiAuthToken());
  const [stage, setStage] = useState<'local' | 'failed'>('local');
  const [blobSrc, setBlobSrc] = useState<string | null>(null);

  useEffect(() => {
    setStage('local');
    setBlobSrc(null);

    if (!hasToken) {
      return undefined;
    }

    const controller = new AbortController();
    let createdUrl: string | null = null;

    void fetchAttachmentBlobUrl(attachment.id, controller.signal)
      .then((objUrl) => {
        if (controller.signal.aborted) {
          URL.revokeObjectURL(objUrl);
          return;
        }
        createdUrl = objUrl;
        setBlobSrc(objUrl);
      })
      .catch(() => {
        if (controller.signal.aborted) return;
        setStage('failed');
      });

    return () => {
      controller.abort();
      if (createdUrl) {
        URL.revokeObjectURL(createdUrl);
      }
    };
  }, [attachment.id, attachment.sourceUrl, hasToken]);

  const handleError = () => {
    setStage('failed');
  };

  if (stage === 'failed') {
    if (variant === 'lightbox') {
      return (
        <div
          className="att-fallback-lightbox"
          onClick={(e) => {
            e.stopPropagation();
            onClick?.(e);
          }}
        >
          <ImageOff size={36} style={{ opacity: 0.7 }} />
          <div style={{ fontSize: 14, fontWeight: 600 }}>
            {hasSafeRemote ? '本地图片副本缺失，可通过外链查看原图' : '本地图片文件缺失或暂无法加载'}
          </div>
          <div style={{ fontSize: 12, opacity: 0.75 }}>{attachment.filename}</div>
          {hasSafeRemote && (
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={(e) => {
                e.stopPropagation();
                void openSafeExternal(attachment.sourceUrl);
              }}
            >
              <ExternalLink size={12} />
              <span>外链打开原图</span>
            </button>
          )}
        </div>
      );
    }

    return (
      <div className="att-fallback-thumb">
        <ImageOff size={20} style={{ opacity: 0.65 }} />
        <span className="att-fallback-label">
          {hasSafeRemote ? '本地副本缺失' : '图片暂不可用'}
        </span>
        {hasSafeRemote && (
          <button
            type="button"
            className="att-fallback-link"
            title="在浏览器中打开原图链接"
            onClick={(e) => {
              e.stopPropagation();
              void openSafeExternal(attachment.sourceUrl);
            }}
          >
            <ExternalLink size={11} />
            <span>外链打开原图</span>
          </button>
        )}
      </div>
    );
  }

  const src = hasToken ? blobSrc : getAttachmentUrl(attachment.id);

  if (!src) {
    return (
      <div className={variant === 'lightbox' ? 'att-img-stage-lightbox' : 'att-img-stage-thumb'} />
    );
  }

  return (
    <div
      className={variant === 'lightbox' ? 'att-img-stage-lightbox' : 'att-img-stage-thumb'}
      onClick={onClick}
    >
      <img
        src={src}
        alt={attachment.filename}
        className={className}
        loading={variant === 'thumb' ? 'lazy' : undefined}
        referrerPolicy="no-referrer"
        onError={handleError}
      />
    </div>
  );
};
