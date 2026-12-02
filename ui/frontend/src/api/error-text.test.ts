import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { i18n } from '@/i18n';
import { ApiErrorException } from './client';
import { errorText } from './error-text';

// A made-up code: no production code has params yet, and test codes stay out
// of the server's registry (internal/apierror) and the catalog files. The
// entry is added to this file's i18n instance only (Vitest isolates modules
// per test file), and is not removed: i18next holds the imported catalogs by
// reference, so removing a bundle would delete them.
const CODE = 'test_games_in_pool';

describe('errorText', () => {
  beforeAll(() => {
    i18n.addResource('en', 'errors', CODE, '{{count}} games are already in {{pool}}');
    i18n.addResource('es', 'errors', CODE, '{{count}} juegos ya están en {{pool}}');
  });

  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  const coded = new ApiErrorException('3 games are already in Backlog', 409, undefined, CODE, {
    count: 3,
    pool: 'Backlog',
  });

  it('shows a coded error in the interface language, its params filled in', async () => {
    expect(errorText(coded, 'fallback')).toBe('3 games are already in Backlog');
    await i18n.changeLanguage('es');
    expect(errorText(coded, 'fallback')).toBe('3 juegos ya están en Backlog');
  });

  it('shows the catalog text of a generic code over the server message', async () => {
    const err = new ApiErrorException('not found', 404, undefined, 'not_found');
    expect(errorText(err, 'fallback')).toBe('It could not be found. It may have been deleted.');
    await i18n.changeLanguage('es');
    expect(errorText(err, 'fallback')).toBe('No se ha encontrado. Puede que se haya eliminado.');
  });

  it('shows the server message for an error without a code', () => {
    expect(errorText(new ApiErrorException('pool name taken', 409), 'fallback')).toBe(
      'pool name taken',
    );
  });

  it('shows the server message for a code the catalogs do not know', async () => {
    const err = new ApiErrorException('something new', 400, undefined, 'not_in_any_catalog');
    await i18n.changeLanguage('es');
    expect(errorText(err, 'fallback')).toBe('something new');
  });

  it('shows the fallback when there is no message', () => {
    expect(errorText(new ApiErrorException('', 500), 'fallback')).toBe('fallback');
    expect(errorText('not an error', 'fallback')).toBe('fallback');
  });
});
