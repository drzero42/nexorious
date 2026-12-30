import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { QueryClient } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { render, waitFor } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { localStorageMock } from '@/test/setup';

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

// A settings endpoint that keeps what is saved, and lists the saves it got.
function fakeSettingsServer(initial: { language: string; browser_language: string }) {
  const settings = { deal_region: 'us', date_format: 'auto', theme: 'system', ...initial };
  const saves: unknown[] = [];
  server.use(
    http.get('/api/settings', () => HttpResponse.json(settings)),
    http.patch('/api/settings', async ({ request }) => {
      const patch = (await request.json()) as object;
      saves.push(patch);
      Object.assign(settings, patch);
      return HttpResponse.json(settings);
    }),
  );
  return { settings, saves };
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
    fakeSettingsServer({ language: 'es', browser_language: '' });
    const { i18n, LanguageSync } = await loadI18n();
    expect(i18n.language).toBe('en');

    render(<LanguageSync />);

    await waitFor(() => expect(i18n.language).toBe('es'));
    expect(localStorage.getItem(CACHE_KEY)).toBe('es');
    expect(document.documentElement.lang).toBe('es');
  });

  it('caches the browser language when the saved setting is auto', async () => {
    localStorage.setItem(CACHE_KEY, 'en');
    fakeSettingsServer({ language: 'auto', browser_language: '' });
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

  describe('reporting the browser language', () => {
    // The loaded settings are applied, which caches the language, and a report,
    // if one was due, is answered.
    async function settled(queryClient: QueryClient) {
      await waitFor(() => expect(localStorage.getItem(CACHE_KEY)).not.toBeNull());
      await waitFor(() => expect(queryClient.isMutating()).toBe(0));
    }

    function newClient() {
      return new QueryClient({ defaultOptions: { queries: { retry: false } } });
    }

    it.each([
      { why: 'none is stored', language: 'auto', stored: '' },
      { why: 'another is stored', language: 'auto', stored: 'en' },
      { why: 'the saved language has no catalog', language: 'gl', stored: '' },
    ])('reports it once when $why', async ({ language, stored }) => {
      const { saves } = fakeSettingsServer({ language, browser_language: stored });
      const { LanguageSync } = await loadI18n();
      const queryClient = newClient();

      render(<LanguageSync />, { queryClient });

      await waitFor(() => expect(saves).toEqual([{ browser_language: 'es' }]));
      await settled(queryClient);
      expect(saves).toHaveLength(1);
    });

    it('reports English for a browser with no translated language', async () => {
      vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['da-DK']);
      const { saves } = fakeSettingsServer({ language: 'auto', browser_language: 'es' });
      const { LanguageSync } = await loadI18n();

      render(<LanguageSync />);

      await waitFor(() => expect(saves).toEqual([{ browser_language: 'en' }]));
    });

    it.each([
      { why: 'it is already stored', language: 'auto', stored: 'es' },
      { why: 'a translated language is chosen', language: 'en', stored: '' },
    ])('reports nothing when $why', async ({ language, stored }) => {
      const { saves } = fakeSettingsServer({ language, browser_language: stored });
      const { LanguageSync } = await loadI18n();
      const queryClient = newClient();

      render(<LanguageSync />, { queryClient });

      await settled(queryClient);
      expect(saves).toEqual([]);
    });

    it('reports it when the setting is switched to Browser default', async () => {
      const { settings, saves } = fakeSettingsServer({ language: 'en', browser_language: 'en' });
      const { LanguageSync } = await loadI18n();
      const queryClient = newClient();
      render(<LanguageSync />, { queryClient });
      await settled(queryClient);

      settings.language = 'auto';
      await queryClient.invalidateQueries({ queryKey: ['settings'] });

      await waitFor(() => expect(saves).toEqual([{ browser_language: 'es' }]));
    });

    it('does not repeat a failed report until the app is opened again', async () => {
      fakeSettingsServer({ language: 'auto', browser_language: '' });
      let attempts = 0;
      server.use(
        http.patch('/api/settings', () => {
          attempts++;
          return new HttpResponse(null, { status: 500 });
        }),
      );
      const { LanguageSync } = await loadI18n();
      const queryClient = newClient();
      const { unmount } = render(<LanguageSync />, { queryClient });
      await waitFor(() => expect(attempts).toBe(1));
      await settled(queryClient);

      await queryClient.invalidateQueries({ queryKey: ['settings'] });
      await settled(queryClient);
      expect(attempts).toBe(1);

      unmount();
      render(<LanguageSync />, { queryClient: newClient() });
      await waitFor(() => expect(attempts).toBe(2));
    });
  });
});
