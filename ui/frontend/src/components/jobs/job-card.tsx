import { Link } from '@tanstack/react-router';
import { Card, CardContent, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import {
  AlertTriangle,
  Clock,
  ExternalLink,
  FileText,
  Loader2,
  Trash2,
  XCircle,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useFailureText } from '@/hooks/use-failure-text';
import { useJobLabels } from '@/hooks/use-job-labels';
import { useJobSourceLabel, useDateFormat } from '@/hooks';
import type { Job } from '@/types';
import {
  JobStatus,
  getJobStatusVariant,
  canCancelJob,
  canDeleteJob,
  isJobInProgress,
} from '@/types';

interface JobCardProps {
  job: Job;
  compact?: boolean;
  onView?: (job: Job) => void;
  onCancel?: (job: Job) => void;
  onDelete?: (job: Job) => void;
  isCancelling?: boolean;
  isDeleting?: boolean;
}

export function JobCard({
  job,
  compact = false,
  onView,
  onCancel,
  onDelete,
  isCancelling,
  isDeleting,
}: JobCardProps) {
  const { t } = useTranslation('sync');
  const failureText = useFailureText();
  const jobSourceLabel = useJobSourceLabel();
  const { jobTypeLabel, jobStatusLabel, durationLabel } = useJobLabels();
  const { formatRelativeTime } = useDateFormat();
  const showProgress = job.status === JobStatus.PROCESSING;

  if (compact) {
    return (
      <Link to="/jobs/$id" params={{ id: String(job.id) }} className="block">
        <Card className="transition-colors hover:border-primary/50">
          <CardContent className="flex items-center justify-between p-4">
            <div className="flex min-w-0 items-center gap-4">
              <Badge variant={getJobStatusVariant(job.status)}>{jobStatusLabel(job.status)}</Badge>
              <div className="min-w-0">
                <div className="truncate text-sm font-medium">
                  {t('jobs.title', {
                    type: jobTypeLabel(job.jobType),
                    source: jobSourceLabel(job.source),
                  })}
                </div>
                <div className="text-xs text-muted-foreground">
                  {formatRelativeTime(job.createdAt)}
                </div>
              </div>
            </div>
            {showProgress && (
              <div className="w-24 flex-shrink-0">
                <Progress value={job.progress.percent} className="h-2" />
              </div>
            )}
          </CardContent>
        </Card>
      </Link>
    );
  }

  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex items-start justify-between">
          <div>
            <CardTitle className="text-lg">
              {t('jobs.title', {
                type: jobTypeLabel(job.jobType),
                source: jobSourceLabel(job.source),
              })}
            </CardTitle>
            <p className="mt-1 text-sm text-muted-foreground">
              {t('jobs.card.started', {
                when: formatRelativeTime(job.startedAt || job.createdAt),
              })}
            </p>
          </div>
          <Badge variant={getJobStatusVariant(job.status)}>
            {isJobInProgress(job) && <Loader2 className="mr-1 h-3 w-3 animate-spin" />}
            {jobStatusLabel(job.status)}
          </Badge>
        </div>
      </CardHeader>

      <CardContent className="space-y-4">
        {/* Progress */}
        {showProgress && job.progress && (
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

        {/* Stats */}
        <div className="grid grid-cols-2 gap-4 text-sm">
          <div className="flex items-center gap-2">
            <Clock className="h-4 w-4 text-muted-foreground" />
            <span className="text-muted-foreground">{t('jobs.card.duration')}</span>
            <span className="font-medium">{durationLabel(job.durationSeconds)}</span>
          </div>
          {!showProgress && job.progress && job.progress.pendingReview > 0 && (
            <div className="flex items-center gap-2">
              <FileText className="h-4 w-4 text-muted-foreground" />
              <span className="text-muted-foreground">{t('jobs.card.pendingReview')}</span>
              <span className="font-medium">{job.progress.pendingReview}</span>
            </div>
          )}
        </div>

        {/* Error message */}
        {job.errorMessage && (
          <div className="flex items-start gap-2 rounded-md bg-destructive/10 p-3 text-sm text-destructive">
            <AlertTriangle className="mt-0.5 h-4 w-4 flex-shrink-0" />
            <span>{failureText(job)}</span>
          </div>
        )}
      </CardContent>

      <CardFooter className="gap-2 border-t pt-4">
        <Button
          variant="outline"
          size="sm"
          asChild
          className="ml-auto"
          onClick={() => onView?.(job)}
        >
          <Link to="/jobs/$id" params={{ id: String(job.id) }}>
            <ExternalLink className="mr-2 h-4 w-4" />
            {t('jobs.card.viewDetails')}
          </Link>
        </Button>
        {canCancelJob(job) && onCancel && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => onCancel(job)}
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
        )}
        {canDeleteJob(job) && onDelete && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => onDelete(job)}
            disabled={isDeleting}
            className="text-destructive hover:bg-destructive/10"
          >
            {isDeleting ? (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            ) : (
              <Trash2 className="mr-2 h-4 w-4" />
            )}
            {t('delete', { ns: 'common' })}
          </Button>
        )}
      </CardFooter>
    </Card>
  );
}
