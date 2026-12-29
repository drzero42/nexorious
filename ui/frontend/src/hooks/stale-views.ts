/**
 * The one place that decides which cached views a change makes stale (#1679).
 *
 * A mutation hook or a Job-ended effect names the event it saw; this module
 * maps the event to the query keys. Breadth is cheap: invalidating refetches
 * only the queries on screen, the rest refetch when next shown.
 *
 * - Library changed: a Game or a Copy was added, changed or removed.
 * - Decision changed: a Match, Skip or Unskip of an External game. A Match
 *   and an Unskip write the Library in the request (ADR 0002), so they are also
 *   Library changed.
 * - Job ended: an ended Import, Sync or metadata refresh is also Library
 *   changed; an ended Sync also changes the External games; an ended Price check
 *   or Track all is Prices changed.
 * - Prices changed: those of the tracked games, on their pages and the Wishlist.
 */
import type { QueryClient, QueryKey } from '@tanstack/react-query';
import { JobType } from '@/types';
import { gameKeys } from './use-games';
import { platformKeys } from './use-platforms';
import { poolKeys } from './use-pools';
import { tagKeys } from './use-tags';
import { smellKeys } from './use-library-health';
import { syncKeys } from './use-sync';
import { jobsKeys } from './use-jobs';
import { priceTrackingKeys } from './use-price-tracking';

// What a change to the Library makes stale: game lists, details, stats, active
// games and filter options (all under gameKeys.all), IGDB results, which mark
// the games the user has, pools (lists, details, suggestions, memberships), tag
// lists, Library health, the platforms, as one with a Copy on it is on and
// locked, whether any game's prices are tracked, which ends when it leaves the
// Wishlist, and the items of a Job, which link to the library entries they wrote.
function libraryViews(): QueryKey[] {
  return [
    gameKeys.all,
    gameKeys.igdb,
    poolKeys.all,
    tagKeys.lists(),
    smellKeys.all,
    platformKeys.all,
    priceTrackingKeys.overview(),
    jobsKeys.details(),
  ];
}

// The sync queries and the review badge.
function decisionViews(): QueryKey[] {
  return [syncKeys.all, jobsKeys.pendingReviewCount()];
}

function invalidate(queryClient: QueryClient, keys: QueryKey[]) {
  for (const queryKey of keys) {
    void queryClient.invalidateQueries({ queryKey });
  }
}

/** A Game or a Copy was added, changed or removed. */
export function markLibraryChanged(queryClient: QueryClient) {
  invalidate(queryClient, libraryViews());
}

export type DecisionChange = 'match' | 'skip' | 'unskip';

/** A Match, Skip or Unskip of an External game. */
export function markDecisionChanged(queryClient: QueryClient, decision: DecisionChange) {
  invalidate(queryClient, decisionViews());
  if (decision !== 'skip') {
    markLibraryChanged(queryClient);
  }
}

/** The tracked prices changed. */
export function markPricesChanged(queryClient: QueryClient) {
  invalidate(queryClient, [priceTrackingKeys.games(), gameKeys.lists()]);
}

/** One game's tracked prices changed, and its own page has them already: the
 * Wishlist shows its best one. */
export function markGamePricesChanged(queryClient: QueryClient) {
  invalidate(queryClient, [gameKeys.lists()]);
}

/** Track all has started tracking games: also whether any is tracked, and any
 * left to track, changed. */
export function markGamesTracked(queryClient: QueryClient) {
  markPricesChanged(queryClient);
  invalidate(queryClient, [priceTrackingKeys.overview()]);
}

// The Job kinds whose work writes the Library.
const libraryWritingKinds: ReadonlySet<JobType> = new Set([
  JobType.IMPORT,
  JobType.SYNC,
  JobType.METADATA_REFRESH,
]);

/** A Job of the kind has Ended. */
export function markJobEnded(queryClient: QueryClient, kind: JobType) {
  invalidate(queryClient, [jobsKeys.all]);
  if (kind === JobType.SYNC) {
    // The review badge is a job query, already stale above.
    invalidate(queryClient, [syncKeys.all]);
  }
  if (kind === JobType.PRICE_CHECK) {
    markPricesChanged(queryClient);
  }
  if (kind === JobType.TRACK_ALL_PRICES) {
    markGamesTracked(queryClient);
  }
  if (libraryWritingKinds.has(kind)) {
    markLibraryChanged(queryClient);
  }
}

/**
 * The Library was cleared: drops the cached data of everything Library changed
 * lists, the job queries, the sync queries and the review badge (Clear Library
 * deletes the user's Jobs too), so no page shows the old Library. Reset rather
 * than removed, so a mounted query (the layout's Job watch, the badges) starts
 * over in the cache instead of polling a query the cache no longer holds.
 */
export function clearLibraryViews(queryClient: QueryClient) {
  for (const queryKey of [...libraryViews(), jobsKeys.all, ...decisionViews()]) {
    void queryClient.resetQueries({ queryKey });
  }
}
