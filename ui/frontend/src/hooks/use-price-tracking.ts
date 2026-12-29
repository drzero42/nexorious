import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import * as priceApi from '@/api/price-tracking';
import { currentSession, isCurrentSession } from '@/lib/session';
import { JobType } from '@/types';
import type {
  GamePriceTracking,
  PriceDefaultsInput,
  PriceProduct,
  PriceTracking,
  StorefrontOutcome,
} from '@/types/price-tracking';
import { markGamePricesChanged, markPricesChanged } from './stale-views';
import { markJobTypeActive } from './use-jobs';

export const priceTrackingKeys = {
  all: ['price-tracking'] as const,
  overview: () => [...priceTrackingKeys.all, 'overview'] as const,
  /** The tracked prices. Not the products to choose from, which a Seller is asked for. */
  games: () => [...priceTrackingKeys.all, 'game'] as const,
  game: (userGameId: string) => [...priceTrackingKeys.games(), userGameId] as const,
  storefronts: (userGameId: string) =>
    [...priceTrackingKeys.all, 'storefronts', userGameId] as const,
  products: (userGameId: string, seller: string, query: string) =>
    [...priceTrackingKeys.all, 'products', userGameId, seller, query] as const,
};

/** Whether price tracking is on for the server, what the user tracks, and their
 * defaults. */
export function usePriceTracking() {
  return useQuery<PriceTracking, Error>({
    queryKey: priceTrackingKeys.overview(),
    queryFn: priceApi.getPriceTracking,
  });
}

/** Saves the overview a mutation answers with. */
function useOverviewMutation<Input>(mutationFn: (input: Input) => Promise<PriceTracking>) {
  const queryClient = useQueryClient();
  return useMutation<PriceTracking, Error, Input, number>({
    mutationFn,
    onMutate: currentSession,
    onSuccess: (overview, _input, session) => {
      if (!isCurrentSession(session)) return;
      queryClient.setQueryData(priceTrackingKeys.overview(), overview);
      // A game that isn't tracked follows the default platforms and storefronts.
      markPricesChanged(queryClient);
    },
  });
}

export function useSavePriceDefaults() {
  return useOverviewMutation<PriceDefaultsInput>(priceApi.savePriceDefaults);
}

export function useSwitchPriceTracking() {
  return useOverviewMutation<priceApi.PriceTrackingSwitches>(priceApi.switchPriceTracking);
}

export function useCheckPricesNow() {
  return useMutation<string | null, Error, void>({ mutationFn: priceApi.checkPricesNow });
}

/** Starts tracking the whole Wishlist; null when there is nothing left to track. */
export function useTrackAllPrices() {
  const queryClient = useQueryClient();
  return useMutation<string | null, Error, void, number>({
    mutationFn: priceApi.trackAllPrices,
    onMutate: currentSession,
    onSuccess: (jobId, _input, session) => {
      if (jobId !== null) {
        markJobTypeActive(queryClient, JobType.TRACK_ALL_PRICES, jobId, session);
      } else {
        void queryClient.invalidateQueries({ queryKey: priceTrackingKeys.overview() });
      }
    },
  });
}

/** A wishlisted game's price tracking. Always read again when shown: a Price
 * check changes it in the background. */
export function useGamePriceTracking(userGameId: string) {
  return useQuery<GamePriceTracking, Error>({
    queryKey: priceTrackingKeys.game(userGameId),
    queryFn: () => priceApi.getGamePriceTracking(userGameId),
    staleTime: 0,
  });
}

export function useChangePriceTracking(userGameId: string) {
  const queryClient = useQueryClient();
  return useMutation<GamePriceTracking, Error, priceApi.PriceTrackingChange, number>({
    mutationFn: (change) => priceApi.changePriceTracking(userGameId, change),
    // One change at a time, so the last answer has them all.
    scope: { id: `price-tracking-${userGameId}` },
    onMutate: currentSession,
    onSuccess: (game, change, session) => {
      if (!isCurrentSession(session)) return;
      queryClient.setQueryData(priceTrackingKeys.game(userGameId), game);
      markGamePricesChanged(queryClient);
      if (change.kind === 'track' || change.kind === 'stop') {
        // It says whether any game is tracked.
        void queryClient.invalidateQueries({ queryKey: priceTrackingKeys.overview() });
      }
    },
  });
}

/** The storefronts to choose from for a game, looked at live and so not retried
 * either (usePriceProducts). */
export function useFindStorefronts(userGameId: string) {
  return useQuery<StorefrontOutcome[], Error>({
    queryKey: priceTrackingKeys.storefronts(userGameId),
    queryFn: () => priceApi.findStorefronts(userGameId),
    retry: false,
    staleTime: 0,
    refetchOnWindowFocus: false,
  });
}

/** The products of a Seller to choose from, searched live. Not retried: a Seller
 * that doesn't answer takes half a minute to say so. */
export function usePriceProducts(userGameId: string, seller: string, query: string) {
  const queryClient = useQueryClient();
  return useQuery<PriceProduct[], Error>({
    queryKey: priceTrackingKeys.products(userGameId, seller, query),
    queryFn: async () => {
      const products = await priceApi.getPriceProducts(userGameId, seller, query);
      // The first look at a Seller settles whether it has the game.
      void queryClient.invalidateQueries({ queryKey: priceTrackingKeys.game(userGameId) });
      return products;
    },
    retry: false,
    staleTime: 0,
  });
}
