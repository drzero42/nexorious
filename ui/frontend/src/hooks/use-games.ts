import {
  mutationOptions,
  MutationObserver,
  useIsMutating,
  useMutation,
  useMutationState,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query';
import * as gamesApi from '@/api/games';
import type {
  GetUserGamesParams,
  UserGameCreateData,
  UserGameUpdateData,
  UserGamesListResponse,
  BulkUpdateData,
  BulkUpdateResult,
  BulkDeleteResult,
  FilterOptions,
} from '@/api/games';
import type {
  UserGame,
  IGDBGameCandidate,
  IGDBSearchShow,
  Game,
  GameId,
  UserGamePlatform,
  GameDlcInfo,
  GameVersionsInfo,
} from '@/types';
import { markLibraryChanged } from './stale-views';

// Query Keys

export const gameKeys = {
  all: ['userGames'] as const,
  lists: () => [...gameKeys.all, 'list'] as const,
  list: (params?: GetUserGamesParams) => [...gameKeys.lists(), params] as const,
  details: () => [...gameKeys.all, 'detail'] as const,
  detail: (id: string) => [...gameKeys.details(), id] as const,
  dlc: (id: string) => [...gameKeys.all, 'dlc', id] as const,
  versions: (id: string) => [...gameKeys.all, 'versions', id] as const,
  stats: () => [...gameKeys.all, 'stats'] as const,
  filterOptions: () => [...gameKeys.all, 'filterOptions'] as const,
  active: () => [...gameKeys.all, 'active'] as const,
  // Results from IGDB, which carry the user's own entry for each game.
  igdb: ['igdb'] as const,
  igdbSearch: (query: string) => [...gameKeys.igdb, 'search', query] as const,
  igdbById: (id: number) => [...gameKeys.igdb, 'byId', id] as const,
  igdbDlc: (id: number) => [...gameKeys.igdb, 'dlc', id] as const,
};

// Query Hooks

export function useUserGames(params?: GetUserGamesParams) {
  return useQuery<UserGamesListResponse, Error>({
    queryKey: gameKeys.list(params),
    queryFn: () => gamesApi.getUserGames(params),
  });
}

export function useUserGame(id: string | undefined) {
  return useQuery<UserGame, Error>({
    queryKey: gameKeys.detail(id ?? ''),
    queryFn: () => gamesApi.getUserGame(id!),
    enabled: !!id,
  });
}

/** The DLC of a user game's game that the user added and, for a DLC, its parent game. */
export function useUserGameDlc(id: string | undefined) {
  return useQuery<GameDlcInfo, Error>({
    queryKey: gameKeys.dlc(id ?? ''),
    queryFn: () => gamesApi.getUserGameDlc(id!),
    enabled: !!id,
  });
}

/** What a user game's page shows about its versions, remakes and remasters. */
export function useUserGameVersions(id: string | undefined) {
  return useQuery<GameVersionsInfo, Error>({
    queryKey: gameKeys.versions(id ?? ''),
    queryFn: () => gamesApi.getUserGameVersions(id!),
    enabled: !!id,
  });
}

/**
 * A game's DLC as IGDB lists it, for the Add DLC dialog. It asks IGDB only
 * while enabled, i.e. while the dialog is open.
 */
export function useIGDBDlc(igdbId: number, enabled: boolean) {
  return useQuery<IGDBGameCandidate[], Error>({
    queryKey: gameKeys.igdbDlc(igdbId),
    queryFn: () => gamesApi.getIGDBDlc(igdbId),
    enabled,
    retry: false,
  });
}

/**
 * Searches IGDB by name. The IGDB-ID query inference lives on the backend
 * (issue #1153): the server treats "igdb:NNNN" (case-insensitive) as a pure ID
 * lookup and a bare "NNNN" as an ID lookup merged with a name search (ID match
 * pinned first), so every front-end behaves identically. The hook just forwards
 * the query.
 *
 * Enabled for 3+ character queries, plus any purely-numeric query so a short
 * bare IGDB id (e.g. "12") still triggers a lookup.
 */
export function useSearchIGDB(
  query: string,
  options?: { limit?: number; externalGameId?: string; show?: IGDBSearchShow },
) {
  const limit = options?.limit;
  const externalGameId = options?.externalGameId;
  const show = options?.show;
  const enabled = query.length >= 3 || /^\d+$/.test(query);

  return useQuery<IGDBGameCandidate[], Error>({
    queryKey: [...gameKeys.igdbSearch(query), externalGameId ?? null, show ?? null] as const,
    queryFn: () => gamesApi.searchIGDB(query, limit, externalGameId, show),
    enabled,
  });
}

/**
 * Used as a fallback on the confirm page when sessionStorage is empty (e.g. page reload).
 */
export function useIGDBGameByID(igdbId: number | null) {
  return useQuery<IGDBGameCandidate[], Error>({
    queryKey: gameKeys.igdbById(igdbId ?? 0),
    queryFn: () => gamesApi.getGameByIGDBId(igdbId!),
    enabled: igdbId !== null,
  });
}

export function useCollectionStats() {
  return useQuery({
    queryKey: gameKeys.stats(),
    queryFn: () => gamesApi.getCollectionStats(),
  });
}

/**
 * Returns genres, game modes, themes, and player perspectives from the user's collection.
 */
export function useFilterOptions() {
  return useQuery<FilterOptions, Error>({
    queryKey: gameKeys.filterOptions(),
    queryFn: () => gamesApi.getFilterOptions(),
    staleTime: 5 * 60 * 1000, // 5 minutes
  });
}

/**
 * Used for the "Currently Playing" dashboard section. Fetches in-progress and
 * replay games in a single multi-status call (the play-status filter accepts an
 * array since #976). perPage is 100 to preserve the combined cap of the former
 * two-call shape (50 in-progress + 50 replay).
 */
export function useActiveGames() {
  return useQuery<UserGamesListResponse, Error>({
    queryKey: gameKeys.active(),
    queryFn: () => gamesApi.getUserGames({ status: ['in_progress', 'replay'], perPage: 100 }),
    staleTime: 5 * 60 * 1000, // 5 minutes
  });
}

/**
 * Disabled by default - call refetch() to trigger.
 */
export function useUserGameIds(params?: GetUserGamesParams, options?: { enabled?: boolean }) {
  return useQuery<string[], Error>({
    queryKey: [...gameKeys.lists(), 'ids', params] as const,
    queryFn: () => gamesApi.getUserGameIds(params),
    enabled: options?.enabled ?? false,
  });
}

// Mutation Hooks
//
// Each mutation that writes the Library names it (markLibraryChanged); the
// stale-views module decides which cached views that makes stale.

export function useCreateUserGame() {
  const queryClient = useQueryClient();

  return useMutation<UserGame, Error, UserGameCreateData>({
    mutationFn: (data: UserGameCreateData) => gamesApi.createUserGame(data),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useUpdateUserGame() {
  const queryClient = useQueryClient();

  return useMutation<UserGame, Error, { id: string; data: UserGameUpdateData }>({
    mutationFn: ({ id, data }) => gamesApi.updateUserGame(id, data),
    onSuccess: (updatedGame, { id }) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(id), updatedGame);
    },
  });
}

/** The key of the changes the Command menu and the shortcuts make to a game. */
export const changeUserGameKey = (id: string) => ['changeUserGame', id] as const;

function changeUserGameOptions(queryClient: QueryClient, id: string) {
  const mutationKey = changeUserGameKey(id);
  return mutationOptions<UserGame, Error, UserGameUpdateData>({
    mutationKey,
    scope: { id: mutationKey.join(':') },
    mutationFn: (data) => gamesApi.updateUserGame(id, data),
    onSuccess: (updatedGame) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(id), updatedGame);
    },
  });
}

