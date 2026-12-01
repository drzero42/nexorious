import { afterEach, describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { i18n } from '@/i18n';
import enCommon from '@/i18n/locales/en/common.json';
import { useEventTypeText } from './use-event-type-text';

describe('useEventTypeText', () => {
  afterEach(() => {
    i18n.addResource(
      'en',
      'common',
      'eventCategories.import_export',
      enCommon.eventCategories.import_export,
    );
  });

  it('takes a known event type label from the catalog, not the server', () => {
    const { result } = renderHook(() => useEventTypeText());
    expect(
      result.current.eventTypeLabel({ type: 'admin.backup.failed', label: 'server label' }),
    ).toBe('Scheduled backup failed');
  });

  it('takes a known category from the catalog by its ID, not the server name', () => {
    // The English catalog repeats the server's names, so give the entry
    // distinct text to see which one is shown.
    i18n.addResource('en', 'common', 'eventCategories.import_export', 'Catalog text');
    const { result } = renderHook(() => useEventTypeText());
    expect(
      result.current.categoryName({ category_id: 'import_export', category: 'Renamed on server' }),
    ).toBe('Catalog text');
  });

  it('shows the server text for an event type or category the catalog does not know', () => {
    const { result } = renderHook(() => useEventTypeText());
    expect(result.current.eventTypeLabel({ type: 'pool.created', label: 'Pool created' })).toBe(
      'Pool created',
    );
    expect(result.current.categoryName({ category_id: 'pools', category: 'Pools' })).toBe('Pools');
  });

  it('shows the server text for a new type whose ID is a prefix of known ones', () => {
    // `admin.backup` names a group of entries in the nested catalog, not a label.
    const { result } = renderHook(() => useEventTypeText());
    expect(result.current.eventTypeLabel({ type: 'admin.backup', label: 'Backup event' })).toBe(
      'Backup event',
    );
  });
});
