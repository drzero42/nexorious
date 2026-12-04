import { useCallback, useEffect, useRef } from 'react';
import { useQuery, useMutation, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import * as syncApi from '@/api/sync';
import { jobsKeys } from '@/hooks/use-jobs';
import { SyncStorefront } from '@/types';
import { errorText } from '@/api/error-text';
import { currentSession, isCurrentSession } from '@/lib/session';
import type {
  SyncConfig,
  SyncConfigUpdateData,
  SyncStatus,
  ManualSyncResponse,
  SteamVerifyResponse,
  SteamConnectionData,
  EpicGamesStoreConnectResponse,
  EpicGamesStoreConnectionResponse,
  GOGConnectResponse,
  GOGConnectionResponse,
  PlaystationStoreStatusResponse,
  HumbleStatusResponse,
  AmazonGamesLoginResponse,
  AmazonGamesConnectResponse,
  AmazonGamesConnectionResponse,
} from '@/types';

// Query Keys

export const syncKeys = {
  all: ['sync'] as const,
  configs: () => [...syncKeys.all, 'configs'] as const,
  config: (platform: SyncStorefront) => [...syncKeys.configs(), platform] as const,
  statuses: () => [...syncKeys.all, 'statuses'] as const,
  status: (platform: SyncStorefront) => [...syncKeys.statuses(), platform] as const,
  steamConnection: () => [...syncKeys.all, 'steamConnection'] as const,
  epicGamesStoreConnection: () => [...syncKeys.all, 'epicGamesStoreConnection'] as const,
  gogConnection: () => [...syncKeys.all, 'gogConnection'] as const,
  playstationStoreStatus: () => [...syncKeys.all, 'playstationStoreStatus'] as const,
  humbleStatus: () => [...syncKeys.all, 'humbleStatus'] as const,
  amazonGamesConnection: () => [...syncKeys.all, 'amazonGamesConnection'] as const,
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
 * Each store page's own connection-status query, refetched with the configs.
 */
const connectionStatusKeys: Partial<Record<SyncStorefront, readonly unknown[]>> = {
  [SyncStorefront.STEAM]: syncKeys.steamConnection(),
  [SyncStorefront.EPIC_GAMES_STORE]: syncKeys.epicGamesStoreConnection(),
  [SyncStorefront.GOG]: syncKeys.gogConnection(),
  [SyncStorefront.PLAYSTATION_STORE]: syncKeys.playstationStoreStatus(),
  [SyncStorefront.HUMBLE]: syncKeys.humbleStatus(),
  [SyncStorefront.AMAZON_GAMES]: syncKeys.amazonGamesConnection(),
};

/**
 * Refetches what shows a store's connection: the sync configs (the list and
 * every store's own, which carry the credentials error) and the store's
 * connection status.
 */
function refreshConnectionState(queryClient: QueryClient, platform: SyncStorefront) {
  queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
  const queryKey = connectionStatusKeys[platform];
  if (queryKey) {
    queryClient.invalidateQueries({ queryKey });
  }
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

export function useVerifySteamCredentials() {
  return useMutation<SteamVerifyResponse, Error, { steamId: string; webApiKey: string }>({
    mutationFn: ({ steamId, webApiKey }) => syncApi.verifySteamCredentials(steamId, webApiKey),
  });
}

export function useDisconnectSteam() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, void>({
    mutationFn: () => syncApi.disconnectSteam(),
    onSuccess: () => {
      // Invalidate all sync-related queries
      queryClient.invalidateQueries({ queryKey: syncKeys.all });
    },
  });
}

/**
 * Returns connected state, credentialsError flag, and username.
 */
export function useSteamConnection(options?: { enabled?: boolean }) {
  return useQuery<SteamConnectionData, Error>({
    queryKey: syncKeys.steamConnection(),
    queryFn: syncApi.getSteamConnection,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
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

// Epic Auth Hooks

/**
 * Tells the UI whether Epic sync is disabled server-side, connected, or
 * simply not configured.
 */
export function useEpicGamesStoreConnection(options?: { enabled?: boolean }) {
  return useQuery<EpicGamesStoreConnectionResponse, Error>({
    queryKey: syncKeys.epicGamesStoreConnection(),
    queryFn: syncApi.getEpicGamesStoreConnection,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

/**
 * On success, refreshes connection status and the user's sync configs.
 */
export function useConnectEpicGamesStore() {
  const queryClient = useQueryClient();

  return useMutation<EpicGamesStoreConnectResponse, Error, string>({
    mutationFn: (authCode: string) => syncApi.connectEpicGamesStore(authCode),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.EPIC_GAMES_STORE) });
      queryClient.invalidateQueries({ queryKey: syncKeys.epicGamesStoreConnection() });
    },
  });
}

/**
 * Invalidates all Epic-related queries on success.
 */
export function useDisconnectEpicGamesStore() {
  const queryClient = useQueryClient();

  return useMutation<void, Error>({
    mutationFn: syncApi.disconnectEpicGamesStore,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.EPIC_GAMES_STORE) });
      queryClient.invalidateQueries({ queryKey: syncKeys.epicGamesStoreConnection() });
    },
    onError: (error) => {
      console.error('Failed to disconnect Epic:', error);
    },
  });
}

// Amazon Games Auth Hooks

/**
 * Tells the UI whether Amazon Games sync is disabled server-side (nile not
 * installed), connected, or simply not configured.
 */
