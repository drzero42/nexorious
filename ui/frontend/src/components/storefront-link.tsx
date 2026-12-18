import type { ReactNode } from 'react';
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

interface StoreSearchLinkProps {
  href: string;
  /** The link's accessible name, saying what it searches for. */
  label: string;
  className: string;
  children: ReactNode;
}

/** A Store search link (#2009): opens the store's search in a new tab, marked
 * with a magnifying glass where a Store link has the external-link icon. */
export function StoreSearchLink({ href, label, className, children }: StoreSearchLinkProps) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className={className}
      aria-label={label}
    >
      {children}
      <Search className="h-3 w-3 text-muted-foreground" aria-hidden />
    </a>
  );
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
      <StoreSearchLink
        href={storeSearchUrl}
        label={t('storeSearchThisGame', { storefront: storefront.display_name })}
        className={linkClass}
      >
        {inner}
      </StoreSearchLink>
    );
  }
  return <span className="text-sm text-muted-foreground">{inner}</span>;
}
