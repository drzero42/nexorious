import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor, act } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { createTestQueryClient } from '@/test/test-utils';
import * as jobsApi from '@/api/jobs';
import { JobType, type JobTypeStatus } from '@/types';
import { jobsKeys } from './use-jobs';
import { markJobEnded } from './stale-views';
import { useJobEndedWatch } from './use-job-ended-watch';

vi.mock('./stale-views', () => ({ markJobEnded: vi.fn() }));

function status(lastCompletedJobId: string | null, lastCompletedAt: string | null): JobTypeStatus {
  return { isActive: false, activeJobId: null, lastCompletedJobId, lastCompletedAt };
}

describe('useJobEndedWatch', () => {
  let getStatus: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    vi.restoreAllMocks();
    vi.mocked(markJobEnded).mockClear();
    getStatus = vi.spyOn(jobsApi, 'getJobTypeStatus');
  });

  // Renders the watch, then answers each later poll with the next status.
  async function watch(first: JobTypeStatus, ...next: JobTypeStatus[]) {
    const qc = createTestQueryClient();
    getStatus.mockResolvedValueOnce(first);
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    );
    const key = jobsKeys.typeStatus(JobType.SYNC);
    // Waits until the watch has rendered with the status.
    const seen = async (s: JobTypeStatus) => {
      await waitFor(() => expect(qc.getQueryData(key)).toEqual(s));
      await act(async () => {});
    };
    renderHook(() => useJobEndedWatch(JobType.SYNC), { wrapper });
    await seen(first);
    for (const s of next) {
      getStatus.mockResolvedValueOnce(s);
      await act(() => qc.refetchQueries({ queryKey: key }));
      await seen(s);
    }
  }

  it('does not count the first value after load as an end', async () => {
    await watch(status('job-1', '2026-12-01T10:00:00Z'));
    expect(markJobEnded).not.toHaveBeenCalled();
  });

  it('counts a new ended Job as an end', async () => {
    await watch(status('job-1', '2026-12-01T10:00:00Z'), status('job-2', '2026-12-01T11:00:00Z'));
    expect(markJobEnded).toHaveBeenCalledTimes(1);
    expect(markJobEnded).toHaveBeenCalledWith(expect.anything(), JobType.SYNC);
  });

  it('counts a changed end time of the same Job as an end (a retried Job ended again)', async () => {
    await watch(status('job-1', '2026-12-01T10:00:00Z'), status('job-1', '2026-12-01T12:00:00Z'));
    expect(markJobEnded).toHaveBeenCalledTimes(1);
  });

  it('does not count an unchanged end, or a change to no end, as an end', async () => {
    await watch(
      status('job-1', '2026-12-01T10:00:00Z'),
      status('job-1', '2026-12-01T10:00:00Z'),
      status(null, null),
    );
    expect(markJobEnded).not.toHaveBeenCalled();
  });

  it('counts the first end after none as an end', async () => {
    await watch(status(null, null), status('job-1', '2026-12-01T10:00:00Z'));
    expect(markJobEnded).toHaveBeenCalledTimes(1);
  });
});
