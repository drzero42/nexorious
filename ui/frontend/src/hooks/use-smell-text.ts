import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { SmellSummaryItem, StorefrontEntryFields } from '@/api/library-health';

// The server's English detail lines (internal/librarysmells/detectors.go, the
// impossible-acquired-date detector), each mapped to its catalog key.
const DETAIL_KEYS: Record<string, 'future' | 'beforeRelease'> = {
  'acquired date is in the future': 'future',
  'acquired before the game was released': 'beforeRelease',
};

/**
 * Display text for library-health checks, in the language shown. The server
 * sends each check's title and description in English; they are translated
 * by check ID from the `collections` catalog, and a flagged item's detail line
 * by its English value. A check ID or detail without a catalog entry shows the
 * server's text.
 */
export function useSmellText() {
  const { t } = useTranslation('collections');
  const checkTitle = useCallback(
    (check: Pick<SmellSummaryItem, 'id' | 'title'>) =>
      t(`libraryHealth.checks.${check.id}.title`, { defaultValue: check.title }),
    [t],
  );
  const checkDescription = useCallback(
    (check: Pick<SmellSummaryItem, 'id' | 'description'>) =>
      t(`libraryHealth.checks.${check.id}.description`, { defaultValue: check.description }),
    [t],
  );
  const detailText = useCallback(
    (detail: string) => {
      const key = DETAIL_KEYS[detail];
      return key ? t(`libraryHealth.detail.${key}`) : detail;
    },
    [t],
  );
  // A game's title with its release year, when known: two IGDB games of one
  // title differ by it.
  const titleWithYear = useCallback(
    (title: string, year?: number) =>
      year ? t('libraryHealth.storeMatch.withYear', { title, year }) : title,
    [t],
  );
  // The line under a flagged storefront entry: the entry on its storefront
  // and the game its store's ID names.
  const storeSaysText = useCallback(
    (entry: StorefrontEntryFields) =>
      t('libraryHealth.storeMatch.storeSays', {
        storefront: entry.storefront_name ?? entry.storefront ?? '',
        entry: entry.external_title ?? '',
        game: titleWithYear(entry.store_igdb_title ?? '', entry.store_igdb_year),
      }),
    [t, titleWithYear],
  );
  return { checkTitle, checkDescription, detailText, titleWithYear, storeSaysText };
}