export function useAmazonGamesConnection(options?: { enabled?: boolean }) {
  return useQuery<AmazonGamesConnectionResponse, Error>({
    queryKey: syncKeys.amazonGamesConnection(),
    queryFn: syncApi.getAmazonGamesConnection,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

/**
 * Starts an Amazon sign-in; returns the URL to open and the attempt id.
 */
export function useStartAmazonGamesLogin() {
  return useMutation<AmazonGamesLoginResponse, Error>({
    mutationFn: syncApi.startAmazonGamesLogin,
  });
}

/**
 * Finishes an Amazon sign-in. On success, refreshes connection status and the
 * user's sync configs.
 */
export function useConnectAmazonGames() {
  const queryClient = useQueryClient();

  return useMutation<AmazonGamesConnectResponse, Error, { attemptId: string; redirectUrl: string }>(
    {
      mutationFn: ({ attemptId, redirectUrl }) =>
        syncApi.connectAmazonGames(attemptId, redirectUrl),
      onSuccess: () => {
        queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
        queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.AMAZON_GAMES) });
        queryClient.invalidateQueries({ queryKey: syncKeys.amazonGamesConnection() });
      },
    },
  );
}

/**
 * Invalidates all Amazon Games queries on success.
 */
export function useDisconnectAmazonGames() {
  const queryClient = useQueryClient();

  return useMutation<void, Error>({
    mutationFn: syncApi.disconnectAmazonGames,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.AMAZON_GAMES) });
      queryClient.invalidateQueries({ queryKey: syncKeys.amazonGamesConnection() });
    },
    onError: (error) => {
      console.error('Failed to disconnect Amazon Games:', error);
    },
  });
}

// GOG Auth Hooks

export function useGOGConnection(options?: { enabled?: boolean }) {
  return useQuery<GOGConnectionResponse, Error>({
    queryKey: syncKeys.gogConnection(),
    queryFn: syncApi.getGOGConnection,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

export function useConnectGOG() {
  const queryClient = useQueryClient();

  return useMutation<GOGConnectResponse, Error, string>({
    mutationFn: (authCode: string) => syncApi.connectGOG(authCode),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.GOG) });
      queryClient.invalidateQueries({ queryKey: syncKeys.gogConnection() });
    },
  });
}

export function useDisconnectGOG() {
  const queryClient = useQueryClient();

  return useMutation<void, Error>({
    mutationFn: syncApi.disconnectGOG,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.GOG) });
      queryClient.invalidateQueries({ queryKey: syncKeys.gogConnection() });
    },
    onError: (error) => {
      console.error('Failed to disconnect GOG:', error);
    },
  });
}

// PSN Auth Hooks

/**
 * Invalidates sync configs and PSN status on success.
 */
export function useConfigurePlaystationStore() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (npssoToken: string) => syncApi.configurePlaystationStore(npssoToken),
    onSuccess: () => {
      // Invalidate sync configs to refresh connection status
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({
        queryKey: syncKeys.config(SyncStorefront.PLAYSTATION_STORE),
      });
      queryClient.invalidateQueries({ queryKey: syncKeys.playstationStoreStatus() });
    },
    onError: (error) => {
      console.error('Failed to configure PSN:', error);
    },
  });
}

/**
 * Cached for 5 minutes.
 */
export function usePlaystationStoreStatus(options?: { enabled?: boolean }) {
  return useQuery<PlaystationStoreStatusResponse, Error>({
    queryKey: syncKeys.playstationStoreStatus(),
    queryFn: syncApi.getPlaystationStoreStatus,
    staleTime: 5 * 60 * 1000, // 5 minutes
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

/**
 * Invalidates all PSN-related queries on success.
 */
export function useDisconnectPlaystationStore() {
  const queryClient = useQueryClient();

  return useMutation<void, Error>({
    mutationFn: syncApi.disconnectPlaystationStore,
    onSuccess: () => {
      // Invalidate all PSN-related queries
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({
        queryKey: syncKeys.config(SyncStorefront.PLAYSTATION_STORE),
      });
      queryClient.invalidateQueries({ queryKey: syncKeys.playstationStoreStatus() });
    },
    onError: (error) => {
      console.error('Failed to disconnect PSN:', error);
    },
  });
}

// Humble Bundle Auth Hooks

/**
 * Connect Humble Bundle. Invalidates sync configs and Humble status on success.
 */
export function useConnectHumble() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (sessionCookie: string) => syncApi.connectHumble(sessionCookie),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.HUMBLE) });
      queryClient.invalidateQueries({ queryKey: syncKeys.humbleStatus() });
    },
    onError: (error) => {
      console.error('Failed to connect Humble Bundle:', error);
    },
  });
}

/**
 * Humble Bundle connection status. Cached for 5 minutes.
 */
export function useHumbleStatus(options?: { enabled?: boolean }) {
  return useQuery<HumbleStatusResponse, Error>({
    queryKey: syncKeys.humbleStatus(),
    queryFn: syncApi.getHumbleStatus,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: true,
    enabled: options?.enabled,
  });
}

/**
 * Disconnect Humble Bundle. Invalidates all Humble-related queries on success.
 */
export function useDisconnectHumble() {
  const queryClient = useQueryClient();

  return useMutation<void, Error>({
    mutationFn: syncApi.disconnectHumble,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: syncKeys.configs() });
      queryClient.invalidateQueries({ queryKey: syncKeys.config(SyncStorefront.HUMBLE) });
      queryClient.invalidateQueries({ queryKey: syncKeys.humbleStatus() });
    },
    onError: (error) => {
      console.error('Failed to disconnect Humble Bundle:', error);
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
