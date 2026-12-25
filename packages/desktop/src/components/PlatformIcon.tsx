import React from 'react';
import { FileText } from 'lucide-react';
import { platformIcons } from '../../../shared/platform-icons';
import { PLATFORM_MAP, type ConversationSummary } from '../types';

export function conversationBrand({ platform, importOrigin, externalId }: ConversationSummary) {
  if (platform === 'custom' && importOrigin === 'alma' && externalId?.startsWith('alma:') && externalId !== 'alma:') {
    return { id: 'alma', name: 'Alma' } as const;
  }
  return PLATFORM_MAP[platform] || PLATFORM_MAP.custom;
}

export const PlatformIcon: React.FC<{ platform: keyof typeof platformIcons; size?: number }> = ({ platform, size = 18 }) => {
  const src = platformIcons[platform];
  if (!src) return <FileText size={size} aria-hidden="true" />;

  return (
    <img
      className="platform-icon"
      data-platform={platform}
      src={src}
      width={size}
      height={size}
      alt=""
      draggable={false}
    />
  );
};
