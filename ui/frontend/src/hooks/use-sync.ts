import { useCallback, useEffect, useRef } from 'react';
import { useQuery, useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import * as syncApi from '@/api/sync';
import { retryJobItem } from '@/api/jobs';
import { jobsKeys } from '@/hooks/use-jobs';
import { SyncStorefront } from '@/types';
import { errorText } from '@/api/error-text';
import { currentSession, isCurrentSession } from '@/lib/session';
import type {
  SyncConfig,
  SyncConfigUpdateData,
  SyncStatus,
  ManualSyncResponse,
  StorefrontConnection,
  AmazonGamesLoginResponse,
  JobItemDetail,
} from '@/types';

// Query Keys

export const syncKeys = {
  all: ['sync'] as const,
  configs: () => [...syncKeys.all, 'configs'] as const,
  config: (platform: SyncStorefront) => [...syncKeys.configs(), platform] as const,
  statuses: () => [...syncKeys.all, 'statuses'] as const,
  status: (platform: SyncStorefront) => [...syncKeys.statuses(), platform] as const,
  connection: (storefront: SyncStorefront) => [...syncKeys.all, 'connection', storefront] as const,
  externalGames: (platform: SyncStorefront) =>
    [...syncKeys.all, 'external-games', platform] as const,
};

// Query Hooks

// The configs carry each store's credentials error, so they refetch on window
// focus (once stale), as the connection-status queries do.
export function useSyncConfigs() {
  return useQuery({
    queryKey: syncKeys.configs(),
    queryFn: () => syncApi.getSyncConfigs(),
    refetchOnWindowFocus: true,
  });
}

export function useSyncConfig(platform: SyncStorefront) {
  return useQuery({
    queryKey: syncKeys.config(platform),
    queryFn: () => syncApi.getSyncConfig(platform),
    refetchOnWindowFocus: true,
  });
}

export function useSyncStatus(platform: SyncStorefront) {
  return useQuery({
    queryKey: syncKeys.status(platform),
    queryFn: () => syncApi.getSyncStatus(platform),
    refetchInterval: (query) => {
      // Poll every 5 seconds if syncing is in progress, otherwise every 30 seconds
      // The baseline 30s polling catches automatic syncs that start in the background
      const data = query.state.data as SyncStatus | undefined;
      return data?.isSyncing ? 5000 : 30000;
    },
  });
}

/**
 * Refetches what shows a store's connection: the sync configs (the list and
 * every store's own, which carry the credentials error) and the store's
 * connection status.
 */
function refreshConnectionState(queryClient: QueryClient, platform: SyncStorefront) {
  queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
  queryClient.invalidateQueries({ queryKey: syncKeys.connection(platform) });
}

/**
 * A callback that refetches a store's connection state, for a page whose
 * connection card connected, reconnected or disconnected the store.
 */
export function useRefreshConnectionState(platform: SyncStorefront) {
  const queryClient = useQueryClient();
  return useCallback(() => refreshConnectionState(queryClient, platform), [queryClient, platform]);
}

/**
 * Whether a newer poll of one store's sync status shows a sync ended, began or
 * was replaced. isSyncing is not compared: the server derives it from
 * activeJobId, so it cannot change without activeJobId changing too.
 */
function syncChangedBetween(prev: SyncStatus, next: SyncStatus): boolean {
  return prev.activeJobId !== next.activeJobId || prev.lastSyncedAt !== next.lastSyncedAt;
}

/**
 * useSyncStatus, plus one refetch of this store's connection state (see
 * refreshConnectionState) whenever a poll shows a sync ended: the job finished, was replaced by another, or the last sync time
 * moved. A sync that ends can have flagged its store's sign-in as rejected, or
 * cleared the flag, and a page already showing the old state must learn that.
 *
 * Steady polls refetch nothing. Limit: a sync that starts and fails entirely
 * between two polls (30 s apart while idle) changes no field the status
 * endpoint reports, so it is not seen here; the page shows it on next load.
 */
export function useSyncStatusRefreshingOnEnd(platform: SyncStorefront) {
  const queryClient = useQueryClient();
  const query = useSyncStatus(platform);
  const { data } = query;
  const prevRef = useRef<{ platform: SyncStorefront; status: SyncStatus } | null>(null);
  useEffect(() => {
    if (!data) return;
    const prev = prevRef.current;
    prevRef.current = { platform, status: data };
    if (!prev || prev.platform !== platform) return;
    if (syncChangedBetween(prev.status, data)) {
      refreshConnectionState(queryClient, platform);
    }
  }, [data, platform, queryClient]);
  return query;
}

/**
 * Returns a map of platform -> status for easy lookup.
 */
export function useSyncStatuses() {
  return {
    steam: useQuery({
      queryKey: syncKeys.status(SyncStorefront.STEAM),
      queryFn: () => syncApi.getSyncStatus(SyncStorefront.STEAM),
      refetchInterval: 10000,
    }),
  };
}

// Mutation Hooks

export function useUpdateSyncConfig() {
  const queryClient = useQueryClient();

  return useMutation<
    SyncConfig,
    Error,
    { storefront: SyncStorefront; data: SyncConfigUpdateData },
    number
  >({
    mutationFn: ({ storefront, data }) => syncApi.updateSyncConfig(storefront, data),
    onMutate: currentSession,
    onSuccess: (updatedConfig, { storefront }, session) => {
      if (!isCurrentSession(session)) return;
      // Update the specific config in cache
      queryClient.setQueryData(syncKeys.config(storefront), updatedConfig);
      // Invalidate the configs list to refetch
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
    },
  });
}

export function useTriggerSync() {
  const queryClient = useQueryClient();

  return useMutation<ManualSyncResponse, Error, SyncStorefront, number>({
    mutationFn: (platform) => syncApi.triggerSync(platform),
    onMutate: currentSession,
    onSuccess: (result, platform, session) => {
      if (!isCurrentSession(session)) return;
      // Optimistically set isSyncing to true and include the jobId from the response
      // This ensures the job progress card can immediately fetch job details
      // without waiting for the next status poll
      queryClient.setQueryData(syncKeys.status(platform), (old: SyncStatus | undefined) => ({
        storefront: old?.storefront ?? platform,
        isSyncing: true,
        lastSyncedAt: old?.lastSyncedAt ?? null,
        activeJobId: result.jobId,
        externalGameCount: old?.externalGameCount ?? 0,
      }));
      // Also invalidate to get fresh data from server
      queryClient.invalidateQueries({ queryKey: syncKeys.status(platform) });
    },
  });
}

/**
 * A storefront's connection status, the same for every storefront: whether a
 * sign-in is stored, its credentials error, the account's name, and whether
 * this server cannot sync the storefront.
 */
export function useConnection(storefront: SyncStorefront, options?: { enabled?: boolean }) {
  return useQuery<StorefrontConnection, Error>({
    queryKey: syncKeys.connection(storefront),
    queryFn: () => syncApi.getConnection(storefront),
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

/**
 * A mutation that changes a store's connection; on success it refetches the
 * store's connection state (see refreshConnectionState).
 */
function useConnectionMutation<TResult, TVariables>(
  storefront: SyncStorefront,
  mutationFn: (variables: TVariables) => Promise<TResult>,
) {
  const queryClient = useQueryClient();
  return useMutation<TResult, Error, TVariables>({
    mutationFn,
    onSuccess: () => refreshConnectionState(queryClient, storefront),
  });
}

export function useConnectSteam() {
  return useConnectionMutation(
    SyncStorefront.STEAM,
    ({ steamId, webApiKey }: { steamId: string; webApiKey: string }) =>
      syncApi.connectSteam(steamId, webApiKey),
  );
}

export function useConnectPlaystationStore() {
  return useConnectionMutation(SyncStorefront.PLAYSTATION_STORE, (npssoToken: string) =>
    syncApi.connectPlaystationStore(npssoToken),
  );
}

export function useConnectEpicGamesStore() {
  return useConnectionMutation(SyncStorefront.EPIC_GAMES_STORE, (authCode: string) =>
    syncApi.connectEpicGamesStore(authCode),
  );
}

export function useConnectGOG() {
  return useConnectionMutation(SyncStorefront.GOG, (authCode: string) =>
    syncApi.connectGOG(authCode),
  );
}

export function useConnectHumble() {
  return useConnectionMutation(SyncStorefront.HUMBLE, (sessionCookie: string) =>
    syncApi.connectHumble(sessionCookie),
  );
}

/**
 * Starts an Amazon sign-in; returns the URL to open and the attempt id.
 */
export function useStartAmazonGamesLogin() {
  return useMutation<AmazonGamesLoginResponse, Error>({
    mutationFn: () => syncApi.startAmazonGamesLogin(),
  });
}

/**
 * Finishes an Amazon sign-in.
 */
export function useConnectAmazonGames() {
  return useConnectionMutation(
    SyncStorefront.AMAZON_GAMES,
    ({ attemptId, redirectUrl }: { attemptId: string; redirectUrl: string }) =>
      syncApi.connectAmazonGames(attemptId, redirectUrl),
  );
}

/**
 * Removes a store's stored sign-in.
 */
export function useDisconnect(storefront: SyncStorefront) {
  return useConnectionMutation(storefront, () => syncApi.disconnect(storefront));
}

export function useResetSyncData() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, SyncStorefront>({
    mutationFn: (platform) => syncApi.resetSyncData(platform),
    onSuccess: (_, platform) => {
      queryClient.invalidateQueries({ queryKey: syncKeys.externalGames(platform) });
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(platform) });
      queryClient.invalidateQueries({ queryKey: syncKeys.status(platform) });
    },
  });
}

// External Games Hooks

export function useExternalGames(platform: SyncStorefront, options?: { refetchInterval?: number }) {
  return useQuery({
    queryKey: syncKeys.externalGames(platform),
    queryFn: () => syncApi.getExternalGames(platform),
    refetchInterval: options?.refetchInterval,
  });
}

/**
 * Invalidates all sync queries and the review badge on success.
 */
export function useSkipExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, onlyThisEdition }: { id: string; onlyThisEdition?: boolean }) =>
      syncApi.skipExternalGame(id, onlyThisEdition),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.all });
      // The review badge follows the storefront list (#1338).
      queryClient.invalidateQueries({ queryKey: jobsKeys.pendingReviewCount() });
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.skipFailed')));
    },
  });
}

