import { useCallback, useRef, useState } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import {
  useImportNexorious,
  useImportSource,
  useImportSources,
  useExportCollection,
  useJob,
  useJobTypeStatus,
  useJobCompletionEffect,
  useCancelJob,
  useDownloadExport,
  useRetryFailedItems,
  jobsKeys,
  useInspectCsv,
  useImportCsv,
} from '@/hooks';
import { ExportFormat, JobType, JobStatus } from '@/types';
import type { ImportSourceInfo, CsvInspectResponse, CsvMapping } from '@/types';
import { CsvMappingDialog } from '@/components/import/csv-mapping-dialog';
import { Card, CardContent } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { JobProgressCard, JobItemsDetails, RecentActivity } from '@/components/jobs';
import {
  AlertCircle,
  Upload,
  Download,
  FileJson,
  FileSpreadsheet,
  Check,
  Loader2,
  RotateCcw,
} from 'lucide-react';
import { errorText } from '@/api/error-text';

export const Route = createFileRoute('/_authenticated/import-export')({
  head: () => ({ meta: [{ title: i18n.t('importExport.pageTitle', { ns: 'sync' }) }] }),
  component: ImportExportPage,
});

// Format names, not translated.
const NEXORIOUS_JSON = 'Nexorious JSON';
const CSV = 'CSV';

interface ImportCardProps {
  title: string;
  description: string;
  features: string[];
  accept: string;
  isUploading: boolean;
  disabled?: boolean;
  onFileSelect: (file: File) => void;
}

function ImportCard({
  title,
  description,
  features,
  accept,
  isUploading,
  disabled,
  onFileSelect,
}: ImportCardProps) {
  const { t } = useTranslation('sync');
  const fileInputRef = useRef<HTMLInputElement>(null);

  const handleButtonClick = () => {
    fileInputRef.current?.click();
  };

  const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (file) {
      onFileSelect(file);
      // Reset input so the same file can be selected again
      event.target.value = '';
    }
  };

  const isDisabled = disabled || isUploading;

  return (
    <Card
      className={`bg-indigo-50 dark:bg-indigo-900/20 border-indigo-200 dark:border-indigo-800 border-2 transition-all ${!isDisabled ? 'hover:border-indigo-400 dark:hover:border-indigo-600' : 'opacity-60'}`}
    >
      <CardContent className="pb-2 pt-6">
        <div className="flex items-center gap-3 mb-2">
          <h3 className="text-lg font-semibold">{title}</h3>
        </div>
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">{description}</p>

          <ul className="space-y-2">
            {features.map((feature) => (
              <li key={feature} className="flex items-center gap-2 text-sm text-muted-foreground">
                <Check className="h-4 w-4 text-green-500 flex-shrink-0" />
                {feature}
              </li>
            ))}
          </ul>

          <input
            ref={fileInputRef}
            type="file"
            accept={accept}
            onChange={handleFileChange}
            className="hidden"
            disabled={isDisabled}
          />

          <Button
            onClick={handleButtonClick}
            disabled={isDisabled}
            className="w-full bg-indigo-600 hover:bg-indigo-700"
          >
            {isUploading ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                {t('importExport.uploading')}
              </>
            ) : (
              <>
                <Upload className="mr-2 h-4 w-4" />
                {t('importExport.selectFile')}
              </>
            )}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

interface ExportCardProps {
  format: ExportFormat;
  onExport: () => void;
  isExporting: boolean;
  disabled?: boolean;
}

const EXPORT_FEATURES = {
  [ExportFormat.JSON]: [
    'importExport.exportFormats.json.features.complete',
    'importExport.exportFormats.json.features.metadata',
    'importExport.exportFormats.json.features.reimport',
  ],
  [ExportFormat.CSV]: [
    'importExport.exportFormats.csv.features.spreadsheet',
    'importExport.exportFormats.csv.features.readable',
    'importExport.exportFormats.csv.features.analysis',
  ],
} as const;

const aboutMarkup = { strong: <strong /> };

