import type { TFunction } from 'i18next';
import type { AchievementFacets, AchievementProgress, UserGame } from '@/types';
import type { SortOrder } from '@/lib/sort-options';

export type { AchievementFacets };

export type AchievementFacetKey = keyof AchievementFacets;

const ACHIEVEMENT_FACET_KEYS: AchievementFacetKey[] = [
  'has_achievements',
  'achievements_missing_min',
  'achievements_missing_max',
  'achievement_pct_min',
  'achievement_pct_max',
];

/** The shortcuts that fill the facets in. Labels are games:filters.achievements.preset.<id>. */
export const ACHIEVEMENT_PRESETS = [
  { id: 'complete', facets: { achievements_missing_max: 0 } },
  { id: 'almostThere', facets: { achievements_missing_min: 1, achievements_missing_max: 5 } },
  { id: 'barelyStarted', facets: { achievement_pct_max: 10 } },
] as const satisfies readonly { id: string; facets: AchievementFacets }[];

export type AchievementPreset = (typeof ACHIEVEMENT_PRESETS)[number];

export function achievementFacetsActive(f: AchievementFacets): boolean {
  return ACHIEVEMENT_FACET_KEYS.some((k) => f[k] != null);
}

/** Only the achievement facets of f, unset ones left out. */
export function pickAchievementFacets(f: AchievementFacets): AchievementFacets {
  const out: AchievementFacets = {};
  if (f.has_achievements) out.has_achievements = true;
  if (f.achievements_missing_min != null) out.achievements_missing_min = f.achievements_missing_min;
  if (f.achievements_missing_max != null) out.achievements_missing_max = f.achievements_missing_max;
  if (f.achievement_pct_min != null) out.achievement_pct_min = f.achievement_pct_min;
  if (f.achievement_pct_max != null) out.achievement_pct_max = f.achievement_pct_max;
  return out;
}

/** f without its achievement facets. */
export function withoutAchievementFacets<T extends AchievementFacets>(f: T): T {
  const out = { ...f };
  for (const k of ACHIEVEMENT_FACET_KEYS) delete out[k];
  return out;
}

/** The preset f is exactly, if any. */
export function matchingPreset(f: AchievementFacets): AchievementPreset | undefined {
  const picked = pickAchievementFacets(f);
  return ACHIEVEMENT_PRESETS.find((p) => {
    const keys = ACHIEVEMENT_FACET_KEYS.filter((k) => picked[k] != null);
    const presetFacets: AchievementFacets = p.facets;
    return (
      keys.length === Object.keys(presetFacets).length &&
      keys.every((k) => picked[k] === presetFacets[k])
    );
  });
}

/**
 * The first facet the server would refuse (a negative or fractional missing
 * count, a percentage outside 0-100, a min above its max), or null. The
 * server checks again; this only lets the page say so before asking.
 */
export function invalidAchievementFacet(f: AchievementFacets): AchievementFacetKey | null {
  const count = (n?: number) => n == null || (Number.isInteger(n) && n >= 0);
  const pct = (n?: number) => n == null || (n >= 0 && n <= 100);
  if (!count(f.achievements_missing_min)) return 'achievements_missing_min';
  if (!count(f.achievements_missing_max)) return 'achievements_missing_max';
  if (
    f.achievements_missing_min != null &&
    f.achievements_missing_max != null &&
    f.achievements_missing_min > f.achievements_missing_max
  )
    return 'achievements_missing_min';
  if (!pct(f.achievement_pct_min)) return 'achievement_pct_min';
  if (!pct(f.achievement_pct_max)) return 'achievement_pct_max';
  if (
    f.achievement_pct_min != null &&
    f.achievement_pct_max != null &&
    f.achievement_pct_min > f.achievement_pct_max
  )
    return 'achievement_pct_min';
  return null;
}

/** Achievement progress as the card and the list show it: unlocked/total. */
export function formatAchievementProgress(p: AchievementProgress): string {
  return `${p.unlocked}/${p.total}`;
}

/**
 * The whole percentage unlocked, rounded down: 199 of 200 is 99, and 100 means
 * every achievement.
 */
export function achievementPercent(p: AchievementProgress): number {
  return Math.floor((p.unlocked * 100) / p.total);
}

export type AchievementSortField = 'achievement_pct' | 'achievements_missing';

function sortValue(p: AchievementProgress, field: AchievementSortField): number {
  return field === 'achievement_pct' ? p.unlocked / p.total : p.total - p.unlocked;
}

/**
 * games sorted by their Achievement progress as the library sorts them:
 * games without it last in either order.
 */
export function sortByAchievements(
  games: UserGame[],
  field: AchievementSortField,
  order: SortOrder,
): UserGame[] {
  return [...games].sort((a, b) => {
    const pa = a.achievement_progress;
    const pb = b.achievement_progress;
    if (!pa || !pb) return (pa ? 0 : 1) - (pb ? 0 : 1);
    const c = sortValue(pa, field) - sortValue(pb, field);
    return order === 'asc' ? c : -c;
  });
}

/**
 * The achievement filter in a few words, for its chip and the tab title: the
 * preset it is, else its ranges, else "Games with achievements"; null when it
 * sets nothing.
 */
export function achievementFilterLabel(
  t: TFunction<'games'> | TFunction<['games', 'common']>,
  f: AchievementFacets,
): string | null {
  const g = t as TFunction<'games'>;
  const preset = matchingPreset(f);
  const range = (min: number | undefined, max: number | undefined, kind: 'Missing' | 'Pct') => {
    if (min != null && max != null) return g(`filters.achievements.range${kind}`, { min, max });
    if (min != null) return g(`filters.achievements.range${kind}Min`, { min });
    if (max != null) return g(`filters.achievements.range${kind}Max`, { max });
    return null;
  };
  const parts = preset
    ? [g(`filters.achievements.preset.${preset.id}`)]
    : [
        range(f.achievements_missing_min, f.achievements_missing_max, 'Missing'),
        range(f.achievement_pct_min, f.achievement_pct_max, 'Pct'),
      ].filter((p): p is string => p != null);
  if (parts.length > 0) return g('filters.achievements.chip', { range: parts.join(', ') });
  return f.has_achievements ? g('filters.achievements.chipHasData') : null;
}

// Each facet's key in the library page's URL.
const SEARCH_KEYS: Record<AchievementFacetKey, string> = {
  has_achievements: 'hasAchievements',
  achievements_missing_min: 'achievementsMissingMin',
  achievements_missing_max: 'achievementsMissingMax',
  achievement_pct_min: 'achievementPctMin',
  achievement_pct_max: 'achievementPctMax',
};

/** The facets as library URL params; an unset one is undefined, so it is removed. */
export function achievementFacetsToSearch(
  f: AchievementFacets | undefined,
): Record<string, string | undefined> {
  return Object.fromEntries(
    ACHIEVEMENT_FACET_KEYS.map((k) => [SEARCH_KEYS[k], f?.[k] == null ? undefined : String(f[k])]),
  );
}

/** The facets read from the library URL, or undefined when none is set. */
export function achievementFacetsFromSearch(
  get: (key: string) => string | undefined,
): AchievementFacets | undefined {
  const f: AchievementFacets = {};
  if (get(SEARCH_KEYS.has_achievements) === 'true') f.has_achievements = true;
  for (const k of ACHIEVEMENT_FACET_KEYS) {
    if (k === 'has_achievements') continue;
    const raw = get(SEARCH_KEYS[k]);
    if (raw != null && raw !== '' && !Number.isNaN(Number(raw))) f[k] = Number(raw);
  }
  return achievementFacetsActive(f) ? f : undefined;
}
