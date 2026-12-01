import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import { render, waitFor } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { localStorageMock } from '@/test/setup';

// Only English is complete today; a second complete language makes it
// observable which of cache, setting and browser is shown.
vi.mock('./languages', () => ({
  LANGUAGES: [
    { code: 'en', name: 'English' },
    { code: 'es', name: 'Español' },
  ],
}));

const CACHE_KEY = 'nexorious:language:v1';

// The test setup stubs localStorage with no-op spies; back them with a Map so
// the cache round-trips.
const store = new Map<string, string>();

// The module resolves its first language when it loads, so each test loads a
// fresh copy after arranging the cache and the browser's languages.
async function loadI18n() {
  vi.resetModules();
  const mod = await import('./index');
  const { LanguageSync } = await import('./language-sync');
  return { ...mod, LanguageSync };
}

function serveSettings(language: string) {
  server.use(
    http.get('/api/settings', () =>
      HttpResponse.json({ deal_region: 'us', date_format: 'auto', theme: 'system', language }),
    ),
  );
}

describe('interface language', () => {
  beforeEach(() => {
    store.clear();
    localStorageMock.getItem.mockImplementation((k: string) => store.get(k) ?? null);
    localStorageMock.setItem.mockImplementation((k: string, v: string) => void store.set(k, v));
    localStorageMock.removeItem.mockImplementation((k: string) => void store.delete(k));
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['es-ES', 'en']);
  });

  afterEach(() => {
    localStorageMock.getItem.mockReset();
    localStorageMock.setItem.mockReset();
    localStorageMock.removeItem.mockReset();
    vi.restoreAllMocks();
  });

  it('follows the browser when nothing is cached', async () => {
    const { i18n } = await loadI18n();
    expect(i18n.language).toBe('es');
    expect(document.documentElement.lang).toBe('es');
  });

  it('renders in the cached language from the first paint, before settings arrive', async () => {
    localStorage.setItem(CACHE_KEY, 'en');
    const { i18n } = await loadI18n();
    expect(i18n.language).toBe('en');
    expect(document.documentElement.lang).toBe('en');
  });

  it('ignores a cached code with no complete catalog', async () => {
    localStorage.setItem(CACHE_KEY, 'da');
    const { i18n } = await loadI18n();
    expect(i18n.language).toBe('es');
  });

  it('replaces the cached language with the server setting when it arrives', async () => {
    localStorage.setItem(CACHE_KEY, 'en');
    serveSettings('es');
    const { i18n, LanguageSync } = await loadI18n();
    expect(i18n.language).toBe('en');

    render(<LanguageSync />);

    await waitFor(() => expect(i18n.language).toBe('es'));
    expect(localStorage.getItem(CACHE_KEY)).toBe('es');
    expect(document.documentElement.lang).toBe('es');
  });

  it('caches the browser language when the saved setting is auto', async () => {
    localStorage.setItem(CACHE_KEY, 'en');
    serveSettings('auto');
    const { i18n, LanguageSync } = await loadI18n();

    render(<LanguageSync />);

    await waitFor(() => expect(i18n.language).toBe('es'));
    expect(localStorage.getItem(CACHE_KEY)).toBe('es');
  });

  it('removes the cached language when the session ends and follows the browser', async () => {
    localStorage.setItem(CACHE_KEY, 'en');
    const { i18n, followBrowserLanguage } = await loadI18n();
    expect(i18n.language).toBe('en');

    followBrowserLanguage();

    expect(localStorage.getItem(CACHE_KEY)).toBeNull();
    await waitFor(() => expect(i18n.language).toBe('es'));
  });
});
