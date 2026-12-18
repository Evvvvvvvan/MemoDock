import type { DatabaseSync } from 'node:sqlite';
import type { PlatformId } from './types.js';

export interface RelayStats {
  sources: { platform: PlatformId; conversations: number }[];
  days: { day: string; messages: number }[];
}

// 会话集合由接力面板按项目目录和手动关联确定，不受当前搜索和原文分页影响。
export function getRelayStats(db: DatabaseSync, ids: string[]): RelayStats {
  const scope = JSON.stringify(ids);
  const sources = db.prepare(`
    SELECT platform, COUNT(*) conversations FROM conversations
    WHERE id IN (SELECT value FROM json_each(?))
    GROUP BY platform ORDER BY conversations DESC, platform
  `).all(scope) as RelayStats['sources'];

  // 按本机自然日分组，补齐没有记录的日期。时间偏移由 SQLite 根据每条消息的时间换算。
  const days = db.prepare(`
    WITH RECURSIVE calendar(day) AS (
      SELECT date('now', 'localtime', '-6 days')
      UNION ALL SELECT date(day, '+1 day') FROM calendar WHERE day < date('now', 'localtime')
    ), activity AS (
      SELECT date(created_at, 'localtime') day, COUNT(*) messages FROM messages
      WHERE conversation_id IN (SELECT value FROM json_each(?))
        AND role IN ('user', 'assistant') AND created_at >= date('now', '-8 days')
      GROUP BY day
    )
    SELECT calendar.day, COALESCE(activity.messages, 0) messages
    FROM calendar LEFT JOIN activity USING(day) ORDER BY calendar.day
  `).all(scope) as RelayStats['days'];
  return { sources, days };
}