function ExportCard({ format, onExport, isExporting, disabled }: ExportCardProps) {
  const { t } = useTranslation('sync');
  const features = EXPORT_FEATURES[format].map((key) => t(key));
  const Icon = format === ExportFormat.JSON ? FileJson : FileSpreadsheet;
  const isDisabled = disabled || isExporting;

  return (
    <Card
      className={`bg-green-50 dark:bg-green-900/20 border-green-200 dark:border-green-800 border-2 transition-all ${!isDisabled ? 'hover:border-green-400 dark:hover:border-green-600' : 'opacity-60'}`}
    >
      <CardContent className="pb-2 pt-6">
        <div className="flex items-center gap-3 mb-2">
          <div className="bg-green-100 dark:bg-green-900/40 text-green-600 dark:text-green-400 rounded-lg p-3">
            <Icon className="h-6 w-6" />
          </div>
          <h3 className="text-lg font-semibold">
            {t(`importExport.exportFormats.${format}.title`)}
          </h3>
        </div>
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">
            {t(`importExport.exportFormats.${format}.description`)}
          </p>

          <ul className="space-y-2">
            {features.map((feature) => (
              <li key={feature} className="flex items-center gap-2 text-sm text-muted-foreground">
                <Check className="h-4 w-4 text-green-500 flex-shrink-0" />
                {feature}
              </li>
            ))}
          </ul>

          <Button
            onClick={onExport}
            disabled={isDisabled}
            className="w-full bg-green-600 hover:bg-green-700"
          >
            {isExporting ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                {t('importExport.exporting')}
              </>
            ) : (
              <>
                <Download className="mr-2 h-4 w-4" />
                {t('importExport.exportFormat', { format: format.toUpperCase() })}
              </>
            )}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

export function ImportExportPage() {
  const { t } = useTranslation('sync');

  // The registry (internal/services/importsource) sends each source's text in
  // English; it is translated by slug, and a source with no catalog entry
  // shows the server's text.
  const importSourceText = (src: ImportSourceInfo) => {
    const sources = t('importExport.sources', { returnObjects: true }) as Partial<
      Record<string, { description: string; features: Record<string, string> }>
    >;
    const text = sources[src.slug];
    if (!text) return { description: src.description, features: src.features };
    return { description: text.description, features: Object.values(text.features) };
  };
  const [uploadingSlug, setUploadingSlug] = useState<string | null>(null);
  const [exportingCollectionFormat, setExportingCollectionFormat] = useState<ExportFormat | null>(
    null,
  );
  const [dismissedJobId, setDismissedJobId] = useState<string | null>(null);
  const [csvFile, setCsvFile] = useState<File | null>(null);
  const [csvInspect, setCsvInspect] = useState<CsvInspectResponse | null>(null);
  const [csvDialogOpen, setCsvDialogOpen] = useState(false);

  const { mutateAsync: importNexorious } = useImportNexorious();
  const { mutateAsync: importFromSource } = useImportSource();
  const { mutateAsync: inspectCsv, isPending: isInspecting } = useInspectCsv();
  const { mutateAsync: importCsv, isPending: isCsvImporting } = useImportCsv();
  const { data: importSources = [] } = useImportSources();
  const { mutateAsync: exportCollection } = useExportCollection();
  const { mutate: cancelJob, isPending: isCancelling } = useCancelJob();
  const { mutate: downloadExport, isPending: isDownloading } = useDownloadExport();
  const { mutateAsync: retryFailedItems, isPending: isRetrying } = useRetryFailedItems();

  const queryClient = useQueryClient();

  // Track import/export job status (active + most recent completed) and fetch
  // the displayed job by id — falling back to the last completed job so the
  // result card (e.g. the export Download button) survives completion.
  const { data: importStatus } = useJobTypeStatus(JobType.IMPORT);
  const { data: exportStatus } = useJobTypeStatus(JobType.EXPORT);

  const importJobId = importStatus?.activeJobId ?? importStatus?.lastCompletedJobId ?? undefined;
  const exportJobId = exportStatus?.activeJobId ?? exportStatus?.lastCompletedJobId ?? undefined;

  const { data: activeImportJob } = useJob(importJobId);
  const { data: activeExportJob } = useJob(exportJobId);

  // Refresh Recent Activity when either job completes. The Recent Activity card
  // is backed by useRecentJobs (jobsKeys.recent), a separate key branch from the
  // jobs list — both must be invalidated for it to refresh.
  const handleJobComplete = useCallback(() => {
    queryClient.invalidateQueries({ queryKey: jobsKeys.lists() });
    queryClient.invalidateQueries({ queryKey: jobsKeys.recents() });
  }, [queryClient]);
  useJobCompletionEffect(importStatus?.activeJobId, handleJobComplete);
  useJobCompletionEffect(exportStatus?.activeJobId, handleJobComplete);

  // A cleanly-completed job (terminal, completed, no failed items) auto-dismisses:
  // the progress box disappears so the upload/export cards return and the run
  // shows up in Recent Activity. The box is kept for failed/cancelled jobs and
  // jobs with failed items, whose Retry Failed action is the only one-click retry
  // path. pending_review keeps the job in 'processing' (non-terminal), so it is
  // already excluded here. (issue #823)
  //
  // Exports are deliberately excluded: their result card holds the Download
  // button (the only path to the file), so auto-dismissing a clean export would
  // strand the user with no way to download — exactly the regression #828 fixes.
  // An export's card persists until the user downloads and clicks "Start New".
  const isCleanlyCompleted = (job: typeof activeImportJob) =>
    !!job &&
    job.isTerminal &&
    job.status === JobStatus.COMPLETED &&
    (job.progress?.failed ?? 0) === 0 &&
    job.jobType !== JobType.EXPORT;

  // Determine which job to display
  // Priority: 1) In-progress jobs, 2) Most recently completed job
  const getActiveJob = () => {
    // A job is displayable unless it was manually dismissed or auto-dismissed
    // because it completed cleanly.
    const importDisplayable =
      activeImportJob &&
      activeImportJob.id !== dismissedJobId &&
      !isCleanlyCompleted(activeImportJob);
    const exportDisplayable =
      activeExportJob &&
      activeExportJob.id !== dismissedJobId &&
      !isCleanlyCompleted(activeExportJob);

    // First, check for any in-progress job
    if (importDisplayable && !activeImportJob.isTerminal) return activeImportJob;
    if (exportDisplayable && !activeExportJob.isTerminal) return activeExportJob;

    // Then, show the most recently completed job
    if (importDisplayable && exportDisplayable) {
      // Compare completion times, show the most recent
      const importTime = activeImportJob.completedAt
        ? new Date(activeImportJob.completedAt).getTime()
        : 0;
      const exportTime = activeExportJob.completedAt
        ? new Date(activeExportJob.completedAt).getTime()
        : 0;
      return exportTime > importTime ? activeExportJob : activeImportJob;
    }

    if (importDisplayable) return activeImportJob;
    if (exportDisplayable) return activeExportJob;

    return null;
  };
  const activeJob = getActiveJob();

  // Check if there's an active job that should show inline progress
  const showJobProgress = activeJob != null;
  const hasActiveJob = activeJob != null && !activeJob.isTerminal;
  // Exclude IDs for recent activity
  const excludeJobIds = activeJob && !activeJob.isTerminal ? [activeJob.id] : [];
  // Check if the currently displayed job is a completed export (for download button)
  const isActiveJobCompletedExport =
    activeJob?.isTerminal &&
    activeJob?.status === JobStatus.COMPLETED &&
    activeJob?.jobType === JobType.EXPORT;

  // Set of source slugs that produce pending_review items (registry-backed sources +
  // CSV which is hand-rendered rather than registry-driven).
  const importSourceSlugs = new Set<string>(importSources.map((s: ImportSourceInfo) => s.slug));
  importSourceSlugs.add('csv');

  const handleImportFile = async (slug: string, file: File) => {
    setUploadingSlug(slug);
    try {
      const result =
        slug === 'nexorious' ? await importNexorious(file) : await importFromSource({ slug, file });
      toast.success(t('importExport.importStarted', { count: result.total_items }));
      setDismissedJobId(null);
    } catch (error) {
      toast.error(errorText(error, t('importExport.importFailed')));
    } finally {
      setUploadingSlug(null);
    }
  };

  const handleCsvSelect = async (file: File) => {
    try {
      const result = await inspectCsv(file);
      setCsvFile(file);
      setCsvInspect(result);
      setCsvDialogOpen(true);
    } catch (error) {
      toast.error(errorText(error, t('importExport.csvReadFailed')));
    }
  };

  const handleCsvImport = async (result: { format: string; mapping: CsvMapping }) => {
    if (!csvFile) return;
    try {
      const created = await importCsv({
        file: csvFile,
        format: result.format,
        mapping: result.mapping,
      });
      toast.success(t('importExport.importStarted', { count: created.total_items }));
      setCsvDialogOpen(false);
      setDismissedJobId(null);
    } catch (error) {
      toast.error(errorText(error, t('importExport.importFailed')));
    }
  };

  const handleCollectionExport = async (format: ExportFormat) => {
    setExportingCollectionFormat(format);

    try {
      const result = await exportCollection(format);
      toast.success(t('importExport.exportStarted', { count: result.estimated_items }));
      // Reset dismissed job; the mutation optimistically marks the job active.
      setDismissedJobId(null);
    } catch (error) {
      const message = errorText(error, t('importExport.exportFailed'));
      toast.error(message);
    } finally {
      setExportingCollectionFormat(null);
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;

    cancelJob(activeJob.id, {
      onSuccess: () => {
        toast.success(t('importExport.jobCancelled'));
        queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(JobType.IMPORT) });
        queryClient.invalidateQueries({ queryKey: jobsKeys.typeStatus(JobType.EXPORT) });
      },
      onError: (error) => {
        toast.error(errorText(error, t('importExport.cancelFailed')));
      },
    });
  };

  const handleDownloadExport = () => {
    if (!activeJob || activeJob.jobType !== JobType.EXPORT) return;

    downloadExport(activeJob.id, {
      onSuccess: () => {
        toast.success(t('exportDownload.started'));
      },
      onError: (error) => {
        toast.error(errorText(error, t('exportDownload.failed')));
      },
    });
  };

  const handleDismissJob = () => {
    if (activeJob) {
      setDismissedJobId(activeJob.id);
    }
  };

  const handleRetryFailed = async () => {
    if (!activeJob) return;

    try {
      const result = await retryFailedItems(activeJob.id);
      toast.success(t('jobs.items.retrying', { count: result.retriedCount }));
    } catch (error) {
      toast.error(errorText(error, t('importExport.retryFailedItems')));
    }
  };

  return (
    <div>
      {/* Header */}
      <div className="mb-6">
        <nav className="mb-2 flex items-center text-sm text-muted-foreground">
          <Link to="/dashboard" className="hover:text-foreground">
            {t('nav.dashboard', { ns: 'shell' })}
          </Link>
          <span className="mx-2">/</span>
          <span className="text-foreground">{t('importExport.heading')}</span>
        </nav>
        <h1 className="text-2xl font-bold">{t('importExport.heading')}</h1>
        <p className="text-muted-foreground">{t('importExport.intro')}</p>
      </div>

      {/* Active Job Progress View */}
      {showJobProgress && activeJob && (
        <section className="mb-8 space-y-4">
          <JobProgressCard job={activeJob} onCancel={handleCancelJob} isCancelling={isCancelling} />

          {/* Registry-backed imports and CSV surface the per-item review actions
              (Find Match / Skip) here: pending_review keeps the job in
              'processing', and RecentActivity only covers terminal jobs, so this
              is the only place the manual-matching box can appear. */}
          {!activeJob.isTerminal &&
            activeJob.jobType === JobType.IMPORT &&
            importSourceSlugs.has(activeJob.source) && (
              <JobItemsDetails
                jobId={activeJob.id}
                progress={activeJob.progress}
                jobStatus={activeJob.status}
              />
            )}

          {/* Actions for completed jobs */}
          {activeJob.isTerminal && (
            <div className="flex gap-3">
              {/* Retry Failed — only when a completed job has failed items: a
                  failed or cancelled job is never reopened. */}
              {activeJob.status === JobStatus.COMPLETED &&
                (activeJob.progress?.failed ?? 0) > 0 && (
                  <Button onClick={handleRetryFailed} disabled={isRetrying}>
                    {isRetrying ? (
                      <>
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        {t('importExport.retrying')}
                      </>
                    ) : (
                      <>
                        <RotateCcw className="mr-2 h-4 w-4" />
                        {t('importExport.retryFailed')}
                      </>
                    )}
                  </Button>
                )}

              {/* Download button for completed exports */}
              {isActiveJobCompletedExport && (
                <Button
                  onClick={handleDownloadExport}
                  disabled={isDownloading}
                  className="bg-green-600 hover:bg-green-700"
                >
                  {isDownloading ? (
                    <>
                      <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                      {t('exportDownload.downloading')}
                    </>
                  ) : (
                    <>
                      <Download className="mr-2 h-4 w-4" />
                      {t('exportDownload.button')}
                    </>
                  )}
                </Button>
              )}

              {/* Start New button */}
              <Button variant="outline" onClick={handleDismissJob}>
                <RotateCcw className="mr-2 h-4 w-4" />
                {t('importExport.startNew')}
              </Button>
            </div>
          )}
        </section>
      )}

      {/* Import Section - hidden only when job is in progress */}
      {!hasActiveJob && (
        <section className="mb-8">
          <h2 className="mb-4 text-lg font-semibold">{t('importExport.importHeading')}</h2>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {/* Nexorious JSON — separate, non-registry path */}
            <ImportCard
              title={NEXORIOUS_JSON}
              description={t('importExport.nexoriousImport.description')}
              features={[
                t('importExport.nexoriousImport.features.metadata'),
                t('importExport.nexoriousImport.features.ratings'),
                t('importExport.nexoriousImport.features.nonInteractive'),
              ]}
              accept=".json,application/json"
              isUploading={uploadingSlug === 'nexorious'}
              disabled={hasActiveJob}
              onFileSelect={(file) => handleImportFile('nexorious', file)}
            />
            {/* CSV — separate, non-registry path with two-step inspect+map flow */}
            <ImportCard
              title={CSV}
              description={t('importExport.csvImport.description')}
              features={[
                t('importExport.csvImport.features.anyLayout'),
                t('importExport.csvImport.features.igdb'),
                t('importExport.csvImport.features.review'),
              ]}
              accept=".csv,text/csv"
              isUploading={isInspecting}
              disabled={hasActiveJob}
              onFileSelect={handleCsvSelect}
            />
            {importSources.map((src: ImportSourceInfo) => (
              <ImportCard
                key={src.slug}
                title={src.display_name}
                {...importSourceText(src)}
                accept={src.accept.join(',')}
                isUploading={uploadingSlug === src.slug}
                disabled={hasActiveJob}
                onFileSelect={(file) => handleImportFile(src.slug, file)}
              />
            ))}
          </div>
        </section>
      )}

      {/* Export Section - hidden only when job is in progress */}
      {!hasActiveJob && (
        <section className="mb-8">
          <h2 className="mb-4 text-lg font-semibold">{t('importExport.exportHeading')}</h2>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <ExportCard
              format={ExportFormat.JSON}
              onExport={() => handleCollectionExport(ExportFormat.JSON)}
              isExporting={exportingCollectionFormat === ExportFormat.JSON}
              disabled={hasActiveJob}
            />
            <ExportCard
              format={ExportFormat.CSV}
              onExport={() => handleCollectionExport(ExportFormat.CSV)}
              isExporting={exportingCollectionFormat === ExportFormat.CSV}
              disabled={hasActiveJob}
            />
          </div>
        </section>
      )}

      {/* Info Alert - always visible */}
      <Alert className="mb-6">
        <AlertCircle className="h-4 w-4" />
        <AlertTitle>{t('importExport.about.title')}</AlertTitle>
        <AlertDescription>
          <p className="mb-2">
            <Trans t={t} i18nKey="importExport.about.json" components={aboutMarkup} />
          </p>
          <p>
            <Trans t={t} i18nKey="importExport.about.csv" components={aboutMarkup} />
          </p>
        </AlertDescription>
      </Alert>

      {/* Recent Activity - shows completed jobs from last 7 days */}
      <section className="mb-6">
        <RecentActivity jobTypes={[JobType.IMPORT, JobType.EXPORT]} excludeJobIds={excludeJobIds} />
      </section>

      {csvInspect && (
        <CsvMappingDialog
          open={csvDialogOpen}
          onOpenChange={setCsvDialogOpen}
          inspect={csvInspect}
          isImporting={isCsvImporting}
          onImport={handleCsvImport}
        />
      )}
    </div>
  );
}
