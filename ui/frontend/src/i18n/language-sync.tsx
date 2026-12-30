import { useEffect } from 'react';
import { useSettings, useUpdateSettings } from '@/hooks';
import { applySavedLanguage } from './index';
import { resolveSavedLanguage } from './resolve';

/**
 * Applies the server-stored language once settings load (and whenever it
 * changes), so the server is the authority over the cached value. While that
 * setting follows the browser, it also reports the language shown when the
 * server has another one stored, so notifications use it. A failed report is
 * silent and is tried again the next time the app is opened.
 * Renders nothing. Mounted inside the authenticated layout so the
 * authenticated /api/settings endpoint is never hit for anonymous visitors.
 */
export function LanguageSync() {
  const { data } = useSettings();
  const { mutate } = useUpdateSettings();
  const language = data?.language;
  const browserLanguage = data?.browserLanguage;

  useEffect(() => {
    if (!language) return;
    const shown = applySavedLanguage(language);
    if (resolveSavedLanguage(language) === 'auto' && shown !== browserLanguage) {
      mutate({ browserLanguage: shown });
    }
  }, [language, browserLanguage, mutate]);

  return null;
}
