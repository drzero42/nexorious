import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import * as backupApi from '@/api/backup';
import type { BackupConfig, BackupConfigUpdateRequest, BackupInfo } from '@/types';

// How long after a backup is requested the list is refetched; the server writes
// the backup in the background.
const CREATED_BACKUP_SETTLE_MS = 2000;

// Query Keys

const backupKeys = {
  all: ['backups'] as const,
  config: () => [...backupKeys.all, 'config'] as const,
  list: () => [...backupKeys.all, 'list'] as const,
};

// Query Hooks
//
// Scheduled backups land in the background, so each visit refetches.

export function useBackupConfig() {
  return useQuery({
    queryKey: backupKeys.config(),
    queryFn: () => backupApi.getBackupConfig(),
    staleTime: 0,
  });
}

/** Loaded apart from the config, which is fast, so only the list waits on it. */
export function useBackups() {
  return useQuery({
    queryKey: backupKeys.list(),
    queryFn: () => backupApi.listBackups(),
    staleTime: 0,
  });
}

// Mutation Hooks

export function useUpdateBackupConfig() {
  const queryClient = useQueryClient();

  return useMutation<BackupConfig, Error, BackupConfigUpdateRequest>({
    mutationFn: (data) => backupApi.updateBackupConfig(data),
    onSuccess: (updated) => {
      queryClient.setQueryData(backupKeys.config(), updated);
    },
  });
}

export function useCreateBackup() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => backupApi.createBackup(),
    onSuccess: () => {
      setTimeout(() => {
        void queryClient.invalidateQueries({ queryKey: backupKeys.list() });
      }, CREATED_BACKUP_SETTLE_MS);
    },
  });
}

export function useDeleteBackup() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => backupApi.deleteBackup(id),
    onSuccess: (_result, id) => {
      queryClient.setQueryData<BackupInfo[]>(backupKeys.list(), (backups) =>
        backups?.filter((b) => b.id !== id),
      );
      void queryClient.invalidateQueries({ queryKey: backupKeys.list() });
    },
  });
}

/** After a restore that did not restart the server: everything may have changed. */
export function useRefreshBackups() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: backupKeys.all });
}
