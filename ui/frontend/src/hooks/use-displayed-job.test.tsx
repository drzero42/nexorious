import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor, act } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { createTestQueryClient } from '@/test/test-utils';
import * as jobsApi from '@/api/jobs';
import { JobSource, JobStatus, JobType, type Job, type JobTypeStatus } from '@/types';
import { jobsKeys } from './use-jobs';
import { markJobEnded } from './stale-views';
import {
  endsToHide,
  selectDisplayedJob,
  useDisplayedJob,
  type FollowedKind,
} from './use-displayed-job';

vi.mock('./stale-views', () => ({ markJobEnded: vi.fn() }));

const IMPORT: FollowedKind = { kind: JobType.IMPORT, hidesCleanCompletion: true };
const EXPORT: FollowedKind = { kind: JobType.EXPORT };

function progress(failed: number) {
  return {
    pending: 0,
    completed: 1,
    pendingReview: 0,
    skipped: 0,
    failed,
    cancelled: 0,
    done: 1 + failed,
    total: 1 + failed,
    percent: 100,
  };
}

function job(id: string, jobType: JobType, over: Partial<Job> = {}): Job {
  return {
    id,
    userId: 'u',
    jobType,
    source: JobSource.NEXORIOUS,
    status: JobStatus.PROCESSING,
    priority: 'high',
    progress: progress(0),
    totalItems: 1,
    errorMessage: null,
    errorCode: null,
    errorParams: null,
    filePath: null,
    createdAt: '2026-12-01T10:00:00Z',
    startedAt: '2026-12-01T10:00:00Z',
    completedAt: null,
    isTerminal: false,
    durationSeconds: null,
    ...over,
  };
}

// An Ended Job: completed with failed items unless said otherwise.
function ended(id: string, jobType: JobType, completedAt: string, over: Partial<Job> = {}): Job {
  return job(id, jobType, {
    status: JobStatus.COMPLETED,
    isTerminal: true,
    completedAt,
    progress: progress(1),
    ...over,
  });
}

function openStatus(activeJobId: string): JobTypeStatus {
  return { isActive: true, activeJobId, lastCompletedJobId: null, lastCompletedAt: null };
}

function endedStatus(lastCompletedJobId: string, lastCompletedAt: string): JobTypeStatus {
  return { isActive: false, activeJobId: null, lastCompletedJobId, lastCompletedAt };
}

const none = new Set<string>();

describe('selectDisplayedJob', () => {
  it('displays an Open Job before an Ended one, whatever the order of kinds', () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z');
    const exp = job('exp', JobType.EXPORT);
    const kinds = [
      { followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') },
      { followed: EXPORT, status: openStatus('exp') },
    ];
    expect(selectDisplayedJob(kinds, [imp, exp], none)?.id).toBe('exp');
  });
});

