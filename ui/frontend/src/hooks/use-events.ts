import { useInfiniteQuery } from '@tanstack/react-query';
import { eventsApi } from '@/api/events';
import type { AdminEventFilters } from '@/types';
import { useInterfaceLanguage } from './use-interface-language';

const eventKeys = {
  all: ['admin-events'] as const,
  lists: () => [...eventKeys.all, 'list'] as const,
  list: (filters: AdminEventFilters, lang: string) =>
    [...eventKeys.lists(), filters, lang] as const,
};

const PAGE_SIZE = 50;

// The server renders each event's title and body in the interface language, so
// the list is part of the key and is fetched again when the language changes.
export function useAdminEvents(filters: AdminEventFilters, enabled = true) {
  const lang = useInterfaceLanguage();
  return useInfiniteQuery({
    queryKey: eventKeys.list(filters, lang),
    queryFn: ({ pageParam }) =>
      eventsApi.list(filters, lang, pageParam as string | undefined, PAGE_SIZE),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) => lastPage.nextCursor ?? undefined,
    enabled,
  });
}
