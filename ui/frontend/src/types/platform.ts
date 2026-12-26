export interface Platform {
  name: string;
  display_name: string;
  icon_url?: string | null;
  /** Every IGDB platform it covers: PlayStation 4 has PlayStation VR's too. */
  igdb_platform_ids?: number[];
  default_storefront?: string | null;
  storefronts?: Storefront[];
}

export interface Storefront {
  name: string;
  display_name: string;
  icon_url?: string | null;
  base_url?: string | null;
}
