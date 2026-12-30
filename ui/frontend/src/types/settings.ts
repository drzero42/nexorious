import type { DateFormatPref } from '@/lib/format-date';
import type { ThemePref } from '@/lib/theme';

/** A dashboard shelf that lists games from the Library. */
export type DashboardShelfId = 'almost_there' | 'achievements_complete' | 'loved';

/** A dashboard section, as `/api/settings` names it. */
export type DashboardSectionId =
  | DashboardShelfId
  | 'currently_playing'
  | 'figures'
  | 'status_breakdown'
  | 'top_genres'
  | 'personal_stats';

export interface DashboardSectionState {
  section: DashboardSectionId;
  hidden: boolean;
}

export interface Settings {
  dealRegion: string;
  dateFormat: DateFormatPref;
  theme: ThemePref;
  /** "auto" or a language code; resolve it with `resolveSavedLanguage`. */
  language: string;
  /**
   * The language a browser last reported while `language` resolved to "auto",
   * empty until one has. Notifications then use it; `LanguageSync` reports it.
   */
  browserLanguage: string;
  /** As saved; `dashboardSections` gives the sections to show. */
  dashboardSections: DashboardSectionState[];
  /** Whether the keyboard shortcuts work, the Command menu's aside. */
  keyboardShortcuts: boolean;
}
