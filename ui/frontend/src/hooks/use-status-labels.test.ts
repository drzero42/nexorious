import { describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { OwnershipStatus, PlayStatus } from '@/types';
import { useStatusLabels } from './use-status-labels';

describe('useStatusLabels', () => {
  const labels = () => renderHook(() => useStatusLabels()).result.current;

  it('labels a known status from the catalog', () => {
    expect(labels().playStatusLabel(PlayStatus.IN_PROGRESS)).toBe('In Progress');
    expect(labels().ownershipStatusLabel(OwnershipStatus.NO_LONGER_OWNED)).toBe('No Longer Owned');
  });

  it('shows an unknown status as its raw value', () => {
    expect(labels().playStatusLabel('abandoned')).toBe('abandoned');
    expect(labels().ownershipStatusLabel('gifted')).toBe('gifted');
  });
});
