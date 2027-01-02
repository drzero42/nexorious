import { useEffect, useRef } from 'react';
import {
  queryOptions,
  useQuery,
  useMutation,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import * as syncApi from '@/api/sync';
import { retryJobItem } from '@/api/jobs';
import { markDecisionChanged, markLibraryChanged } from './stale-views';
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
  ItchIOLoginResponse,
  NintendoEShopLoginResponse,
  MicrosoftStoreLoginResponse,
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

export function syncStatusQueryOptions(platform: SyncStorefront) {
  return queryOptions({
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

export function useSyncStatus(platform: SyncStorefront) {
  return useQuery(syncStatusQueryOptions(platform));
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
 * Hands a Battle.net library over, which starts its sync: the store has no
 * Connection, so this is the only way one starts.
 */
export function useHandOverBattleNet() {
  const queryClient = useQueryClient();
  const platform = SyncStorefront.BATTLE_NET;

  return useMutation<
    ManualSyncResponse,
    Error,
    { gamesAndSubs: string; classicGames: string },
    number
  >({
    mutationFn: ({ gamesAndSubs, classicGames }) =>
      syncApi.handOverBattleNet(gamesAndSubs, classicGames),
    onMutate: currentSession,
    onSuccess: (result, _texts, session) => {
      if (!isCurrentSession(session)) return;
      // As useTriggerSync: the page shows the sync's progress at once.
      queryClient.setQueryData(syncKeys.status(platform), (old: SyncStatus | undefined) => ({
        storefront: old?.storefront ?? platform,
        isSyncing: true,
        lastSyncedAt: old?.lastSyncedAt ?? null,
        activeJobId: result.jobId,
        externalGameCount: old?.externalGameCount ?? 0,
      }));
      queryClient.invalidateQueries({ queryKey: syncKeys.status(platform) });
    },
  });
}

/**
 * A storefront's connection status, the same for every storefront: whether a
 * sign-in is stored, its credentials error, and the account's name.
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

export function useAddSteamStoreSignIn() {
  return useConnectionMutation(SyncStorefront.STEAM, (refreshToken: string) =>
    syncApi.addSteamStoreSignIn(refreshToken),
  );
}

export function useRemoveSteamStoreSignIn() {
  return useConnectionMutation(SyncStorefront.STEAM, () => syncApi.removeSteamStoreSignIn());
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
 * Starts an itch.io sign-in; returns the itch.io page to open and the attempt id.
 */
export function useStartItchIOLogin() {
  return useMutation<ItchIOLoginResponse, Error>({
    mutationFn: () => syncApi.startItchIOLogin(),
  });
}

/**
 * Finishes an itch.io sign-in with the pasted code.
 */
export function useConnectItchIO() {
  return useConnectionMutation(
    SyncStorefront.ITCH_IO,
    ({ attemptId, authCode }: { attemptId: string; authCode: string }) =>
      syncApi.connectItchIO(attemptId, authCode),
  );
}

/**
 * Starts a Nintendo sign-in; returns Nintendo's page to open and the attempt id.
 */
export function useStartNintendoEShopLogin() {
  return useMutation<NintendoEShopLoginResponse, Error>({
    mutationFn: () => syncApi.startNintendoEShopLogin(),
  });
}

/**
 * Finishes a Nintendo sign-in with the pasted link.
 */
export function useConnectNintendoEShop() {
  return useConnectionMutation(
    SyncStorefront.NINTENDO_ESHOP,
    ({ attemptId, link }: { attemptId: string; link: string }) =>
      syncApi.connectNintendoEShop(attemptId, link),
  );
}

/**
 * Starts a Microsoft Store sign-in; returns the code to enter at Microsoft and the attempt id.
 */
export function useStartMicrosoftStoreLogin() {
  return useMutation<MicrosoftStoreLoginResponse, Error>({
    mutationFn: () => syncApi.startMicrosoftStoreLogin(),
  });
}

/**
 * Asks whether the code of a Microsoft Store sign-in has been entered. Resolves
 * to null while it has not; the connection state is refreshed only once it has.
 */
export function useConnectMicrosoftStore() {
  const queryClient = useQueryClient();
  return useMutation<StorefrontConnection | null, Error, string>({
    mutationFn: (attemptId) => syncApi.connectMicrosoftStore(attemptId),
    onSuccess: (connection) =>
      connection ? refreshConnectionState(queryClient, SyncStorefront.MICROSOFT_STORE) : undefined,
  });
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
      // Resetting removes the storefront's Copies.
      markLibraryChanged(queryClient);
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
 * Waits until the External games on screen are refetched after a decision, so
 * its mutation is pending for as long as the list still shows the old state.
 * Joins the refetch the decision already started.
 */
function externalGamesRefetched(queryClient: QueryClient): Promise<void> {
  return queryClient.refetchQueries(
    { queryKey: [...syncKeys.all, 'external-games'], type: 'active' },
    { cancelRefetch: false },
  );
}

/**
 * Names the decision on success (stale-views). Pending until the list shows it.
 */
export function useSkipExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, onlyThisEdition }: { id: string; onlyThisEdition?: boolean }) =>
      syncApi.skipExternalGame(id, onlyThisEdition),
    onSuccess: () => {
      markDecisionChanged(queryClient, 'skip');
      return externalGamesRefetched(queryClient);
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.skipFailed')));
    },
  });
}

/**
 * Skip the rest: skips the given ids, then says how many the server could not
 * skip. The list refreshes after a failure too: the games of the requests
 * before it were skipped.
 */
export function useSkipExternalGames() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => syncApi.skipExternalGames(ids),
    onSettled: () => {
      markDecisionChanged(queryClient, 'skip');
    },
    onSuccess: (notSkipped) => {
      if (notSkipped.length > 0) {
        toast.error(t('externalGames.skipRest.notSkipped', { count: notSkipped.length }));
      }
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.skipFailed')));
    },
  });
}

