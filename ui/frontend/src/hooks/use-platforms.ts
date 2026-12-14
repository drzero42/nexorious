import { useQuery } from '@tanstack/react-query';
import * as platformsApi from '@/api/platforms';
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
 * Uses Infinity staleTime since platforms rarely change.
 */
export function useAllPlatforms() {
  return useQuery<Platform[], Error>({
    queryKey: platformKeys.lists(),
    queryFn: () => platformsApi.getAllPlatforms(),
    staleTime: Infinity,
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
