import { Monitor, Sun, Moon, type LucideIcon } from 'lucide-react';

export type ThemePref = 'system' | 'light' | 'dark';

interface ThemeOption {
  value: ThemePref;
  icon: LucideIcon;
}

// Labels are the `common` catalog's theme.<value>, resolved when shown.
export const THEME_OPTIONS: ThemeOption[] = [
  { value: 'system', icon: Monitor },
  { value: 'light', icon: Sun },
  { value: 'dark', icon: Moon },
];
