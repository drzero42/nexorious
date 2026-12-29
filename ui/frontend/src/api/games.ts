import { api, apiUploadFile } from './client';
import type {
  AchievementFacets,
  UserGame,
  Game,
  GameId,
  PlayStatus,
  OwnershipStatus,
  UserGamePlatform,
  IGDBGameCandidate,
  IGDBSearchShow,
  GameKind,
  GameDlcInfo,
  GameVersionsInfo,
} from '@/types';

// ============================================================================
// API Response Types (snake_case from backend)
// ============================================================================

interface FilterOptionsApiResponse {
  genres: string[];
  game_modes: string[];
  themes: string[];
  player_perspectives: string[];
}

interface UserGameListApiResponse {
  user_games: UserGame[];
  total: number;
  page: number;
  per_page: number;
  pages: number;
}

interface IGDBSearchApiResponse {
  games: IGDBGameCandidate[];
  total: number;
}

// ============================================================================
// Request Parameter Types
// ============================================================================

export interface GetUserGamesParams {
  status?: string[];
  ownershipStatus?: OwnershipStatus;
  platform?: string | string[];
  storefront?: string | string[];
  genre?: string[];
  gameMode?: string[];
  theme?: string[];
  playerPerspective?: string[];
  tags?: string[];
  /** Games in any of these pools (ids). */
  inPool?: string[];
  /** Games in none of the user's pools; ORs with inPool. */
  noPool?: boolean;
  /** Only games or only DLC; absent shows both. */
  kind?: GameKind;
  /** One entry per game, by one of its versions (#2018). */
  onePerGame?: boolean;
  search?: string;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
  page?: number;
  perPage?: number;
  limit?: number;
  isLoved?: boolean;
  ratingMin?: number;
  ratingMax?: number;
  /** The achievement facets, sent under their own names. */
  achievements?: AchievementFacets;
  hasNotes?: boolean;
  fuzzyThreshold?: number;
  wishlist?: boolean;
  /** Only games with a product on target. */
  onTarget?: boolean;
}

export interface UserGameCreateData {
  gameId: GameId;
  playStatus?: PlayStatus;
  personalRating?: number | null;
  isLoved?: boolean;
  isWishlisted?: boolean;
  hoursPlayed?: number;
  personalNotes?: string;
  platforms?: Array<{
    platform: string;
    storefront?: string;
    isAvailable?: boolean;
    hoursPlayed?: number;
    ownershipStatus?: OwnershipStatus;
    acquiredDate?: string;
  }>;
}

export interface UserGameUpdateData {
  personalRating?: number | null;
  isLoved?: boolean;
  playStatus?: PlayStatus;
  hoursPlayed?: number;
  personalNotes?: string;
}

export interface UserGamePlatformData {
  platform: string;
  storefront?: string;
  isAvailable?: boolean;
  hoursPlayed?: number;
  ownershipStatus?: OwnershipStatus;
  acquiredDate?: string;
}

export interface BulkUpdateData {
  playStatus: PlayStatus;
}

export interface BulkUpdateResult {
  updated: number;
}

export interface BulkDeleteResult {
  deleted: number;
}

// ============================================================================
// Response Types
// ============================================================================

export interface UserGamesListResponse {
  items: UserGame[];
  total: number;
  page: number;
  perPage: number;
  pages: number;
}

// ============================================================================
// Helper: Convert camelCase params to snake_case for API
// ============================================================================

/**
 * Helper function to append a value or array of values to URLSearchParams.
 * For arrays, appends each value with the same key (e.g., ?platform=windows&platform=ps5)
 */
function appendParam(
  searchParams: URLSearchParams,
  key: string,
  value: string | string[] | number | boolean | undefined | null,
): void {
  if (value === undefined || value === null) return;

  if (Array.isArray(value)) {
    value.forEach((v) => searchParams.append(key, String(v)));
  } else {
    searchParams.append(key, String(value));
  }
}

/**
 * Build query string for user games API requests.
 * Supports multi-value params by appending the same key multiple times.
 * Returns undefined if no params provided or all params are undefined.
 */
