import { useState, useEffect } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { PageHeader } from '@/components/layout/page-header';
import { Skeleton } from '@/components/ui/skeleton';
import { Badge } from '@/components/ui/badge';
import { Label } from '@/components/ui/label';
import { Input } from '@/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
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
import { Checkbox } from '@/components/ui/checkbox';
import { toast } from 'sonner';
import {
  DatabaseBackup,
  Download,
  Trash2,
  RotateCcw,
  Upload,
  Loader2,
  Settings,
  HardDrive,
  Users,
  Gamepad2,
  Tag,
  AlertTriangle,
} from 'lucide-react';
import * as backupApi from '@/api/backup';
import {
  useBackupConfig,
  useBackups,
  useCreateBackup,
  useDeleteBackup,
  useRefreshBackups,
  useUpdateBackupConfig,
} from '@/hooks/use-backups';
import { triggerBlobDownload } from '@/api/import-export';
import {
  mustWaitForRestart,
  readHealth,
  restoreBody,
  stashRestoreOutcome,
  waitForNewInstance,
} from '@/lib/server-restart';
import type { RestoreOutcome } from '@/lib/server-restart';
import type {
  BackupConfig,
  BackupInfo,
  BackupSchedule,
  RestoreResponse,
  RetentionMode,
} from '@/types';
import { useDateFormat } from '@/hooks';
import { errorText } from '@/api/error-text';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/backups')({
  head: () => ({ meta: [{ title: i18n.t('backups.pageTitle', { ns: 'admin' }) }] }),
  component: BackupPage,
});

const BYTE_UNITS = ['B', 'KB', 'MB', 'GB'] as const;

// A byte count in the largest unit that keeps it at 1 or more, to one
// decimal. The number follows the browser locale, like all numbers (#1562);
// the unit comes from the catalog.
function useFormatBytes() {
  const { t } = useTranslation('admin');
  return (bytes: number) => {
    const i =
      bytes > 0 ? Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), BYTE_UNITS.length - 1) : 0;
    const value = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(
      bytes / Math.pow(1024, i),
    );
    return t(`backups.bytes.${BYTE_UNITS[i]}`, { value });
  };
}

const BACKUP_TYPES = ['scheduled', 'manual', 'pre_restore', 'pre_migration'] as const;
type KnownBackupType = (typeof BACKUP_TYPES)[number];

function isKnownBackupType(type: string): type is KnownBackupType {
  return (BACKUP_TYPES as readonly string[]).includes(type);
}

// The display name of a backup type; an unknown type shows its raw value.
function useBackupTypeLabel() {
  const { t } = useTranslation('admin');
  return (type: string) => (isKnownBackupType(type) ? t(`backups.type.${type}`) : type);
}

function BackupTypeBadge({ type }: { type: string }) {
  const label = useBackupTypeLabel()(type);
  switch (type) {
    case 'scheduled':
      return <Badge variant="default">{label}</Badge>;
    case 'manual':
      return <Badge variant="secondary">{label}</Badge>;
    case 'pre_restore':
    case 'pre_migration':
      return (
        <Badge variant="outline" className="border-warning text-warning">
          {label}
        </Badge>
      );
    default:
      return <Badge variant="outline">{label}</Badge>;
  }
}

// Day-of-week values as the API numbers them, Monday first.
const WEEKDAYS = ['0', '1', '2', '3', '4', '5', '6'] as const;

function BackupPageSkeleton() {
  return (
    <div className="space-y-6">
      <div>
        <Skeleton className="mb-2 h-8 w-48" />
        <Skeleton className="h-4 w-64" />
      </div>
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Skeleton className="h-64" />
        <Skeleton className="h-64" />
      </div>
      <Skeleton className="h-96" />
    </div>
  );
}

// A stable empty list while the backups load.
const NO_BACKUPS: BackupInfo[] = [];

/**
 * The schedule and retention form, starting from the saved config; keyed by
 * the config's update time so a reloaded config resets it.
 */
