import { LANGUAGES, type LanguageCode } from './languages';

/** The language used when neither the setting nor the browser names a complete one. */
export const FALLBACK_LANGUAGE: LanguageCode = 'en';

/** Whether code names a language with a complete catalog. */
export function isCompleteLanguage(code: string): code is LanguageCode {
  return LANGUAGES.some((l) => l.code === code);
}

// Resolves one language tag on its language part ("es-MX" → "es"), or null
// when that language has no complete catalog.
function completeLanguageOf(tag: string): LanguageCode | null {
  const base = tag.split('-')[0]?.toLowerCase() ?? '';
  return isCompleteLanguage(base) ? base : null;
}

/**
 * Resolves a saved language setting to what the SPA honours: a complete
 * language, or "auto" for "auto" itself and for a code with no complete
 * catalog. The Language select shows this value.
 */
export function resolveSavedLanguage(saved: string | null | undefined): LanguageCode | 'auto' {
  if (!saved || saved === 'auto') return 'auto';
  return completeLanguageOf(saved) ?? 'auto';
}

/**
 * Picks the interface language: the saved setting when it resolves to a
 * complete language, otherwise the first of the browser's languages that does,
 * otherwise English.
 */
export function resolveLanguage(
  saved: string | null | undefined,
  browserLanguages: readonly string[],
): LanguageCode {
  const fromSetting = resolveSavedLanguage(saved);
  if (fromSetting !== 'auto') return fromSetting;
  for (const tag of browserLanguages) {
    const code = completeLanguageOf(tag);
    if (code) return code;
  }
  return FALLBACK_LANGUAGE;
}
