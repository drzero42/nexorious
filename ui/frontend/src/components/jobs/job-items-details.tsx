import { useState, useEffect, useRef } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { useFailureText } from '@/hooks/use-failure-text';
import { useJobLabels } from '@/hooks/use-job-labels';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Skeleton } from '@/components/ui/skeleton';
import {
  ChevronDown,
  ChevronRight,
  AlertCircle,
  CheckCircle,
  Clock,
  Loader2,
  RotateCcw,
  Search,
  Ban,
} from 'lucide-react';
import { Link } from '@tanstack/react-router';
import {
  useJobItems,
  useRetryFailedItems,
  useRetryJobItem,
  useResolveJobItem,
  useSkipJobItem,
} from '@/hooks';
import { IGDBMatchDialog } from '@/components/sync/igdb-match-dialog';
import { JobItemStatus, JobStatus, getJobItemStatusVariant } from '@/types';
import { errorText } from '@/api/error-text';

interface JobItemsDetailsProps {
  jobId: string;
  progress: {
    pending: number;
    completed: number;
    pendingReview: number;
    skipped: number;
    failed: number;
    cancelled: number;
  };
  /** The Job's status. Failed items can be retried only in a completed Job. */
  jobStatus: string;
}

interface StatusSectionProps {
  jobId: string;
  status: JobItemStatus;
  count: number;
  defaultOpen?: boolean;
  canRetry: boolean;
}

function StatusSection({
  jobId,
  status,
  count,
  defaultOpen = false,
  canRetry,
}: StatusSectionProps) {
  const { t } = useTranslation('sync');
  const failureText = useFailureText();
  const { jobItemStatusLabel } = useJobLabels();
  const [isOpen, setIsOpen] = useState(defaultOpen);
  const [page, setPage] = useState(1);
  const prevCountRef = useRef(count);
  const { data, isLoading, refetch } = useJobItems(jobId, status, page, 20, {
    enabled: isOpen && count > 0,
  });

  // Refetch items when count changes (triggered by parent job polling)
  // This avoids duplicate polling - parent polls job, we react to count changes
  useEffect(() => {
    if (isOpen && count !== prevCountRef.current) {
      refetch();
    }
    prevCountRef.current = count;
  }, [count, isOpen, refetch]);

  // Retry mutations
  const retryAllMutation = useRetryFailedItems();
  const retryItemMutation = useRetryJobItem();

  // Review actions (pending_review import items)
  const resolveMutation = useResolveJobItem();
  const skipMutation = useSkipJobItem();
  const [matchItem, setMatchItem] = useState<{ id: string; title: string } | null>(null);

  // Determine section behavior
  const isFailedSection = status === JobItemStatus.FAILED;
  const isReviewSection = status === JobItemStatus.PENDING_REVIEW;
  const canRetryAll = isFailedSection && canRetry;
  const canRetryItem = canRetryAll;

  const handleSkip = async (itemId: string) => {
    try {
      await skipMutation.mutateAsync(itemId);
      toast.success(t('jobs.items.skipped'));
      refetch();
    } catch (error) {
      toast.error(errorText(error, t('jobs.items.skipFailed')));
    }
  };

  const handleSelectMatch = async (itemId: string, igdbId: number) => {
    try {
      await resolveMutation.mutateAsync({ itemId, igdbId });
      toast.success(t('jobs.items.matchApplied'));
      setMatchItem(null);
      refetch();
    } catch (error) {
      toast.error(errorText(error, t('jobs.items.matchFailed')));
    }
  };

  const handleRetryAll = async () => {
    try {
      const result = await retryAllMutation.mutateAsync(jobId);
      toast.success(t('jobs.items.retrying', { count: result.retriedCount }));
    } catch (error) {
      toast.error(errorText(error, t('jobs.items.retryAllFailed')));
    }
  };

  const handleRetryItem = async (itemId: string) => {
    try {
      await retryItemMutation.mutateAsync(itemId);
      toast.success(t('jobs.items.retryQueued'));
      refetch();
    } catch (error) {
      toast.error(errorText(error, t('jobs.items.retryFailed')));
    }
  };

  // Use the items query total when section is open and data is loaded,
  // ensuring the count badge stays in sync with the displayed items
  const displayCount = isOpen && data ? data.total : count;

  if (count === 0) return null;

  const iconMap: Record<JobItemStatus, React.ReactNode> = {
    [JobItemStatus.PENDING]: <Clock className="h-4 w-4 text-muted-foreground" />,
    [JobItemStatus.COMPLETED]: <CheckCircle className="h-4 w-4 text-success" />,
    [JobItemStatus.PENDING_REVIEW]: <AlertCircle className="h-4 w-4 text-warning" />,
    [JobItemStatus.SKIPPED]: <Clock className="h-4 w-4 text-muted-foreground" />,
    [JobItemStatus.FAILED]: <AlertCircle className="h-4 w-4 text-destructive" />,
    [JobItemStatus.CANCELLED]: <Ban className="h-4 w-4 text-muted-foreground" />,
  };

  return (
    <Collapsible open={isOpen} onOpenChange={setIsOpen}>
      <CollapsibleTrigger asChild>
        <Button variant="ghost" className="w-full justify-between px-4 py-2 h-auto">
          <div className="flex items-center gap-2">
            {isOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
            {iconMap[status]}
            <span>{jobItemStatusLabel(status)}</span>
          </div>
          <div className="flex items-center gap-2">
            {canRetryAll && (
              <Button
                variant="outline"
                size="sm"
                onClick={(e) => {
                  e.stopPropagation();
                  handleRetryAll();
                }}
                disabled={retryAllMutation.isPending}
                className="h-7"
              >
                {retryAllMutation.isPending ? (
                  <Loader2 className="h-3 w-3 animate-spin mr-1" />
                ) : (
                  <RotateCcw className="h-3 w-3 mr-1" />
                )}
                {t('jobs.items.retryAll')}
              </Button>
            )}
            <Badge variant={getJobItemStatusVariant(status)}>{displayCount}</Badge>
          </div>
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div className="border-l-2 border-muted ml-6 pl-4 py-2 space-y-2">
          {isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          ) : (
            <>
              {data?.items.map((item) => (
                <div
                  key={item.id}
                  className="flex items-start justify-between rounded-md border p-3 text-sm"
                >
                  <div className="min-w-0 flex-1">
                    {item.libraryEntryId ? (
                      <Link
                        to="/games/$id"
                        params={{ id: String(item.libraryEntryId) }}
                        className="font-medium truncate hover:underline text-primary block"
                      >
                        {item.libraryEntryTitle ?? item.sourceTitle}
                      </Link>
                    ) : (
                      <div className="font-medium truncate">{item.sourceTitle}</div>
                    )}
                    {item.libraryEntryTitle && item.libraryEntryTitle !== item.sourceTitle && (
                      <div className="text-xs truncate text-muted-foreground">
                        {item.sourceTitle}
                      </div>
                    )}
                    {item.errorMessage && (
                      <div className="text-xs mt-1 text-destructive">{failureText(item)}</div>
                    )}
                  </div>
                  {canRetryItem && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => handleRetryItem(item.id)}
                      disabled={retryItemMutation.isPending}
                      className="ml-2 h-8"
                      title={t('jobs.items.retry')}
                    >
                      {retryItemMutation.isPending ? (
                        <Loader2 className="h-3 w-3 animate-spin" />
                      ) : (
                        <RotateCcw className="h-3 w-3" />
                      )}
                    </Button>
                  )}
                  {isReviewSection && (
                    <div className="ml-2 flex gap-1">
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-8"
                        onClick={() => setMatchItem({ id: item.id, title: item.sourceTitle })}
                      >
                        <Search className="h-3 w-3 mr-1" />
                        {t('jobs.items.findMatch')}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-8"
                        onClick={() => handleSkip(item.id)}
                        disabled={skipMutation.isPending}
                        title={t('jobs.items.skip')}
                      >
                        <Ban className="h-3 w-3" />
                      </Button>
                    </div>
                  )}
                </div>
              ))}
              {data && data.pages > 1 && (
                <div className="flex items-center justify-center gap-2 pt-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    disabled={page <= 1}
                  >
                    {t('previous', { ns: 'common' })}
                  </Button>
                  <span className="text-sm text-muted-foreground">
                    {t('page', { ns: 'common', page, pages: data.pages })}
                  </span>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPage((p) => Math.min(data.pages, p + 1))}
                    disabled={page >= data.pages}
                  >
                    {t('next', { ns: 'common' })}
                  </Button>
                </div>
              )}
            </>
          )}
        </div>
      </CollapsibleContent>
      {matchItem && (
        <IGDBMatchDialog
          open
          title={t('jobs.items.matchDialogTitle')}
          initialQuery={matchItem.title}
          onClose={() => setMatchItem(null)}
          onSelect={(candidate) => handleSelectMatch(matchItem.id, candidate.igdb_id)}
          initialShow="games"
        />
      )}
    </Collapsible>
  );
}

