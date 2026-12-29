import { useRouterState } from '@tanstack/react-router';
import { userGameIdOf } from '@/components/command-menu/current-game';
import { useUserGame } from '@/hooks/use-games';

// `/admin` matches only itself: its children are items of their own.
function matchesPath(href: string, pathname: string): boolean {
  if (pathname === href) return true;
  if (href === '/admin' || href === '/') return false;
  return pathname.startsWith(href.endsWith('/') ? href : `${href}/`);
}

/** The longest of `navHrefs` that `pathname` is at or under, if any. */
function longestMatch(pathname: string, navHrefs: readonly string[]): string | undefined {
  let best: string | undefined;
  for (const href of navHrefs) {
    if (matchesPath(href, pathname) && (best === undefined || href.length > best.length)) {
      best = href;
    }
  }
  return best;
}

/**
 * The href of the one navigation item to highlight, if any: the longest that
 * matches the current path. A user game's page and Edit page belong to the
 * Wishlist or the Library, whichever the game is in, and to neither while that
 * is not known.
 *
 * Call it where the navigation is always mounted, not in a drawer's content:
 * mounting it asks again for a game that failed to load.
 */
export function useActiveNavHref(navHrefs: readonly string[]): string | undefined {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const userGameId = userGameIdOf(pathname);
  const { data: game, error } = useUserGame(userGameId);

  if (userGameId === undefined) return longestMatch(pathname, navHrefs);
  // The page shows an error as "not found", even with an older copy cached.
  if (error || !game) return undefined;
  return game.is_wishlisted ? '/wishlist' : '/games';
}
