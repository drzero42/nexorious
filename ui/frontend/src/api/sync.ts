import { api, ApiErrorException } from './client';
import { SyncStorefront } from '@/types';
import type {
  SyncConfig,
  SyncConfigUpdateData,
  SyncStatus,
  ManualSyncResponse,
  SyncFrequency,
  StorefrontConnection,
  StoreSignIn,
  AmazonGamesLoginResponse,
  ItchIOLoginResponse,
  NintendoEShopLoginResponse,
  MicrosoftStoreLoginResponse,
  ExternalGame,
} from '@/types';

// ============================================================================
// API Response Types (snake_case from backend)
// ============================================================================

interface SyncConfigApiResponse {
  id: string;
  user_id: string;
  storefront: string;
  frequency: string;
  last_synced_at: string | null;
  created_at: string;
  updated_at: string;
  connected: boolean;
  credentials_error: boolean;
}

interface SyncConfigListApiResponse {
  configs: SyncConfigApiResponse[];
  total: number;
}

interface SyncStatusApiResponse {
  storefront: string;
  is_syncing: boolean;
  last_synced_at: string | null;
  active_job_id: string | null;
  external_game_count: number;
}

interface ManualSyncApiResponse {
  message: string;
  job_id: string;
  storefront: string;
  status: string;
}

// ============================================================================
// Response Types
// ============================================================================

interface SyncConfigsResponse {
  configs: SyncConfig[];
  total: number;
}

// ============================================================================
// Transformation Functions
// ============================================================================

function transformSyncConfig(apiConfig: SyncConfigApiResponse): SyncConfig {
  return {
    id: apiConfig.id,
    userId: apiConfig.user_id,
    storefront: apiConfig.storefront as SyncStorefront,
    frequency: apiConfig.frequency as SyncFrequency,
    lastSyncedAt: apiConfig.last_synced_at,
    createdAt: apiConfig.created_at,
    updatedAt: apiConfig.updated_at,
    connected: apiConfig.connected,
    credentialsError: apiConfig.credentials_error,
  };
}

function transformSyncStatus(apiStatus: SyncStatusApiResponse): SyncStatus {
  return {
    storefront: apiStatus.storefront as SyncStorefront,
    isSyncing: apiStatus.is_syncing,
    lastSyncedAt: apiStatus.last_synced_at,
    activeJobId: apiStatus.active_job_id,
    externalGameCount: apiStatus.external_game_count ?? 0,
  };
}

function transformManualSyncResponse(apiResponse: ManualSyncApiResponse): ManualSyncResponse {
  return {
    message: apiResponse.message,
    jobId: apiResponse.job_id,
    storefront: apiResponse.storefront,
    status: apiResponse.status,
  };
}

// ============================================================================
// API Functions
// ============================================================================

/**
 * Get all sync configurations for the current user.
 */
export async function getSyncConfigs(): Promise<SyncConfigsResponse> {
  const response = await api.get<SyncConfigListApiResponse>('/sync/config');
  return {
    configs: response.configs.map(transformSyncConfig),
    total: response.total,
  };
}

/**
 * Get sync configuration for a specific platform.
 */
export async function getSyncConfig(platform: SyncStorefront): Promise<SyncConfig> {
  const response = await api.get<SyncConfigApiResponse>(`/sync/config/${platform}`);
  return transformSyncConfig(response);
}

/**
 * Update sync configuration for a specific platform.
 */
export async function updateSyncConfig(
  platform: SyncStorefront,
  data: SyncConfigUpdateData,
): Promise<SyncConfig> {
  const requestBody: Record<string, unknown> = {};

  if (data.frequency !== undefined) {
    requestBody.frequency = data.frequency;
  }

  const response = await api.put<SyncConfigApiResponse>(`/sync/config/${platform}`, requestBody);
  return transformSyncConfig(response);
}

/**
 * Trigger a manual sync for a specific platform.
 */
