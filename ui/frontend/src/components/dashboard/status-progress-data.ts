import { PlayStatus } from '@/types';

export const statusIcons: Record<PlayStatus, string> = {
  [PlayStatus.NOT_STARTED]: '⏸️',
  [PlayStatus.IN_PROGRESS]: '🎮',
  [PlayStatus.COMPLETED]: '✅',
  [PlayStatus.MASTERED]: '🏆',
  [PlayStatus.DOMINATED]: '👑',
  [PlayStatus.SHELVED]: '📚',
  [PlayStatus.DROPPED]: '❌',
  [PlayStatus.REPLAY]: '🔄',
};

// Descriptions are the `games` catalog's dashboard.statusDescription.<status>.
