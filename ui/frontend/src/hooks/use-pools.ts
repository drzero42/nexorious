import { useQuery, useMutation, useMutationState, useQueryClient } from '@tanstack/react-query';
import * as poolsApi from '@/api/pools';
import { getPoolSuggestions, type PoolSuggestionsParams } from '@/api/games';
import type { PoolListItem, PoolDetail, PoolMembership } from '@/types';
import type { UserGamesListResponse } from '@/api/games';
import { gameKeys } from './use-games';

export const poolKeys = {
  all: ['pools'] as const,
  lists: () => [...poolKeys.all, 'list'] as const,
  details: () => [...poolKeys.all, 'detail'] as const,
  detail: (id: string) => [...poolKeys.details(), id] as const,
  // Omit the params element when absent so the broad-invalidation key
  // (`['pools','suggestions',id]`) is a true prefix of the active query key
  // (`[...,id,{sort,page}]`). A trailing `undefined` would NOT partial-match,
  // leaving the suggestions grid stale after add/remove/queue mutations.
  suggestions: (id: string, params?: Omit<PoolSuggestionsParams, 'poolId'>) =>
    params === undefined
      ? ([...poolKeys.all, 'suggestions', id] as const)
      : ([...poolKeys.all, 'suggestions', id, params] as const),
  memberships: (userGameId: string) => [...poolKeys.all, 'memberships', userGameId] as const,
};

export function usePools() {
  return useQuery<PoolListItem[], Error>({
    queryKey: poolKeys.lists(),
    queryFn: poolsApi.getPools,
  });
}

export function usePool(id: string | undefined) {
  return useQuery<PoolDetail, Error>({
    queryKey: poolKeys.detail(id ?? ''),
    queryFn: () => poolsApi.getPool(id!),
    enabled: !!id,
  });
}

export function usePoolSuggestions(params: PoolSuggestionsParams) {
  const { poolId, ...rest } = params;
  return useQuery<UserGamesListResponse, Error>({
    queryKey: poolKeys.suggestions(poolId, rest),
    queryFn: () => getPoolSuggestions(params),
    enabled: !!poolId,
  });
}

export function useGamePoolMemberships(userGameId: string | undefined) {
  return useQuery<PoolMembership[], Error>({
    queryKey: poolKeys.memberships(userGameId ?? ''),
    queryFn: () => poolsApi.getGamePoolMemberships(userGameId!),
    enabled: !!userGameId,
  });
}

export function useCreatePool() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (data: poolsApi.PoolCreateData) => poolsApi.createPool(data),
    onSuccess: () => qc.invalidateQueries({ queryKey: poolKeys.lists() }),
  });
}

// The library's cards show each game's pools (name, colour, place, in pool
// order), so any change to them leaves the library lists stale.
function invalidateLibrary(qc: ReturnType<typeof useQueryClient>) {
  qc.invalidateQueries({ queryKey: gameKeys.lists() });
}

export function useUpdatePool() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: poolsApi.PoolUpdateData }) =>
      poolsApi.updatePool(id, data),
    onSuccess: (_r, { id }) => {
      qc.invalidateQueries({ queryKey: poolKeys.lists() });
      qc.invalidateQueries({ queryKey: poolKeys.detail(id) });
      qc.invalidateQueries({ queryKey: poolKeys.suggestions(id) });
      invalidateLibrary(qc);
    },
  });
}

export function useDeletePool() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => poolsApi.deletePool(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: poolKeys.lists() });
      invalidateLibrary(qc);
    },
  });
}

export function useReorderPools() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => poolsApi.reorderPools(ids),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: poolKeys.lists() });
      invalidateLibrary(qc);
    },
  });
}

// Membership + queue mutations all invalidate the affected pool detail, its
// suggestions, and any open per-game membership query. The components layer
// optimistic queue ordering on top via setQueryData before calling these.
function invalidateMembership(
  qc: ReturnType<typeof useQueryClient>,
  poolId: string,
  userGameId: string,
) {
  qc.invalidateQueries({ queryKey: poolKeys.detail(poolId) });
  qc.invalidateQueries({ queryKey: poolKeys.suggestions(poolId) });
  qc.invalidateQueries({ queryKey: poolKeys.memberships(userGameId) });
  qc.invalidateQueries({ queryKey: poolKeys.lists() });
  invalidateLibrary(qc);
}

export function useAddPoolGame() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ poolId, userGameId }: { poolId: string; userGameId: string }) =>
      poolsApi.addPoolGame(poolId, userGameId),
    onSuccess: (_r, { poolId, userGameId }) => {
      invalidateMembership(qc, poolId, userGameId);
    },
  });
}

// Bulk add many games as candidates in one round-trip (library selection
// toolbar). Invalidates every per-game membership query in one pass rather than
// per id, since the selection can be the whole library.
export function useBulkAddPoolGames() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ poolId, userGameIds }: { poolId: string; userGameIds: string[] }) =>
      poolsApi.bulkAddPoolGames(poolId, userGameIds),
    onSuccess: (_r, { poolId }) => {
      qc.invalidateQueries({ queryKey: poolKeys.detail(poolId) });
      qc.invalidateQueries({ queryKey: poolKeys.suggestions(poolId) });
      qc.invalidateQueries({ queryKey: [...poolKeys.all, 'memberships'] });
      qc.invalidateQueries({ queryKey: poolKeys.lists() });
      invalidateLibrary(qc);
    },
  });
}

export function useRemovePoolGame() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ poolId, userGameId }: { poolId: string; userGameId: string }) =>
      poolsApi.removePoolGame(poolId, userGameId),
    onSuccess: (_r, { poolId, userGameId }) => {
      invalidateMembership(qc, poolId, userGameId);
    },
  });
}

export function useSetQueue() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ poolId, ids }: { poolId: string; ids: string[] }) =>
      poolsApi.setQueue(poolId, ids),
    onSuccess: (_r, { poolId }) => {
      qc.invalidateQueries({ queryKey: poolKeys.detail(poolId) });
      qc.invalidateQueries({ queryKey: poolKeys.lists() });
      invalidateLibrary(qc);
    },
  });
}

/** A game added to a pool or taken out of it. */
export interface PoolChange {
  poolId: string;
  member: boolean;
}

/**
 * Changes which pools a game is in. The changes to a game run one after
 * another, so the last one made to a pool is the one that stays. `pending`
 * holds the changes not saved yet, oldest first.
 */
export function useChangeGamePool(userGameId: string) {
  const qc = useQueryClient();
  const mutationKey = ['changeGamePool', userGameId];

  const { mutateAsync: changePool } = useMutation<void, Error, PoolChange>({
    mutationKey,
    scope: { id: mutationKey.join(':') },
    mutationFn: ({ poolId, member }) =>
      member
        ? poolsApi.addPoolGame(poolId, userGameId)
        : poolsApi.removePoolGame(poolId, userGameId),
    onSuccess: (_r, { poolId, member }) => {
      invalidateMembership(qc, poolId, userGameId);
      qc.setQueryData<PoolMembership[]>(poolKeys.memberships(userGameId), (old) => {
        const others = old?.filter((m) => m.pool_id !== poolId);
        return member ? others?.concat({ pool_id: poolId, position: null }) : others;
      });
    },
    onError: () => {
      void qc.invalidateQueries({ queryKey: poolKeys.memberships(userGameId) });
    },
  });
  const pending = useMutationState({
    filters: { mutationKey, status: 'pending' },
    select: (mutation) => mutation.state.variables as PoolChange,
  });

  return { changePool, pending };
}
