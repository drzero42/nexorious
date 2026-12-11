import { OwnershipStatus, PlayStatus } from '@/types';

// Every play status and ownership status, in display order. Labels are the
// `common` catalog's playStatus.<value> / ownershipStatus.<value>, resolved
// when shown.
export const PLAY_STATUSES = Object.values(PlayStatus);
export const OWNERSHIP_STATUSES = Object.values(OwnershipStatus);

// Canonical colour token per play status. Single source of truth for the game
// card, the game list, the detail page and the dashboard. The token names a CSS
// custom property in globals.css (`--status-<value>`); the icons live with
// StatusLabel (components/games/status-label.tsx).
export const statusTokens: Record<PlayStatus, string> = {
  [PlayStatus.NOT_STARTED]: 'status-not-started',
  [PlayStatus.IN_PROGRESS]: 'status-in-progress',
  [PlayStatus.COMPLETED]: 'status-completed',
  [PlayStatus.MASTERED]: 'status-mastered',
  [PlayStatus.DOMINATED]: 'status-dominated',
  [PlayStatus.SHELVED]: 'status-shelved',
  [PlayStatus.DROPPED]: 'status-dropped',
  [PlayStatus.REPLAY]: 'status-replay',
};

/** The CSS colour value of a play status, e.g. `var(--status-completed)`. */
export function statusColor(status: PlayStatus): string {
  return `var(--${statusTokens[status]})`;
}
