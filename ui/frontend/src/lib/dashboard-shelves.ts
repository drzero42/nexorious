import type { GetUserGamesParams } from '@/api/games';
import type { AchievementFacets } from '@/types';
import type { DashboardShelfId } from '@/types/settings';
import { ACHIEVEMENT_PRESETS, achievementFacetsToSearch } from './achievements';
import { LIBRARY_DEFAULT_STATUSES } from './play-status';
import type { SortField } from './sort-options';

const SHELF_SIZE = 20;

interface ShelfGames {
  achievements?: AchievementFacets;
  isLoved?: true;
  /** Always descending. */
  sortBy: SortField;
}

function presetFacets(id: (typeof ACHIEVEMENT_PRESETS)[number]['id']): AchievementFacets {
  return ACHIEVEMENT_PRESETS.find((p) => p.id === id)!.facets;
}

const SHELF_GAMES: Record<DashboardShelfId, ShelfGames> = {
  almost_there: { achievements: presetFacets('almostThere'), sortBy: 'achievement_pct' },
  achievements_complete: { achievements: presetFacets('complete'), sortBy: 'hours_played' },
  loved: { isLoved: true, sortBy: 'hours_played' },
};

/** Every shelf the user can hide, in the order the dashboard shows them. */
export const DASHBOARD_SHELVES = Object.keys(SHELF_GAMES) as DashboardShelfId[];

/** The shelf's games, listed as the Library lists them with shelfLibrarySearch. */
export function shelfQuery(shelf: DashboardShelfId): GetUserGamesParams {
  return {
    ...SHELF_GAMES[shelf],
    sortOrder: 'desc',
    status: LIBRARY_DEFAULT_STATUSES,
    kind: 'game',
    perPage: SHELF_SIZE,
  };
}

/** The Library URL params that list all of the shelf's games in its order. */
export function shelfLibrarySearch(shelf: DashboardShelfId): Record<string, string | undefined> {
  const { achievements, isLoved, sortBy } = SHELF_GAMES[shelf];
  return {
    ...achievementFacetsToSearch(achievements),
    loved: isLoved ? 'true' : undefined,
    sort: sortBy,
    order: 'desc',
  };
}
