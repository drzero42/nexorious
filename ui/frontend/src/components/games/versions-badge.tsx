import { Layers } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@/components/ui/badge';

/**
 * Marks a library entry that stands for a game the user owns in several
 * versions (#2018), with how many; nothing for one version or none known.
 */
export function VersionsBadge({ count }: { count: number | undefined }) {
  const { t } = useTranslation('games');
  if (!count || count < 2) return null;
  const label = t('card.versionsOwned', { count });
  return (
    <Badge variant="outline" className="shrink-0 gap-1" aria-label={label} title={label}>
      <Layers className="h-3 w-3" aria-hidden="true" />
      {count}
    </Badge>
  );
}
