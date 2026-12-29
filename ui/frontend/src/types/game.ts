import type { PriceSummary } from './price-tracking';
import type { Platform, Storefront } from './platform';

// Branded types for type-safe IDs
export type GameId = number & { readonly __brand: 'GameId' };
export type UserGameId = string & { readonly __brand: 'UserGameId' };

// Type guard for game IDs
function isGameId(value: unknown): value is GameId {
  return typeof value === 'number' && Number.isInteger(value) && value > 0;
}

// Convert a value to GameId with validation
export function toGameId(value: unknown): GameId {
  if (typeof value === 'string') {
    const parsed = parseInt(value, 10);
    if (!isNaN(parsed) && isGameId(parsed)) {
      return parsed as GameId;
    }
  } else if (isGameId(value)) {
    return value as GameId;
  }
  throw new Error(`Invalid game ID: ${value}`);
}

export enum OwnershipStatus {
  OWNED = 'owned',
  BORROWED = 'borrowed',
  RENTED = 'rented',
  SUBSCRIPTION = 'subscription',
  NO_LONGER_OWNED = 'no_longer_owned',
}

export enum PlayStatus {
  NOT_STARTED = 'not_started',
  IN_PROGRESS = 'in_progress',
  COMPLETED = 'completed',
  MASTERED = 'mastered',
  DOMINATED = 'dominated',
  SHELVED = 'shelved',
  DROPPED = 'dropped',
  NOT_INTERESTED = 'not_interested',
  REPLAY = 'replay',
}

/**
 * Selection mode for bulk game selection.
 * - manual: Individual games selected by clicking
 * - all-visible: All currently loaded games selected
 * - all-collection: All games in collection selected (fetched from API)
 */
export type SelectionMode = 'manual' | 'all-visible' | 'all-collection';

export interface Game {
  id: GameId;
  title: string;
  description?: string;
  genre?: string;
  developer?: string;
  publisher?: string;
  release_date?: string;
  cover_art_url?: string;
  rating_average?: number;
  rating_count: number;
  game_metadata?: string;
  howlongtobeat_main?: number;
  howlongtobeat_extra?: number;
  howlongtobeat_completionist?: number;
  igdb_slug?: string;
  /** The IDs of the platforms IGDB lists: read with storedIgdbPlatformIds. */
  igdb_platform_ids?: string | null;
  igdb_platform_names?: string;
  game_modes?: string;
  themes?: string;
  player_perspectives?: string;
  /** IGDB's game type (0 Main Game, 1 DLC, 2 Expansion, 6 Episode, ...). */
  igdb_game_type?: number | null;
  /** The IGDB id of the game a DLC belongs to. */
  igdb_parent_game_id?: number | null;
  created_at: string;
  updated_at: string;
}

/** The REST API's games vs. DLC facet; absent lists both. */
export type GameKind = 'game' | 'dlc';

/**
 * The library page's games vs. DLC choice. Absent lists only games, the
 * default; 'all' lists games and DLC.
 */
export type LibraryKind = 'dlc' | 'all';

/** The user's library entry for a related game (a DLC or its parent). */
interface DlcLibraryEntry {
  user_game_id: UserGameId;
  play_status: PlayStatus;
  is_wishlisted: boolean;
}

/** One DLC of a game that the user has added, with their entry for it. */
export interface GameDlc {
  igdb_id: number;
  title: string;
  cover_art_url: string | null;
  release_date: string | null;
  game_type: number | null;
  library: DlcLibraryEntry;
  /** The platforms of the user's copies, each once; empty on the wishlist. */
  platforms: string[];
}

/**
 * A game's DLC that the user has added and, for a DLC, its parent game, all
 * read from the database. has_dlc says whether IGDB listed any DLC of the game
 * when it was last fetched, and igdb_configured whether Add DLC can look the
 * game's DLC up on IGDB.
 */
export interface GameDlcInfo {
  parent: { igdb_id: number; title: string | null; library: DlcLibraryEntry | null } | null;
  dlc: GameDlc[];
  has_dlc: boolean;
  igdb_configured: boolean;
}

/** One of the user's games in the library, as a game's page lists it (#2018). */
export interface GameVersionEntry {
  user_game_id: UserGameId;
  igdb_id: number;
  title: string;
  cover_art_url: string | null;
  release_date: string | null;
  game_type: number | null;
  play_status: PlayStatus;
  /** The user's copies: each platform and its storefront. */
  platforms: { platform: string; storefront: string | null }[];
}

