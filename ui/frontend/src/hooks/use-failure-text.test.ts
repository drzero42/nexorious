import { afterEach, describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { i18n } from '@/i18n';
import { useFailureText } from './use-failure-text';

const failure = (
  errorMessage: string | null,
  errorCode: string | null = null,
  errorParams: Record<string, unknown> | null = null,
) => ({ errorMessage, errorCode, errorParams });

describe('useFailureText', () => {
  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  it('shows a coded failure from the catalog, its count picking the plural form', () => {
    const { result } = renderHook(() => useFailureText());
    const text = (count: number) =>
      result.current(failure('the storefront returned …', 'empty_library_fetch', { count }));
    expect(text(1)).toContain('while 1 game is known');
    expect(text(3)).toContain('while 3 games are known');
  });

  it('shows the server message for a failure without a code, or with an unknown one', () => {
    const { result } = renderHook(() => useFailureText());
    expect(result.current(failure('parse payload: boom'))).toBe('parse payload: boom');
    expect(result.current(failure('something new', 'added_later'))).toBe('something new');
  });

  it('is null without a failure', () => {
    const { result } = renderHook(() => useFailureText());
    expect(result.current(failure(null))).toBeNull();
  });
});
