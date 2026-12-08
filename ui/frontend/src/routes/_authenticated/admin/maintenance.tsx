import { useState, useEffect, useCallback } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useAuth } from '@/providers';
import { useJob, useJobTypeStatus, useJobCompletionEffect, useCancelJob, jobsKeys } from '@/hooks';
import { JobType, type JobTypeStatus } from '@/types';
import { markJobEnded } from '@/hooks/stale-views';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Skeleton } from '@/components/ui/skeleton';
import { JobProgressCard, JobItemsDetails, RecentActivity } from '@/components/jobs';
import { toast } from 'sonner';
import { RefreshCw, Loader2, RotateCcw, AlertTriangle } from 'lucide-react';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { useHealthStatus } from '@/hooks/use-health-status';
import * as adminApi from '@/api/admin';
import { errorText } from '@/api/error-text';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/maintenance')({
  head: () => ({ meta: [{ title: i18n.t('maintenance.pageTitle', { ns: 'admin' }) }] }),
  component: MaintenancePage,
});

// The word typed to confirm a database reset. It is a fixed token, not
// translated: the check compares against it.
const RESET_WORD = 'RESET';

// mostRecentCompletedJobId returns the id of whichever status has the more
// recent last-completed job, so the result card shows the job that finished most
// recently across both maintenance job types.
export function mostRecentCompletedJobId(
  a: JobTypeStatus | undefined,
  b: JobTypeStatus | undefined,
): string | undefined {
  const aId = a?.lastCompletedJobId ?? undefined;
  const bId = b?.lastCompletedJobId ?? undefined;
  if (aId && bId) {
    return (a?.lastCompletedAt ?? '') >= (b?.lastCompletedAt ?? '') ? aId : bId;
  }
  return aId ?? bId;
}

function MaintenancePageSkeleton() {
  return (
    <div className="space-y-6">
      <div>
        <Skeleton className="mb-2 h-8 w-48" />
        <Skeleton className="h-4 w-64" />
      </div>
      <Skeleton className="h-64" />
      <Skeleton className="h-64" />
    </div>
  );
}

