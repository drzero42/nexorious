/** The groups the Platforms card lists, in its order. */
export const PLATFORM_GROUPS = [
  'pc_mobile',
  'playstation',
  'xbox',
  'nintendo',
  'sega',
  'atari',
  'vr',
  'home_computers',
  'other_consoles',
  'other_handhelds',
] as const;

export type PlatformGroup = (typeof PLATFORM_GROUPS)[number];

export interface Platform {
  name: string;
  display_name: string;
  icon_url?: string | null;
  /** Every IGDB platform it covers: PlayStation 4 has PlayStation VR's too. */
  igdb_platform_ids?: number[];
  default_storefront?: string | null;
  storefronts?: Storefront[];
  /** This and the two below come only with the list of all platforms. */
  group?: PlatformGroup;
  /** False when the user is not offered it; see `offeredPlatforms`. */
  enabled?: boolean;
  /** The user has a copy on it, so it can't be turned off. */
  locked?: boolean;
}

export interface Storefront {
  name: string;
  display_name: string;
  icon_url?: string | null;
  base_url?: string | null;
}
