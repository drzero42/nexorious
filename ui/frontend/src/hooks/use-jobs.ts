import {
  queryOptions,
  useQuery,
  useMutation,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query';
import * as jobsApi from '@/api/jobs';
import type { RecentJobsFilters } from '@/api/jobs';
import type {
  Job,
  JobCancelResponse,
  JobItemStatus,
  JobType,
  JobTypeStatus,
  JobItemDetail,
  RetryFailedResponse,
} from '@/types';
import { isJobInProgress } from '@/types';
import { isCurrentSession } from '@/lib/session';

// Query Keys

export const jobsKeys = {
  all: ['jobs'] as const,
  details: () => [...jobsKeys.all, 'detail'] as const,
  detail: (id: string) => [...jobsKeys.details(), id] as const,
  items: (jobId: string, status?: JobItemStatus, page?: number) =>
    [...jobsKeys.detail(jobId), 'items', { status, page }] as const,
  typeStatuses: () => [...jobsKeys.all, 'typeStatus'] as const,
  typeStatus: (jobType: JobType) => [...jobsKeys.typeStatuses(), jobType] as const,
  recents: () => [...jobsKeys.all, 'recent'] as const,
  pendingReviewCount: () => [...jobsKeys.all, 'pendingReviewCount'] as const,
  recent: (filters: RecentJobsFilters) => [...jobsKeys.recents(), filters] as const,
};

// Query Hooks

// A Job by id, polled every 3 seconds while it is in progress.
export function jobQueryOptions(jobId: string | undefined) {
  return queryOptions({
    queryKey: jobsKeys.detail(jobId || ''),
    queryFn: () => jobsApi.getJob(jobId!),
    enabled: !!jobId,
    refetchInterval: (query) => {
      const data = query.state.data as Job | undefined;
      return data && isJobInProgress(data) ? 3000 : false;
    },
  });
}

/**
 * Automatically polls when job is in progress.
 */
export function useJob(jobId: string | undefined, options?: { enabled?: boolean }) {
  const base = jobQueryOptions(jobId);
  return useQuery({ ...base, enabled: base.enabled && (options?.enabled ?? true) });
}

/**
 * Useful for viewing details of what a job processed.
 * Supports polling via refetchInterval option.
 */
export function useJobItems(
  jobId: string,
  status?: JobItemStatus,
  page: number = 1,
  pageSize: number = 50,
  options?: { enabled?: boolean; refetchInterval?: number | false },
) {
  return useQuery({
    queryKey: jobsKeys.items(jobId, status, page),
    queryFn: () => jobsApi.getJobItems(jobId, status, page, pageSize),
    enabled: options?.enabled !== false && !!jobId,
    refetchInterval: options?.refetchInterval,
  });
}

// A kind's status. Polls every 30 s at baseline and every 3 s while a job is
// active — the baseline poll catches background jobs and reliably detects
// completion.
export function jobTypeStatusQueryOptions(jobType: JobType) {
  return queryOptions({
    queryKey: jobsKeys.typeStatus(jobType),
    queryFn: () => jobsApi.getJobTypeStatus(jobType),
    refetchInterval: (query) => {
      const data = query.state.data as JobTypeStatus | undefined;
      return data?.isActive ? 3000 : 30000;
    },
  });
}

export function useJobTypeStatus(jobType: JobType, options?: { enabled?: boolean }) {
  return useQuery({ ...jobTypeStatusQueryOptions(jobType), enabled: options?.enabled !== false });
}

/**
 * Marks a kind active with the Job just started, so a page following the kind
 * displays it at once, without waiting for the next status poll, and refreshes
 * the status. Skipped once the session the request started in has ended
 * (lib/session.ts).
 */
export function markJobTypeActive(
  queryClient: QueryClient,
  jobType: JobType,
  jobId: string,
  session: number | undefined,
) {
  if (!isCurrentSession(session)) return;
  queryClient.setQueryData<JobTypeStatus>(jobsKeys.typeStatus(jobType), (old) => ({
    isActive: true,
    activeJobId: jobId,
    lastCompletedJobId: old?.lastCompletedJobId ?? null,
    lastCompletedAt: old?.lastCompletedAt ?? null,
  }));
  void queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(jobType) });
}

/**
 * Polls every 30 seconds for badge updates.
 */
export function usePendingReviewCount() {
  return useQuery({
    queryKey: jobsKeys.pendingReviewCount(),
    queryFn: () => jobsApi.getPendingReviewCount(),
    refetchInterval: 30000,
  });
}

/**
 * Hook to fetch recent completed/failed jobs (any type) with per-item change details.
 */
export function useRecentJobs(filters: RecentJobsFilters = {}, options?: { enabled?: boolean }) {
  return useQuery({
    queryKey: jobsKeys.recent(filters),
    queryFn: () => jobsApi.getRecentJobs(filters),
    enabled: options?.enabled !== false,
  });
}

// Mutation Hooks

export function useCancelJob() {
  const queryClient = useQueryClient();

  return useMutation<JobCancelResponse, Error, string>({
    mutationFn: (jobId) => jobsApi.cancelJob(jobId),
    onSuccess: (result, jobId) => {
      if (result.success && result.job) {
        // Update the specific job in cache
        queryClient.setQueryData(jobsKeys.detail(jobId), result.job);
      }
    },
  });
}

export function useRetryFailedItems() {
  const queryClient = useQueryClient();

  return useMutation<RetryFailedResponse, Error, string>({
    mutationFn: (jobId) => jobsApi.retryFailedItems(jobId),
    onSuccess: (result, jobId) => {
      if (result.success) {
        // Refresh the Job, and the kinds' statuses so its next end is named
        // within one poll (the Retry reopened it).
        queryClient.invalidateQueries({ queryKey: jobsKeys.detail(jobId) });
        queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatuses() });
      }
    },
  });
}

export function useRetryJobItem() {
  const queryClient = useQueryClient();

  return useMutation<JobItemDetail, Error, string>({
    mutationFn: (itemId) => jobsApi.retryJobItem(itemId),
    onSuccess: () => {
      // Invalidate all job queries to refresh progress
      queryClient.invalidateQueries({ queryKey: jobsKeys.all });
    },
  });
}

/** Resolve a pending-review import item to a chosen IGDB game. */
export function useResolveJobItem() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, { itemId: string; igdbId: number }>({
    mutationFn: ({ itemId, igdbId }) => jobsApi.resolveJobItem(itemId, igdbId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: jobsKeys.all });
    },
  });
}

/** Skip a pending-review import item. */
export function useSkipJobItem() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (itemId) => jobsApi.skipJobItem(itemId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: jobsKeys.all });
    },
  });
}
