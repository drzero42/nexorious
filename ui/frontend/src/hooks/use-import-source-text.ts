import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { ImportSourceInfo } from '@/types';

/**
 * Display text for an import source, in the language shown. The server
 * registry (internal/services/importsource/registry.go) sends each source's
 * description and features in English; they are translated by source slug
 * (`importExport.sources.vglist`) from the `sync` catalog. A source without a
 * catalog entry shows the server's text.
 */
export function useImportSourceText() {
  const { t } = useTranslation('sync');
  return useCallback(
    (src: Pick<ImportSourceInfo, 'slug' | 'description' | 'features'>) => {
      const sources = t('importExport.sources', { returnObjects: true });
      if (!Object.hasOwn(sources, src.slug)) {
        return { description: src.description, features: src.features };
      }
      const text = sources[src.slug as keyof typeof sources];
      return { description: text.description, features: Object.values(text.features) };
    },
    [t],
  );
}