export async function triggerSync(platform: SyncStorefront): Promise<ManualSyncResponse> {
  const response = await api.post<ManualSyncApiResponse>(`/sync/${platform}`);
  return transformManualSyncResponse(response);
}

/**
 * Hand over a Battle.net library: the text of its games-and-subs and
 * classic-games pages, either of which may be empty. Starts a sync on it.
 */
export async function handOverBattleNet(
  gamesAndSubs: string,
  classicGames: string,
): Promise<ManualSyncResponse> {
  const response = await api.post<ManualSyncApiResponse>('/sync/battle-net/library', {
    games_and_subs: gamesAndSubs,
    classic_games: classicGames,
  });
  return transformManualSyncResponse(response);
}

/**
 * Get the current sync status for a platform.
 */
export async function getSyncStatus(platform: SyncStorefront): Promise<SyncStatus> {
  const response = await api.get<SyncStatusApiResponse>(`/sync/${platform}/status`);
  return transformSyncStatus(response);
}

// ============================================================================
// Storefront Connections
// ============================================================================

/** The one shape every storefront's status, and a successful connect, answer with. */
interface ConnectionApiResponse {
  connected: boolean;
  credentials_error: boolean;
  account: string;
  store_sign_in?: StoreSignIn;
}

function transformConnection(response: ConnectionApiResponse): StorefrontConnection {
  return {
    connected: response.connected,
    credentialsError: response.credentials_error,
    account: response.account,
    ...(response.store_sign_in ? { storeSignIn: response.store_sign_in } : {}),
  };
}

/** PUT a storefront's sign-in; each storefront takes its own request body. */
async function connect(
  storefront: SyncStorefront,
  body: Record<string, string>,
): Promise<StorefrontConnection> {
  return transformConnection(
    await api.put<ConnectionApiResponse>(`/sync/${storefront}/connection`, body),
  );
}

/** Get a storefront's connection status. */
export async function getConnection(storefront: SyncStorefront): Promise<StorefrontConnection> {
  return transformConnection(
    await api.get<ConnectionApiResponse>(`/sync/${storefront}/connection`),
  );
}

/** Remove the stored sign-in for a storefront. */
export async function disconnect(storefront: SyncStorefront): Promise<void> {
  await api.delete(`/sync/${storefront}/connection`);
}

/**
 * Connect Steam. A refused sign-in is an API error whose code names the cause
 * (invalid_steam_id, invalid_steam_api_key, ...).
 */
export function connectSteam(steamId: string, webApiKey: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.STEAM, { steam_id: steamId, web_api_key: webApiKey });
}

/** Add or replace the store sign-in of a connected Steam. */
export async function addSteamStoreSignIn(refreshToken: string): Promise<void> {
  await api.put('/sync/steam/connection/store-sign-in', { refresh_token: refreshToken });
}

/** Remove Steam's store sign-in; the Web API key stays. */
export async function removeSteamStoreSignIn(): Promise<void> {
  await api.delete('/sync/steam/connection/store-sign-in');
}

/** Connect PlayStation Store with an NPSSO token. */
export function connectPlaystationStore(npssoToken: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.PLAYSTATION_STORE, { npsso_token: npssoToken });
}

/**
 * Connect Epic Games Store with the code from Epic's login page. The backend
 * exchanges the code for Epic's sign-in and stores it.
 */
export function connectEpicGamesStore(authCode: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.EPIC_GAMES_STORE, { auth_code: authCode });
}

/** Connect GOG with the code, or the whole address, from GOG's login page. */
export function connectGOG(authCode: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.GOG, { auth_code: authCode });
}

/** Connect Humble Bundle by submitting and verifying a session cookie. */
export function connectHumble(sessionCookie: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.HUMBLE, { session_cookie: sessionCookie });
}

interface AmazonGamesLoginApiResponse {
  attempt_id: string;
  login_url: string;
}

/**
 * Start an Amazon sign-in. The browser gets the sign-in URL and an attempt id
 * to finish with, which carries what finishing needs encrypted.
 */