/**
 * Changes a game from the Command menu. All its changes to a game run one after
 * another, so a late answer never puts older data in the cache.
 */
export function useChangeUserGame(id: string) {
  return useMutation(changeUserGameOptions(useQueryClient(), id));
}

/** Loves a game, or unloves it: a change as `useChangeUserGame` makes, to any game. */
export function useToggleLoved(): (game: UserGame) => Promise<UserGame> {
  const queryClient = useQueryClient();
  return (game) => {
    // What the changes still being saved make it.
    const pending = queryClient
      .getMutationCache()
      .findAll({ mutationKey: changeUserGameKey(game.id), status: 'pending' })
      .map((m) => (m.state.variables as UserGameUpdateData | undefined)?.isLoved)
      .filter((isLoved) => isLoved !== undefined)
      .at(-1);
    const change = new MutationObserver(queryClient, changeUserGameOptions(queryClient, game.id));
    return change.mutate({ isLoved: !(pending ?? game.is_loved) });
  };
}

/** Whether changes made to a game from the Command menu or by shortcut are still being saved. */
export function useIsChangingUserGame(id: string): boolean {
  return useIsMutating({ mutationKey: changeUserGameKey(id) }) > 0;
}

/** A change to a game's Copies: one added, one removed, or some of what one has. */
export type CopyChange =
  | { add: gamesApi.UserGamePlatformData }
  | { remove: string }
  | { copyId: string; set: Partial<gamesApi.UserGamePlatformData> };

/**
 * Changes a game's Copies from the Command menu, in turn with its other
 * changes to the game. A change lasts until the game is fetched anew: the
 * server may change its play status with the hours, and the Edit form must not
 * start from the old one. `adding` holds the Copies not saved yet.
 */
