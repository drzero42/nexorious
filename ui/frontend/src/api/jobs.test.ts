import { describe, it, expect, vi, beforeEach } from 'vitest';
import * as jobsApi from './jobs';
import { transformJobItem } from './jobs';
import { api } from './client';
import { JobType, JobSource, JobStatus } from '@/types';

vi.mock('./client', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    delete: vi.fn(),
  },
}));

// Mock API response data (snake_case from backend)
const mockJobApiResponse = {
  id: 'job-1',
  user_id: 'user-1',
  job_type: 'sync',
  source: 'steam',
  status: 'processing',
  priority: 'high',
  progress: {
    pending: 10,
    completed: 30,
    pending_review: 3,
    skipped: 2,
    failed: 0,
    done: 35,
    total: 50,
    percent: 70,
  },
  total_items: 50,
  error_message: null,
  error_code: null,
  error_params: null,
  file_path: null,
  created_at: '2025-01-01T00:00:00Z',
  started_at: '2025-01-01T00:01:00Z',
  completed_at: null,
  is_terminal: false,
  duration_seconds: 60,
};

describe('jobsApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('getJob', () => {
    it('should fetch and transform single job', async () => {
      vi.mocked(api.get).mockResolvedValueOnce(mockJobApiResponse);

      const result = await jobsApi.getJob('job-1');

      expect(api.get).toHaveBeenCalledWith('/jobs/job-1');
      expect(result.id).toBe('job-1');
      expect(result.userId).toBe('user-1');
      expect(result.jobType).toBe(JobType.SYNC);
      expect(result.source).toBe(JobSource.STEAM);
      expect(result.status).toBe(JobStatus.PROCESSING);
      expect(result.totalItems).toBe(50);
      expect(result.progress.percent).toBe(70);
    });
  });

  describe('cancelJob', () => {
    it('should cancel job and return transformed response', async () => {
      const cancelledJob = {
        ...mockJobApiResponse,
        status: 'cancelled',
        is_terminal: true,
        completed_at: '2025-01-01T00:02:00Z',
      };

      const mockResponse = {
        success: true,
        message: 'Job cancelled successfully',
        job: cancelledJob,
      };

      vi.mocked(api.post).mockResolvedValueOnce(mockResponse);

      const result = await jobsApi.cancelJob('job-1');

      expect(api.post).toHaveBeenCalledWith('/jobs/job-1/cancel');
      expect(result.success).toBe(true);
      expect(result.message).toBe('Job cancelled successfully');
      expect(result.job?.status).toBe(JobStatus.CANCELLED);
      expect(result.job?.isTerminal).toBe(true);
    });

    it('should handle cancel failure with null job', async () => {
      const mockResponse = {
        success: false,
        message: 'Cannot cancel completed job',
        job: null,
      };

      vi.mocked(api.post).mockResolvedValueOnce(mockResponse);

      const result = await jobsApi.cancelJob('job-1');

      expect(result.success).toBe(false);
      expect(result.message).toBe('Cannot cancel completed job');
      expect(result.job).toBeNull();
    });
  });

  describe('retryFailedItems', () => {
    it('should call POST /jobs/{jobId}/retry-failed', async () => {
      const mockResponse = {
        success: true,
        message: 'Retrying 3 failed items',
        retried_count: 3,
      };

      vi.mocked(api.post).mockResolvedValueOnce(mockResponse);

      const result = await jobsApi.retryFailedItems('job-123');

      expect(api.post).toHaveBeenCalledWith('/jobs/job-123/retry-failed');
      expect(result).toEqual({
        success: true,
        message: 'Retrying 3 failed items',
        retriedCount: 3,
      });
    });
  });

  describe('retryJobItem', () => {
    it('should call POST /job-items/{itemId}/retry', async () => {
      const mockResponse = {
        id: 'item-123',
        job_id: 'job-123',
        item_key: 'game_1',
        source_title: 'Test Game',
        status: 'pending',
        error_message: null,
        error_code: null,
        error_params: null,
        result_game_title: null,
        result_igdb_id: null,
        result_user_game_id: null,
        created_at: '2024-01-01T00:00:00Z',
        processed_at: null,
        source_metadata_json: '{}',
        result_json: '{}',
        igdb_candidates_json: '[]',
        resolved_igdb_id: null,
        resolved_at: null,
        external_game_id: null,
      };

      vi.mocked(api.post).mockResolvedValueOnce(mockResponse);

      const result = await jobsApi.retryJobItem('item-123');

      expect(api.post).toHaveBeenCalledWith('/job-items/item-123/retry');
      expect(result.status).toBe('pending');
    });
  });
});

describe('transformJobItem external_game_id mapping', () => {
  it.each([
    ['non-null', 'item-1', 'pending_review', 'eg-123', 'eg-123'],
    ['null', 'item-2', 'completed', null, null],
  ] as const)(
    'maps external_game_id (%s) to externalGameId',
    (_label, id, status, externalGameId, expected) => {
      const apiItem = {
        id,
        job_id: 'job-1',
        item_key: 'k',
        source_title: 'Test',
        status,
        error_message: null,
        error_code: null,
        error_params: null,
        result_game_title: null,
        result_igdb_id: null,
        result_user_game_id: null,
        created_at: '2026-05-26T00:00:00Z',
        processed_at: null,
        external_game_id: externalGameId,
      };
      const result = transformJobItem(apiItem);
      expect(result.externalGameId).toBe(expected);
    },
  );
});
