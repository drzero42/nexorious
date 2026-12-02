import { useMemo } from 'react';
import { useSettings } from './use-settings';
import { useInterfaceLanguage } from './use-interface-language';
import {
  formatDate as fmtDate,
  formatDateTime as fmtDateTime,
  formatRelativeTime as fmtRelativeTime,
  type DateFormatPref,
} from '@/lib/format-date';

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
  const lng = useInterfaceLanguage();
  return useMemo(
    () => ({
      formatDate: (value: DateValue, nullLabel = '-') => fmtDate(value, pref, nullLabel),
      formatDateTime: (value: DateValue, nullLabel = '-') => fmtDateTime(value, pref, nullLabel),
      formatRelativeTime: (value: DateValue, nullLabel = '-') =>
        fmtRelativeTime(value, nullLabel, pref, lng),
    }),
    [pref, lng],
  );
}
