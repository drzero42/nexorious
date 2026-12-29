import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { searchCollection, type SearchResults } from '@/api/search';
import { gameKeys } from './use-games';

/**
 * Searches the Collection for the Command menu. While a longer query loads,
 * the results of the one before it stay (isPlaceholderData).
 */
export function useCommandMenuSearch(query: string) {
  return useQuery<SearchResults, Error>({
    // Under gameKeys.all, so a change to the Library makes it stale.
    queryKey: [...gameKeys.all, 'search', query],
    queryFn: () => searchCollection(query),
    enabled: query !== '',
    // Renaming a pool does not touch the games' keys.
    staleTime: 0,
    placeholderData: keepPreviousData,
  });
}
