import { api } from './client';
import type { Platform, Storefront } from '@/types/platform';

/**
 * Get the active platforms: the first page of up to 100, which holds them all.
 */
export async function getAllPlatforms(): Promise<Platform[]> {
  const response = await api.get<{ platforms: Platform[] }>('/platforms', {
    params: { active_only: true, page: 1, per_page: 100 },
  });
  return response.platforms;
}

/**
 * Get the active storefronts: the first page of up to 100, which holds them all.
 */
export async function getAllStorefronts(): Promise<Storefront[]> {
  const response = await api.get<{ storefronts: Storefront[] }>('/platforms/storefronts', {
    params: { active_only: true, page: 1, per_page: 100 },
  });
  return response.storefronts;
}

/**
 * Get a single storefront by name (slug).
 */
export async function getStorefront(name: string): Promise<Storefront> {
  return api.get<Storefront>(`/platforms/storefronts/${name}`);
}
