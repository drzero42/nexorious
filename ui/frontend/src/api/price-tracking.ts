import { api } from './client';
import type {
  GamePriceTracking,
  ListingState,
  Price,
  PriceDefaults,
  PriceDefaultsInput,
  PriceProduct,
  PriceSeller,
  PriceTracking,
  StorefrontOutcome,
} from '@/types/price-tracking';

interface DefaultsApi {
  storefronts: string[];
  platforms: string[];
  min_discount: number;
  frequency: PriceDefaults['frequency'];
  confirmed: boolean;
}

interface PriceTrackingApi {
  enabled: boolean;
  humble_bundle: boolean;
  storefronts: string[];
  tracks_any: boolean;
  has_untracked: boolean;
  defaults: DefaultsApi;
}

interface ListingApi {
  id: string;
  title: string;
  url: string;
  state: ListingState;
  price: Price | null;
  discount: number;
  on_target: boolean;
  checked_at: string | null;
  max_price: number | null;
  max_price_currency: string;
  max_price_ignored: boolean;
}

interface GameApi {
  platforms: string[];
  platforms_chosen: boolean;
  storefronts: string[];
  storefronts_chosen: boolean;
  tracked: boolean;
  min_discount: number;
  sellers: {
    seller: string;
    seller_name: string;
    storefront: string;
    outcome: PriceSeller['outcome'];
    never_asked: boolean;
    listings: ListingApi[];
  }[];
}

function toPriceTracking({ defaults: d, ...r }: PriceTrackingApi): PriceTracking {
  return {
    enabled: r.enabled,
    humbleBundle: r.humble_bundle,
    storefronts: r.storefronts,
    tracksAny: r.tracks_any,
    hasUntracked: r.has_untracked,
    defaults: {
      storefronts: d.storefronts,
      platforms: d.platforms,
      minDiscount: d.min_discount,
      frequency: d.frequency,
      confirmed: d.confirmed,
    },
  };
}

function toGame(r: GameApi): GamePriceTracking {
  return {
    platforms: r.platforms,
    platformsChosen: r.platforms_chosen,
    storefronts: r.storefronts,
    storefrontsChosen: r.storefronts_chosen,
    tracked: r.tracked,
    minDiscount: r.min_discount,
    sellers: r.sellers.map((s) => ({
      seller: s.seller,
      sellerName: s.seller_name,
      storefront: s.storefront,
      outcome: s.outcome,
      neverAsked: s.never_asked,
      listings: s.listings.map((l) => ({
        id: l.id,
        title: l.title,
        url: l.url,
        state: l.state,
        price: l.price,
        discount: l.discount,
        onTarget: l.on_target,
        checkedAt: l.checked_at,
        maxPrice: l.max_price,
        maxPriceCurrency: l.max_price_currency,
        maxPriceIgnored: l.max_price_ignored,
      })),
    })),
  };
}

const ofGame = (userGameId: string) => `/user-games/${userGameId}/price-tracking`;

export async function getPriceTracking(): Promise<PriceTracking> {
  return toPriceTracking(await api.get<PriceTrackingApi>('/price-tracking'));
}

export async function savePriceDefaults(d: PriceDefaultsInput): Promise<PriceTracking> {
  return toPriceTracking(
    await api.put<PriceTrackingApi>('/price-tracking/defaults', {
      storefronts: d.storefronts,
      platforms: d.platforms,
      min_discount: d.minDiscount,
      frequency: d.frequency,
    }),
  );
}

/** The admin's switches for the whole server. One left out stays as it is. */
export type PriceTrackingSwitches = Partial<Pick<PriceTracking, 'enabled' | 'humbleBundle'>>;

export async function switchPriceTracking(s: PriceTrackingSwitches): Promise<PriceTracking> {
  return toPriceTracking(
    await api.put<PriceTrackingApi>('/admin/price-tracking', {
      enabled: s.enabled,
      humble_bundle: s.humbleBundle,
    }),
  );
}

/** Starts a Price check of all the user's Listings; null when there are none to check. */
export async function checkPricesNow(): Promise<string | null> {
  return (await api.post<{ job_id: string | null }>('/price-tracking/check')).job_id;
}

/** Starts tracking every game on the Wishlist, in a Job; null when all are tracked. */
export async function trackAllPrices(): Promise<string | null> {
  return (await api.post<{ job_id: string | null }>('/price-tracking/track-all')).job_id;
}

export async function getGamePriceTracking(userGameId: string): Promise<GamePriceTracking> {
  return toGame(await api.get<GameApi>(ofGame(userGameId)));
}

/** Looks for the game at every storefront that sells for its platforms. */
export async function findStorefronts(userGameId: string): Promise<StorefrontOutcome[]> {
  const path = `${ofGame(userGameId)}/storefronts`;
  return (await api.get<{ storefronts: StorefrontOutcome[] }>(path)).storefronts;
}

export async function getPriceProducts(
  userGameId: string,
  seller: string,
  query: string,
): Promise<PriceProduct[]> {
  const path = `${ofGame(userGameId)}/sellers/${seller}/products`;
  return (await api.get<{ products: PriceProduct[] }>(path, { params: { q: query } })).products;
}

/** One change of a game's price tracking. */
export type PriceTrackingChange =
  | { kind: 'track' }
  | { kind: 'stop' }
  | { kind: 'minDiscount'; percent: number }
  /** null: the user's default platforms. */
  | { kind: 'platforms'; platforms: string[] | null }
  /** null: the user's default storefronts. */
  | { kind: 'storefronts'; storefronts: string[] | null }
  | { kind: 'addListings'; seller: string; productIds: string[] }
  | { kind: 'removeListing'; listingId: string }
  /** In hundredths of the currency of the Listing's price; null for none. */
  | { kind: 'maxPrice'; listingId: string; maxPrice: number | null };

/** Makes the change and returns the game's price tracking after it. */
export async function changePriceTracking(
  userGameId: string,
  change: PriceTrackingChange,
): Promise<GamePriceTracking> {
  const base = ofGame(userGameId);
  const send = () => {
    switch (change.kind) {
      case 'track':
        return api.post<GameApi>(base);
      case 'stop':
        return api.delete<GameApi>(base);
      case 'minDiscount':
        return api.patch<GameApi>(base, { min_discount: change.percent });
      case 'platforms':
        return change.platforms
          ? api.put<GameApi>(`${base}/platforms`, { platforms: change.platforms })
          : api.delete<GameApi>(`${base}/platforms`);
      case 'storefronts':
        return change.storefronts
          ? api.put<GameApi>(`${base}/storefronts`, { storefronts: change.storefronts })
          : api.delete<GameApi>(`${base}/storefronts`);
      case 'addListings':
        return api.post<GameApi>(`${base}/sellers/${change.seller}/listings`, {
          product_ids: change.productIds,
        });
      case 'removeListing':
        return api.delete<GameApi>(`${base}/listings/${change.listingId}`);
      case 'maxPrice':
        return api.patch<GameApi>(`${base}/listings/${change.listingId}`, {
          max_price: change.maxPrice,
        });
    }
  };
  return toGame(await send());
}
