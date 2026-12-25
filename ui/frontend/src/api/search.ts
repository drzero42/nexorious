import { api } from './client';
import type { Platform, PlayStatus } from '@/types';

/** A game of the Collection found by title. */
export interface FoundGame {
  id: string;
  title: string;
  release_date: string | null;
  cover_art_url: string | null;
  igdb_game_type: number | null;
  play_status: PlayStatus | null;
  is_wishlisted: boolean;
  /** The Platforms of the game's Copies, each once. */
  platforms: Platform[];
}

export interface FoundPool {
  id: string;
  name: string;
  color: string | null;
}

export interface SearchResults {
  games: FoundGame[];
  /** More games match than the ones listed. */
  more_games: boolean;
  pools: FoundPool[];
}

/** Searches the Collection's titles and the pools' names, for the Command menu. */
export async function searchCollection(query: string): Promise<SearchResults> {
  return api.get<SearchResults>('/search', { params: { q: query } });
}
