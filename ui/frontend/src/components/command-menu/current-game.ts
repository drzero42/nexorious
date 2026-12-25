import { useQuery, type QueryClient } from '@tanstack/react-query';
import { getUserGame, type UserGamesListResponse } from '@/api/games';
import { gameKeys } from '@/hooks/use-games';
import { poolKeys } from '@/hooks/use-pools';
import type { GameReturn } from '@/lib/game-return';
import type { PoolDetail, UserGame } from '@/types';

/** The game the Command menu acts on, fixed when the menu opens. */
export interface CurrentGame {
  id: string;
  /** The game as the list behind the menu shows it, until its own data is here. */
  listed?: UserGame;
  /** The list it is focused in; none when its own page is open. */
  list?: GameReturn;
}

interface Location {
  pathname: string;
  search: object;
}

/** The user game a path is the page of, or the Edit page, if any. */
function gamePageAt(pathname: string): { id: string; editing: boolean } | undefined {
  const [, id, edit] = /^\/games\/([^/]+)(\/edit)?\/?$/.exec(pathname) ?? [];
  return id && id !== 'add' ? { id, editing: edit !== undefined } : undefined;
}

/** The user game whose page or Edit page a path is, if any. */
export function userGameIdOf(pathname: string): string | undefined {
  return gamePageAt(pathname)?.id;
}

/** The Library, the Wishlist or a Pool, when a location is one, to return to. */
export function listAt({ pathname, search }: Location): GameReturn | undefined {
  const path = pathname.replace(/\/$/, '');
  if (path === '/games') {
    return { to: path, search: search as Record<string, string>, label: 'games' };
  }
  if (path === '/wishlist') {
    return { to: path, search: search as Record<string, string>, label: 'wishlist' };
  }
  const poolId = /^\/pools\/([^/]+)$/.exec(path)?.[1];
  return poolId ? { to: '/pools/$id', params: { id: poolId }, label: 'pool' } : undefined;
}

/** A game as last fetched, by itself or in any list. */
export function findFetched(queryClient: QueryClient, id: string): UserGame | undefined {
  const cache = queryClient.getQueryCache();
  const fetched = <T>(queryKey: readonly unknown[], games: (data: T) => UserGame[]) =>
    cache.findAll({ queryKey }).flatMap(({ state }) =>
      state.data
        ? games(state.data as T)
            .filter((game) => game.id === id)
            .map((game) => ({ game, at: state.dataUpdatedAt }))
        : [],
    );
  // The ids of a "select all" are under the lists too, without items.
  const items = (page: UserGamesListResponse) => page.items ?? [];
  return [
    ...fetched<UserGame>(gameKeys.detail(id), (game) => [game]),
    ...fetched(gameKeys.lists(), items),
    ...fetched([...poolKeys.all, 'suggestions'], items),
    ...fetched<PoolDetail>(poolKeys.details(), (pool) => [...pool.queue, ...pool.candidates]),
  ].reduce<{ game: UserGame; at: number } | undefined>(
    (latest, found) => (latest && latest.at >= found.at ? latest : found),
    undefined,
  )?.game;
}

/**
 * The current game: the one whose page is open, or the one with the focus in
 * the Library, the Wishlist or a Pool. None on the Edit page, whose form would
 * overwrite a change made through the menu when it is saved.
 */
export function findCurrentGame(
  location: Location,
  focused: Element | null,
  queryClient: QueryClient,
): CurrentGame | null {
  const page = gamePageAt(location.pathname);
  if (page) return page.editing ? null : { id: page.id };

  const list = listAt(location);
  const id = focused?.closest<HTMLElement>('[data-user-game-id]')?.dataset.userGameId;
  return list && id ? { id, list, listed: findFetched(queryClient, id) } : null;
}

/** The current game's data, fetched anew when the menu opens. */
export function useCurrentGame(current: CurrentGame | null) {
  return useQuery<UserGame, Error>({
    queryKey: gameKeys.detail(current?.id ?? ''),
    queryFn: () => getUserGame(current!.id),
    enabled: current !== null,
    refetchOnMount: 'always',
    placeholderData: current?.listed,
  });
}
