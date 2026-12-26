import { useTranslation } from 'react-i18next';
import { Link } from '@tanstack/react-router';
import { ExternalLink } from 'lucide-react';
import { PLATFORMS_HASH } from '@/lib/platforms-hash';
import { cn } from '@/lib/utils';

/**
 * Ends every list for choosing a copy's platform. It opens the Platforms card
 * in a new tab, so nothing filled in here is lost.
 */
export function ChoosePlatformsLink({ className }: { className?: string }) {
  const { t } = useTranslation('shell');
  return (
    <Link
      to="/profile"
      hash={PLATFORMS_HASH}
      target="_blank"
      className={cn(
        'inline-flex min-h-6 items-center gap-1.5 text-sm text-primary hover:underline',
        className,
      )}
    >
      {t('platformSelector.choosePlatforms')}
      <ExternalLink className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
    </Link>
  );
}
