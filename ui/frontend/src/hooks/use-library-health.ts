import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query';
import * as smellsApi from '@/api/library-health';
import type {
  SmellSummaryItem,
  FlaggedListResponse,
  IgnoredListResponse,
  ApplyResult,
} from '@/api/library-health';
import { markLibraryChanged } from './stale-views';

// Page size for the per-check flagged listing. Small enough to keep each
// accordion section compact; the listing paginates beyond this.
const SMELL_PAGE_SIZE = 25;

export const smellKeys = {
  all: ['librarySmells'] as const,
  summary: () => [...smellKeys.all, 'summary'] as const,
  list: (checkID: string) => [...smellKeys.all, 'list', checkID] as const,
  ignored: (checkID: string) => [...smellKeys.all, 'ignored', checkID] as const,
};

export function useSmellSummary() {
  return useQuery<SmellSummaryItem[], Error>({
    queryKey: smellKeys.summary(),
    queryFn: () => smellsApi.getSmellSummary(),
  });
}

export function useSmellItems(checkID: string, page: number, enabled: boolean) {
  return useQuery<FlaggedListResponse, Error>({
    // Page is appended to the list key so each page caches separately while
    // invalidating smellKeys.list(checkID) (the prefix) still clears them all.
    queryKey: [...smellKeys.list(checkID), page],
    queryFn: () => smellsApi.getSmellItems(checkID, SMELL_PAGE_SIZE, page),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useIgnoredItems(checkID: string, page: number, enabled: boolean) {
  return useQuery<IgnoredListResponse, Error>({
    // Same per-page caching as useSmellItems: invalidating the
    // smellKeys.ignored(checkID) prefix clears every page.
    queryKey: [...smellKeys.ignored(checkID), page],
    queryFn: () => smellsApi.getIgnoredItems(checkID, SMELL_PAGE_SIZE, page),
    enabled,
    placeholderData: keepPreviousData,
  });
}

function useInvalidateSmells() {
  const queryClient = useQueryClient();
  return (checkID: string) => {
    queryClient.invalidateQueries({ queryKey: smellKeys.summary() });
    queryClient.invalidateQueries({ queryKey: smellKeys.list(checkID) });
    queryClient.invalidateQueries({ queryKey: smellKeys.ignored(checkID) });
  };
}

export function useApplySmell() {
  const queryClient = useQueryClient();
  return useMutation<ApplyResult, Error, { checkID: string; userGameIds: string[] }>({
    mutationFn: ({ checkID, userGameIds }) => smellsApi.applySmell(checkID, userGameIds),
    // A Check's fix writes the Library; Library changed covers Library health.
    onSuccess: () => markLibraryChanged(queryClient),
  });
}

export function useApplyAllSmell() {
  const queryClient = useQueryClient();
  return useMutation<ApplyResult, Error, { checkID: string }>({
    mutationFn: ({ checkID }) => smellsApi.applyAllSmell(checkID),
    // A Check's fix writes the Library; Library changed covers Library health.
    onSuccess: () => markLibraryChanged(queryClient),
  });
}

export function useIgnoreSmell() {
  const invalidate = useInvalidateSmells();
  return useMutation<{ ignored: number }, Error, { checkID: string; userGameIds: string[] }>({
    mutationFn: ({ checkID, userGameIds }) => smellsApi.ignoreSmell(checkID, userGameIds),
    onSuccess: (_res, { checkID }) => invalidate(checkID),
  });
}

export function useRestoreSmell() {
  const invalidate = useInvalidateSmells();
  return useMutation<{ restored: number }, Error, { checkID: string; userGameIds: string[] }>({
    mutationFn: ({ checkID, userGameIds }) => smellsApi.restoreSmell(checkID, userGameIds),
    onSuccess: (_res, { checkID }) => invalidate(checkID),
  });
}
