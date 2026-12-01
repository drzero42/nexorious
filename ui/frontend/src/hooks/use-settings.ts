import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import * as settingsApi from '@/api/settings';
import { currentSession, isCurrentSession } from '@/lib/session';
import type { Settings } from '@/types/settings';

export const settingsKey = ['settings'] as const;

export function useSettings() {
  return useQuery<Settings, Error>({
    queryKey: settingsKey,
    queryFn: settingsApi.getSettings,
    staleTime: 5 * 60 * 1000,
  });
}

export function useUpdateSettings() {
  const queryClient = useQueryClient();
  return useMutation<Settings, Error, Partial<Settings>, number>({
    mutationFn: settingsApi.updateSettings,
    onMutate: currentSession,
    onSuccess: (updated, _patch, session) => {
      if (!isCurrentSession(session)) return;
      queryClient.setQueryData(settingsKey, updated);
    },
  });
}
