import type { PlatformSelection } from '@/components/ui/platform-selector';
import type { Platform } from '@/types/platform';

interface Copy {
  platform?: string;
  storefront?: string;
}

/**
 * The copies a DLC starts with when added from its parent game's page: the
 * parent's copies on the platforms IGDB lists for the DLC (dlcPlatforms), or
 * all of them when IGDB lists none. Each copy appears once.
 */
export function copiesFromParent(
  parentCopies: Copy[],
  dlcPlatforms: Platform[],
): PlatformSelection[] {
  const onDlc = new Set(dlcPlatforms.map((p) => p.name));
  const seen = new Set<string>();
  const out: PlatformSelection[] = [];
  for (const { platform, storefront } of parentCopies) {
    if (!platform || (onDlc.size > 0 && !onDlc.has(platform))) continue;
    const key = `parent:${platform}:${storefront ?? ''}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ key, platform, storefront });
  }
  return out;
}
