import { i18n } from '@/i18n';
import type { ExternalGameEdition } from '@/types';

/**
 * editionLabel tells an edition (or a sync entry) apart from same-title ones:
 * its platforms and the storefront's id for it (#1452). Resolved in the
 * language shown when called, so call it when rendering.
 */
export function editionLabel(edition: Pick<ExternalGameEdition, 'platforms' | 'external_id'>) {
  const platforms =
    edition.platforms.length > 0
      ? edition.platforms.join(', ')
      : i18n.t('edition.noPlatforms', { ns: 'sync' });
  return i18n.t('edition.label', { ns: 'sync', platforms, id: edition.external_id });
}
