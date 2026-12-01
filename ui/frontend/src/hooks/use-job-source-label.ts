import { useTranslation } from 'react-i18next';
import { useAllStorefronts } from '@/hooks';
import { JobSource } from '@/types/jobs';

// Non-storefront sources whose name is a proper noun, shown as-is in every language.
const PROPER_NOUN_SOURCES: Partial<Record<JobSource, string>> = {
  [JobSource.VGLIST]: 'vglist',
  [JobSource.NEXORIOUS]: 'Nexorious',
  [JobSource.CSV]: 'CSV',
};

/**
 * Returns a labeller for job sources. Storefront-typed sources (steam,
 * epic-games-store, gog, playstation-store, humble-bundle, amazon-games) resolve to the
 * catalog display_name — the single source of truth. Non-storefront origins
 * are either proper nouns (vglist, csv, ...) or translated words (manual, system).
 */
export function useJobSourceLabel(): (source: JobSource | string) => string {
  const { t } = useTranslation('sync');
  const { data: storefronts } = useAllStorefronts();
  const byName = new Map((storefronts ?? []).map((s) => [s.name, s.display_name]));
  return (source) => {
    const storefront = byName.get(source);
    if (storefront) return storefront;
    if (source === JobSource.MANUAL || source === JobSource.SYSTEM) {
      return t(`jobs.source.${source}`);
    }
    return PROPER_NOUN_SOURCES[source as JobSource] ?? source;
  };
}
