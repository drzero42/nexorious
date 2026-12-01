import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { EventTypeMeta } from '@/api/notifications';

/**
 * Display text for notification event types, in the language shown. The
 * server registry (internal/notify/registry.go) sends each event type's label
 * and category name in English; a label is translated by event type
 * (`sync.failed`, nested in the catalog on its dots) and a category by its
 * category ID (`import_export`), from the `common` catalog. One without a
 * catalog entry shows the server's text.
 */
export function useEventTypeText() {
  const { t } = useTranslation('common');
  const eventTypeLabel = useCallback(
    (meta: Pick<EventTypeMeta, 'type' | 'label'>) =>
      t(`eventTypes.${meta.type}`, { defaultValue: meta.label }),
    [t],
  );
  const categoryName = useCallback(
    (meta: Pick<EventTypeMeta, 'category_id' | 'category'>) =>
      t(`eventCategories.${meta.category_id}`, { defaultValue: meta.category }),
    [t],
  );
  return { eventTypeLabel, categoryName };
}
