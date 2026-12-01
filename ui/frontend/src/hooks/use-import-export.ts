import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import * as importExportApi from '@/api/import-export';
import { JobType } from '@/types';
import type {
  ImportJobCreatedResponse,
  ExportJobCreatedResponse,
  ExportFormat,
  ImportSourceInfo,
  JobTypeStatus,
  CsvInspectResponse,
  CsvMapping,
} from '@/types';
import { currentSession, isCurrentSession } from '@/lib/session';
import { jobsKeys } from './use-jobs';

// Query Keys

export const importExportKeys = {
  all: ['import-export'] as const,
  jobs: () => [...importExportKeys.all, 'jobs'] as const,
};

// Optimistically mark a job type active so the progress card appears
// immediately, without waiting for the next status poll. Mirrors useTriggerSync.
// Skipped once the session the request started in has ended (lib/session.ts).
function markJobTypeActive(
  queryClient: ReturnType<typeof useQueryClient>,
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
  queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(jobType) });
}

// Import Mutation Hooks

/**
 * Non-interactive import that trusts IGDB IDs.
 */
export function useImportNexorious() {
  const queryClient = useQueryClient();
  return useMutation<ImportJobCreatedResponse, Error, File, number>({
    mutationFn: (file) => importExportApi.importNexoriousJson(file),
    onMutate: currentSession,
    onSuccess: (result, _vars, session) => {
      markJobTypeActive(queryClient, JobType.IMPORT, result.job_id, session);
    },
  });
}

/** Fetch the registry of mapper-based import sources. */
export function useImportSources() {
  return useQuery<ImportSourceInfo[]>({
    queryKey: [...importExportKeys.all, 'sources'],
    queryFn: () => importExportApi.fetchImportSources(),
    staleTime: Infinity,
  });
}

/** Generic import upload for a registered source slug. */
export function useImportSource() {
  const queryClient = useQueryClient();
  return useMutation<ImportJobCreatedResponse, Error, { slug: string; file: File }, number>({
    mutationFn: ({ slug, file }) => importExportApi.importFromSource(slug, file),
    onMutate: currentSession,
    onSuccess: (result, _vars, session) => {
      markJobTypeActive(queryClient, JobType.IMPORT, result.job_id, session);
    },
  });
}

/** Inspect a CSV file to drive the mapping dialog. */
export function useInspectCsv() {
  return useMutation<CsvInspectResponse, Error, File>({
    mutationFn: (file) => importExportApi.inspectCsv(file),
  });
}

/** Import a CSV with a chosen format ('generic' + a user mapping, or a preset slug). */
export function useImportCsv() {
  const queryClient = useQueryClient();
  return useMutation<
    ImportJobCreatedResponse,
    Error,
    { file: File; format: string; mapping: CsvMapping },
    number
  >({
    mutationFn: ({ file, format, mapping }) => importExportApi.importCsv(file, format, mapping),
    onMutate: currentSession,
    onSuccess: (result, _vars, session) => {
      markJobTypeActive(queryClient, JobType.IMPORT, result.job_id, session);
    },
  });
}

// Export Mutation Hooks

/**
 * Returns the job ID for tracking progress.
 */
export function useExportCollection() {
  const queryClient = useQueryClient();
  return useMutation<ExportJobCreatedResponse, Error, ExportFormat, number>({
    mutationFn: (format) => {
      if (format === 'json') {
        return importExportApi.exportCollectionJson();
      }
      return importExportApi.exportCollectionCsv();
    },
    onMutate: currentSession,
    onSuccess: (result, _vars, session) => {
      markJobTypeActive(queryClient, JobType.EXPORT, result.job_id, session);
    },
  });
}

export function useDownloadExport() {
  return useMutation<{ blob: Blob; filename: string }, Error, string>({
    mutationFn: (jobId) => importExportApi.downloadExport(jobId),
    onSuccess: ({ blob, filename }) => {
      importExportApi.triggerBlobDownload(blob, filename);
    },
  });
}
