import { describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { useSmellText } from './use-smell-text';

describe('useSmellText', () => {
  it('takes a known check title and description from the catalog, not the server', () => {
    const { result } = renderHook(() => useSmellText());
    const check = { id: 'orphan-game', title: 'server title', description: 'server description' };
    expect(result.current.checkTitle(check)).toBe('Orphan game');
    expect(result.current.checkDescription(check)).toBe(
      "This game is in your library but isn't listed on any platform.",
    );
  });

  it('shows the server text for a check ID the catalog does not know', () => {
    const { result } = renderHook(() => useSmellText());
    const check = { id: 'future-check', title: 'Future check', description: 'Added later.' };
    expect(result.current.checkTitle(check)).toBe('Future check');
    expect(result.current.checkDescription(check)).toBe('Added later.');
  });

  it('translates a known detail line by value and passes an unknown one through', () => {
    const { result } = renderHook(() => useSmellText());
    expect(result.current.detailText('acquired date is in the future')).toBe(
      'acquired date is in the future',
    );
    expect(result.current.detailText('some new detail')).toBe('some new detail');
  });
});
