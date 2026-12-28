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

/** What is saved of the defaults. Storefronts or platforms left out stay as they are. */
export type PriceDefaultsInput = Pick<PriceDefaults, 'minDiscount' | 'frequency'> &
  Partial<Pick<PriceDefaults, 'storefronts' | 'platforms'>>;

export interface PriceTracking {
  /** The admin's switch for the whole server. */
  enabled: boolean;
  /** The storefronts whose prices can be tracked. */
  storefronts: string[];
  /** The user tracks a game. */
  tracksAny: boolean;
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

/** What looking for a game came to. */
type PriceOutcome = 'found' | 'not_found' | 'unanswered';

/** Whether a storefront has the game. */
export interface StorefrontOutcome {
  storefront: string;
  outcome: PriceOutcome;
}

export interface PriceSeller {
  seller: string;
  storefront: string;
  /** What looking for the game there came to; '' when it was not asked. */
  outcome: '' | PriceOutcome;
  listings: PriceListing[];
}

export interface GamePriceTracking {
  /** The platforms the game is wanted on. */
  platforms: string[];
  /** The user chose them for this game; otherwise they are the default. */
  platformsChosen: boolean;
  /** The storefronts the user would buy the game from. */
  storefronts: string[];
  /** The user chose them for this game; otherwise they are the default. */
  storefrontsChosen: boolean;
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
