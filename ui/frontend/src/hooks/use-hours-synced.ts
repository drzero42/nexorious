import { SyncFrequency, SyncStorefront } from '@/types/sync';
import { useSyncConfig } from './use-sync';

/**
 * Tells whether the hours of a Copy on a storefront come from its sync, which
 * would overwrite what the user sets.
 */
export function useHoursSynced(): (storefront: string | null | undefined) => boolean {
  const { data: steam } = useSyncConfig(SyncStorefront.STEAM);
  const steamSyncs = !!steam?.connected && steam.frequency !== SyncFrequency.MANUAL;
  return (storefront) => steamSyncs && storefront === SyncStorefront.STEAM;
}