export function useChangeUserGameCopies(userGameId: string) {
  const queryClient = useQueryClient();
  const changeKey = changeUserGameKey(userGameId);
  const mutationKey = [...changeKey, 'copy'];
  const refetchGame = () =>
    queryClient.invalidateQueries({
      queryKey: gameKeys.detail(userGameId),
      refetchType: 'all',
    });

  const { mutateAsync: changeCopies } = useMutation<unknown, Error, CopyChange>({
    mutationKey,
    scope: { id: changeKey.join(':') },
    mutationFn: (change) => {
      if ('add' in change) return gamesApi.addPlatformToUserGame(userGameId, change.add);
      if ('remove' in change) {
        return gamesApi.removePlatformFromUserGame(userGameId, change.remove);
      }
      return gamesApi.updatePlatformAssociation(userGameId, change.copyId, change.set);
    },
    onSuccess: () => {
      markLibraryChanged(queryClient);
      return refetchGame();
    },
    onError: () => {
      void refetchGame();
    },
  });
  const adding = useMutationState({
    filters: { mutationKey, status: 'pending' },
    select: (mutation) => mutation.state.variables as CopyChange,
  }).flatMap((change) => ('add' in change ? [change.add] : []));

  return { changeCopies, adding };
}

export function useDeleteUserGame() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (id: string) => gamesApi.deleteUserGame(id),
    onSuccess: (_data, id) => {
      // Remove the deleted game's detail first, so marking the Library changed
      // does not refetch it.
      queryClient.removeQueries({ queryKey: gameKeys.detail(id) });
      markLibraryChanged(queryClient);
    },
  });
}

export function useImportFromIGDB() {
  return useMutation<Game, Error, { igdbId: GameId }>({
    mutationFn: ({ igdbId }) => gamesApi.importFromIGDB(igdbId),
  });
}

export function useBulkUpdateUserGames() {
  const queryClient = useQueryClient();

  return useMutation<BulkUpdateResult, Error, { ids: string[]; updates: BulkUpdateData }>({
    mutationFn: ({ ids, updates }) => gamesApi.bulkUpdateUserGames(ids, updates),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useBulkDeleteUserGames() {
  const queryClient = useQueryClient();

  return useMutation<BulkDeleteResult, Error, string[]>({
    mutationFn: (ids: string[]) => gamesApi.bulkDeleteUserGames(ids),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useAddPlatformToUserGame() {
  const queryClient = useQueryClient();

  return useMutation<
    UserGamePlatform,
    Error,
    { userGameId: string; data: gamesApi.UserGamePlatformData }
  >({
    mutationFn: ({ userGameId, data }) => gamesApi.addPlatformToUserGame(userGameId, data),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useUpdatePlatformAssociation() {
  const queryClient = useQueryClient();

  return useMutation<
    UserGamePlatform,
    Error,
    {
      userGameId: string;
      platformAssociationId: string;
      data: gamesApi.UserGamePlatformData;
    }
  >({
    mutationFn: ({ userGameId, platformAssociationId, data }) =>
      gamesApi.updatePlatformAssociation(userGameId, platformAssociationId, data),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}

export function useMoveToLibrary() {
  const queryClient = useQueryClient();

  return useMutation<
    UserGame,
    Error,
    { userGameId: string; platforms: gamesApi.UserGamePlatformData[] }
  >({
    mutationFn: ({ userGameId, platforms }) => gamesApi.moveToLibrary(userGameId, platforms),
    onSuccess: (updated, { userGameId }) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(userGameId), updated);
    },
  });
}

export function useSetCustomCover() {
  const queryClient = useQueryClient();

  return useMutation<UserGame, Error, { userGameId: string; file: File }>({
    mutationFn: ({ userGameId, file }) => gamesApi.setCustomCover(userGameId, file),
    onSuccess: (updated, { userGameId }) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(userGameId), updated);
    },
  });
}

export function useRemoveCustomCover() {
  const queryClient = useQueryClient();

  return useMutation<UserGame, Error, string>({
    mutationFn: (userGameId) => gamesApi.removeCustomCover(userGameId),
    onSuccess: (updated, userGameId) => {
      markLibraryChanged(queryClient);
      queryClient.setQueryData(gameKeys.detail(userGameId), updated);
    },
  });
}

export function useRemovePlatformFromUserGame() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, { userGameId: string; platformAssociationId: string }>({
    mutationFn: ({ userGameId, platformAssociationId }) =>
      gamesApi.removePlatformFromUserGame(userGameId, platformAssociationId),
    onSuccess: () => {
      markLibraryChanged(queryClient);
    },
  });
}
