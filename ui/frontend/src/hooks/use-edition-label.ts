import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { ExternalGameEdition } from '@/types';

/**
 * Returns a labeller that tells an edition (or a sync entry) apart from
 * same-title ones: its platforms and the storefront's id for it (#1452), in
 * the language shown.
 */
export function useEditionLabel() {
  const { t } = useTranslation('sync');
  return useCallback(
    (edition: Pick<ExternalGameEdition, 'platforms' | 'external_id'>) => {
      const platforms =
        edition.platforms.length > 0 ? edition.platforms.join(', ') : t('edition.noPlatforms');
      return t('edition.label', { platforms, id: edition.external_id });
    },
    [t],
  );
}