/**
 * What a game's page shows about its versions, read from the database: the
 * user's other versions of the game, their remakes and remasters of it, and
 * for a remake or remaster (game_type 8 or 9) the game it remakes: the user's
 * versions of it, or when they have none, its title and IGDB slug.
 */
export interface GameVersionsInfo {
  other_versions: GameVersionEntry[];
  remakes: GameVersionEntry[];
  remake_of: {
    game_type: number;
    versions: GameVersionEntry[];
    title: string | null;
    igdb_slug: string | null;
  } | null;
}

export interface UserGamePlatform {
  id: string;
  platform?: string;
  storefront?: string;
  platform_details?: Platform;
  storefront_details?: Storefront;
  store_url?: string;
  /** A search on the store, sent only when store_url is absent (#2009). */
  store_search_url?: string;
  is_available: boolean;
  hours_played: number;
  achievements_unlocked?: number | null;
  achievements_total?: number | null;
  ownership_status: OwnershipStatus;
  acquired_date?: string;
  created_at: string;
}

export interface Tag {
  id: string;
  user_id: string;
  name: string;
  color: string | null;
  created_at: string;
  updated_at: string;
  game_count?: number;
}

/** One pool a listed game is in. */
export interface UserGamePool {
  id: string;
  name: string;
  color: string | null;
  /** The game's place in the pool's Queue from 1 (Play Next); null for a Candidate. */
  queue_position: number | null;
}

export interface UserGame {
  id: UserGameId;
  game: Game;
  /** Whose cover game.cover_art_url is: the user's own, IGDB's, or none. */
  cover_source: 'custom' | 'igdb' | 'none';
  personal_rating?: number | null;
  is_loved: boolean;
  play_status: PlayStatus;
  is_wishlisted: boolean;
  hours_played: number;
  personal_notes?: string;
  platforms: UserGamePlatform[];
  tags?: Tag[];
  /** Present only on GET /api/user-games?pool=:id responses. */
  pool_membership?: 'queued' | 'candidate';
  /** The game's pools in pool order; present only on GET /api/user-games. */
  pools?: UserGamePool[];
  /**
   * How many versions of the game the user owns, set by the library list
   * when it shows each game once (#2018).
   */
  versions_owned?: number;
  /** The game's tracked prices; only in the Wishlist, for a tracked game. */
  price_summary?: PriceSummary;
  /**
   * The game's Achievement progress: the counts of its Copy with the highest
   * share unlocked (the server's rule), or null when no Copy has counts.
   */
  achievement_progress?: AchievementProgress | null;
  created_at: string;
  updated_at: string;
}

/**
 * The achievement facets of the library list and a pool card, under the API's
 * names. Each bound is inclusive, and any of them keeps only games with
 * Achievement progress. There is no has_achievements false.
 */
export interface AchievementFacets {
  has_achievements?: true;
  achievements_missing_min?: number;
  achievements_missing_max?: number;
  achievement_pct_min?: number;
  achievement_pct_max?: number;
}

/** A game's achievements unlocked out of its total. */
export interface AchievementProgress {
  unlocked: number;
  total: number;
}

/**
 * Which entries an IGDB search shows (#2097): games leaves out DLC,
 * expansions, packs, mods and updates; dlc shows only DLC and expansions.
 */
export const IGDB_SEARCH_SHOWS = ['games', 'dlc', 'all'] as const;
export type IGDBSearchShow = (typeof IGDB_SEARCH_SHOWS)[number];

export interface IGDBGameCandidate {
  igdb_id: GameId;
  igdb_slug?: string;
  title: string;
  release_date?: string;
  cover_art_url?: string;
  description?: string;
  platforms: string[];
  platform_ids?: number[];
  howlongtobeat_main?: number;
  howlongtobeat_extra?: number;
  howlongtobeat_completionist?: number;
  /**
   * The id of the requesting user's existing library entry for this game, or
   * undefined when the game is not yet in their library. Set by the IGDB search
   * endpoint so the Add Game UI can surface "already in library"/"in wishlist"
   * and link to the detail page instead of re-adding (#856).
   */
  user_game_id?: string;
  /**
   * Set alongside user_game_id. True when the existing entry is wishlist-only;
   * false when it is a regular library entry. Undefined when user_game_id is
   * not set.
   */
  user_game_is_wishlisted?: boolean;
}
