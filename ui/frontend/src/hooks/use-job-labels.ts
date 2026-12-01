import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { JobItemStatus, JobStatus, JobType } from '@/types';

/**
 * Display labels for job types, job and item statuses, and durations: the
 * `sync` catalog's jobs.* keys, in the language shown.
 */
export function useJobLabels() {
  const { t } = useTranslation('sync');
  const jobTypeLabel = useCallback((type: JobType) => t(`jobs.type.${type}`), [t]);
  const jobStatusLabel = useCallback((status: JobStatus) => t(`jobs.status.${status}`), [t]);
  const jobItemStatusLabel = useCallback(
    (status: JobItemStatus) => t(`jobs.itemStatus.${status}`),
    [t],
  );
  const durationLabel = useCallback(
    (seconds: number | null) => {
      if (seconds === null || seconds === undefined) return t('jobs.duration.none');
      if (seconds < 60) return t('jobs.duration.seconds', { seconds: Math.round(seconds) });
      if (seconds < 3600) {
        const minutes = Math.floor(seconds / 60);
        const secs = Math.round(seconds % 60);
        return secs > 0
          ? t('jobs.duration.minutesSeconds', { minutes, seconds: secs })
          : t('jobs.duration.minutes', { minutes });
      }
      const hours = Math.floor(seconds / 3600);
      const minutes = Math.round((seconds % 3600) / 60);
      return minutes > 0
        ? t('jobs.duration.hoursMinutes', { hours, minutes })
        : t('jobs.duration.hours', { hours });
    },
    [t],
  );
  return { jobTypeLabel, jobStatusLabel, jobItemStatusLabel, durationLabel };
}