function buildUserGamesQueryParams(params?: GetUserGamesParams): string | undefined {
  if (!params) return undefined;

  const searchParams = new URLSearchParams();

  appendParam(searchParams, 'play_status', params.status);
  appendParam(searchParams, 'ownership_status', params.ownershipStatus);
  appendParam(searchParams, 'platform', params.platform);
  appendParam(searchParams, 'storefront', params.storefront);
  appendParam(searchParams, 'genre', params.genre);
  appendParam(searchParams, 'game_mode', params.gameMode);
  appendParam(searchParams, 'theme', params.theme);
  appendParam(searchParams, 'player_perspective', params.playerPerspective);
  appendParam(searchParams, 'tag', params.tags);
  appendParam(searchParams, 'in_pool', params.inPool);
  if (params.noPool) appendParam(searchParams, 'no_pool', true);
  appendParam(searchParams, 'kind', params.kind);
  if (params.onePerGame) appendParam(searchParams, 'one_per_game', true);
  appendParam(searchParams, 'q', params.search);
  appendParam(searchParams, 'sort_by', params.sortBy);
  appendParam(searchParams, 'sort_order', params.sortOrder);
  appendParam(searchParams, 'page', params.page);
  appendParam(searchParams, 'per_page', params.perPage);
  appendParam(searchParams, 'limit', params.limit);
  appendParam(searchParams, 'is_loved', params.isLoved);
  appendParam(searchParams, 'rating_min', params.ratingMin);
  appendParam(searchParams, 'rating_max', params.ratingMax);
  for (const [key, value] of Object.entries(params.achievements ?? {})) {
    appendParam(searchParams, key, value);
  }
  appendParam(searchParams, 'has_notes', params.hasNotes);
  appendParam(searchParams, 'fuzzy_threshold', params.fuzzyThreshold);
  appendParam(searchParams, 'wishlist', params.wishlist);
  if (params.onTarget) appendParam(searchParams, 'on_target', true);

  const queryString = searchParams.toString();
  return queryString || undefined;
}

// ============================================================================
// API Functions
// ============================================================================

/**
 * Get user's game collection with optional filtering and pagination.
 */
export async function getUserGames(params?: GetUserGamesParams): Promise<UserGamesListResponse> {
  const queryString = buildUserGamesQueryParams(params);
  const path = queryString ? `/user-games?${queryString}` : '/user-games';
  const response = await api.get<UserGameListApiResponse>(path);

  return {
    items: response.user_games,
    total: response.total,
    page: response.page,
    perPage: response.per_page,
    pages: response.pages,
  };
}

/**
 * Get a single user game by ID.
 */
export async function getUserGame(id: string): Promise<UserGame> {
  return api.get<UserGame>(`/user-games/${id}`);
}

/**
 * Get the DLC of a user game's game and, for a DLC, its parent game.
 */
export async function getUserGameDlc(id: string): Promise<GameDlcInfo> {
  return api.get<GameDlcInfo>(`/user-games/${id}/dlc`);
}

/**
 * Get what a user game's page shows about its versions: the user's other
 * versions of its game, their remakes and remasters, and what a remake remakes.
 */
export async function getUserGameVersions(id: string): Promise<GameVersionsInfo> {
  return api.get<GameVersionsInfo>(`/user-games/${id}/versions`);
}

/**
 * Add a game to the user's collection.
 */
export async function createUserGame(data: UserGameCreateData): Promise<UserGame> {
  const requestBody = {
    game_id: data.gameId,
    play_status: data.playStatus,
    personal_rating: data.personalRating,
    is_loved: data.isLoved,
    is_wishlisted: data.isWishlisted,
    hours_played: data.hoursPlayed,
    personal_notes: data.personalNotes,
    platforms: data.platforms?.map((p) => ({
      platform: p.platform,
      storefront: p.storefront,
      is_available: p.isAvailable ?? true,
      hours_played: p.hoursPlayed,
      ownership_status: p.ownershipStatus,
      acquired_date: p.acquiredDate,
    })),
  };

  return api.post<UserGame>('/user-games', requestBody);
}

/**
 * Update a user game entry.
 */
export async function updateUserGame(id: string, data: UserGameUpdateData): Promise<UserGame> {
  const requestBody: Record<string, unknown> = {};

  if (data.personalRating !== undefined) {
    requestBody.personal_rating = data.personalRating;
  }
  if (data.isLoved !== undefined) {
    requestBody.is_loved = data.isLoved;
  }
  if (data.playStatus !== undefined) {
    requestBody.play_status = data.playStatus;
  }
  if (data.hoursPlayed !== undefined) {
    requestBody.hours_played = data.hoursPlayed;
  }
  if (data.personalNotes !== undefined) {
    requestBody.personal_notes = data.personalNotes;
  }

  return api.put<UserGame>(`/user-games/${id}`, requestBody);
}

