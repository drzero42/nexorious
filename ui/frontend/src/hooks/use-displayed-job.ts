/**
 * The one place that decides which Job a page displays (#1680).
 *
 * A page names the Job kinds it follows. Each kind offers one Job: the Open Job
 * its status names, else its last Ended Job. The page displays one of the
 * offered Jobs (`selectDisplayedJob`), says whether it is Open or Ended, and
 * cancels it or hides it with Start New. When a Job of a followed kind has
 * Ended, the module names Job ended (stale-views) by the last-end rule.
 *
 * Start New hides ends, not Jobs: a hidden Job a Retry reopens is displayed
 * again, and its next end is not a hidden one. Hidden ends are remembered for
 * as long as the page is open.
 *
 * A Job started from the page is displayed at once through its kind's status
 * in the cache (`markJobTypeActive`).
 */
import { useEffect, useRef, useState } from 'react';
import { useQueries, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { JobStatus, type Job, type JobType, type JobTypeStatus } from '@/types';
import { errorText } from '@/api/error-text';
import { jobQueryOptions, jobTypeStatusQueryOptions, jobsKeys, useCancelJob } from './use-jobs';
import { isNewEnd, jobEnd, lastEnd } from './use-job-ended-watch';
import { markJobEnded } from './stale-views';

/** A Job kind a page follows. */
export interface FollowedKind {
  kind: JobType;
  /** A cleanly completed Job (completed, no failed items) is not displayed. */
  hidesCleanCompletion?: boolean;
}

/** A followed kind and its status. */
export interface KindState {
  followed: FollowedKind;
  status: JobTypeStatus | undefined;
}

// The id of the Job the kind offers: the Open Job its status names, else its last Ended Job.
function offeredJobId(status: JobTypeStatus | undefined): string | undefined {
  return status?.activeJobId ?? status?.lastCompletedJobId ?? undefined;
}

function isCleanlyCompleted(job: Job): boolean {
  return job.isTerminal && job.status === JobStatus.COMPLETED && (job.progress?.failed ?? 0) === 0;
}

function endTime(job: Job): number {
  return job.completedAt ? new Date(job.completedAt).getTime() : 0;
}

// The Job each kind offers, in the page's order of kinds; a kind whose Job is
// not loaded yet offers none.
function offers(kinds: readonly KindState[], jobs: readonly Job[]): [FollowedKind, Job][] {
  const result: [FollowedKind, Job][] = [];
  for (const { followed, status } of kinds) {
    const id = offeredJobId(status);
    const job = id === undefined ? undefined : jobs.find((j) => j.id === id);
    if (job) result.push([followed, job]);
  }
  return result;
}

function endOf(job: Job): string {
  return jobEnd(job.id, job.completedAt);
}

/**
 * The Job a page displays: an Open Job before an Ended one, between Open Jobs
 * the page's order of kinds, between Ended Jobs the one that Ended last.
 * Whether a Job is Open is read from the Job, not from the kind's status: a
 * Retry reopens an Ended Job, and the status can be a poll behind. An Ended Job
 * is not displayed when its end is hidden, or when it completed cleanly and its
 * kind hides that.
 */
export function selectDisplayedJob(
  kinds: readonly KindState[],
  jobs: readonly Job[],
  hidden: ReadonlySet<string>,
): Job | null {
  const displayable = offers(kinds, jobs)
    .filter(
      ([followed, job]) =>
        !job.isTerminal ||
        !(hidden.has(endOf(job)) || (followed.hidesCleanCompletion && isCleanlyCompleted(job))),
    )
    .map(([, job]) => job);
  const open = displayable.find((j) => !j.isTerminal);
  if (open) return open;
  // The one that Ended last; on a tie, the page's order of kinds.
  return displayable.reduce<Job | null>(
    (last, j) => (last === null || endTime(j) > endTime(last) ? j : last),
    null,
  );
}

/** The ends Start New hides: those of every Ended Job the kinds offer. */
export function endsToHide(kinds: readonly KindState[], jobs: readonly Job[]): string[] {
  return offers(kinds, jobs)
    .filter(([, job]) => job.isTerminal)
    .map(([, job]) => endOf(job));
}

/** The toast texts of cancelling, supplied by the page. */
export interface CancelTexts {
  cancelled: string;
  cancelFailed: string;
}

export interface DisplayedJob {
  /** The displayed Job, or null when the page displays none. */
  job: Job | null;
  /** The displayed Job is Open: not yet Ended. */
  isOpen: boolean;
  /** The displayed Job has Ended. */
  isEnded: boolean;
  /** Cancels the displayed Job and refreshes the followed kinds' statuses. */
  cancel: () => void;
  isCancelling: boolean;
  /** Hides every Ended Job the followed kinds offer. */
  startNew: () => void;
}

// The queries' data; a stable combine keeps the result's identity while no
// query changed.
function dataOf<T>(results: { data: T | undefined }[]): (T | undefined)[] {
  return results.map((r) => r.data);
}

/**
 * Follows the Jobs of `kinds`, in the page's order. `kinds` should be a stable
 * reference (a module constant).
 */
export function useDisplayedJob(
  kinds: readonly FollowedKind[],
  cancelTexts: CancelTexts,
): DisplayedJob {
  const queryClient = useQueryClient();
  const statuses = useQueries({
    queries: kinds.map(({ kind }) => jobTypeStatusQueryOptions(kind)),
    combine: dataOf,
  });
  const states: KindState[] = kinds.map((followed, i) => ({ followed, status: statuses[i] }));
  const ids = states
    .map(({ status }) => offeredJobId(status))
    .filter((id): id is string => id !== undefined);
  const jobs = useQueries({
    queries: ids.map((id) => jobQueryOptions(id)),
    combine: dataOf,
  }).filter((j): j is Job => j !== undefined);

  const [hidden, setHidden] = useState<ReadonlySet<string>>(() => new Set());
  const job = selectDisplayedJob(states, jobs, hidden);

  // Name Job ended by the last-end rule, per kind. undefined: no value seen
  // since load.
  const prevEnds = useRef(new Map<JobType, string | null>());
  useEffect(() => {
    kinds.forEach(({ kind }, i) => {
      const status = statuses[i];
      if (!status) return;
      const end = lastEnd(status);
      const prev = prevEnds.current.get(kind);
      prevEnds.current.set(kind, end);
      if (isNewEnd(prev, end)) markJobEnded(queryClient, kind);
    });
  }, [kinds, statuses, queryClient]);

  const { mutate: cancelJob, isPending: isCancelling } = useCancelJob();
  const { cancelled, cancelFailed } = cancelTexts;
  const cancel = () => {
    if (!job) return;
    cancelJob(job.id, {
      onSuccess: () => {
        toast.success(cancelled);
        for (const { kind } of kinds) {
          void queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(kind) });
        }
      },
      onError: (error) => {
        toast.error(errorText(error, cancelFailed));
      },
    });
  };

  const startNew = () => {
    const ends = endsToHide(states, jobs);
    setHidden((prev) => new Set([...prev, ...ends]));
  };

  const isOpen = job !== null && !job.isTerminal;
  return { job, isOpen, isEnded: job !== null && job.isTerminal, cancel, isCancelling, startNew };
}