describe('selectDisplayedJob between Ended Jobs', () => {
  it('displays the one that Ended last', () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z');
    const exp = ended('exp', JobType.EXPORT, '2026-12-01T11:00:00Z');
    const kinds = [
      { followed: EXPORT, status: endedStatus('exp', '2026-12-01T11:00:00Z') },
      { followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') },
    ];
    expect(selectDisplayedJob(kinds, [imp, exp], none)?.id).toBe('imp');
  });

  it('does not display a cleanly completed Import', () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z', { progress: progress(0) });
    const kinds = [{ followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') }];
    expect(selectDisplayedJob(kinds, [imp], none)).toBeNull();
  });

  it('displays a cleanly completed Export: its card holds the Download button', () => {
    const exp = ended('exp', JobType.EXPORT, '2026-12-01T12:00:00Z', { progress: progress(0) });
    const kinds = [{ followed: EXPORT, status: endedStatus('exp', '2026-12-01T12:00:00Z') }];
    expect(selectDisplayedJob(kinds, [exp], none)?.id).toBe('exp');
  });
});

describe('Start New', () => {
  it('hides every Ended Job the kinds offer, so one press clears the card', () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z', { status: JobStatus.FAILED });
    const exp = ended('exp', JobType.EXPORT, '2026-12-01T11:00:00Z', { progress: progress(0) });
    const kinds = [
      { followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') },
      { followed: EXPORT, status: endedStatus('exp', '2026-12-01T11:00:00Z') },
    ];
    const hidden = new Set(endsToHide(kinds, [imp, exp]));
    expect(selectDisplayedJob(kinds, [imp, exp], hidden)).toBeNull();
  });

  it('keeps a Job hidden after a new Job starts and is hidden in turn', () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z', { status: JobStatus.FAILED });
    const exp1 = ended('exp1', JobType.EXPORT, '2026-12-01T11:00:00Z');
    let kinds = [
      { followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') },
      { followed: EXPORT, status: endedStatus('exp1', '2026-12-01T11:00:00Z') },
    ];
    let hidden = new Set(endsToHide(kinds, [imp, exp1]));

    // A new Export starts and Ends; its end is not a hidden one.
    const exp2 = ended('exp2', JobType.EXPORT, '2026-12-01T13:00:00Z');
    kinds = [kinds[0], { followed: EXPORT, status: endedStatus('exp2', '2026-12-01T13:00:00Z') }];
    expect(selectDisplayedJob(kinds, [imp, exp2], hidden)?.id).toBe('exp2');

    // Start New on it does not bring the Import back.
    hidden = new Set([...hidden, ...endsToHide(kinds, [imp, exp2])]);
    expect(selectDisplayedJob(kinds, [imp, exp2], hidden)).toBeNull();
  });

  it('displays a hidden Job again once a Retry reopens it, and when it Ends again', () => {
    const before = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z');
    const kinds = [{ followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') }];
    const hidden = new Set(endsToHide(kinds, [before]));

    const reopened = job('imp', JobType.IMPORT);
    const reopenedKinds = [{ followed: IMPORT, status: openStatus('imp') }];
    expect(selectDisplayedJob(reopenedKinds, [reopened], hidden)?.id).toBe('imp');

    const again = ended('imp', JobType.IMPORT, '2026-12-01T14:00:00Z');
    const againKinds = [{ followed: IMPORT, status: endedStatus('imp', '2026-12-01T14:00:00Z') }];
    expect(selectDisplayedJob(againKinds, [again], hidden)?.id).toBe('imp');
  });
});

describe('Open or Ended is read from the Job', () => {
  it("displays an Ended Job reopened by a Retry as Open before its kind's status says so", () => {
    const imp = ended('imp', JobType.IMPORT, '2026-12-01T12:00:00Z');
    const exp = ended('exp', JobType.EXPORT, '2026-12-01T13:00:00Z');
    const kinds = [
      { followed: IMPORT, status: endedStatus('imp', '2026-12-01T12:00:00Z') },
      { followed: EXPORT, status: endedStatus('exp', '2026-12-01T13:00:00Z') },
    ];
    const hidden = new Set(endsToHide(kinds, [imp, exp]));
    // The status still names the Import as Ended; the Job says it is Open.
    const reopened = job('imp', JobType.IMPORT);
    const shown = selectDisplayedJob(kinds, [reopened, exp], hidden);
    expect(shown?.id).toBe('imp');
    expect(shown?.isTerminal).toBe(false);
  });
});

const KINDS: readonly FollowedKind[] = [
  { kind: JobType.METADATA_REFRESH },
  { kind: JobType.STORE_LINK_REFRESH },
];
const TEXTS = { cancelled: 'cancelled', cancelFailed: 'cancel failed' };

function lastEndStatus(
  lastCompletedJobId: string | null,
  lastCompletedAt: string | null,
): JobTypeStatus {
  return { isActive: false, activeJobId: null, lastCompletedJobId, lastCompletedAt };
}

// The module names Job ended for a followed kind by the last-end rule; the rule
// itself is tested with the layout's watch (use-job-ended-watch.test.tsx).
describe('useDisplayedJob names Job ended', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.mocked(markJobEnded).mockClear();
    vi.spyOn(jobsApi, 'getJob').mockReturnValue(new Promise(() => {}));
  });

  it('for the kind whose last end changed', async () => {
    const qc = createTestQueryClient();
    const statuses: Record<string, JobTypeStatus> = {
      [JobType.METADATA_REFRESH]: lastEndStatus('meta-1', '2026-12-01T10:00:00Z'),
      [JobType.STORE_LINK_REFRESH]: lastEndStatus('store-1', '2026-12-01T10:00:00Z'),
    };
    vi.spyOn(jobsApi, 'getJobTypeStatus').mockImplementation(async (kind) => statuses[kind]);
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    );
    renderHook(() => useDisplayedJob(KINDS, TEXTS), { wrapper });
    const storeKey = jobsKeys.typeStatus(JobType.STORE_LINK_REFRESH);
    await waitFor(() => expect(qc.getQueryData(storeKey)).toBeDefined());
    await act(async () => {});
    expect(markJobEnded).not.toHaveBeenCalled();

    statuses[JobType.STORE_LINK_REFRESH] = lastEndStatus('store-2', '2026-12-01T11:00:00Z');
    await act(() => qc.refetchQueries({ queryKey: storeKey }));

    await waitFor(() => expect(markJobEnded).toHaveBeenCalledTimes(1));
    expect(markJobEnded).toHaveBeenCalledWith(qc, JobType.STORE_LINK_REFRESH);
  });
});