export function MaintenancePage() {
  const { t } = useTranslation('admin');
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { user: currentUser } = useAuth();
  const [isRefreshLoading, setIsRefreshLoading] = useState(false);
  const [isStoreLinkLoading, setIsStoreLinkLoading] = useState(false);
  // The job started from this page is pinned so it shows immediately (its row
  // now exists server-side the moment the POST returns).
  const [startedJobId, setStartedJobId] = useState<string | null>(null);
  // After "Start New", suppress the most-recent-completed fallback until a new
  // job is started, so a just-dismissed completed job isn't re-shown (#884).
  const [showCompletedFallback, setShowCompletedFallback] = useState(true);

  const { data: health } = useHealthStatus();
  const igdbUnavailable = health?.igdb_status !== undefined && health.igdb_status !== 'ok';

  // Reset database state: 0 = closed, 1 = first confirm dialog, 2 = typed confirm dialog.
  const [resetStep, setResetStep] = useState(0);
  const [resetConfirmText, setResetConfirmText] = useState('');
  const [isResetting, setIsResetting] = useState(false);

  const handleReset = async () => {
    setIsResetting(true);
    try {
      await adminApi.resetDatabase();
      // Clear the entire query cache — every data type was wiped by the reset.
      queryClient.clear();
      toast.success(t('maintenance.resetDone'));
      setResetStep(0);
      setResetConfirmText('');
      void navigate({ to: '/dashboard' });
    } catch (err) {
      toast.error(errorText(err, t('maintenance.resetFailed')));
    } finally {
      setIsResetting(false);
    }
  };

  // Track both maintenance job types (metadata refresh + store-link refresh) and
  // display whichever is relevant: any active job first, else the most recently
  // completed of the two, so the result card survives completion.
  const { data: refreshStatus } = useJobTypeStatus(JobType.METADATA_REFRESH);
  const { data: storeLinkStatus } = useJobTypeStatus(JobType.STORE_LINK_REFRESH);
  const activeJobId = refreshStatus?.activeJobId ?? storeLinkStatus?.activeJobId ?? undefined;
  const completedJobId = mostRecentCompletedJobId(refreshStatus, storeLinkStatus);
  const displayJobId =
    startedJobId ?? activeJobId ?? (showCompletedFallback ? completedJobId : undefined);
  const { data: activeMaintenanceJob } = useJob(displayJobId ?? undefined);
  const { mutate: cancelJob, isPending: isCancelling } = useCancelJob();

  const handleRefreshComplete = useCallback(
    () => markJobEnded(queryClient, JobType.METADATA_REFRESH),
    [queryClient],
  );
  const handleStoreLinkComplete = useCallback(
    () => markJobEnded(queryClient, JobType.STORE_LINK_REFRESH),
    [queryClient],
  );
  useJobCompletionEffect(refreshStatus?.activeJobId, handleRefreshComplete);
  useJobCompletionEffect(storeLinkStatus?.activeJobId, handleStoreLinkComplete);

  const activeJob = activeMaintenanceJob ?? null;

  const showJobProgress = activeJob != null;
  const hasActiveJob = activeJob != null && !activeJob.isTerminal;

  // Check admin access
  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  const handleStartStoreLinkRefresh = async () => {
    try {
      setIsStoreLinkLoading(true);
      setShowCompletedFallback(true);
      const { jobId } = await adminApi.startStoreLinkRefreshJob();
      setStartedJobId(jobId);
      toast.success(t('maintenance.storeLinkStarted'));
      queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(JobType.STORE_LINK_REFRESH) });
    } catch (err) {
      const message = errorText(err, t('maintenance.storeLinkFailed'));
      toast.error(message);
    } finally {
      setIsStoreLinkLoading(false);
    }
  };

  const handleStartMetadataRefresh = async () => {
    try {
      setIsRefreshLoading(true);
      setShowCompletedFallback(true);
      const { jobId } = await adminApi.startMetadataRefreshJob();
      setStartedJobId(jobId);
      toast.success(t('maintenance.metadataStarted'));
      queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(JobType.METADATA_REFRESH) });
    } catch (err) {
      const message = errorText(err, t('maintenance.metadataFailed'));
      toast.error(message);
    } finally {
      setIsRefreshLoading(false);
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;

    cancelJob(activeJob.id, {
      onSuccess: () => {
        toast.success(t('maintenance.jobCancelled'));
        queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(JobType.METADATA_REFRESH) });
        queryClient.invalidateQueries({
          queryKey: jobsKeys.typeStatus(JobType.STORE_LINK_REFRESH),
        });
      },
      onError: (error) => {
        toast.error(errorText(error, t('maintenance.cancelFailed')));
      },
    });
  };

  const handleDismissJob = () => {
    setStartedJobId(null);
    setShowCompletedFallback(false);
  };

  if (!currentUser) {
    return <MaintenancePageSkeleton />;
  }

  if (!currentUser.isAdmin) {
    return null;
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="border-b pb-5">
        <nav className="mb-2 flex items-center text-sm text-muted-foreground">
          <Link to="/dashboard" className="hover:text-foreground">
            {t('breadcrumb.dashboard')}
          </Link>
          <span className="mx-2">/</span>
          <Link to="/admin" className="hover:text-foreground">
            {t('breadcrumb.admin')}
          </Link>
          <span className="mx-2">/</span>
          <span className="text-foreground">{t('maintenance.breadcrumb')}</span>
        </nav>
        <h1 className="text-3xl font-bold">{t('maintenance.title')}</h1>
        <p className="mt-2 text-muted-foreground">{t('maintenance.subtitle')}</p>
      </div>

      {/* Active Job Progress View */}
      {showJobProgress && activeJob && (
        <section className="space-y-4">
          <JobProgressCard job={activeJob} onCancel={handleCancelJob} isCancelling={isCancelling} />

          {activeJob.progress && (
            <JobItemsDetails
              jobId={activeJob.id}
              progress={activeJob.progress}
              jobStatus={activeJob.status}
            />
          )}

          {/* Actions for completed jobs */}
          {activeJob.isTerminal && (
            <div className="flex gap-3">
              <Button variant="outline" onClick={handleDismissJob}>
                <RotateCcw className="mr-2 h-4 w-4" />
                {t('maintenance.startNew')}
              </Button>
            </div>
          )}
        </section>
      )}

      {/* IGDB Refresh Section - Full width, hidden when job is in progress */}
      {!hasActiveJob && (
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <RefreshCw className="h-5 w-5" />
              {t('maintenance.igdbTitle')}
            </CardTitle>
            <CardDescription>{t('maintenance.igdbDescription')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-sm text-muted-foreground">{t('maintenance.igdbDetail')}</p>
            {igdbUnavailable ? (
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <div className="w-full">
                      <Button disabled className="w-full">
                        <RefreshCw className="mr-2 h-4 w-4" />
                        {t('maintenance.refreshMetadata')}
                      </Button>
                    </div>
                  </TooltipTrigger>
                  <TooltipContent>{t('maintenance.igdbNotConfigured')}</TooltipContent>
                </Tooltip>
              </TooltipProvider>
            ) : (
              <Button
                onClick={handleStartMetadataRefresh}
                disabled={isRefreshLoading}
                className="w-full"
              >
                {isRefreshLoading ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    {t('maintenance.starting')}
                  </>
                ) : (
                  <>
                    <RefreshCw className="mr-2 h-4 w-4" />
                    {t('maintenance.refreshMetadata')}
                  </>
                )}
              </Button>
            )}
          </CardContent>
        </Card>
      )}

      {/* Store Links Section */}
      {!hasActiveJob && (
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <RefreshCw className="h-5 w-5" />
              {t('maintenance.storeLinksTitle')}
            </CardTitle>
            <CardDescription>{t('maintenance.storeLinksDescription')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <p className="text-sm text-muted-foreground">{t('maintenance.storeLinksDetail')}</p>
            <Button
              onClick={handleStartStoreLinkRefresh}
              disabled={isStoreLinkLoading}
              className="w-full"
            >
              {isStoreLinkLoading ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {t('maintenance.starting')}
                </>
              ) : (
                <>
                  <RefreshCw className="mr-2 h-4 w-4" />
                  {t('maintenance.refreshStoreLinks')}
                </>
              )}
            </Button>
          </CardContent>
        </Card>
      )}

      {/* Recent Maintenance Jobs - shows completed jobs from last 7 days */}
      {!hasActiveJob && (
        <RecentActivity
          jobTypes={[JobType.METADATA_REFRESH, JobType.STORE_LINK_REFRESH]}
          excludeJobIds={activeJob ? [activeJob.id] : []}
        />
      )}

      {/* Danger Zone */}
      <Card className="border-red-200 dark:border-red-800">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-red-600 dark:text-red-400">
            <AlertTriangle className="h-5 w-5" />
            {t('maintenance.dangerZone')}
          </CardTitle>
          <CardDescription>{t('maintenance.dangerZoneDescription')}</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="flex items-center justify-between">
            <div>
              <p className="font-medium">{t('maintenance.resetDatabase')}</p>
              <p className="text-sm text-muted-foreground">
                {t('maintenance.resetDatabaseDetail')}
              </p>
            </div>
            <Button variant="destructive" onClick={() => setResetStep(1)}>
              {t('maintenance.resetDatabase')}
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Step 1: First confirmation */}
      <Dialog
        open={resetStep === 1}
        onOpenChange={(open) => {
          if (!open) setResetStep(0);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('maintenance.resetDatabase')}</DialogTitle>
            <DialogDescription>{t('maintenance.resetConfirm')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setResetStep(0)}>
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button variant="destructive" onClick={() => setResetStep(2)}>
              {t('maintenance.yesContinue')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Step 2: Typed confirmation */}
      <Dialog
        open={resetStep === 2}
        onOpenChange={(open) => {
          if (!open) {
            setResetStep(0);
            setResetConfirmText('');
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('maintenance.lastChance')}</DialogTitle>
            <DialogDescription>
              <Trans
                t={t}
                i18nKey="maintenance.typeToConfirmIrreversible"
                values={{ word: RESET_WORD }}
                components={{ strong: <strong /> }}
              />
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <p className="text-sm text-muted-foreground">
              <Trans
                t={t}
                i18nKey="maintenance.typeToConfirm"
                values={{ word: RESET_WORD }}
                components={{ strong: <strong /> }}
              />
            </p>
            <Input
              value={resetConfirmText}
              onChange={(e) => setResetConfirmText(e.target.value)}
              placeholder={t('maintenance.typeToConfirmPlaceholder', { word: RESET_WORD })}
              autoComplete="off"
            />
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setResetStep(0);
                setResetConfirmText('');
              }}
            >
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive"
              disabled={resetConfirmText !== RESET_WORD || isResetting}
              onClick={handleReset}
            >
              {isResetting ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {t('maintenance.resetting')}
                </>
              ) : (
                t('maintenance.resetDatabase')
              )}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
