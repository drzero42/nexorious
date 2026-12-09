import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Progress } from '@/components/ui/progress';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Loader2, XCircle } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useFailureText } from '@/hooks/use-failure-text';
import { useJobLabels } from '@/hooks/use-job-labels';
import { useJobSourceLabel } from '@/hooks';
import type { Job } from '@/types';
import { getJobStatusVariant, isJobInProgress } from '@/types';

interface JobProgressCardProps {
  job: Job;
  onCancel: () => void | Promise<void>;
  isCancelling?: boolean;
}

export function JobProgressCard({ job, onCancel, isCancelling }: JobProgressCardProps) {
  const [confirmCancel, setConfirmCancel] = useState(false);
  const { t } = useTranslation('sync');
  const failureText = useFailureText();
  const jobSourceLabel = useJobSourceLabel();
  const { jobTypeLabel, jobStatusLabel } = useJobLabels();
  const showProgress = isJobInProgress(job);

  const handleCancel = async () => {
    await onCancel();
    setConfirmCancel(false);
  };

  return (
    <>
      <Card>
        <CardHeader className="pb-2">
          <div className="flex items-center justify-between">
            <CardTitle className="text-lg">
              {t('jobs.title', {
                type: jobTypeLabel(job.jobType),
                source: jobSourceLabel(job.source),
              })}
            </CardTitle>
            <Badge variant={getJobStatusVariant(job.status)}>
              {isJobInProgress(job) && <Loader2 className="mr-1 h-3 w-3 animate-spin" />}
              {jobStatusLabel(job.status)}
            </Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {showProgress && job.progress && job.progress.total > 0 && (
            <div>
              <div className="mb-2 flex justify-between gap-2 text-sm text-muted-foreground">
                <span>
                  {job.progress.pendingReview > 0
                    ? t('jobs.progress.waitingForReview', { count: job.progress.pendingReview })
                    : t('jobs.progress.label')}
                </span>
                <span className="whitespace-nowrap">
                  {t('jobs.progress.counts', {
                    done: job.progress.done,
                    total: job.progress.total,
                    percent: job.progress.percent,
                  })}
                </span>
              </div>
              <Progress value={job.progress.percent} aria-label={t('jobs.progress.label')} />
            </div>
          )}

          {job.progress && (
            <div className="grid grid-cols-2 gap-4 text-sm sm:grid-cols-5">
              <div>
                <div className="text-muted-foreground">{t('jobs.progress.matched')}</div>
                <div className="text-lg font-semibold text-green-700 dark:text-green-400">
                  {job.progress.completed}
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">{t('jobs.progress.pendingReview')}</div>
                <div className="text-lg font-semibold text-yellow-700 dark:text-yellow-400">
                  {job.progress.pendingReview}
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">{t('jobs.progress.skipped')}</div>
                <div className="text-lg font-semibold">{job.progress.skipped}</div>
              </div>
              <div>
                <div className="text-muted-foreground">{t('jobs.progress.failed')}</div>
                <div className="text-lg font-semibold text-red-600 dark:text-red-400">
                  {job.progress.failed}
                </div>
              </div>
              <div>
                <div className="text-muted-foreground">{t('jobs.progress.pending')}</div>
                <div className="text-lg font-semibold">{job.progress.pending}</div>
              </div>
            </div>
          )}

          {job.errorMessage && (
            <div className="rounded-md bg-destructive/10 p-3 text-sm text-destructive">
              {failureText(job)}
            </div>
          )}

          {!job.isTerminal && (
            <div className="flex justify-end">
              <Button
                variant="outline"
                size="sm"
                onClick={() => setConfirmCancel(true)}
                disabled={isCancelling}
                className="text-amber-600 hover:bg-amber-50 hover:text-amber-700 dark:text-amber-400 dark:hover:bg-amber-950 dark:hover:text-amber-300"
              >
                {isCancelling ? (
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                ) : (
                  <XCircle className="mr-2 h-4 w-4" />
                )}
                {t('cancel', { ns: 'common' })}
              </Button>
            </div>
          )}
        </CardContent>
      </Card>

      <AlertDialog open={confirmCancel} onOpenChange={setConfirmCancel}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('jobs.progress.confirmTitle')}</AlertDialogTitle>
            <AlertDialogDescription>{t('jobs.progress.confirmDescription')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('jobs.progress.keepRunning')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleCancel}
              disabled={isCancelling}
              className="bg-amber-600 hover:bg-amber-700"
            >
              {isCancelling && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('jobs.progress.confirmCancel')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