export async function startAmazonGamesLogin(): Promise<AmazonGamesLoginResponse> {
  const response = await api.post<AmazonGamesLoginApiResponse>(
    '/sync/amazon-games/connection/login',
  );
  return { attemptId: response.attempt_id, loginUrl: response.login_url };
}

/**
 * Finish an Amazon sign-in with the address Amazon landed on (or the bare
 * code). The backend registers the device at Amazon.
 */
export function connectAmazonGames(
  attemptId: string,
  redirectUrl: string,
): Promise<StorefrontConnection> {
  return connect(SyncStorefront.AMAZON_GAMES, {
    attempt_id: attemptId,
    redirect_url: redirectUrl,
  });
}

interface ItchIOLoginApiResponse {
  attempt_id: string;
  login_url: string;
}

/**
 * Start an itch.io sign-in: the itch.io page to approve Nexorious on, and the
 * attempt id that carries the sign-in's PKCE verifier, sealed by the server.
 */
export async function startItchIOLogin(): Promise<ItchIOLoginResponse> {
  const response = await api.post<ItchIOLoginApiResponse>('/sync/itch-io/connection/login');
  return { attemptId: response.attempt_id, loginUrl: response.login_url };
}

/** Finish an itch.io sign-in with the code itch.io showed after approving. */
export function connectItchIO(attemptId: string, authCode: string): Promise<StorefrontConnection> {
  return connect(SyncStorefront.ITCH_IO, { attempt_id: attemptId, auth_code: authCode });
}

interface NintendoEShopLoginApiResponse {
  attempt_id: string;
  login_url: string;
}

/**
 * Start a Nintendo sign-in: Nintendo's sign-in page, and the attempt id that
 * carries the sign-in's PKCE verifier, sealed by the server.
 */
export async function startNintendoEShopLogin(): Promise<NintendoEShopLoginResponse> {
  const response = await api.post<NintendoEShopLoginApiResponse>(
    '/sync/nintendo-eshop/connection/login',
  );
  return { attemptId: response.attempt_id, loginUrl: response.login_url };
}

/** Finish a Nintendo sign-in with the link of the "Select this person" button. */
export function connectNintendoEShop(
  attemptId: string,
  link: string,
): Promise<StorefrontConnection> {
  return connect(SyncStorefront.NINTENDO_ESHOP, { attempt_id: attemptId, link });
}

interface MicrosoftStoreLoginApiResponse {
  attempt_id: string;
  user_code: string;
  verification_uri: string;
  expires_in: number;
  interval: number;
}

/**
 * Start a Microsoft Store sign-in: the code to enter at Microsoft, and the
 * attempt id that carries the sign-in, sealed by the server.
 */
export async function startMicrosoftStoreLogin(): Promise<MicrosoftStoreLoginResponse> {
  const response = await api.post<MicrosoftStoreLoginApiResponse>(
    '/sync/microsoft-store/connection/login',
  );
  return {
    attemptId: response.attempt_id,
    userCode: response.user_code,
    verificationUri: response.verification_uri,
    expiresIn: response.expires_in,
    interval: response.interval,
  };
}

/**
 * Ask whether the code of a Microsoft Store sign-in has been entered. Resolves
 * to the connection once it has, and to null while it has not.
 */
export async function connectMicrosoftStore(
  attemptId: string,
): Promise<StorefrontConnection | null> {
  const response = await api.put<ConnectionApiResponse | { pending: true }>(
    `/sync/${SyncStorefront.MICROSOFT_STORE}/connection`,
    { attempt_id: attemptId },
  );
  return 'pending' in response ? null : transformConnection(response);
}

// ============================================================================
// External Games
// ============================================================================

export async function getExternalGames(platform: SyncStorefront): Promise<ExternalGame[]> {
  const response = await api.get<ExternalGame[]>(`/sync/${platform}/external-games`);
  return response;
}

