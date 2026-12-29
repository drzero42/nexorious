import type { TFunction } from 'i18next';
import { OWNERSHIP_STATUSES, PLAY_STATUSES } from '@/lib/play-status';
import { SORT_FIELDS, type SortField, type SortOrder } from '@/lib/sort-options';
import { achievementFilterLabel, type AchievementFacets } from '@/lib/achievements';
import type { LibraryKind } from '@/types';

/** Translates the title's text: `games` keys, plus status and sort labels from `common`. */
export type LibraryTitleT = TFunction<['games', 'common']>;

/**
 * The label for a value read from the URL: from the catalog when it is one of
 * `values`, otherwise humanised (an unknown value still reads sensibly).
 */
function catalogLabelOrHumanized<V extends string>(
  values: readonly V[],
  value: string,
  label: (known: V) => string,
): string {
  return (values as readonly string[]).includes(value) ? label(value as V) : humanize(value);
}

/** Default library sort — kept out of the title so an unfiltered view stays "Library". */
const DEFAULT_SORT_BY: SortField = 'title';
const DEFAULT_SORT_ORDER: SortOrder = 'asc';

/** Cap the number of filter labels shown so the title stays readable. */
const MAX_LABELS = 4;

/** Fields read from the library route's filter state. */
export interface LibraryTitleFilters {
  achievements?: AchievementFacets;
  status?: string[];
  ownershipStatus?: string;
  isLoved?: boolean;
  kind?: LibraryKind;
  onePerGame?: boolean;
  platforms?: string[];
  storefronts?: string[];
  genres?: string[];
  gameModes?: string[];
  themes?: string[];
  playerPerspectives?: string[];
  tags?: string[];
}

export interface LibraryTitleLookups {
  /** platform `name` → display name */
  platformLabels?: Record<string, string>;
  /** storefront `name` → display name */
  storefrontLabels?: Record<string, string>;
}

function humanize(value: string): string {
  return value
    .split('-')
    .map((part) => (part ? part.charAt(0).toUpperCase() + part.slice(1) : part))
    .join(' ');
}

/**
 * Build the browser-tab title for the library view, summarising the active
 * filters and (non-default) sort. Reflecting the filter/sort state in the title
 * is both informative and the mechanism that keeps Firefox Android showing a
 * title (see `nextTitleWrite` in `document-title.tsx`).
 *
 * Examples:
 *   - no filters, default sort  → "Library | Nexorious"
 *   - filters, default sort     → "Not Started, PC — Library | Nexorious"
 *   - filters + sort            → "Not Started · by IGDB Rating — Library | Nexorious"
 */
export function buildLibraryTitle(
  t: LibraryTitleT,
  filters: LibraryTitleFilters,
  sortBy: SortField,
  sortOrder: SortOrder,
  lookups: LibraryTitleLookups = {},
): string {
  const labels: string[] = [];

  for (const s of filters.status ?? []) {
    labels.push(
      catalogLabelOrHumanized(PLAY_STATUSES, s, (v) => t(`playStatus.${v}`, { ns: 'common' })),
    );
  }
  if (filters.ownershipStatus) {
    labels.push(
      catalogLabelOrHumanized(OWNERSHIP_STATUSES, filters.ownershipStatus, (v) =>
        t(`ownershipStatus.${v}`, { ns: 'common' }),
      ),
    );
  }
  if (filters.isLoved === true) labels.push(t('library.title.loved'));
  else if (filters.isLoved === false) labels.push(t('library.title.notLoved'));
  if (filters.kind === 'dlc') labels.push(t('library.title.dlcOnly'));
  else if (filters.kind === 'all') labels.push(t('library.title.gamesAndDlc'));
  if (filters.onePerGame) labels.push(t('library.title.onePerGame'));
  for (const p of filters.platforms ?? []) labels.push(lookups.platformLabels?.[p] ?? humanize(p));
  for (const sf of filters.storefronts ?? [])
    labels.push(lookups.storefrontLabels?.[sf] ?? humanize(sf));
  for (const g of filters.genres ?? []) labels.push(g);
  for (const gm of filters.gameModes ?? []) labels.push(gm);
  for (const theme of filters.themes ?? []) labels.push(theme);
  for (const pp of filters.playerPerspectives ?? []) labels.push(pp);
  for (const tag of filters.tags ?? []) labels.push(tag);
  const achievements = achievementFilterLabel(t, filters.achievements ?? {});
  if (achievements) labels.push(achievements);

  let filterSummary = '';
  if (labels.length > 0) {
    const shown = labels.slice(0, MAX_LABELS);
    const extra = labels.length - shown.length;
    filterSummary = shown.join(', ');
    if (extra > 0) {
      filterSummary = t('library.title.more', { list: filterSummary, count: extra });
    }
  }

  const sortIsDefault = sortBy === DEFAULT_SORT_BY && sortOrder === DEFAULT_SORT_ORDER;
  const sortLabel = SORT_FIELDS.includes(sortBy) ? t(`sort.${sortBy}`, { ns: 'common' }) : sortBy;
  const sortSummary = sortIsDefault ? '' : t('library.title.sortedBy', { field: sortLabel });

  const lead = [filterSummary, sortSummary].filter(Boolean).join(' · ');
  return lead ? t('library.title.withLead', { lead }) : t('library.pageTitle');
}
