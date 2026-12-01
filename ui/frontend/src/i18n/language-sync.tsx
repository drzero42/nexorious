import { useEffect } from 'react';
import { useSettings } from '@/hooks';
import { applySavedLanguage } from './index';

/**
 * One-way bridge: applies the server-stored language once settings load (and
 * whenever it changes), so the server is the authority over the cached value.
 * Renders nothing. Mounted inside the authenticated layout so the
 * authenticated /api/settings endpoint is never hit for anonymous visitors.
 */
export function LanguageSync() {
  const { data } = useSettings();
  const language = data?.language;

  useEffect(() => {
    if (language) applySavedLanguage(language);
  }, [language]);

  return null;
}
