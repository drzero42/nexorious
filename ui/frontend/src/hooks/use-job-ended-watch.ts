import { useCallback, useEffect, useRef } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import * as jobsApi from '@/api/jobs';
import type { JobType, JobTypeStatus } from '@/types';
import { jobsKeys } from './use-jobs';
import { markJobEnded } from './stale-views';

// The layout polls each watched kind at this rate, and no faster while a Job is
// active: a Sync waiting on the user stays active for as long as that takes.
const WATCH_INTERVAL_MS = 30_000;

// The kind's last end: its last ended Job and that Job's end time, or null when
// the kind has no ended Job. The end time is part of it because a Retry reopens
// an ended Job, which then ends again under the same id.
function lastEnd(status: JobTypeStatus): string | null {
  if (!status.lastCompletedJobId) return null;
  return `${status.lastCompletedJobId}@${status.lastCompletedAt ?? ''}`;
}

/**
 * Calls `onEnd` when a Job of the kind has Ended: the kind's last end changes
 * to a new one. The first value after load is not an end, nor is a change to
 * no end (Clear Library deletes the Jobs).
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
    if (prev !== undefined && end !== null && end !== prev) {
      onEnd();
    }
  }, [status, onEnd]);
}

/**
 * Watches a Job kind from the layout and names Job ended (stale-views) when one
 * ends, on whichever page the user is.
 */
export function useJobEndedWatch(kind: JobType) {
  const queryClient = useQueryClient();
  const { data } = useQuery({
    queryKey: jobsKeys.typeStatus(kind),
    queryFn: () => jobsApi.getJobTypeStatus(kind),
    refetchInterval: WATCH_INTERVAL_MS,
  });
  const onEnd = useCallback(() => markJobEnded(queryClient, kind), [queryClient, kind]);
  useJobEndEffect(data, onEnd);
}
