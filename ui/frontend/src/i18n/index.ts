/**
 * Interface language for the SPA: the i18next instance, which language is
 * shown, and the pattern every converted file follows.
 *
 * Which language is shown
 *
 * The saved setting (`user_settings.language`) wins, then the browser's
 * languages in order, then English; a code resolves on its language part
 * (`es-MX` → `es`), and only languages in `LANGUAGES` (complete catalogs) are
 * ever resolved to. Signed out, the interface follows the browser. Signed in,
 * `LanguageSync` applies the saved setting when it loads. Until it does, the
 * language last resolved for the signed-in user is kept in localStorage and
 * used from the first paint, so a reload does not flash the browser's
 * language. The server's setting stays the authority and replaces the cached
 * value; the cached value is removed when the session ends
 * (`followBrowserLanguage`). The `<html lang>` attribute follows the language.
 *
 * While the setting follows the browser, `LanguageSync` also reports the
 * language shown to the server (`user_settings.browser_language`), which sends
 * notifications in it.
 *
 * Converting a file
 *
 * - Text in a component: `const { t } = useTranslation('<namespace>')`, then
 *   `t('key')`. Catalogs live in `locales/en/<namespace>.json`, one namespace
 *   per area plus `common` for words more than one area uses. Keys are typed
 *   against the English catalog, so a misspelt key fails `npm run check`.
 * - Interpolation and plurals: `t('library.cleared', { count })` with
 *   `cleared_one` / `cleared_other` keys holding `{{count}}`. Never build a
 *   plural with a ternary on the count.
 * - Toasts are ordinary calls: `toast.success(t('…'))` inside the component.
 * - A sentence with markup in it (`<strong>`, `<code>`, a link) is one
 *   catalog entry rendered with `<Trans t={t} i18nKey="…" components={…} />`,
 *   the markup named in the text (`<strong>…</strong>`), so a translation can
 *   move it. See the warning banners in `routes/_authenticated.tsx`.
 * - A page title in a route's `head()` is `i18n.t('…', { ns })`. It is read
 *   on navigation, so after a language change it updates on the next one.
 * - Text defined outside a component is resolved when it is shown, never when
 *   the module loads (the language is not known then, and may change):
 *   - A label map holds keys or the values a key is built from, not text:
 *     `THEME_OPTIONS` holds values and is rendered with
 *     t(`theme.${o.value}`), so the key stays typed.
 *   - A validation schema passes a function as the message, so it is read
 *     when validation runs: `z.string().min(1, { error: () =>
 *     i18n.t('apiKeys.nameRequired', { ns: 'profile' }) })`.
 * - API errors become display text through `errorText` (`@/api/error-text`),
 *   given the caller's per-action fallback. Keep the failure, not its text,
 *   in state, and call `errorText` when rendering (see `AuthProvider`). An
 *   error the server sends with a code (internal/apierror) is shown with the
 *   `errors` namespace's text for that code, keyed by the code.
 * - `components/ui` holds shadcn components with their text converted:
 *   re-adding one with `npx shadcn add` overwrites that, so convert it again.
 *
 * What the lint rule does not check
 *
 * `i18next/no-literal-string` runs in `jsx-only` mode on the files listed in
 * `eslint.config.mjs` (each area adds its own): it flags JSX text and the
 * text-bearing attributes (`aria-label`, `aria-description`, `title`,
 * `placeholder`, `alt`, `label`); other attributes hold identifiers and are not
 * checked. It does not see toast messages, validation messages, label maps or
 * template literals, so a passing rule does not show those are converted.
 * Check them by reading the code.
 *
 * Adding a language
 *
 * Copy every namespace of `locales/en` to `locales/<code>`, translate it,
 * register it in `resources.ts` and add it to `LANGUAGES`. `catalogs.test.ts`
 * fails until each namespace has exactly English's keys (plural keys with the
 * language's own plural forms) and each entry keeps English's placeholders and
 * markup. Proper nouns (Nexorious, platform and storefront names, game titles)
 * stay as they are. Server-produced text gets no entries, apart from the
 * `errors` namespace: the text for the codes the server's errors carry.
 *
 * Tests load the real English catalog (`src/test/setup.ts`), so text queries
 * match the English strings.
 */
import { createInstance } from 'i18next';
import { initReactI18next } from 'react-i18next';
import { LANGUAGES, type LanguageCode } from './languages';
import { FALLBACK_LANGUAGE, isCompleteLanguage, resolveLanguage } from './resolve';
import { defaultNS, resources } from './resources';

const CACHE_KEY = 'nexorious:language:v1';

function browserLanguages(): readonly string[] {
  if (typeof navigator === 'undefined') return [];
  return navigator.languages?.length ? navigator.languages : [navigator.language];
}

function readCachedLanguage(): LanguageCode | null {
  try {
    const cached = localStorage.getItem(CACHE_KEY);
    return cached && isCompleteLanguage(cached) ? cached : null;
  } catch {
    return null;
  }
}

function writeCachedLanguage(code: LanguageCode): void {
  try {
    localStorage.setItem(CACHE_KEY, code);
  } catch {
    // Storage unavailable: the next load follows the browser until settings arrive.
  }
}

function clearCachedLanguage(): void {
  try {
    localStorage.removeItem(CACHE_KEY);
  } catch {
    // Storage unavailable: nothing was cached.
  }
}

function show(code: LanguageCode): void {
  if (i18n.language !== code) void i18n.changeLanguage(code);
}

export const i18n = createInstance();

void i18n.use(initReactI18next).init({
  resources,
  lng: readCachedLanguage() ?? resolveLanguage(null, browserLanguages()),
  fallbackLng: FALLBACK_LANGUAGE,
  supportedLngs: LANGUAGES.map((l) => l.code),
  ns: Object.keys(resources.en),
  defaultNS,
  interpolation: { escapeValue: false },
  initAsync: false,
  react: { useSuspense: false },
});

if (typeof document !== 'undefined') {
  document.documentElement.lang = i18n.language;
  i18n.on('languageChanged', (lng) => {
    document.documentElement.lang = lng;
  });
}

/**
 * Shows the signed-in user's saved language (resolved; "auto" follows the
 * browser), caches it for the next load and returns it.
 */
export function applySavedLanguage(saved: string): LanguageCode {
  const code = resolveLanguage(saved, browserLanguages());
  writeCachedLanguage(code);
  show(code);
  return code;
}

/** Ends the signed-in user's language: drops the cached value and follows the browser. */
export function followBrowserLanguage(): void {
  clearCachedLanguage();
  show(resolveLanguage(null, browserLanguages()));
}
