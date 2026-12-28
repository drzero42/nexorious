import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Loader2, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { Button } from '@/components/ui/button';
import { useJob, useJobItems } from '@/hooks/use-jobs';
import { useCheckPricesNow } from '@/hooks/use-price-tracking';
import { markJobEnded } from '@/hooks/stale-views';
import { JobItemStatus, JobStatus, JobType } from '@/types';

/** Checks all the user's prices now, and says how that went. */
export function CheckPricesButton() {
  const { t, i18n } = useTranslation('games');
  const queryClient = useQueryClient();
  const check = useCheckPricesNow();
  const jobId = check.data ?? undefined;
  const { data: job } = useJob(jobId);
  const ended = job?.isTerminal ?? false;
  const failed = ended && (job?.progress.failed ?? 0) > 0;
  const { data: failures } = useJobItems(jobId ?? '', JobItemStatus.FAILED, 1, 50, {
    enabled: failed,
  });
  const checking = check.isPending || (jobId !== undefined && !ended);

  // The checked prices are on screen.
  useEffect(() => {
    if (ended) markJobEnded(queryClient, JobType.PRICE_CHECK);
  }, [ended, jobId, queryClient]);

  const start = () =>
    check.mutate(undefined, {
      onSuccess: (id) => {
        if (id === null) toast.info(t('priceTracking.check.nothing'));
      },
      onError: (err) => toast.error(errorText(err, t('priceTracking.check.failed'))),
    });

  const result = () => {
    if (checking) return t('priceTracking.check.checking');
    if (failures && failed) {
      const names = failures.items.map((i) => i.sourceTitle);
      return t('priceTracking.check.unanswered', {
        storefronts: new Intl.ListFormat(i18n.language).format(names),
      });
    }
    if (ended && !failed && job?.status === JobStatus.COMPLETED) {
      return t('priceTracking.check.done');
    }
    return t('priceTracking.check.nowHint');
  };

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <Button type="button" variant="outline" size="sm" onClick={start} disabled={checking}>
        {checking ? (
          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
        ) : (
          <RefreshCw className="mr-2 h-4 w-4" />
        )}
        {t('priceTracking.check.now')}
      </Button>
      <span role="status" className="text-caption text-muted-foreground">
        {result()}
      </span>
    </div>
  );
}
