/**
 * The page-size choices a paginated games list offers, and how a list reads
 * its `page` and `perPage` URL search params. An absent or invalid value falls
 * back to the first page and the default page size.
 */
export const PER_PAGE_OPTIONS = [25, 50, 100, 500] as const;
export const DEFAULT_PER_PAGE = 50;

export function parsePage(raw: string | undefined): number {
  const n = parseInt(raw ?? '1', 10);
  return isNaN(n) || n < 1 ? 1 : n;
}

export function parsePerPage(raw: string | undefined): number {
  const n = parseInt(raw ?? '', 10);
  return (PER_PAGE_OPTIONS as readonly number[]).includes(n) ? n : DEFAULT_PER_PAGE;
}
