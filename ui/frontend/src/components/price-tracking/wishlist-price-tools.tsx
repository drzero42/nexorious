import { useTranslation } from 'react-i18next';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { useJobEndedWatch } from '@/hooks/use-job-ended-watch';
import { JobType } from '@/types';
import type { PriceTracking } from '@/types/price-tracking';
import { CheckPricesButton } from './check-prices-button';
import { TrackAll } from './track-all';

interface WishlistPriceToolsProps {
  tracking: PriceTracking;
  /** Only the games on target are shown. */
  onTarget: boolean;
  onTargetChange: (on: boolean) => void;
}

/** What the Wishlist page offers while price tracking is on. */
export function WishlistPriceTools({
  tracking,
  onTarget,
  onTargetChange,
}: WishlistPriceToolsProps) {
  const { t } = useTranslation('games');
  // Shows what a check on schedule found.
  useJobEndedWatch(JobType.PRICE_CHECK);

  return (
    <div className="space-y-3">
      <TrackAll tracking={tracking} />
      {tracking.tracksAny && <CheckPricesButton />}
      {(tracking.tracksAny || onTarget) && (
        <div className="flex items-center gap-2">
          <Switch id="on-target-only" checked={onTarget} onCheckedChange={onTargetChange} />
          <Label htmlFor="on-target-only">{t('priceTracking.onTargetOnly')}</Label>
        </div>
      )}
    </div>
  );
}
