import { OwnershipStatus, PlayStatus } from '@/types';

// Every play status and ownership status, in display order. Labels are the
// `common` catalog's playStatus.<value> / ownershipStatus.<value>, resolved
// when shown.
export const PLAY_STATUSES = Object.values(PlayStatus);
export const OWNERSHIP_STATUSES = Object.values(OwnershipStatus);

// Canonical badge background colour per play status. Single source of truth for
// the game list, the game card, and the dashboard status breakdown.
export const statusColors: Record<PlayStatus, string> = {
  [PlayStatus.NOT_STARTED]: 'bg-gray-500',
  [PlayStatus.IN_PROGRESS]: 'bg-blue-500',
  [PlayStatus.COMPLETED]: 'bg-green-500',
  [PlayStatus.MASTERED]: 'bg-purple-500',
  [PlayStatus.DOMINATED]: 'bg-yellow-500',
  [PlayStatus.SHELVED]: 'bg-orange-500',
  [PlayStatus.DROPPED]: 'bg-red-500',
  [PlayStatus.REPLAY]: 'bg-cyan-500',
};
