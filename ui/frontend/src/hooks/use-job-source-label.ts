import { useTranslation } from 'react-i18next';
import { useAllStorefronts } from '@/hooks';
import { JobSource } from '@/types/jobs';

// How each non-storefront source is named: a word translated from the
// `sync` catalog's jobs.source.<value>, or a proper noun shown as-is in every
// language.
const NON_STOREFRONT_SOURCES: Partial<
  Record<JobSource, { translate: 'manual' | 'system' } | { name: string }>
> = {
  [JobSource.MANUAL]: { translate: 'manual' },
  [JobSource.SYSTEM]: { translate: 'system' },
  [JobSource.VGLIST]: { name: 'vglist' },
  [JobSource.NEXORIOUS]: { name: 'Nexorious' },
  [JobSource.CSV]: { name: 'CSV' },
};

/**
 * Returns a labeller for job sources. Storefront-typed sources (steam,
 * epic-games-store, gog, playstation-store, humble-bundle, amazon-games) resolve to the
 * catalog display_name — the single source of truth. Other sources are named
 * by NON_STOREFRONT_SOURCES; an unknown one shows as its raw value.
 */
export function useJobSourceLabel(): (source: JobSource | string) => string {
  const { t } = useTranslation('sync');
  const { data: storefronts } = useAllStorefronts();
  const byName = new Map((storefronts ?? []).map((s) => [s.name, s.display_name]));
  return (source) => {
    const storefront = byName.get(source);
    if (storefront) return storefront;
    const named = NON_STOREFRONT_SOURCES[source as JobSource];
    if (!named) return source;
    return 'translate' in named ? t(`jobs.source.${named.translate}`) : named.name;
  };
}
