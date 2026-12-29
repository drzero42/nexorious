import type { Platform, Storefront } from '@/types/platform';

/**
 * The one rule for which platforms a picker or a filter offers: those that are
 * on for the user, and any already selected in it, so that turning a platform
 * off never drops what the user picked.
 */
export function offeredPlatforms(platforms: Platform[], selected: string[] = []): Platform[] {
  return platforms.filter((p) => p.enabled !== false || selected.includes(p.name));
}

/**
 * The one rule for which storefronts a filter offers: those that go with a
 * platform that is on for the user, and any already selected in it.
 */
export function offeredStorefronts(
  storefronts: Storefront[],
  platforms: Platform[],
  selected: string[] = [],
): Storefront[] {
  const names = new Set(selected);
  for (const p of offeredPlatforms(platforms)) {
    for (const s of p.storefronts ?? []) names.add(s.name);
  }
  return storefronts.filter((s) => names.has(s.name));
}
