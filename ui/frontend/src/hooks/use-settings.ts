import { useQuery, useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query';
import * as settingsApi from '@/api/settings';
import type { Settings } from '@/types/settings';

export const settingsKey = ['settings'] as const;

type SettingsQuery = ReturnType<typeof findSettingsQuery>;

function findSettingsQuery(queryClient: QueryClient) {
  return queryClient.getQueryCache().find<Settings>({ queryKey: settingsKey, exact: true });
}

export function useSettings() {
  return useQuery<Settings, Error>({
    queryKey: settingsKey,
    queryFn: settingsApi.getSettings,
    staleTime: 5 * 60 * 1000,
  });
}

export function useUpdateSettings() {
  const queryClient = useQueryClient();
  return useMutation<Settings, Error, Partial<Settings>, SettingsQuery | undefined>({
    mutationFn: settingsApi.updateSettings,
    onMutate: () => findSettingsQuery(queryClient),
    // Write only into the settings the save started from. A save that finishes
    // after sign-out cleared the cache would otherwise put this user's settings
    // back, or overwrite the next user's.
    onSuccess: (updated, _patch, savedFrom) => {
      if (savedFrom && findSettingsQuery(queryClient) === savedFrom) {
        queryClient.setQueryData(settingsKey, updated);
      }
    },
  });
}
