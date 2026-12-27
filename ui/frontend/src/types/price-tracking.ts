import type { SyncFrequency } from './sync';

/** What a user starts tracking a game with, and how often prices are checked. */
export interface PriceDefaults {
  /** Storefront slugs. */
  storefronts: string[];
  /** Platform names. */
  platforms: string[];
  minDiscount: number;
  frequency: SyncFrequency;
  /** False until the user has saved them once. */
  confirmed: boolean;
}

export interface PriceTracking {
  /** The admin's switch for the whole server. */
  enabled: boolean;
  /** The storefronts whose prices can be tracked. */
  storefronts: string[];
  defaults: PriceDefaults;
}

/** In hundredths of the currency. */
export interface Price {
  current: number;
  regular: number;
  currency: string;
}

/** What a Seller says of a product; '' until it is looked up in the deal region. */
export type ListingState = '' | 'priced' | 'free' | 'not_in_region' | 'not_released' | 'gone';

export interface PriceListing {
  id: string;
  title: string;
  url: string;
  state: ListingState;
  price: Price | null;
  discount: number;
  onTarget: boolean;
  checkedAt: string | null;
  /** In hundredths of maxPriceCurrency. */
  maxPrice: number | null;
  maxPriceCurrency: string;
  /** The maximum price is in another currency than the price. */
  maxPriceIgnored: boolean;
}

export interface PriceSeller {
  seller: string;
  storefront: string;
  /** What looking for the game there came to; '' when it was not asked. */
  outcome: '' | 'found' | 'not_found' | 'unanswered';
  listings: PriceListing[];
}

export interface GamePriceTracking {
  /** The platforms the game is wanted on. */
  platforms: string[];
  /** The user chose them for this game; otherwise they are the default. */
  platformsChosen: boolean;
  tracked: boolean;
  minDiscount: number;
  sellers: PriceSeller[];
}

/** A product to choose as a Listing. */
export interface PriceProduct {
  id: string;
  title: string;
  url: string;
  platforms: string[];
  state: ListingState;
  price: Price | null;
  discount: number;
  /** The game already has a Listing for it. */
  listed: boolean;
}
