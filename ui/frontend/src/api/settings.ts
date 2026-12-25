import { api } from './client';
import type { DashboardSectionState, Settings } from '@/types/settings';
import type { DateFormatPref } from '@/lib/format-date';
import type { ThemePref } from '@/lib/theme';

interface SettingsApiResponse {
  deal_region: string;
  date_format: DateFormatPref;
  theme: ThemePref;
  language: string;
  dashboard_sections: DashboardSectionState[];
}

function transform(r: SettingsApiResponse): Settings {
  return {
    dealRegion: r.deal_region,
    dateFormat: r.date_format,
    theme: r.theme,
    language: r.language,
    dashboardSections: r.dashboard_sections,
  };
}

export async function getSettings(): Promise<Settings> {
  return transform(await api.get<SettingsApiResponse>('/settings'));
}

export async function updateSettings(patch: Partial<Settings>): Promise<Settings> {
  const body: Record<string, unknown> = {};
  if (patch.dealRegion !== undefined) body.deal_region = patch.dealRegion;
  if (patch.dateFormat !== undefined) body.date_format = patch.dateFormat;
  if (patch.theme !== undefined) body.theme = patch.theme;
  if (patch.language !== undefined) body.language = patch.language;
  if (patch.dashboardSections !== undefined) body.dashboard_sections = patch.dashboardSections;
  return transform(await api.patch<SettingsApiResponse>('/settings', body));
}
