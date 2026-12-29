import { describe, it, expect, beforeEach } from 'vitest';
import { QueryClient, type QueryKey } from '@tanstack/react-query';
import { JobItemStatus, JobType } from '@/types';
import { gameKeys } from './use-games';
import { platformKeys } from './use-platforms';
import { poolKeys } from './use-pools';
import { tagKeys } from './use-tags';
import { smellKeys } from './use-library-health';
import { syncKeys } from './use-sync';
import { jobsKeys } from './use-jobs';
import {
  clearLibraryViews,
  markDecisionChanged,
  markJobEnded,
  markLibraryChanged,
} from './stale-views';
import { priceTrackingKeys } from './use-price-tracking';
import { SyncStorefront } from '@/types';

// One cached view of each kind the events name, plus views no event names.
const views = {
  gameList: gameKeys.list({ page: 1 }),
  gameDetail: gameKeys.detail('ug-1'),
  stats: gameKeys.stats(),
  active: gameKeys.active(),
  filterOptions: gameKeys.filterOptions(),
  poolList: poolKeys.lists(),
  poolDetail: poolKeys.detail('p-1'),
  poolSuggestions: poolKeys.suggestions('p-1'),
  poolMemberships: poolKeys.memberships('ug-1'),
  tagList: tagKeys.lists(),
  smells: smellKeys.summary(),
  platforms: platformKeys.lists(),
  externalGames: syncKeys.externalGames(SyncStorefront.STEAM),
  reviewBadge: jobsKeys.pendingReviewCount(),
  jobDetail: jobsKeys.detail('job-1'),
  jobItems: jobsKeys.items('job-1', JobItemStatus.COMPLETED, 1),
  typeStatus: jobsKeys.typeStatus(JobType.IMPORT),
  igdbSearch: gameKeys.igdbSearch('zelda'),
  // As useSearchIGDB caches a search: with its External game and Games · DLC · All choice.
  igdbFilteredSearch: [...gameKeys.igdbSearch('zelda'), 'eg-1', 'dlc'],
  igdbById: gameKeys.igdbById(1022),
  igdbDlc: gameKeys.igdbDlc(1022),
  priceOverview: priceTrackingKeys.overview(),
  gamePrices: priceTrackingKeys.game('ug-1'),
  version: ['version'],
} satisfies Record<string, QueryKey>;
type View = keyof typeof views;

const library: View[] = [
  'gameList',
  'gameDetail',
  'stats',
  'active',
  'filterOptions',
  'poolList',
  'poolDetail',
  'poolSuggestions',
  'poolMemberships',
  'tagList',
  'smells',
  'platforms',
  'igdbSearch',
  'igdbFilteredSearch',
  'igdbById',
  'igdbDlc',
  'priceOverview',
  'jobDetail',
  'jobItems',
];
const decision: View[] = ['externalGames', 'reviewBadge'];
const jobs: View[] = ['reviewBadge', 'jobDetail', 'jobItems', 'typeStatus'];

let qc: QueryClient;

beforeEach(() => {
  qc = new QueryClient();
  for (const key of Object.values(views)) qc.setQueryData(key, { cached: true });
});

function stale(): View[] {
  return (Object.keys(views) as View[]).filter((v) => qc.getQueryState(views[v])?.isInvalidated);
}

function sorted(list: View[]): View[] {
  return [...new Set(list)].sort();
}

describe('stale-views', () => {
  it('Library changed makes the Library views stale', () => {
    markLibraryChanged(qc);
    expect(sorted(stale())).toEqual(sorted(library));
  });

  it('a Skip makes only the sync queries and the review badge stale', () => {
    markDecisionChanged(qc, 'skip');
    expect(sorted(stale())).toEqual(sorted(decision));
  });

  it.each(['match', 'unskip'] as const)('a %s is also Library changed', (d) => {
    markDecisionChanged(qc, d);
    expect(sorted(stale())).toEqual(sorted([...decision, ...library]));
  });

  it('an ended Export makes only the job queries stale', () => {
    markJobEnded(qc, JobType.EXPORT);
    expect(sorted(stale())).toEqual(sorted(jobs));
  });

  it.each([JobType.IMPORT, JobType.METADATA_REFRESH])(
    'an ended %s is also Library changed',
    (k) => {
      markJobEnded(qc, k);
      expect(sorted(stale())).toEqual(sorted([...jobs, ...library]));
    },
  );

  it('an ended Price check makes the prices stale, on the Wishlist too', () => {
    markJobEnded(qc, JobType.PRICE_CHECK);
    expect(sorted(stale())).toEqual(sorted([...jobs, 'gameList', 'gamePrices']));
  });

  it('an ended Track all also makes stale whether a game is left to track', () => {
    markJobEnded(qc, JobType.TRACK_ALL_PRICES);
    expect(sorted(stale())).toEqual(sorted([...jobs, 'gameList', 'gamePrices', 'priceOverview']));
  });

  it('an ended Sync also makes the sync queries stale', () => {
    markJobEnded(qc, JobType.SYNC);
    expect(sorted(stale())).toEqual(sorted([...jobs, ...decision, ...library]));
  });

  it('Clear Library drops the Library, job and sync views', () => {
    clearLibraryViews(qc);
    const dropped = (Object.keys(views) as View[]).filter(
      (v) => qc.getQueryData(views[v]) === undefined,
    );
    expect(sorted(dropped)).toEqual(sorted([...library, ...jobs, ...decision]));
  });
});
