import { describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { useEventTypeText } from './use-event-type-text';

describe('useEventTypeText', () => {
  it('takes a known event type label and category from the catalog, not the server', () => {
    const { result } = renderHook(() => useEventTypeText());
    expect(
      result.current.eventTypeLabel({ type: 'admin.backup.failed', label: 'server label' }),
    ).toBe('Scheduled backup failed');
    expect(result.current.categoryName('Import / Export')).toBe('Import / Export');
  });

  it('shows the server text for an event type or category the catalog does not know', () => {
    const { result } = renderHook(() => useEventTypeText());
    expect(result.current.eventTypeLabel({ type: 'pool.created', label: 'Pool created' })).toBe(
      'Pool created',
    );
    expect(result.current.categoryName('Pools')).toBe('Pools');
  });

  it('shows the server text for a new type whose ID is a prefix of known ones', () => {
    // `admin.backup` names a group of entries in the nested catalog, not a label.
    const { result } = renderHook(() => useEventTypeText());
    expect(result.current.eventTypeLabel({ type: 'admin.backup', label: 'Backup event' })).toBe(
      'Backup event',
    );
  });
});
