import { Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { StorefrontIcon } from '@/components/ui/platform-icon';
import type { Storefront } from '@/types';

interface StorefrontLabelProps {
  storefront: Storefront;
  storeUrl?: string;
  /** A Store search link, used only when there is no storeUrl (#2009). */
  storeSearchUrl?: string;
}

export function StorefrontLabel({ storefront, storeUrl, storeSearchUrl }: StorefrontLabelProps) {
  const { t } = useTranslation('common');
  const inner = (
    <span className="inline-flex items-center gap-1">
      <StorefrontIcon storefront={storefront} size="sm" decorative />
      {storefront.display_name}
    </span>
  );
  const linkClass =
    'inline-flex items-center gap-1 text-sm text-muted-foreground underline-offset-2 hover:underline';

  if (storeUrl) {
    return (
      <a href={storeUrl} target="_blank" rel="noopener noreferrer" className={linkClass}>
        {inner}
      </a>
    );
  }
  if (storeSearchUrl) {
    return (
      <a
        href={storeSearchUrl}
        target="_blank"
        rel="noopener noreferrer"
        className={linkClass}
        aria-label={t('storeSearchThisGame', { storefront: storefront.display_name })}
      >
        {inner}
        <Search className="h-3 w-3" aria-hidden />
      </a>
    );
  }
  return <span className="text-sm text-muted-foreground">{inner}</span>;
}
