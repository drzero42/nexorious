import type { Platform } from '@/types/platform';

/** The platforms, split by whether IGDB lists them for a game. */
export interface IgdbPlatformSplit {
  /** Empty when IGDB lists none that Nexorious supports: show one full list. */
  listed: Platform[];
  others: Platform[];
}

/**
 * The one rule for which platforms IGDB lists for a game. It matches on IGDB's
 * platform IDs, as the names differ: IGDB's "Xbox Series X|S" is "Xbox Series
 * X/S" here. A platform is listed when IGDB lists any platform it covers.
 */
export function splitByIgdb(
  platforms: Platform[],
  igdbPlatformIds: number[] = [],
): IgdbPlatformSplit {
  const ids = new Set(igdbPlatformIds);
  const isListed = (p: Platform) => (p.igdb_platform_ids ?? []).some((id) => ids.has(id));
  return {
    listed: platforms.filter(isListed),
    others: platforms.filter((p) => !isListed(p)),
  };
}

/**
 * The IGDB platform IDs stored with a game, a JSON array in a string. Any
 * other value counts as none: an old row can hold a comma-separated list until
 * its next metadata refresh.
 */
export function storedIgdbPlatformIds(stored: string | null | undefined): number[] {
  if (!stored) return [];
  try {
    const ids: unknown = JSON.parse(stored);
    return Array.isArray(ids) ? ids : [];
  } catch {
    return [];
  }
}
