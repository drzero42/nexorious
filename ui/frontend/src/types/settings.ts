import type { DateFormatPref } from '@/lib/format-date';
import type { ThemePref } from '@/lib/theme';

/** A dashboard shelf the user can hide, as `/api/settings` names it. */
export type DashboardShelfId = 'almost_there' | 'achievements_complete' | 'loved';

export interface Settings {
  dealRegion: string;
  dateFormat: DateFormatPref;
  theme: ThemePref;
  /** "auto" or a language code; resolve it with `resolveSavedLanguage`. */
  language: string;
  hiddenDashboardSections: DashboardShelfId[];
}
