import React from 'react';
import { FileText } from 'lucide-react';
import { platformIcons } from '../../../shared/platform-icons';
import type { PlatformId } from '../types';

export const PlatformIcon: React.FC<{ platform: PlatformId; size?: number }> = ({ platform, size = 18 }) => {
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
