/** The pages G and then a key goes to, by path. */
export const PAGE_SHORTCUTS: Record<string, string> = {
  '/dashboard': 'D',
  '/games': 'L',
  '/wishlist': 'W',
  '/games/add': 'A',
  '/sync': 'S',
  '/tags': 'T',
  '/pools': 'P',
  '/library-health': 'H',
  '/import-export': 'I',
};

/** What a key does to the current game. */
export type GameShortcut = 'status' | 'pools' | 'tags' | 'love' | 'edit';

export const GAME_SHORTCUTS: Record<GameShortcut, string> = {
  status: 'S',
  pools: 'P',
  tags: 'T',
  love: 'L',
  edit: 'E',
};

/** What a key does to the focused Unmatched game. */
export type ReviewShortcut = 'match' | 'skip';

export const REVIEW_SHORTCUTS: Record<ReviewShortcut, string> = {
  match: 'M',
  skip: 'X',
};

export const OVERLAY_SHORTCUT = '?';

/** The keys that go to a page, pressed one after the other; undefined if none do. */
export function pageShortcut(path: string): string[] | undefined {
  const key = PAGE_SHORTCUTS[path];
  return key ? ['G', key] : undefined;
}
