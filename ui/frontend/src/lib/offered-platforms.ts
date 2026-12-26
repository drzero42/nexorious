import type { Platform } from '@/types/platform';

/**
 * The one rule for which platforms a picker or a filter offers: those that are
 * on for the user, and any already selected in it, so that turning a platform
 * off never drops what the user picked.
 */
export function offeredPlatforms(platforms: Platform[], selected: string[] = []): Platform[] {
  return platforms.filter((p) => p.enabled !== false || selected.includes(p.name));
}
