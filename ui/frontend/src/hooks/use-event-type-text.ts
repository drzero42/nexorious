import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { EventTypeMeta } from '@/api/notifications';

// The server registry's English category names (internal/notify/registry.go),
// each mapped to its catalog key.
const CATEGORY_KEYS: Record<
  string,
  'sync' | 'importExport' | 'backups' | 'maintenance' | 'updates'
> = {
  Sync: 'sync',
  'Import / Export': 'importExport',
  Backups: 'backups',
  Maintenance: 'maintenance',
  Updates: 'updates',
};

/**
 * Display text for notification event types, in the language shown. The
 * server registry sends each event type's label and category in English; a
 * label is translated by event type (`sync.failed`, nested in the catalog on
 * its dots) and a category by its English name, from the `common` catalog.
 * One without a catalog entry shows the server's text.
 */
export function useEventTypeText() {
  const { t } = useTranslation('common');
  const eventTypeLabel = useCallback(
    (meta: Pick<EventTypeMeta, 'type' | 'label'>) =>
      t(`eventTypes.${meta.type}`, { defaultValue: meta.label }),
    [t],
  );
  const categoryName = useCallback(
    (category: string) => {
      const key = CATEGORY_KEYS[category];
      return key ? t(`eventCategories.${key}`) : category;
    },
    [t],
  );
  return { eventTypeLabel, categoryName };
}
