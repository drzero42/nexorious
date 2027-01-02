/**
 * Types for sync configuration and status management.
 */

export enum SyncStorefront {
  STEAM = 'steam',
  EPIC_GAMES_STORE = 'epic-games-store',
  GOG = 'gog',
  PLAYSTATION_STORE = 'playstation-store',
  HUMBLE = 'humble-bundle',
  AMAZON_GAMES = 'amazon-games',
  ITCH_IO = 'itch-io',
  MICROSOFT_STORE = 'microsoft-store',
  NINTENDO_ESHOP = 'nintendo-eshop',
  BATTLE_NET = 'battle-net',
}

export const SUPPORTED_SYNC_STOREFRONTS: SyncStorefront[] = [
  SyncStorefront.STEAM,
  SyncStorefront.EPIC_GAMES_STORE,
  SyncStorefront.GOG,
  SyncStorefront.PLAYSTATION_STORE,
  SyncStorefront.HUMBLE,
  SyncStorefront.AMAZON_GAMES,
  SyncStorefront.ITCH_IO,
  SyncStorefront.MICROSOFT_STORE,
  SyncStorefront.NINTENDO_ESHOP,
  SyncStorefront.BATTLE_NET,
];

/**
 * Whether the storefront has no Connection: its sync starts only when the
 * user's browser hands a library over, so it is never connected, disconnected
 * or scheduled (Battle.net).
 */
export function isHandedOver(storefront: SyncStorefront): boolean {
  return storefront === SyncStorefront.BATTLE_NET;
}

/** The two Battle.net pages a browser hands over, as the site answers them. */
export const BATTLE_NET_ACCOUNT_URL = 'https://account.battle.net/';
export const BATTLE_NET_GAMES_AND_SUBS_URL = 'https://account.battle.net/api/games-and-subs';
export const BATTLE_NET_CLASSIC_GAMES_URL = 'https://account.battle.net/api/classic-games';

export enum SyncFrequency {
  MANUAL = 'manual',
  HOURLY = 'hourly',
  DAILY = 'daily',
  WEEKLY = 'weekly',
}

export interface SyncConfig {
  id: string;
  userId: string;
  storefront: SyncStorefront;
  frequency: SyncFrequency;
  lastSyncedAt: string | null;
  createdAt: string;
  updatedAt: string;
  /** A sign-in is stored. */
  connected: boolean;
  /** A sync flagged the stored sign-in, or it does not decrypt. */
  credentialsError: boolean;
}

/**
 * A storefront Connection as its status route, and a successful connect,
 * answer it: the same shape for every storefront.
 */
export interface StorefrontConnection {
  /** A sign-in is stored. */
  connected: boolean;
  /** The stored sign-in does not decrypt, or a sync flagged it. */
  credentialsError: boolean;
  /** The account's display name; empty where the storefront stores none. */
  account: string;
  /** Steam's optional store sign-in; undefined when none is stored, and for every other storefront. */
  storeSignIn?: StoreSignIn;
}

/**
 * Steam's store sign-in, which its DLC is read with: stored, or refused by
 * Steam, when the credentials error is about it and not the Web API key.
 */
export type StoreSignIn = 'stored' | 'refused';

export interface SyncConfigUpdateData {
  frequency?: SyncFrequency;
}

export interface SyncStatus {
  storefront: SyncStorefront;
  isSyncing: boolean;
  lastSyncedAt: string | null;
  activeJobId: string | null;
  requiresReauth?: boolean;
  authExpired?: boolean;
  externalGameCount: number;
}

export interface ManualSyncResponse {
  message: string;
  jobId: string;
  storefront: string;
  status: string;
}

// Epic Auth Types

/**
 * The address that gives an authorization code for the Epic Games Launcher's
 * client id. Users visit this in a browser, log in to Epic, and receive a
 * short-lived authorization code which the backend exchanges for a sign-in.
 */
export const EPIC_AUTH_URL =
  'https://www.epicgames.com/id/api/redirect?clientId=34a02cf8f4414e29b15921876da36f9a&responseType=code';

export const GOG_AUTH_URL =
  'https://login.gog.com/auth?client_id=46899977096215655&redirect_uri=https%3A%2F%2Fembed.gog.com%2Fon_login_success%3Forigin%3Dclient&response_type=code&layout=client2';

export interface ExternalGame {
  id: string;
  storefront: string;
  external_id: string;
  title: string;
  resolved_igdb_id: number | null;
  is_skipped: boolean;
  is_available: boolean;
  is_subscription: boolean;
  has_user_game: boolean;
  user_game_id: string | null;
  igdb_title: string | null;
  user_game_other_platform_count: number;
  sync_status: 'failed' | 'matched' | 'skipped' | 'unmatched';
  failed_job_item_id: string | null;
  platforms: string[];
  store_url: string | null;
  /** A search on the store for the title, sent only when store_url is null
   * and the storefront offers one (Epic Games Store, #2009). */
  store_search_url?: string;
  /** The entry's editions in id order, at least one (#1452). */
  editions: ExternalGameEdition[];
}

/** One edition of an ExternalGame entry: the id a decision on it alone goes to. */
export interface ExternalGameEdition {
  id: string;
  external_id: string;
  platforms: string[];
  store_url: string | null;
  is_available: boolean;
}

// Amazon Games Auth Types
export interface AmazonGamesLoginResponse {
  attemptId: string;
  loginUrl: string;
}

// itch.io Auth Types
export interface ItchIOLoginResponse {
  attemptId: string;
  loginUrl: string;
}

// Nintendo eShop Auth Types
export interface NintendoEShopLoginResponse {
  attemptId: string;
  loginUrl: string;
}

// Microsoft Store Auth Types
export interface MicrosoftStoreLoginResponse {
  attemptId: string;
  /** The code the user enters at verificationUri. */
  userCode: string;
  verificationUri: string;
  /** Seconds until the sign-in can no longer be finished. */
  expiresIn: number;
  /** Seconds to wait between asking whether the code has been entered. */
  interval: number;
}
