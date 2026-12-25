import type { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { focusGameInList } from './game-list-focus';

/**
 * Labeled referrer for game detail/edit "Back" navigation.
 *
 * Every place that opens a game detail page sets this referrer first, so the
 * detail page's back button can return to the actual origin (Library Health,
 * Wishlist, a Pool, the games list with its filters) rather than always
 * dumping the user back in `/games`.
 */
export interface GameReturn {
  /** Target route path, e.g. `/games`, `/library-health`, `/pools/$id`. */
  to: string;
  /** Route params for parameterized targets (e.g. `{ id }` for `/pools/$id`). */
  params?: Record<string, string>;
  /** Search params to restore (e.g. the games-list filter state). */
  search?: Record<string, string>;
  /**
   * Where the button leads, named by key: it renders `← Back to {label}` with
   * the `games` catalog's returnLabel.<label>, so the text follows the language
   * shown, not the one the caller navigated in. `game` is another game's page
   * and renders its title instead.
   */
  label: GameReturnLabel;
  /** The game's title, for the `game` label. */
  title?: string;
  /**
   * For the `game` label: where that game's page was opened from, which its
   * back button leads to once the user is back on it.
   */
  previous?: GameReturn;
}

const GAME_RETURN_LABELS = ['games', 'wishlist', 'libraryHealth', 'pool'] as const;
type CatalogLabel = (typeof GAME_RETURN_LABELS)[number];
type GameReturnLabel = CatalogLabel | 'game';

function isCatalogLabel(value: unknown): value is CatalogLabel {
  return (GAME_RETURN_LABELS as readonly unknown[]).includes(value);
}

const STORAGE_KEY = 'game_return';

const DEFAULT_RETURN: GameReturn = { to: '/games', label: 'games' };

// Game-to-game hops kept: a user bouncing between a game and its DLC must not
// grow the stored value without end.
const MAX_GAME_HOPS = 10;

/** Persist the referrer before navigating into a game detail/edit page. */
export function setGameReturn(target: GameReturn): void {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(target));
  } catch {
    // sessionStorage may be unavailable (private mode / quota); back nav then
    // falls back to the default, which is acceptable.
  }
}

/**
 * Persist "back to this game" before navigating from a game's page to another
 * game's (a DLC and its game): userGameId and title name the game whose page
 * the user is leaving, and the referrer stored for it is kept to return to
 * after.
 */
export function setReturnToGame(userGameId: string, title: string): void {
  let previous: GameReturn | undefined = getGameReturn(userGameId);
  let hops = 0;
  for (let r: GameReturn | undefined = previous; r?.label === 'game'; r = r.previous) {
    if (++hops >= MAX_GAME_HOPS) {
      previous = undefined;
      break;
    }
  }
  setGameReturn({
    to: '/games/$id',
    params: { id: userGameId },
    label: 'game',
    title,
    ...(previous ? { previous } : {}),
  });
}

/** Drop the stored referrer. Never throws. */
export function clearGameReturn(): void {
  try {
    sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // sessionStorage unavailable: nothing was stored.
  }
}

/** A stored referrer read back, or null when it isn't a valid one. */
function parseReturn(value: unknown): GameReturn | null {
  if (typeof value !== 'object' || value === null) return null;
  const parsed = value as Partial<GameReturn>;
  if (typeof parsed.to !== 'string') return null;
  if (parsed.label === 'game') {
    if (typeof parsed.title !== 'string' || typeof parsed.params?.id !== 'string') return null;
  } else if (!isCatalogLabel(parsed.label)) {
    return null;
  }
  const previous = parsed.label === 'game' ? parseReturn(parsed.previous) : null;
  return {
    to: parsed.to,
    label: parsed.label,
    ...(parsed.params ? { params: parsed.params } : {}),
    ...(parsed.search ? { search: parsed.search } : {}),
    ...(parsed.label === 'game' ? { title: parsed.title } : {}),
    ...(previous ? { previous } : {}),
  };
}

/** Whether r leads to the page of the user game currentGameId. */
function leadsTo(r: GameReturn, currentGameId: string | undefined): boolean {
  return r.label === 'game' && currentGameId !== undefined && r.params?.id === currentGameId;
}

/**
 * Read the stored referrer, defaulting to the games list when absent or
 * unparseable (direct-URL load, refresh, or a malformed value). On a game's
 * page, pass its user game id (currentGameId): a referrer leading back to
 * that same page is skipped for the one stored before it.
 */
export function getGameReturn(currentGameId?: string): GameReturn {
  let r: GameReturn | null;
  try {
    const stored = sessionStorage.getItem(STORAGE_KEY);
    r = stored ? parseReturn(JSON.parse(stored)) : null;
  } catch {
    r = null;
  }
  while (r && leadsTo(r, currentGameId)) r = r.previous ?? null;
  return r ?? DEFAULT_RETURN;
}

/**
 * Navigate to the stored referrer (or the games list when none is set), from
 * the page of currentGameId when on a game's page. Returning to a game stores
 * that game's own referrer, so its back button works in turn; returning to a
 * list gives the focus to the game left.
 */
export function navigateToGameReturn(
  navigate: ReturnType<typeof useNavigate>,
  currentGameId?: string,
): void {
  const target = getGameReturn(currentGameId);
  if (target.label === 'game') {
    if (target.previous) setGameReturn(target.previous);
    else clearGameReturn();
  } else if (currentGameId) {
    focusGameInList(currentGameId);
  }
  const { to, params, search } = target;
  const arg: Record<string, unknown> = { to };
  if (params) arg.params = params;
  if (search) arg.search = search;
  // TanStack's typed route union can't be expressed for a target read from
  // storage at runtime, so the stored navigation is replayed through one cast.
  navigate(arg as Parameters<typeof navigate>[0]);
}

/**
 * The back button's text, `Back to {label}`, for the stored referrer in the
 * language shown; on the page of currentGameId when given.
 */
export function useGameReturnBackText(currentGameId?: string): string {
  const { t } = useTranslation('games');
  const r = getGameReturn(currentGameId);
  const label = r.label === 'game' ? (r.title ?? '') : t(`returnLabel.${r.label}`);
  return t('backTo', { label });
}