/**
 * Invalidates all sync queries and the review badge on success.
 */
export function useUnskipExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, onlyThisEdition }: { id: string; onlyThisEdition?: boolean }) =>
      syncApi.unskipExternalGame(id, onlyThisEdition),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.all });
      // The review badge follows the storefront list (#1338).
      queryClient.invalidateQueries({ queryKey: jobsKeys.pendingReviewCount() });
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.unskipFailed')));
    },
  });
}

/**
 * Invalidates external games query on success.
 */
export function useRetryFailedExternalGames() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation<void, Error, SyncStorefront>({
    mutationFn: (storefront) => syncApi.retryFailedExternalGames(storefront),
    onSuccess: (_, storefront) => {
      queryClient.invalidateQueries({ queryKey: syncKeys.externalGames(storefront) });
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.retryFailedGamesFailed')));
    },
  });
}

/**
 * Retries the failed sync of one External game: its failed Job item.
 * Invalidates the storefront's external games on success.
 */
export function useRetryExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation<
    JobItemDetail,
    Error,
    { storefront: SyncStorefront; gameId: string; jobItemId: string }
  >({
    mutationFn: ({ jobItemId }) => retryJobItem(jobItemId),
    onSuccess: (_, { storefront }) => {
      queryClient.invalidateQueries({ queryKey: syncKeys.externalGames(storefront) });
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.retryGameFailed')));
    },
  });
}

/**
 * Invalidates all sync queries and the review badge on success.
 */
export function useRematchExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      igdbId,
      orphanAction,
      onlyThisEdition,
    }: {
      id: string;
      igdbId: number;
      orphanAction?: 'keep' | 'remove';
      onlyThisEdition?: boolean;
    }) => syncApi.rematchExternalGame(id, igdbId, orphanAction, onlyThisEdition),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.all });
      // The review badge follows the storefront list (#1338).
      queryClient.invalidateQueries({ queryKey: jobsKeys.pendingReviewCount() });
    },
    onError: (err: Error) => {
      // The caller asks keep or remove and repeats the request.
      if (syncApi.isOrphanActionRequired(err)) return;
      toast.error(errorText(err, t('actions.rematchFailed')));
    },
  });
}
