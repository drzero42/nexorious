import { useCallback, useEffect } from 'react';

/**
 * The page-size choices a paginated games list offers, and how a list reads
 * and writes its `page` and `perPage` URL search params. An absent or invalid
 * value falls back to the first page and the default page size; the first
 * page and the default page size are left out of the URL.
 */
export const PER_PAGE_OPTIONS = [25, 50, 100, 500] as const;
const DEFAULT_PER_PAGE = 50;

export function parsePage(raw: string | undefined): number {
  const n = parseInt(raw ?? '1', 10);
  return isNaN(n) || n < 1 ? 1 : n;
}

export function parsePerPage(raw: string | undefined): number {
  const n = parseInt(raw ?? '', 10);
  return (PER_PAGE_OPTIONS as readonly number[]).includes(n) ? n : DEFAULT_PER_PAGE;
}

/** URL search param updates; `undefined` removes the param. */
type PageParamUpdates = { page?: string; perPage?: string };

/**
 * Writes a games list's page and page size to the URL through `writeParams`,
 * the list's own URL writer, so a list that saves more with each write (the
 * library's last-used view) keeps a single way of writing its URL.
 *
 * `pages` is the page count of the loaded data. While the URL names a page
 * past it (say after removing every game on the last page), the hook heads
 * back to the first page and reports `pastLastPage`: the list then holds games
 * the current page does not show, so the caller shows loading, not its empty
 * message.
 */
export function useGamesListPageParams({
  page,
  pages,
  writeParams,
}: {
  page: number;
  pages: number | undefined;
  writeParams: (updates: PageParamUpdates) => void;
}) {
  const pastLastPage = pages !== undefined && pages > 0 && page > pages;
  useEffect(() => {
    if (pastLastPage) writeParams({ page: undefined });
  }, [pastLastPage, writeParams]);

  const onPageChange = useCallback(
    (newPage: number) => writeParams({ page: newPage === 1 ? undefined : String(newPage) }),
    [writeParams],
  );

  const onPerPageChange = useCallback(
    (perPage: number) =>
      writeParams({
        perPage: perPage === DEFAULT_PER_PAGE ? undefined : String(perPage),
        page: undefined,
      }),
    [writeParams],
  );

  return { pastLastPage, onPageChange, onPerPageChange };
}