// The query parameters of a decision on one edition alone (#1452); without
// them a Match, Skip or Unskip acts on the edition's whole set.
function editionParams(onlyThisEdition?: boolean) {
  return onlyThisEdition ? { only_this_edition: true } : undefined;
}

export async function skipExternalGame(id: string, onlyThisEdition?: boolean): Promise<void> {
  await api.post(`/sync/ignored/${id}`, undefined, { params: editionParams(onlyThisEdition) });
}

/**
 * A game Skip the rest or Unskip all did not decide, with the API error code
 * of the reason.
 */
export interface NotDecidedGame {
  id: string;
  code: string;
}

// The most ids the server takes in one Skip the rest or Unskip all request.
const DECISION_IDS_PER_REQUEST = 200;

/**
 * Sends ids to a Decision on many games in requests of at most
 * DECISION_IDS_PER_REQUEST ids, one after another, and returns the games the
 * server did not decide, read from each response's notDoneKey. A failed
 * request rejects, and the ids after it are not sent; those before it stay
 * decided.
 */
async function decideInBatches<K extends string>(
  ids: string[],
  notDoneKey: K,
  send: (batch: string[]) => Promise<Record<K, NotDecidedGame[]>>,
): Promise<NotDecidedGame[]> {
  const notDone: NotDecidedGame[] = [];
  for (let i = 0; i < ids.length; i += DECISION_IDS_PER_REQUEST) {
    const response = await send(ids.slice(i, i + DECISION_IDS_PER_REQUEST));
    notDone.push(...response[notDoneKey]);
  }
  return notDone;
}

/**
 * Skip the rest: skip the External games ids, each with its editions
 * (decideInBatches). Returns the games the server could not skip.
 */
export function skipExternalGames(ids: string[]): Promise<NotDecidedGame[]> {
  return decideInBatches(ids, 'not_skipped', (batch) =>
    api.post<{ not_skipped: NotDecidedGame[] }>('/sync/ignored', { ids: batch }),
  );
}

/**
 * Unskip all: unskip the External games ids, each as a single Unskip of it
 * (decideInBatches). Returns the games the server could not unskip.
 */
export function unskipExternalGames(ids: string[]): Promise<NotDecidedGame[]> {
  return decideInBatches(ids, 'not_unskipped', (batch) =>
    api.delete<{ not_unskipped: NotDecidedGame[] }>('/sync/ignored', {
      body: JSON.stringify({ ids: batch }),
    }),
  );
}

export async function unskipExternalGame(id: string, onlyThisEdition?: boolean): Promise<void> {
  await api.delete(`/sync/ignored/${id}`, { params: editionParams(onlyThisEdition) });
}

/**
 * What a Rematch does with a library game it would leave with no copies:
 * keep it without copies, or remove it from the library.
 */
export type OrphanAction = 'keep' | 'remove';

export async function matchExternalGame(
  id: string,
  igdbId: number,
  orphanAction?: OrphanAction,
  onlyThisEdition?: boolean,
): Promise<void> {
  await api.post(
    `/sync/external-games/${id}/match`,
    {
      igdb_id: igdbId,
      orphan_action: orphanAction ?? '',
    },
    { params: editionParams(onlyThisEdition) },
  );
}

/**
 * Whether a Rematch was refused because it would leave a library game with no
 * storefront link and no orphan_action was given. The route has other 409s, so
 * this one is told apart by the start of its message, as nexctl does.
 */
export function isOrphanActionRequired(err: unknown): boolean {
  return (
    err instanceof ApiErrorException &&
    err.status === 409 &&
    err.message.startsWith('orphan_action required')
  );
}

export async function resetSyncData(platform: SyncStorefront): Promise<void> {
  await api.delete(`/sync/${platform}/data`);
}

export async function retryFailedExternalGames(storefront: SyncStorefront): Promise<void> {
  await api.post(`/sync/${storefront}/external-games/retry-failed`);
}
