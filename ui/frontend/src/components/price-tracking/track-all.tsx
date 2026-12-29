import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Loader2, Tag } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { useDisplayedJob, type FollowedKind } from '@/hooks/use-displayed-job';
import { markGamesTracked } from '@/hooks/stale-views';
import { useTrackAllPrices } from '@/hooks/use-price-tracking';
import { useSettings } from '@/hooks/use-settings';
import { JobStatus, JobType } from '@/types';
import type { PriceTracking } from '@/types/price-tracking';
import { SetupDialog } from './setup-dialog';

const FOLLOWED_KINDS: readonly FollowedKind[] = [
  { kind: JobType.TRACK_ALL_PRICES, hidesCleanCompletion: true },
];

/** Starts tracking every game on the Wishlist, and shows how far that is. */
export function TrackAll({ tracking }: { tracking: PriceTracking }) {
  const { t } = useTranslation('games');
  const queryClient = useQueryClient();
  const { data: settings } = useSettings();
  const [settingUp, setSettingUp] = useState(false);
  const trackAll = useTrackAllPrices();
  const { job, isOpen, isEnded, cancel, isCancelling } = useDisplayedJob(FOLLOWED_KINDS, {
    cancelled: t('priceTracking.trackAll.cancelled'),
    cancelFailed: t('priceTracking.trackAll.cancelFailed'),
  });

  // Shows the prices found so far: a long Wishlist takes hours.
  const done = isOpen && job ? job.progress.done : 0;
  useEffect(() => {
    if (done > 0) markGamesTracked(queryClient);
  }, [done, queryClient]);

  const start = () =>
    trackAll.mutate(undefined, {
      onError: (err) => toast.error(errorText(err, t('priceTracking.trackAll.failed'))),
    });

  if (job && isOpen) {
    const { total, percent } = job.progress;
    const title = t('priceTracking.trackAll.title');
    return (
      <section aria-label={title} className="max-w-md space-y-2">
        <div className="flex items-baseline justify-between gap-2 text-sm">
          <span className="font-medium">{title}</span>
          <span className="text-muted-foreground tabular-nums">
            {t('priceTracking.trackAll.progress', { done, total })}
          </span>
        </div>
        <Progress value={percent} aria-label={title} />
        <div className="flex items-center justify-between gap-2">
          <span className="text-caption text-muted-foreground">
            {t('priceTracking.trackAll.hintRunning')}
          </span>
          <Button variant="outline" size="sm" onClick={cancel} disabled={isCancelling}>
            {t('cancel', { ns: 'common' })}
          </Button>
        </div>
      </section>
    );
  }
  if (!tracking.hasUntracked) return null;

  const incomplete = isEnded && job?.status === JobStatus.COMPLETED && job.progress.failed > 0;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <Button
        variant="outline"
        size="sm"
        // The dialog asks to confirm the deal region, so it must be known.
        disabled={trackAll.isPending || !settings}
        onClick={() => (tracking.defaults.confirmed ? start() : setSettingUp(true))}
      >
        {trackAll.isPending ? (
          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
        ) : (
          <Tag className="mr-2 h-4 w-4" />
        )}
        {trackAll.isPending
          ? t('priceTracking.trackAll.starting')
          : t('priceTracking.trackAll.start')}
      </Button>
      <span className="text-caption text-muted-foreground">
        {incomplete ? t('priceTracking.trackAll.incomplete') : t('priceTracking.trackAll.hint')}
      </span>
      {settingUp && settings && (
        <SetupDialog
          tracking={tracking}
          dealRegion={settings.dealRegion}
          confirmLabel={t('priceTracking.trackAll.confirm')}
          onClose={() => setSettingUp(false)}
          onSaved={() => {
            setSettingUp(false);
            start();
          }}
        />
      )}
    </div>
  );
}
