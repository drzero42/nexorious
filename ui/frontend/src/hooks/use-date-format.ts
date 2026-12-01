import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useSettings } from './use-settings';
import {
  formatDate as fmtDate,
  formatDateTime as fmtDateTime,
  type DateFormatPref,
} from '@/lib/format-date';
import { formatRelativeTime as fmtRelative } from '@/types/jobs';

type DateValue = string | number | Date | null | undefined;

/**
 * Returns date formatters bound to the user's date_format preference
 * (from useSettings, defaulting to 'auto'). Use these instead of inline
 * toLocaleDateString/toLocaleString so all dates honour the preference.
 * Relative times follow the interface language, and re-render when it changes.
 */
export function useDateFormat() {
  const { data } = useSettings();
  const pref: DateFormatPref = data?.dateFormat ?? 'auto';
  const { i18n } = useTranslation();
  const lng = i18n.resolvedLanguage ?? i18n.language;
  return useMemo(
    () => ({
      formatDate: (value: DateValue, nullLabel = '-') => fmtDate(value, pref, nullLabel),
      formatDateTime: (value: DateValue, nullLabel = '-') => fmtDateTime(value, pref, nullLabel),
      formatRelativeTime: (value: string | null, nullLabel = '-') =>
        fmtRelative(value, nullLabel, pref, lng),
    }),
    [pref, lng],
  );
}
