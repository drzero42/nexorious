import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import * as settingsApi from '@/api/settings';
import { priceTrackingKeys } from './use-price-tracking';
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
    // One save at a time: the server reads the row and writes it back, so two at
    // once could undo each other.
    scope: { id: 'settings' },
    onMutate: currentSession,
    onSuccess: (updated, patch, session) => {
      if (!isCurrentSession(session)) return;
      queryClient.setQueryData(settingsKey, updated);
      if (patch.dealRegion !== undefined) {
        // The tracked prices are looked up again in the new region.
        void queryClient.invalidateQueries({ queryKey: priceTrackingKeys.games() });
      }
    },
  });
}
