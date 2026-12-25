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
function listAt({ pathname, search }: Location): GameReturn | undefined {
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

/** A game as any list fetched so far has it. */
function findListed(queryClient: QueryClient, id: string): UserGame | undefined {
  const pages = [gameKeys.lists(), [...poolKeys.all, 'suggestions']].flatMap((queryKey) =>
    queryClient.getQueriesData<UserGamesListResponse>({ queryKey }),
  );
  const pools = queryClient.getQueriesData<PoolDetail>({ queryKey: poolKeys.details() });
  return [
    // The ids of a "select all" are under the lists too, without items.
    ...pages.flatMap(([, page]) => page?.items ?? []),
    ...pools.flatMap(([, pool]) => (pool ? [...pool.queue, ...pool.candidates] : [])),
  ].find((game) => game.id === id);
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
  return list && id ? { id, list, listed: findListed(queryClient, id) } : null;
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
