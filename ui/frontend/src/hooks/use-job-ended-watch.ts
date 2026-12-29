import { useCallback, useEffect, useRef } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { JobType, JobTypeStatus } from '@/types';
import { jobTypeStatusQueryOptions } from './use-jobs';
import { markJobEnded } from './stale-views';

// Each watched kind is polled at this rate, and no faster while a Job is
// active: a Sync waiting on the user stays active for as long as that takes.
const WATCH_INTERVAL_MS = 30_000;

/**
 * An end: an ended Job and its end time. The end time is part of it because a
 * Retry reopens an ended Job, which then ends again under the same id.
 */
export function jobEnd(jobId: string, completedAt: string | null): string {
  return `${jobId}@${completedAt ?? ''}`;
}

/** The kind's last end, or null when the kind has no ended Job. */
export function lastEnd(status: JobTypeStatus): string | null {
  if (!status.lastCompletedJobId) return null;
  return jobEnd(status.lastCompletedJobId, status.lastCompletedAt);
}

/**
 * The last-end rule: a Job of the kind has Ended when its last end changes to a
 * new one. `prev` is undefined when no value was seen since load: the first
 * value after load is not an end, nor is a change to no end (Clear Library
 * deletes the Jobs).
 */
export function isNewEnd(prev: string | null | undefined, end: string | null): boolean {
  return prev !== undefined && end !== null && end !== prev;
}

/**
 * Calls `onEnd` when a Job of the kind has Ended (the last-end rule).
 *
 * Unlike watching the active Job, this sees a Sync that ends while another
 * storefront's Sync is still open, and a Job that starts and ends between two
 * polls. Callers should memoise `onEnd`.
 */
function useJobEndEffect(status: JobTypeStatus | undefined, onEnd: () => void) {
  // undefined: no value seen since load.
  const prevRef = useRef<string | null | undefined>(undefined);
  useEffect(() => {
    if (!status) return;
    const prev = prevRef.current;
    const end = lastEnd(status);
    prevRef.current = end;
    if (isNewEnd(prev, end)) {
      onEnd();
    }
  }, [status, onEnd]);
}

/**
 * Watches a Job kind while the caller is mounted, and names Job ended
 * (stale-views) when one ends. In the layout, it watches on every page.
 */
export function useJobEndedWatch(kind: JobType) {
  const queryClient = useQueryClient();
  const { data } = useQuery({
    ...jobTypeStatusQueryOptions(kind),
    refetchInterval: WATCH_INTERVAL_MS,
  });
  const onEnd = useCallback(() => markJobEnded(queryClient, kind), [queryClient, kind]);
  useJobEndEffect(data, onEnd);
}