/**
 * Names the decision on success (stale-views).
 */
export function useUnskipExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, onlyThisEdition }: { id: string; onlyThisEdition?: boolean }) =>
      syncApi.unskipExternalGame(id, onlyThisEdition),
    onSuccess: () => {
      markDecisionChanged(queryClient, 'unskip');
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.unskipFailed')));
    },
  });
}

/**
 * Unskip all: unskips the given ids, then says how many the server could not
 * unskip. The list refreshes after a failure too: the games of the requests
 * before it were unskipped.
 */
export function useUnskipExternalGames() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => syncApi.unskipExternalGames(ids),
    onSettled: () => {
      markDecisionChanged(queryClient, 'unskip');
    },
    onSuccess: (notUnskipped) => {
      if (notUnskipped.length > 0) {
        toast.error(t('externalGames.unskipAll.notUnskipped', { count: notUnskipped.length }));
      }
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.unskipFailed')));
    },
  });
}

/**
 * Refreshes what a Retry changes on the store's page: its External games and
 * its sync status. A Retry can reopen the store's Sync Job, and the status
 * would otherwise show it only at the next idle poll.
 */
function refreshRetriedStore(queryClient: QueryClient, storefront: SyncStorefront) {
  queryClient.invalidateQueries({ queryKey: syncKeys.externalGames(storefront) });
  queryClient.invalidateQueries({ queryKey: syncKeys.status(storefront) });
}

/**
 * Retries a store's failed External games. Refreshes the store's External
 * games and sync status on success.
 */
export function useRetryFailedExternalGames() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation<void, Error, SyncStorefront>({
    mutationFn: (storefront) => syncApi.retryFailedExternalGames(storefront),
    onSuccess: (_, storefront) => {
      refreshRetriedStore(queryClient, storefront);
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.retryFailedGamesFailed')));
    },
  });
}

/**
 * Retries the failed sync of one External game: its failed Job item.
 * Refreshes the store's External games and sync status on success.
 */
export function useRetryExternalGame() {
  const { t } = useTranslation('sync');
  const queryClient = useQueryClient();
  return useMutation<
    void,
    Error,
    { storefront: SyncStorefront; gameId: string; jobItemId: string }
  >({
    mutationFn: ({ jobItemId }) => retryJobItem(jobItemId),
    onSuccess: (_, { storefront }) => {
      refreshRetriedStore(queryClient, storefront);
    },
    onError: (err: Error) => {
      toast.error(errorText(err, t('actions.retryGameFailed')));
    },
  });
}

/**
 * Names the decision on success (stale-views). Pending until the list shows it.
 */
export function useMatchExternalGame() {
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
      orphanAction?: syncApi.OrphanAction;
      onlyThisEdition?: boolean;
    }) => syncApi.matchExternalGame(id, igdbId, orphanAction, onlyThisEdition),
    onSuccess: () => {
      markDecisionChanged(queryClient, 'match');
      return externalGamesRefetched(queryClient);
    },
    onError: (err: Error) => {
      // The caller asks keep or remove and repeats the request.
      if (syncApi.isOrphanActionRequired(err)) return;
      toast.error(errorText(err, t('actions.matchFailed')));
    },
  });
}