/**
 * Remove a game from the user's collection.
 */
export async function deleteUserGame(id: string): Promise<void> {
  await api.delete(`/user-games/${id}`);
}

/**
 * Remove all games from the authenticated user's library.
 */
export async function clearLibrary(): Promise<BulkDeleteResult> {
  return api.delete<BulkDeleteResult>('/user-games');
}

/**
 * Search for games in the IGDB database.
 */
export async function searchIGDB(
  query: string,
  limit?: number,
  externalGameId?: string,
  show?: IGDBSearchShow,
): Promise<IGDBGameCandidate[]> {
  const body: {
    query: string;
    limit: number;
    external_game_id?: string;
    show?: IGDBSearchShow;
  } = {
    query,
    limit: limit ?? 10,
  };
  if (externalGameId) {
    body.external_game_id = externalGameId;
  }
  if (show) {
    body.show = show;
  }
  const response = await api.post<IGDBSearchApiResponse>('/games/search/igdb', body);

  return response.games;
}

/**
 * Get a game from IGDB by its ID.
 * Returns the same format as searchIGDB for consistency.
 */
export async function getGameByIGDBId(igdbId: number): Promise<IGDBGameCandidate[]> {
  const response = await api.get<IGDBSearchApiResponse>(`/games/igdb/${igdbId}`);
  return response.games;
}

/**
 * List a game's DLC on IGDB, each marked when the user has added it. A live
 * IGDB lookup: only the Add DLC dialog calls it.
 */
export async function getIGDBDlc(igdbId: number): Promise<IGDBGameCandidate[]> {
  const response = await api.get<IGDBSearchApiResponse>(`/games/igdb/${igdbId}/dlc`);
  return response.games;
}

/**
 * Import a game from IGDB to the database.
 */
export async function importFromIGDB(igdbId: GameId): Promise<Game> {
  return api.post<Game>('/games/igdb-import', { igdb_id: igdbId });
}

/**
 * Bulk update multiple user games. The API only takes a play status.
 */
export async function bulkUpdateUserGames(
  ids: string[],
  updates: BulkUpdateData,
): Promise<BulkUpdateResult> {
  return api.put<BulkUpdateResult>('/user-games/bulk-update', {
    ids,
    updates: { play_status: updates.playStatus },
  });
}

/**
 * Bulk delete multiple user games.
 */
export async function bulkDeleteUserGames(ids: string[]): Promise<BulkDeleteResult> {
  return api.delete<BulkDeleteResult>('/user-games/bulk-delete', {
    body: JSON.stringify({ ids }),
  });
}

/**
 * Get collection statistics for the current user.
 */
export async function getCollectionStats(): Promise<{
  totalGames: number;
  completionStats: Record<PlayStatus, number>;
  ownershipStats: Record<OwnershipStatus, number>;
  platformStats: Record<string, number>;
  genreStats: Record<string, number>;
  pileOfShame: number;
  completionRate: number;
  averageRating: number | null;
  totalHoursPlayed: number;
}> {
  const response = await api.get<{
    total_games: number;
    completion_stats: Record<PlayStatus, number>;
    ownership_stats: Record<OwnershipStatus, number>;
    platform_stats: Record<string, number>;
    genre_stats: Record<string, number>;
    pile_of_shame: number;
    completion_rate: number;
    average_rating: number | null;
    total_hours_played: number;
  }>('/user-games/stats');

  return {
    totalGames: response.total_games,
    completionStats: response.completion_stats,
    ownershipStats: response.ownership_stats,
    platformStats: response.platform_stats,
    genreStats: response.genre_stats,
    pileOfShame: response.pile_of_shame,
    completionRate: response.completion_rate,
    averageRating: response.average_rating,
    totalHoursPlayed: response.total_hours_played,
  };
}

/**
 * Get all user game IDs matching filters (for bulk selection).
 */
export async function getUserGameIds(params?: GetUserGamesParams): Promise<string[]> {
  const queryString = buildUserGamesQueryParams(params);
  const path = queryString ? `/user-games/ids?${queryString}` : '/user-games/ids';
  const response = await api.get<{ ids: string[] }>(path);

  return response.ids;
}

/**
 * Add a platform association to a user game.
 */
