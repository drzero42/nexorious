import { i18n } from '@/i18n';

export type DateFormatPref = 'auto' | 'iso' | 'dmy' | 'mdy';

// A fixed format is labelled with its pattern, which is not translated. Auto
// has no pattern; its label is the `profile` catalog's
// preferences.dateFormat.auto, resolved when shown.
export const DATE_FORMAT_OPTIONS: { value: DateFormatPref; pattern?: string }[] = [
  { value: 'auto' },
  { value: 'iso', pattern: 'YYYY-MM-DD' },
  { value: 'dmy', pattern: 'DD-MM-YYYY' },
  { value: 'mdy', pattern: 'MM-DD-YYYY' },
];

function toDate(value: string | number | Date | null | undefined): Date | null {
  if (value === null || value === undefined || value === '') return null;
  const d = value instanceof Date ? value : new Date(value);
  return Number.isNaN(d.getTime()) ? null : d;
}

function pad(n: number): string {
  return String(n).padStart(2, '0');
}

/**
 * Format the date portion of `value` per the user's preference.
 * `auto` follows the browser locale (numeric short); the explicit prefs build
 * a fixed numeric order from LOCAL date components.
 */
export function formatDate(
  value: string | number | Date | null | undefined,
  pref: DateFormatPref = 'auto',
  nullLabel = '-',
): string {
  const d = toDate(value);
  if (!d) return nullLabel;

  if (pref === 'auto') {
    return d.toLocaleDateString(undefined, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    });
  }

  const y = String(d.getFullYear());
  const m = pad(d.getMonth() + 1);
  const day = pad(d.getDate());
  switch (pref) {
    case 'iso':
      return `${y}-${m}-${day}`;
    case 'dmy':
      return `${day}-${m}-${y}`;
    case 'mdy':
      return `${m}-${day}-${y}`;
  }
}

/**
 * Format `value` as the preference-aware date plus a fixed 24-hour HH:MM
 * (local time), separated by a space.
 */
export function formatDateTime(
  value: string | number | Date | null | undefined,
  pref: DateFormatPref = 'auto',
  nullLabel = '-',
): string {
  const d = toDate(value);
  if (!d) return nullLabel;
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  return `${formatDate(d, pref)} ${time}`;
}

/**
 * Format `value` as a relative time (e.g., "5m ago") in `lng`, the
 * interface language; components get it bound through `useDateFormat`.
 * `nullLabel` is the caller's placeholder for a missing or invalid date (e.g.
 * '-' for activity, a translated "Never" for last-sync timestamps). The counts come
 * from `Intl.RelativeTimeFormat`, so every language gets its own grammar
 * without catalog entries; only "Just now" is in the catalog. A date a week or
 * more old is shown in the date format setting (`formatDate`).
 */
export function formatRelativeTime(
  value: string | number | Date | null | undefined,
  nullLabel: string,
  pref: DateFormatPref,
  lng: string,
): string {
  const date = toDate(value);
  if (!date) return nullLabel;
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffMins = Math.floor(diffMs / 60000);
  const diffHours = Math.floor(diffMins / 60);
  const diffDays = Math.floor(diffHours / 24);

  if (diffMins < 1) return i18n.t('relativeTime.justNow', { ns: 'common', lng });
  // numeric 'always' keeps "1d ago" rather than "yesterday".
  const rtf = new Intl.RelativeTimeFormat(lng, { style: 'narrow', numeric: 'always' });
  if (diffMins < 60) return rtf.format(-diffMins, 'minute');
  if (diffHours < 24) return rtf.format(-diffHours, 'hour');
  if (diffDays < 7) return rtf.format(-diffDays, 'day');
  return formatDate(date, pref);
}
