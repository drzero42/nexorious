import { describe, expect, it, vi } from 'vitest';
import { renderHook } from '@testing-library/react';
import { JobSource } from '@/types/jobs';
import { useJobSourceLabel } from './use-job-source-label';

vi.mock('@/hooks', () => ({
  useAllStorefronts: () => ({ data: [{ name: 'steam', display_name: 'Steam' }] }),
}));

describe('useJobSourceLabel', () => {
  const label = () => renderHook(() => useJobSourceLabel()).result.current;

  it('names a storefront source by its catalog display name', () => {
    expect(label()('steam')).toBe('Steam');
  });

  it('translates the sources named by a word', () => {
    expect(label()(JobSource.MANUAL)).toBe('Manual');
    expect(label()(JobSource.SYSTEM)).toBe('System');
  });

  it('shows proper-noun sources as-is', () => {
    expect(label()(JobSource.VGLIST)).toBe('vglist');
    expect(label()(JobSource.NEXORIOUS)).toBe('Nexorious');
    expect(label()(JobSource.CSV)).toBe('CSV');
  });

  it('shows an unknown source as its raw value', () => {
    expect(label()('future-source')).toBe('future-source');
  });
});
