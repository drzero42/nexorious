import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import * as platformsApi from '@/api/platforms';
import { currentSession, isCurrentSession } from '@/lib/session';
import type { Platform, Storefront } from '@/types/platform';

// Query Keys

export const platformKeys = {
  all: ['platforms'] as const,
  lists: () => [...platformKeys.all, 'list'] as const,
};

export const storefrontKeys = {
  all: ['storefronts'] as const,
  lists: () => [...storefrontKeys.all, 'list'] as const,
  details: () => [...storefrontKeys.all, 'detail'] as const,
  detail: (id: string) => [...storefrontKeys.details(), id] as const,
};

/**
 * All platforms, those that are off for the user too: names and icons are
 * looked up here. A picker or a filter offers `offeredPlatforms` of them.
 *
 * The platforms rarely change, so they never go stale by themselves. Which are
 * on can change outside this tab (on another device, or by a copy nexctl adds),
 * so coming back to it refetches them; a change to the library does too
 * (stale-views.ts).
 */
export function useAllPlatforms() {
  return useQuery<Platform[], Error>({
    queryKey: platformKeys.lists(),
    queryFn: () => platformsApi.getAllPlatforms(),
    staleTime: Infinity,
    refetchOnWindowFocus: 'always',
  });
}

const choosePlatformsKey = ['platforms', 'choose'] as const;

/** Turns platforms on or off, which shows at once. */
export function useChoosePlatforms() {
  const queryClient = useQueryClient();
  // A later change still being saved is in the cache but not in this answer.
  const isLast = () => queryClient.isMutating({ mutationKey: choosePlatformsKey }) === 1;
  return useMutation<Platform[], Error, Record<string, boolean>, number>({
    mutationKey: choosePlatformsKey,
    mutationFn: platformsApi.choosePlatforms,
    // One save at a time, so they land in the order they were made.
    scope: { id: 'platform-choices' },
    onMutate: async (choices) => {
      const session = currentSession();
      await queryClient.cancelQueries({ queryKey: platformKeys.lists() });
      queryClient.setQueryData<Platform[]>(platformKeys.lists(), (platforms) =>
        platforms?.map((p) =>
          p.name in choices && !p.locked ? { ...p, enabled: choices[p.name] } : p,
        ),
      );
      return session;
    },
    onSuccess: (platforms, _choices, session) => {
      if (isCurrentSession(session) && isLast()) {
        queryClient.setQueryData(platformKeys.lists(), platforms);
      }
    },
    onError: () => {
      if (isLast()) void queryClient.invalidateQueries({ queryKey: platformKeys.lists() });
    },
  });
}

/**
 * Uses Infinity staleTime since storefronts rarely change.
 */
export function useAllStorefronts() {
  return useQuery<Storefront[], Error>({
    queryKey: storefrontKeys.lists(),
    queryFn: () => platformsApi.getAllStorefronts(),
    staleTime: Infinity,
  });
}

export function useStorefront(id: string | undefined) {
  return useQuery<Storefront, Error>({
    queryKey: storefrontKeys.detail(id ?? ''),
    queryFn: () => platformsApi.getStorefront(id!),
    enabled: !!id,
    staleTime: Infinity,
  });
}
