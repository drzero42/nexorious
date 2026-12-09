import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor, act } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { QueryWrapper } from '@/test/test-utils';
import {
  useJob,
  useCancelJob,
  useRetryFailedItems,
  useRetryJobItem,
  useJobTypeStatus,
  jobsKeys,
} from './use-jobs';
import { JobType, JobStatus, JobItemStatus } from '@/types';

const API_URL = '/api';

// Mock job data (API format - snake_case)
const mockJobApi = {
  id: 'job-1',
  user_id: 'user-1',
  job_type: 'sync',
  source: 'steam',
  status: 'processing',
  priority: 'high',
  progress: {
    pending: 20,
    completed: 50,
    pending_review: 3,
    skipped: 2,
    failed: 0,
    total: 100,
    done: 52,
    percent: 52,
  },
  total_items: 100,
  error_message: null,
  file_path: null,
  created_at: '2025-01-01T00:00:00Z',
  started_at: '2025-01-01T00:01:00Z',
  completed_at: null,
  is_terminal: false,
  duration_seconds: 60,
};

describe('use-jobs hooks', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('jobsKeys', () => {
    it('recents() is the shared prefix of every recent() key', () => {
      expect(jobsKeys.recents()).toEqual(['jobs', 'recent']);
      // recent(filters) must start with recents() so a recents() invalidation
      // matches it.
      expect(jobsKeys.recent({ source: 'steam' })).toEqual(['jobs', 'recent', { source: 'steam' }]);
      expect(jobsKeys.recent({ source: 'steam' }).slice(0, 2)).toEqual(jobsKeys.recents());
    });
  });

  describe('useJob', () => {
    it('fetches single job successfully', async () => {
      server.use(
        http.get(`${API_URL}/jobs/job-1`, () => {
          return HttpResponse.json(mockJobApi);
        }),
      );

      const { result } = renderHook(() => useJob('job-1'), {
        wrapper: QueryWrapper,
      });

      await waitFor(() => {
        expect(result.current.isSuccess).toBe(true);
      });

      expect(result.current.data?.id).toBe('job-1');
      expect(result.current.data?.jobType).toBe(JobType.SYNC);
      expect(result.current.data?.progress.percent).toBe(52);
    });

    it('does not fetch when jobId is undefined', () => {
      const { result } = renderHook(() => useJob(undefined), {
        wrapper: QueryWrapper,
      });

      expect(result.current.isLoading).toBe(false);
      expect(result.current.isFetching).toBe(false);
    });

    it('handles 404 error', async () => {
      server.use(
        http.get(`${API_URL}/jobs/non-existent`, () => {
          return HttpResponse.json({ detail: 'Job not found' }, { status: 404 });
        }),
      );

      const { result } = renderHook(() => useJob('non-existent'), {
        wrapper: QueryWrapper,
      });

      await waitFor(() => {
        expect(result.current.isError).toBe(true);
      });

      expect(result.current.error?.message).toBe('Job not found');
    });
  });

  describe('useCancelJob', () => {
    it('cancels job successfully', async () => {
      const cancelledJob = {
        ...mockJobApi,
        status: 'cancelled',
        is_terminal: true,
      };

      server.use(
        http.post(`${API_URL}/jobs/job-1/cancel`, () => {
          return HttpResponse.json({
            success: true,
            message: 'Job cancelled successfully',
            job: cancelledJob,
          });
        }),
      );

      const { result } = renderHook(() => useCancelJob(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        await result.current.mutateAsync('job-1');
      });

      await waitFor(() => {
        expect(result.current.isSuccess).toBe(true);
      });

      expect(result.current.data?.success).toBe(true);
      expect(result.current.data?.job?.status).toBe(JobStatus.CANCELLED);
    });

    it('handles cancel error', async () => {
      server.use(
        http.post(`${API_URL}/jobs/job-1/cancel`, () => {
          return HttpResponse.json({ detail: 'Cannot cancel completed job' }, { status: 400 });
        }),
      );

      const { result } = renderHook(() => useCancelJob(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        try {
          await result.current.mutateAsync('job-1');
        } catch {
          // Expected error
        }
      });

      await waitFor(() => {
        expect(result.current.isError).toBe(true);
      });

      expect(result.current.error?.message).toBe('Cannot cancel completed job');
    });
  });

  describe('useRetryFailedItems', () => {
    // The Retry reopens the Job: its kind's status must refresh, so the Job's
    // next end is named within one poll.
    it("refreshes the kinds' statuses", async () => {
      let statusCalls = 0;
      server.use(
        http.post(`${API_URL}/jobs/job-123/retry-failed`, () =>
          HttpResponse.json({ success: true, message: 'Retrying 1 item', retried_count: 1 }),
        ),
        http.get(`${API_URL}/jobs/status/import`, () => {
          statusCalls += 1;
          return HttpResponse.json({
            is_active: false,
            active_job_id: null,
            last_completed_job_id: 'job-123',
            last_completed_at: '2026-12-01T10:00:00Z',
          });
        }),
      );
      const { result } = renderHook(
        () => ({ retry: useRetryFailedItems(), status: useJobTypeStatus(JobType.IMPORT) }),
        { wrapper: QueryWrapper },
      );
      await waitFor(() => expect(result.current.status.isSuccess).toBe(true));
      expect(statusCalls).toBe(1);

      await act(async () => {
        await result.current.retry.mutateAsync('job-123');
      });

      await waitFor(() => expect(statusCalls).toBe(2));
    });

    it('returns the retried count', async () => {
      server.use(
        http.post(`${API_URL}/jobs/job-123/retry-failed`, () => {
          return HttpResponse.json({
            success: true,
            message: 'Retrying 3 items',
            retried_count: 3,
          });
        }),
      );

      const { result } = renderHook(() => useRetryFailedItems(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        await result.current.mutateAsync('job-123');
      });

      await waitFor(() => {
        expect(result.current.isSuccess).toBe(true);
      });

      expect(result.current.data?.success).toBe(true);
      expect(result.current.data?.retriedCount).toBe(3);
    });

    it('handles retry error', async () => {
      server.use(
        http.post(`${API_URL}/jobs/job-123/retry-failed`, () => {
          return HttpResponse.json({ detail: 'No failed items to retry' }, { status: 400 });
        }),
      );

      const { result } = renderHook(() => useRetryFailedItems(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        try {
          await result.current.mutateAsync('job-123');
        } catch {
          // Expected error
        }
      });

      await waitFor(() => {
        expect(result.current.isError).toBe(true);
      });

      expect(result.current.error?.message).toBe('No failed items to retry');
    });
  });

  describe('useRetryJobItem', () => {
    it('should invalidate queries on success', async () => {
      server.use(
        http.post(`${API_URL}/job-items/item-123/retry`, () => {
          return HttpResponse.json({
            id: 'item-123',
            job_id: 'job-123',
            item_key: 'game_1',
            source_title: 'Test Game',
            status: 'pending',
            error_message: null,
            result_game_title: null,
            result_igdb_id: null,
            created_at: '2024-01-01T00:00:00Z',
            processed_at: null,
            source_metadata_json: '{}',
            result_json: '{}',
            igdb_candidates_json: '[]',
            resolved_igdb_id: null,
            resolved_at: null,
          });
        }),
      );

      const { result } = renderHook(() => useRetryJobItem(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        await result.current.mutateAsync('item-123');
      });

      await waitFor(() => {
        expect(result.current.isSuccess).toBe(true);
      });

      expect(result.current.data?.id).toBe('item-123');
      expect(result.current.data?.status).toBe(JobItemStatus.PENDING);
    });

    it('handles retry error for non-failed item', async () => {
      server.use(
        http.post(`${API_URL}/job-items/item-123/retry`, () => {
          return HttpResponse.json({ detail: 'Item is not in failed state' }, { status: 400 });
        }),
      );

      const { result } = renderHook(() => useRetryJobItem(), {
        wrapper: QueryWrapper,
      });

      await act(async () => {
        try {
          await result.current.mutateAsync('item-123');
        } catch {
          // Expected error
        }
      });

      await waitFor(() => {
        expect(result.current.isError).toBe(true);
      });

      expect(result.current.error?.message).toBe('Item is not in failed state');
    });
  });

  describe('useJobTypeStatus', () => {
    it('fetches and transforms job type status', async () => {
      server.use(
        http.get(`${API_URL}/jobs/status/import`, () =>
          HttpResponse.json({
            is_active: true,
            active_job_id: 'job-9',
            last_completed_job_id: 'job-8',
            last_completed_at: '2026-01-01T00:00:00Z',
          }),
        ),
      );

      const { result } = renderHook(() => useJobTypeStatus(JobType.IMPORT), {
        wrapper: QueryWrapper,
      });

      await waitFor(() => expect(result.current.isSuccess).toBe(true));
      expect(result.current.data).toEqual({
        isActive: true,
        activeJobId: 'job-9',
        lastCompletedJobId: 'job-8',
        lastCompletedAt: '2026-01-01T00:00:00Z',
      });
    });
  });
});
