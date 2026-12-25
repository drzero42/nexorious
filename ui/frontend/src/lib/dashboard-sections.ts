import type { DashboardSectionId, DashboardSectionState } from '@/types/settings';

/**
 * Every dashboard section, in the default order, with its name: a key of the
 * `games` catalog.
 */
export const DASHBOARD_SECTION_TITLES = {
  currently_playing: 'dashboard.currentlyPlaying',
  figures: 'dashboard.figures',
  status_breakdown: 'dashboard.progressBreakdown',
  almost_there: 'dashboard.shelf.almost_there',
  achievements_complete: 'dashboard.shelf.achievements_complete',
  loved: 'dashboard.shelf.loved',
  top_genres: 'dashboard.topGenres',
  personal_stats: 'dashboard.personalStats',
} as const satisfies Record<DashboardSectionId, string>;

const DEFAULT_ORDER = Object.keys(DASHBOARD_SECTION_TITLES) as DashboardSectionId[];

/**
 * Every section in the order the user saved. One the saved list lacks (added
 * in a later version, or nothing was saved) is shown, after the section it
 * follows by default; one this version doesn't know is left out.
 */
export function dashboardSections(saved: DashboardSectionState[]): DashboardSectionState[] {
  const sections = saved.filter((s) => DEFAULT_ORDER.includes(s.section));
  DEFAULT_ORDER.forEach((section, i) => {
    if (sections.some((s) => s.section === section)) return;
    // The one before it by default is in the list by now; -1 puts the first
    // section at the start.
    const before = sections.findIndex((s) => s.section === DEFAULT_ORDER[i - 1]);
    sections.splice(before + 1, 0, { section, hidden: false });
  });
  return sections;
}