function BackupScheduleCard({ config }: { config: BackupConfig }) {
  const { t } = useTranslation('admin');
  const updateConfig = useUpdateBackupConfig();
  const isSavingConfig = updateConfig.isPending;
  const [schedule, setSchedule] = useState<BackupSchedule>(config.schedule);
  const [scheduleTime, setScheduleTime] = useState(config.scheduleTime);
  const [scheduleDay, setScheduleDay] = useState<number>(config.scheduleDay ?? 0);
  const [retentionMode, setRetentionMode] = useState<RetentionMode>(config.retentionMode);
  const [retentionValue, setRetentionValue] = useState(config.retentionValue);

  const handleSaveConfig = async () => {
    try {
      await updateConfig.mutateAsync({
        schedule,
        schedule_time: scheduleTime,
        schedule_day: schedule === 'weekly' ? scheduleDay : undefined,
        retention_mode: retentionMode,
        retention_value: retentionValue,
      });
      toast.success(t('backups.configSaved'));
    } catch (err) {
      toast.error(errorText(err, t('backups.configSaveFailed')));
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Settings className="h-5 w-5" />
          {t('backups.scheduleTitle')}
        </CardTitle>
        <CardDescription>{t('backups.scheduleDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <Label>{t('backups.schedule')}</Label>
          <Select value={schedule} onValueChange={(v) => setSchedule(v as BackupSchedule)}>
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="manual">{t('backups.scheduleOption.manual')}</SelectItem>
              <SelectItem value="daily">{t('backups.scheduleOption.daily')}</SelectItem>
              <SelectItem value="weekly">{t('backups.scheduleOption.weekly')}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        {schedule !== 'manual' && (
          <div className="space-y-2">
            <Label>{t('backups.timeUtc')}</Label>
            <Input
              type="time"
              value={scheduleTime}
              onChange={(e) => setScheduleTime(e.target.value)}
            />
          </div>
        )}

        {schedule === 'weekly' && (
          <div className="space-y-2">
            <Label>{t('backups.dayOfWeek')}</Label>
            <Select value={String(scheduleDay)} onValueChange={(v) => setScheduleDay(Number(v))}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {WEEKDAYS.map((day) => (
                  <SelectItem key={day} value={day}>
                    {t(`backups.weekday.${day}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )}

        <div className="space-y-2">
          <Label>{t('backups.retentionPolicy')}</Label>
          <div className="flex gap-2">
            <Select
              value={retentionMode}
              onValueChange={(v) => setRetentionMode(v as RetentionMode)}
            >
              <SelectTrigger className="w-32">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="count">{t('backups.keepLast')}</SelectItem>
                <SelectItem value="days">{t('backups.keepFor')}</SelectItem>
              </SelectContent>
            </Select>
            <Input
              type="number"
              min={1}
              value={retentionValue}
              onChange={(e) => setRetentionValue(Number(e.target.value))}
              className="w-20"
            />
            <span className="flex items-center text-sm text-muted-foreground">
              {retentionMode === 'count'
                ? t('backups.retentionBackups')
                : t('backups.retentionDays')}
            </span>
          </div>
        </div>

        <Button onClick={handleSaveConfig} disabled={isSavingConfig} className="w-full">
          {isSavingConfig ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {t('backups.saving')}
            </>
          ) : (
            t('backups.saveConfig')
          )}
        </Button>
      </CardContent>
    </Card>
  );
}

export function BackupPage() {
  const { t } = useTranslation('admin');
  const backupTypeLabel = useBackupTypeLabel();
  const formatBytes = useFormatBytes();
  const { formatDateTime } = useDateFormat();
  const { data: config, error: configError } = useBackupConfig();
  const {
    data: backups = NO_BACKUPS,
    isLoading: backupsLoading,
    error: backupsError,
  } = useBackups();
  const createBackup = useCreateBackup();
  const isCreatingBackup = createBackup.isPending;
  const deleteBackup = useDeleteBackup();
  const isDeleting = deleteBackup.isPending ? deleteBackup.variables : null;
  const refreshBackups = useRefreshBackups();
  const [isDownloading, setIsDownloading] = useState<string | null>(null);
  const [isRestoring, setIsRestoring] = useState(false);
  const [restartWait, setRestartWait] = useState<{
    outcome: RestoreOutcome;
    timedOut: boolean;
  } | null>(null);

  // Dialog state
  const [restoreBackupId, setRestoreBackupId] = useState<string | null>(null);
  const [restoreConfirmed, setRestoreConfirmed] = useState(false);
  const [deleteBackupId, setDeleteBackupId] = useState<string | null>(null);
  const [uploadDialogOpen, setUploadDialogOpen] = useState(false);
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [uploadConfirmed, setUploadConfirmed] = useState(false);

  // A failed load is told in a toast; the page keeps its skeleton without a config.
  useEffect(() => {
    if (configError) toast.error(errorText(configError, t('backups.configLoadFailed')));
  }, [configError, t]);
  useEffect(() => {
    if (backupsError) toast.error(errorText(backupsError, t('backups.loadFailed')));
  }, [backupsError, t]);

  const handleCreateBackup = async () => {
    try {
      await createBackup.mutateAsync();
      toast.success(t('backups.created'));
    } catch (err) {
      toast.error(errorText(err, t('backups.createFailed')));
    }
  };

  const handleDownload = async (backupId: string) => {
    try {
      setIsDownloading(backupId);
      const { blob, filename } = await backupApi.downloadBackup(backupId);
      triggerBlobDownload(blob, filename);
      toast.success(t('backups.downloaded'));
    } catch (err) {
      const message = errorText(err, t('backups.downloadFailed'));
      toast.error(message);
    } finally {
      setIsDownloading(null);
    }
  };

  const handleDelete = async () => {
    if (!deleteBackupId) return;
    try {
      await deleteBackup.mutateAsync(deleteBackupId);
      toast.success(t('backups.deleted'));
    } catch (err) {
      toast.error(errorText(err, t('backups.deleteFailed')));
    } finally {
      setDeleteBackupId(null);
    }
  };

  // The server's message and migration_error are English; the field only
  // tells that the migration failed, and the text is the SPA's own.
  const restoredText = (result: RestoreResponse) => {
    const message = t(result.restarting ? 'backups.restored' : 'backups.restoredNoRestart', {
      backupId: result.backup_id ?? '',
    });
    return result.migration_error ? t('backups.restoreMigrationWarning', { message }) : message;
  };

  // Runs one restore. A restore that has started ends with the server
  // restarting (#1341), on success and on failure, so the outcome is shown
  // while waiting for the new server and again after the page loads afresh.
  const runRestore = async (send: () => Promise<RestoreResponse>, fallbackError: string) => {
    setIsRestoring(true);
    const before = await readHealth();
    let result: RestoreResponse | undefined;
    let error: unknown;
    try {
      result = await send();
    } catch (err) {
      error = err;
    }
    setRestoreBackupId(null);
    setRestoreConfirmed(false);
    setUploadDialogOpen(false);
    setUploadFile(null);
    setUploadConfirmed(false);

    const errorMessage = errorText(error, fallbackError);
    if (!mustWaitForRestart(result, error)) {
      setIsRestoring(false);
      if (error !== undefined || !result) {
        toast.error(errorMessage);
      } else {
        toast.success(restoredText(result));
        void refreshBackups();
      }
      return;
    }

    const body = restoreBody(result, error);
    const oldId = typeof body?.instance_id === 'string' ? body.instance_id : before?.instance_id;
    // Unlike other errors on this page, the outcome is kept as text: it is
    // stashed across the reload that follows the restart and shown by the
    // root route, which knows nothing of this action's failure.
    let outcome: RestoreOutcome;
    if (result) {
      outcome = { kind: 'success', message: restoredText(result) };
    } else if (body) {
      outcome = { kind: 'error', message: errorMessage };
    } else {
      outcome = {
        kind: 'error',
        message: t('backups.restoreNoAnswer'),
      };
    }
    setRestartWait({ outcome, timedOut: false });
    try {
      await waitForNewInstance(oldId);
      stashRestoreOutcome(outcome);
      // The session belongs to the restored database: /login forwards a
      // session that is still valid, and asks for a login otherwise.
      window.location.assign('/login');
    } catch {
      setRestartWait({ outcome, timedOut: true });
    }
  };

  const handleRestore = async () => {
    if (!restoreBackupId) return;
    const id = restoreBackupId;
    await runRestore(() => backupApi.restoreBackup(id), t('backups.restoreFailed'));
  };

  const handleUploadRestore = async () => {
    if (!uploadFile) return;
    const file = uploadFile;
    await runRestore(
      () => backupApi.uploadAndRestoreBackup(file),
      t('backups.uploadRestoreFailed'),
    );
  };

  if (!config) {
    return <BackupPageSkeleton />;
  }

  const restoreBackup = restoreBackupId ? backups.find((b) => b.id === restoreBackupId) : null;

  return (
    <div className="space-y-6">
      <PageHeader
        back={
          <nav className="ml-1 flex items-center text-sm text-muted-foreground">
            <Link to="/dashboard" className="hover:text-foreground">
              {t('breadcrumb.dashboard')}
            </Link>
            <span className="mx-2">/</span>
            <Link to="/admin" className="hover:text-foreground">
              {t('breadcrumb.admin')}
            </Link>
            <span className="mx-2">/</span>
            <span className="text-foreground">{t('backups.title')}</span>
          </nav>
        }
        title={t('backups.title')}
        description={t('backups.subtitle')}
      />

      {/* Configuration and Actions */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        {/* Configuration */}
        <BackupScheduleCard key={config.updatedAt} config={config} />

        {/* Actions */}
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <DatabaseBackup className="h-5 w-5" />
              {t('backups.actionsTitle')}
            </CardTitle>
            <CardDescription>{t('backups.actionsDescription')}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="rounded-lg border p-4">
              <div className="flex items-center justify-between">
                <div>
                  <p className="font-medium">{t('backups.createNow')}</p>
                  <p className="text-sm text-muted-foreground">{t('backups.createNowDetail')}</p>
                </div>
                <Button onClick={handleCreateBackup} disabled={isCreatingBackup}>
                  {isCreatingBackup ? (
                    <>
                      <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                      {t('backups.creating')}
                    </>
                  ) : (
                    <>
                      <DatabaseBackup className="mr-2 h-4 w-4" />
                      {t('backups.backupNow')}
                    </>
                  )}
                </Button>
              </div>
            </div>

            <div className="rounded-lg border p-4">
              <div className="flex items-center justify-between">
                <div>
                  <p className="font-medium">{t('backups.restoreFromFile')}</p>
                  <p className="text-sm text-muted-foreground">
                    {t('backups.restoreFromFileDetail')}
                  </p>
                </div>
                <Button variant="outline" onClick={() => setUploadDialogOpen(true)}>
                  <Upload className="mr-2 h-4 w-4" />
                  {t('backups.uploadAndRestore')}
                </Button>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Backups List */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <HardDrive className="h-5 w-5" />
            {t('backups.available')}
          </CardTitle>
          <CardDescription>
            {backupsLoading
              ? t('backups.loadingBackups')
              : t('backups.availableCount', { count: backups.length })}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {backupsLoading ? (
            <div className="space-y-3">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : backups.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-8 text-center text-muted-foreground">
              <DatabaseBackup className="mb-4 h-12 w-12 opacity-50" />
              <p>{t('backups.noBackups')}</p>
              <p className="text-sm">{t('backups.noBackupsHint')}</p>
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('backups.columns.created')}</TableHead>
                  <TableHead>{t('backups.columns.type')}</TableHead>
                  <TableHead>{t('backups.columns.size')}</TableHead>
                  <TableHead>{t('backups.columns.contents')}</TableHead>
                  <TableHead className="text-right">{t('backups.columns.actions')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {backups.map((backup) => (
                  <TableRow key={backup.id}>
                    <TableCell className="font-medium">
                      {formatDateTime(backup.createdAt)}
                    </TableCell>
                    <TableCell>
                      <BackupTypeBadge type={backup.backupType} />
                    </TableCell>
                    <TableCell>{formatBytes(backup.sizeBytes)}</TableCell>
                    <TableCell>
                      <div className="flex items-center gap-3 text-sm text-muted-foreground">
                        <span className="flex items-center gap-1">
                          <Users className="h-3 w-3" />
                          {backup.stats.users}
                        </span>
                        <span className="flex items-center gap-1">
                          <Gamepad2 className="h-3 w-3" />
                          {backup.stats.games}
                        </span>
                        <span className="flex items-center gap-1">
                          <Tag className="h-3 w-3" />
                          {backup.stats.tags}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell className="text-right">
                      <div className="flex justify-end gap-2">
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => handleDownload(backup.id)}
                          disabled={isDownloading === backup.id}
                        >
                          {isDownloading === backup.id ? (
                            <Loader2 className="h-4 w-4 animate-spin" />
                          ) : (
                            <Download className="h-4 w-4" />
                          )}
                        </Button>
                        <Button
                          variant="outline"
                          size="sm"
                          aria-label={t('backups.restoreBackup')}
                          onClick={() => {
                            setRestoreBackupId(backup.id);
                            setRestoreConfirmed(false);
                          }}
                        >
                          <RotateCcw className="h-4 w-4" />
                        </Button>
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => setDeleteBackupId(backup.id)}
                          disabled={isDeleting === backup.id}
                        >
                          {isDeleting === backup.id ? (
                            <Loader2 className="h-4 w-4 animate-spin" />
                          ) : (
                            <Trash2 className="h-4 w-4" />
                          )}
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {/* Restore Confirmation Dialog */}
      <Dialog open={!!restoreBackupId} onOpenChange={(open) => !open && setRestoreBackupId(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <AlertTriangle className="h-5 w-5 text-warning" />
              {t('backups.restoreTitle')}
            </DialogTitle>
            <DialogDescription>{t('backups.restoreDescription')}</DialogDescription>
          </DialogHeader>
          {restoreBackup && (
            <div className="space-y-4">
              <div className="rounded-lg bg-muted p-4 text-sm">
                <p>
                  <Trans
                    t={t}
                    i18nKey="backups.detailBackup"
                    values={{ date: formatDateTime(restoreBackup.createdAt) }}
                    components={{ strong: <strong /> }}
                  />
                </p>
                <p>
                  <Trans
                    t={t}
                    i18nKey="backups.detailType"
                    values={{ type: backupTypeLabel(restoreBackup.backupType) }}
                    components={{ strong: <strong /> }}
                  />
                </p>
                <p>
                  <Trans
                    t={t}
                    i18nKey="backups.detailContents"
                    values={{
                      users: t('backups.users', { count: restoreBackup.stats.users }),
                      games: t('backups.games', { count: restoreBackup.stats.games }),
                      tags: t('backups.tags', { count: restoreBackup.stats.tags }),
                    }}
                    components={{ strong: <strong /> }}
                  />
                </p>
              </div>
              <Alert variant="warning">
                <AlertTriangle className="h-4 w-4" />
                <AlertTitle>{t('backups.warning')}</AlertTitle>
                <AlertDescription>
                  <ul className="list-inside list-disc">
                    <li>{t('backups.warnings.replaced')}</li>
                    <li>{t('backups.warnings.preRestore')}</li>
                    <li>{t('backups.warnings.cancelled')}</li>
                    <li>{t('backups.warnings.restart')}</li>
                  </ul>
                </AlertDescription>
              </Alert>
              <div className="flex items-center space-x-2">
                <Checkbox
                  id="restore-confirm"
                  checked={restoreConfirmed}
                  onCheckedChange={(checked) => setRestoreConfirmed(checked === true)}
                />
                <Label htmlFor="restore-confirm" className="text-sm">
                  {t('backups.understand')}
                </Label>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setRestoreBackupId(null)}>
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive-solid"
              onClick={handleRestore}
              disabled={!restoreConfirmed || isRestoring}
            >
              {isRestoring ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {t('backups.restoring')}
                </>
              ) : (
                t('backups.restore')
              )}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Upload Restore Dialog */}
      <Dialog
        open={uploadDialogOpen}
        onOpenChange={(open) => {
          if (!open) {
            setUploadDialogOpen(false);
            setUploadFile(null);
            setUploadConfirmed(false);
          }
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Upload className="h-5 w-5" />
              {t('backups.uploadTitle')}
            </DialogTitle>
            <DialogDescription>{t('backups.uploadDescription')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="space-y-2">
              <Label>{t('backups.backupFile')}</Label>
              <Input
                type="file"
                accept=".tar.gz,.tgz"
                onChange={(e) => setUploadFile(e.target.files?.[0] ?? null)}
              />
            </div>
            {uploadFile && (
              <>
                <div className="rounded-lg bg-muted p-4 text-sm">
                  <p>
                    <Trans
                      t={t}
                      i18nKey="backups.detailFile"
                      values={{ name: uploadFile.name }}
                      components={{ strong: <strong /> }}
                    />
                  </p>
                  <p>
                    <Trans
                      t={t}
                      i18nKey="backups.detailSize"
                      values={{ size: formatBytes(uploadFile.size) }}
                      components={{ strong: <strong /> }}
                    />
                  </p>
                </div>
                <Alert variant="warning">
                  <AlertTriangle className="h-4 w-4" />
                  <AlertTitle>{t('backups.warning')}</AlertTitle>
                  <AlertDescription>
                    <ul className="list-inside list-disc">
                      <li>{t('backups.warnings.replaced')}</li>
                      <li>{t('backups.warnings.preRestore')}</li>
                      <li>{t('backups.warnings.validated')}</li>
                      <li>{t('backups.warnings.cancelled')}</li>
                      <li>{t('backups.warnings.restart')}</li>
                    </ul>
                  </AlertDescription>
                </Alert>
                <div className="flex items-center space-x-2">
                  <Checkbox
                    id="upload-confirm"
                    checked={uploadConfirmed}
                    onCheckedChange={(checked) => setUploadConfirmed(checked === true)}
                  />
                  <Label htmlFor="upload-confirm" className="text-sm">
                    {t('backups.understand')}
                  </Label>
                </div>
              </>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setUploadDialogOpen(false)}>
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="destructive-solid"
              onClick={handleUploadRestore}
              disabled={!uploadFile || !uploadConfirmed || isRestoring}
            >
              {isRestoring ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  {t('backups.restoring')}
                </>
              ) : (
                t('backups.restore')
              )}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Server restart after a restore */}
      <AlertDialog open={!!restartWait}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {restartWait?.outcome.kind === 'success'
                ? t('backups.restoreCompleted')
                : t('backups.restoreFailedTitle')}
            </AlertDialogTitle>
            <AlertDialogDescription>{restartWait?.outcome.message}</AlertDialogDescription>
          </AlertDialogHeader>
          {restartWait?.timedOut ? (
            <>
              <p className="text-sm text-destructive">{t('backups.serverDidNotReturn')}</p>
              <AlertDialogFooter>
                <Button onClick={() => window.location.reload()}>{t('backups.reload')}</Button>
              </AlertDialogFooter>
            </>
          ) : (
            <p className="flex items-center text-sm text-muted-foreground">
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {t('backups.serverRestarting')}
            </p>
          )}
        </AlertDialogContent>
      </AlertDialog>

      {/* Delete Confirmation Dialog */}
      <AlertDialog
        open={!!deleteBackupId}
        onOpenChange={(open) => !open && setDeleteBackupId(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('backups.deleteTitle')}</AlertDialogTitle>
            <AlertDialogDescription>{t('backups.deleteDescription')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction onClick={handleDelete} variant="destructive-solid">
              {t('delete', { ns: 'common' })}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
