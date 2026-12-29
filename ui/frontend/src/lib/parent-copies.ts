import type { PlatformSelection } from '@/components/ui/platform-selector';
import type { Platform } from '@/types/platform';

interface Copy {
  platform?: string;
  storefront?: string;
}

/** The parent game's copies a DLC could be on, and the ones it starts with. */
export interface ParentCopies {
  owned: PlatformSelection[];
  selected: PlatformSelection[];
}

const PHYSICAL = 'physical';

/**
 * The copies a DLC added from its parent game's page starts with (#2017).
 *
 * owned is the parent's copies on the platforms IGDB lists for the DLC
 * (dlcPlatforms), or all of them when IGDB lists none, each once. A DLC is
 * almost never physical: a physical copy's DLC is in the platform's default
 * store (from platforms), and has no store when that default is physical too.
 *
 * selected is owned when it holds one copy; with several there is no telling
 * which the DLC is on, so nothing is selected.
 */
export function copiesFromParent(
  parentCopies: Copy[],
  dlcPlatforms: Platform[],
  platforms: Platform[],
): ParentCopies {
  const onDlc = new Set(dlcPlatforms.map((p) => p.name));
  const defaultStore = new Map(platforms.map((p) => [p.name, p.default_storefront ?? undefined]));
  const seen = new Set<string>();
  const owned: PlatformSelection[] = [];
  for (const copy of parentCopies) {
    const { platform } = copy;
    if (!platform || (onDlc.size > 0 && !onDlc.has(platform))) continue;
    let storefront = copy.storefront;
    if (storefront === PHYSICAL) {
      const fallback = defaultStore.get(platform);
      storefront = fallback === PHYSICAL ? undefined : fallback;
    }
    const key = `parent:${platform}:${storefront ?? ''}`;
    if (seen.has(key)) continue;
    seen.add(key);
    owned.push({ key, platform, storefront });
  }
  return { owned, selected: owned.length === 1 ? owned : [] };
}
