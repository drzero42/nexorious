import { useTranslation } from 'react-i18next';

/** The language the interface is shown in; re-renders when it changes. */
export function useInterfaceLanguage(): string {
  const { i18n } = useTranslation();
  return i18n.resolvedLanguage ?? i18n.language;
}
