export interface Platform {
  name: string;
  display_name: string;
  icon_url?: string | null;
  igdb_platform_id?: number | null;
  default_storefront?: string | null;
  storefronts?: Storefront[];
}

export interface Storefront {
  name: string;
  display_name: string;
  icon_url?: string | null;
  base_url?: string | null;
}