export function JobItemsDetails({ jobId, progress, jobStatus }: JobItemsDetailsProps) {
  const { t } = useTranslation('sync');
  // Retry reopens a completed Job; a failed or cancelled Job is never reopened
  // (the server answers 409), and an active one is still being worked.
  const canRetry = jobStatus === JobStatus.COMPLETED;
  // Order sections: needs review first (action required), then failed, then others
  const sections = [
    {
      status: JobItemStatus.PENDING_REVIEW,
      count: progress.pendingReview,
      defaultOpen: progress.pendingReview > 0,
    },
    { status: JobItemStatus.FAILED, count: progress.failed, defaultOpen: progress.failed > 0 },
    { status: JobItemStatus.PENDING, count: progress.pending, defaultOpen: false },
    { status: JobItemStatus.COMPLETED, count: progress.completed, defaultOpen: false },
    { status: JobItemStatus.SKIPPED, count: progress.skipped, defaultOpen: false },
    { status: JobItemStatus.CANCELLED, count: progress.cancelled, defaultOpen: false },
  ];

  const hasItems = sections.some((s) => s.count > 0);

  if (!hasItems) {
    return null;
  }

  return (
    <div className="rounded-lg border">
      <div className="border-b p-3">
        <h3 className="font-medium">{t('jobs.items.heading')}</h3>
      </div>
      <div className="divide-y">
        {sections.map(({ status, count, defaultOpen }) => (
          <StatusSection
            key={status}
            jobId={jobId}
            status={status}
            count={count}
            defaultOpen={defaultOpen}
            canRetry={canRetry}
          />
        ))}
      </div>
    </div>
  );
}
