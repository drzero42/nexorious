import { describe, it, expect, vi, beforeAll } from 'vitest';

// Only English is complete today; a second complete language makes the
// choices between setting, browser and fallback observable.
vi.mock('./languages', () => ({
  LANGUAGES: [
    { code: 'en', name: 'English' },
    { code: 'es', name: 'Español' },
  ],
}));

// The test setup has already loaded the real modules; load fresh copies that
// see the mocked list.
let resolveLanguage: typeof import('./resolve').resolveLanguage;
let resolveSavedLanguage: typeof import('./resolve').resolveSavedLanguage;
beforeAll(async () => {
  vi.resetModules();
  ({ resolveLanguage, resolveSavedLanguage } = await import('./resolve'));
});

describe('resolveLanguage', () => {
  it('uses the saved setting over the browser', () => {
    expect(resolveLanguage('es', ['en-US', 'en'])).toBe('es');
    expect(resolveLanguage('en', ['es-ES'])).toBe('en');
  });

  it('resolves a saved regional code on its language part', () => {
    expect(resolveLanguage('es-MX', ['en-US'])).toBe('es');
  });

  it('follows the browser for auto and for no setting', () => {
    expect(resolveLanguage('auto', ['es-ES', 'en'])).toBe('es');
    expect(resolveLanguage(null, ['es-ES'])).toBe('es');
    expect(resolveLanguage(undefined, ['es-ES'])).toBe('es');
    expect(resolveLanguage('', ['es-ES'])).toBe('es');
  });

  it('follows the browser when the saved code has no complete catalog', () => {
    expect(resolveLanguage('da', ['es-ES'])).toBe('es');
    expect(resolveLanguage('fr-CA', ['es'])).toBe('es');
  });

  it('takes the first browser language that has a complete catalog', () => {
    expect(resolveLanguage('auto', ['da-DK', 'es-419', 'en-GB'])).toBe('es');
    expect(resolveLanguage('auto', ['da', 'en-GB', 'es'])).toBe('en');
  });

  it('resolves browser tags with a script or numeric region on the language part', () => {
    expect(resolveLanguage('auto', ['es-419'])).toBe('es');
    expect(resolveLanguage('auto', ['zh-Hans-CN', 'es-Latn-MX'])).toBe('es');
  });

  it('matches the language part case-insensitively', () => {
    expect(resolveLanguage('auto', ['ES-es'])).toBe('es');
  });

  it('falls back to English when nothing resolves', () => {
    expect(resolveLanguage('auto', ['da-DK', 'sv'])).toBe('en');
    expect(resolveLanguage('xx', [])).toBe('en');
  });
});

describe('resolveSavedLanguage', () => {
  it('keeps a complete language and resolves a regional code to it', () => {
    expect(resolveSavedLanguage('es')).toBe('es');
    expect(resolveSavedLanguage('es-MX')).toBe('es');
  });

  it('is auto for auto, no setting, and a code with no complete catalog', () => {
    expect(resolveSavedLanguage('auto')).toBe('auto');
    expect(resolveSavedLanguage(undefined)).toBe('auto');
    expect(resolveSavedLanguage('da')).toBe('auto');
  });
});