export async function addPlatformToUserGame(
  userGameId: string,
  data: UserGamePlatformData,
): Promise<UserGamePlatform> {
  const requestBody = {
    platform: data.platform,
    storefront: data.storefront,
    is_available: data.isAvailable ?? true,
    hours_played: data.hoursPlayed ?? 0,
    ownership_status: data.ownershipStatus,
    acquired_date: data.acquiredDate,
  };

  return api.post<UserGamePlatform>(`/user-games/${userGameId}/platforms`, requestBody);
}

/**
 * Move a wishlisted game to the library by attaching platforms and clearing the wishlist flag.
 */
export async function moveToLibrary(
  userGameId: string,
  platforms: UserGamePlatformData[],
): Promise<UserGame> {
  return api.post<UserGame>(`/user-games/${userGameId}/move-to-library`, {
    platforms: platforms.map((p) => ({
      platform: p.platform,
      storefront: p.storefront,
      is_available: p.isAvailable ?? true,
      hours_played: p.hoursPlayed,
      ownership_status: p.ownershipStatus,
      acquired_date: p.acquiredDate,
    })),
  });
}

/** Make an image the game's custom cover, in place of any it had. */
export async function setCustomCover(userGameId: string, file: File): Promise<UserGame> {
  return apiUploadFile<UserGame>(`/user-games/${userGameId}/cover`, file, undefined, 'PUT');
}

/** Take the game's custom cover away, back to IGDB's cover. */
export async function removeCustomCover(userGameId: string): Promise<UserGame> {
  return api.delete<UserGame>(`/user-games/${userGameId}/cover`);
}

/**
 * Update a platform association on a user game. What `data` leaves out stays
 * as it is; an empty storefront or acquired date clears it.
 */
export async function updatePlatformAssociation(
  userGameId: string,
  platformAssociationId: string,
  data: Partial<UserGamePlatformData>,
): Promise<UserGamePlatform> {
  const requestBody = {
    platform: data.platform,
    storefront: data.storefront,
    is_available: data.isAvailable,
    hours_played: data.hoursPlayed,
    ownership_status: data.ownershipStatus,
    acquired_date: data.acquiredDate,
  };

  return api.put<UserGamePlatform>(
    `/user-games/${userGameId}/platforms/${platformAssociationId}`,
    requestBody,
  );
}

/**
 * Remove a platform association from a user game.
 */
export async function removePlatformFromUserGame(
  userGameId: string,
  platformAssociationId: string,
): Promise<void> {
  await api.delete(`/user-games/${userGameId}/platforms/${platformAssociationId}`);
}

/**
 * Filter options response type for frontend consumption.
 */
export interface FilterOptions {
  genres: string[];
  gameModes: string[];
  themes: string[];
  playerPerspectives: string[];
}

/**
 * Get filter options (unique values) from the user's game collection.
 * Returns only values that exist in the user's collection for each filter type.
 */
export async function getFilterOptions(): Promise<FilterOptions> {
  const response = await api.get<FilterOptionsApiResponse>('/user-games/filter-options');
  return {
    genres: response.genres,
    gameModes: response.game_modes,
    themes: response.themes,
    playerPerspectives: response.player_perspectives,
  };
}

export interface PoolSuggestionsParams {
  poolId: string;
  sortBy?: string;
  sortOrder?: 'asc' | 'desc';
  page?: number;
  perPage?: number;
}

/**
 * Suggestions for a pool: owned+wishlist games matching the pool's OR-of-cards
 * filter (finished statuses excluded), each annotated with pool_membership.
 * Served by GET /api/user-games?pool=:id (HandleListUserGames adds the pool
 * filter + pool_membership annotation; /api/games ignores the pool param).
 */
export async function getPoolSuggestions(
  params: PoolSuggestionsParams,
): Promise<UserGamesListResponse> {
  const searchParams = new URLSearchParams();
  searchParams.append('pool', params.poolId);
  appendParam(searchParams, 'sort_by', params.sortBy);
  appendParam(searchParams, 'sort_order', params.sortOrder);
  appendParam(searchParams, 'page', params.page);
  appendParam(searchParams, 'per_page', params.perPage);
  const response = await api.get<UserGameListApiResponse>(`/user-games?${searchParams.toString()}`);
  return {
    items: response.user_games,
    total: response.total,
    page: response.page,
    perPage: response.per_page,
    pages: response.pages,
  };
}
