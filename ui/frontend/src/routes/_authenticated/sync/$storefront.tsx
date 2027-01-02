import { useCallback, useEffect, useState } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useQueryClient } from '@tanstack/react-query';
import {
  useSyncConfig,
  useSyncStatusRefreshingOnEnd,
  useUpdateSyncConfig,
  useTriggerSync,
  useResetSyncData,
  useJob,
  useCancelJob,
  useConnection,
  useJobCompletionEffect,
  markJobEnded,
  useStorefront,
  useDateFormat,
} from '@/hooks';
import {
  SteamConnectionCard,
  SteamDlcHint,
  EpicGamesStoreConnectionCard,
  GOGConnectionCard,
  PlaystationStoreConnectionCard,
  HumbleConnectionCard,
  AmazonGamesConnectionCard,
  ItchIOConnectionCard,
  MicrosoftStoreConnectionCard,
  NintendoEShopConnectionCard,
  BattleNetHandOverCard,
  ExternalGamesSection,
  ConnectionBadge,
  connectionState,
  type ConnectionStatus,
} from '@/components/sync';
import { RecentActivity } from '@/components/jobs';
import {
  JobType,
  SyncStorefront,
  SyncFrequency,
  SUPPORTED_SYNC_STOREFRONTS,
  isHandedOver,
} from '@/types';
import type { SyncConfigUpdateData } from '@/types';
import { JobProgressCard } from '@/components/jobs';
import { Card, CardContent, CardHeader, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { ArrowLeft, RefreshCw, Loader2, AlertCircle, Clock, ChevronDown } from 'lucide-react';
import { PageHeader } from '@/components/layout/page-header';
import { config as envConfig } from '@/lib/env';
import { Collapsible, CollapsibleContent } from '@/components/ui/collapsible';
import { errorText } from '@/api/error-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/sync/$storefront')({
  head: () => ({ meta: [{ title: i18n.t('overview.pageTitle', { ns: 'sync' }) }] }),
  component: SyncDetailPage,
});

/**
 * The status badge in a store page's header, which also opens and closes the
 * connection card below it.
 */
export function ConnectionToggle({
  status,
  open,
  onToggle,
}: {
  status: ConnectionStatus;
  open: boolean;
  onToggle: () => void;
}) {
  return (
    <button type="button" aria-expanded={open} onClick={onToggle} className="cursor-pointer">
      <ConnectionBadge status={status}>
        <ChevronDown
          aria-hidden="true"
          className={`ml-1 h-3 w-3 transition-transform ${open ? 'rotate-180' : ''}`}
        />
      </ConnectionBadge>
    </button>
  );
}

function SyncDetailPageSkeleton() {
  return (
    <div className="space-y-6">
      {/* Header Skeleton */}
      <div className="flex items-center justify-between">
        <Skeleton className="h-10 w-32" />
        <Skeleton className="h-10 w-28" />
      </div>

      {/* Platform Header Skeleton */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-4">
            <Skeleton className="h-16 w-16 rounded-lg" />
            <div className="space-y-2">
              <Skeleton className="h-6 w-32" />
              <Skeleton className="h-4 w-48" />
            </div>
          </div>
        </CardHeader>
      </Card>

      {/* Configuration Skeleton */}
      <Card>
        <CardHeader>
          <Skeleton className="h-5 w-32" />
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <Skeleton className="h-4 w-24" />
            <Skeleton className="h-6 w-10" />
          </div>
          <div className="flex items-center justify-between">
            <Skeleton className="h-4 w-28" />
            <Skeleton className="h-9 w-36" />
          </div>
          <div className="flex items-center justify-between">
            <Skeleton className="h-4 w-28" />
            <Skeleton className="h-6 w-10" />
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

// What decides whether the connection section needs the user's attention.
interface AttentionInputs {
  storefront: string;
  configLoaded: boolean;
  connected: boolean;
  credentialsError: boolean;
}

function sameAttentionInputs(a: AttentionInputs, b: AttentionInputs): boolean {
  return (Object.keys(a) as (keyof AttentionInputs)[]).every((key) => a[key] === b[key]);
}

function SyncDetailPage() {
  const { storefront: storefrontParam } = Route.useParams();
  const storefront = storefrontParam as SyncStorefront;
  const queryClient = useQueryClient();
  const { t } = useTranslation('sync');
  const { formatRelativeTime } = useDateFormat();

  // Local state for optimistic updates
  const [localFrequency, setLocalFrequency] = useState<SyncFrequency | null>(null);

  const isValidPlatform = SUPPORTED_SYNC_STOREFRONTS.includes(storefront);
  // A store with no Connection (Battle.net): nothing to connect, no
  // frequency, and its sync starts from its hand-over card.
  const handedOver = isHandedOver(storefront);

  // Fetch sync config and status
  const { data: config, isLoading: configLoading, error: configError } = useSyncConfig(storefront);
  const { data: status, isLoading: statusLoading } = useSyncStatusRefreshingOnEnd(storefront);
  // The account name every connection card shows. Whether the store is
  // connected or flagged comes from the config.
  const { data: connection } = useConnection(storefront, {
    enabled: isValidPlatform && !handedOver,
  });
  const account = connection?.account ?? '';

  // Fetch job details if there's an active job
  const { data: activeJob } = useJob(status?.activeJobId ?? undefined, {
    enabled: !!status?.activeJobId,
  });

  const handleSyncComplete = useCallback(
    () => markJobEnded(queryClient, JobType.SYNC),
    [queryClient],
  );
  useJobCompletionEffect(status?.activeJobId, handleSyncComplete);

  // Mutations
  const { mutateAsync: updateConfig, isPending: isUpdating } = useUpdateSyncConfig();
  const { mutateAsync: triggerSync, isPending: isTriggeringSyncPending } = useTriggerSync();
  const { mutateAsync: resetSync, isPending: isResetting } = useResetSyncData();
  const { mutateAsync: cancelJob, isPending: isCancelling } = useCancelJob();
  const [resetDialogOpen, setResetDialogOpen] = useState(false);

  const { data: storefrontInfo } = useStorefront(storefront);
  const displayName = storefrontInfo?.display_name ?? storefront;
  const isLoading = configLoading || statusLoading;
  const isSyncing = isTriggeringSyncPending || status?.isSyncing;

  // Title and heading share one source (the catalog), so they cannot disagree.
  useEffect(() => {
    document.title = t('storefront.pageTitle', { name: displayName });
  }, [displayName, t]);

  // Use local state if set, otherwise use config values
  const effectiveFrequency = localFrequency ?? config?.frequency ?? SyncFrequency.DAILY;

  // The sync config is the one source of the Connection's flags on this page,
  // and connectionState the one reading of them, so the header, the
  // connection section and the cards cannot disagree.
  const credentialsError = config?.credentialsError ?? false;
  const connected = config?.connected ?? false;
  const storeConnection = connectionState({ connected, credentialsError });

  // The connection section is open while the store needs the user's attention.
  // A choice the user makes by hand wins until the connection state changes;
  // any change, even back to an earlier state, drops it.
  const configLoaded = config !== undefined;
  const attentionInputs: AttentionInputs = {
    storefront,
    configLoaded,
    connected,
    credentialsError,
  };
  const [choiceMadeIn, setChoiceMadeIn] = useState(attentionInputs);
  const [chosenConnectionOpen, setChosenConnectionOpen] = useState<boolean | null>(null);
  if (!sameAttentionInputs(choiceMadeIn, attentionInputs)) {
    setChoiceMadeIn(attentionInputs);
    setChosenConnectionOpen(null);
  }
  const connectionSectionOpen =
    chosenConnectionOpen ?? (configLoaded && storeConnection.needsAttention);

  // Only once the connection has loaded, so the hint does not flash by for a
  // user who has a store sign-in.
  const steamWithoutDlc =
    storefront === SyncStorefront.STEAM &&
    storeConnection.status === 'connected' &&
    connection !== undefined &&
    !connection.storeSignIn;

  const handleUpdateConfig = async (data: SyncConfigUpdateData) => {
    try {
      await updateConfig({ storefront, data });
      toast.success(t('storefront.settingsUpdated'));
    } catch (err) {
      const message = errorText(err, t('storefront.settingsUpdateFailed'));
      toast.error(message);
      // Reset local state on error
      if (data.frequency !== undefined) setLocalFrequency(null);
    }
  };

  const handleFrequencyChange = async (frequency: SyncFrequency) => {
    setLocalFrequency(frequency);
    await handleUpdateConfig({ frequency });
  };

  const handleTriggerSync = async () => {
    try {
      await triggerSync(storefront);
      toast.success(t('storefront.syncStarted', { name: displayName }));
    } catch (err) {
      const message = errorText(err, t('storefront.syncStartFailed'));
      toast.error(message);
    }
  };

  const handleReset = async (event: React.MouseEvent<HTMLButtonElement>) => {
    // Keep Radix from closing the dialog at once; it closes when the reset
    // settles.
    event.preventDefault();
    try {
      await resetSync(storefront);
      toast.success(t('storefront.resetDone', { name: displayName }));
    } catch (err) {
      const message = errorText(err, t('storefront.resetFailed'));
      toast.error(message);
    } finally {
      setResetDialogOpen(false);
    }
  };

  const handleCancelJob = async () => {
    if (!activeJob) return;
    try {
      await cancelJob(activeJob.id);
      toast.success(t('storefront.cancelled'));
    } catch (err) {
      const message = errorText(err, t('storefront.cancelFailed'));
      toast.error(message);
    }
  };

  // Validate storefront - only allow supported storefronts
  if (!isValidPlatform) {
    return (
      <div className="text-center py-12">
        <h1 className="mt-4 text-heading-lg">{t('storefront.notFound.title')}</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          {t('storefront.notFound.description', { storefront: storefrontParam })}
        </p>
        <div className="mt-6">
          <Link to="/sync">
            <Button>{t('storefront.backToSync')}</Button>
          </Link>
        </div>
      </div>
    );
  }

  if (isLoading) {
    return <SyncDetailPageSkeleton />;
  }

  if (configError || !config) {
    return (
      <div className="space-y-6">
        <PageHeader
          back={
            <Button variant="ghost" size="sm" asChild>
              <Link to="/sync">
                <ArrowLeft className="h-4 w-4" />
                {t('storefront.backToSync')}
              </Link>
            </Button>
          }
          title={displayName}
        />

        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>{t('overview.errorTitle')}</AlertTitle>
          <AlertDescription>{t('storefront.loadFailed', { name: displayName })}</AlertDescription>
        </Alert>
      </div>
    );
  }

  // Every connection card gets its state the same way.
  const cardProps = { state: storeConnection, connected, account };

  return (
    <div className="space-y-6">
      <PageHeader
        back={
          <nav className="ml-1 flex items-center text-sm text-muted-foreground">
            <Link to="/dashboard" className="hover:text-foreground">
              {t('nav.dashboard', { ns: 'shell' })}
            </Link>
            <span className="mx-2">/</span>
            <Link to="/sync" className="hover:text-foreground">
              {t('overview.heading')}
            </Link>
            <span className="mx-2">/</span>
            <span className="text-foreground">{displayName}</span>
          </nav>
        }
        title={displayName}
        count={
          (status?.externalGameCount ?? 0) > 0
            ? t('serviceCard.gameCount', { count: status!.externalGameCount })
            : undefined
        }
        actions={
          <>
            {(config.connected || (handedOver && config.lastSyncedAt !== null)) && (
              <AlertDialog
                open={resetDialogOpen}
                onOpenChange={(open) => {
                  if (!open && isResetting) return;
                  setResetDialogOpen(open);
                }}
              >
                <AlertDialogTrigger asChild>
                  <Button variant="ghost" disabled={isResetting}>
                    {t('storefront.reset.button')}
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>{t('storefront.reset.title')}</AlertDialogTitle>
                    <AlertDialogDescription>
                      {t('storefront.reset.description', { name: displayName })}
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel disabled={isResetting}>
                      {t('cancel', { ns: 'common' })}
                    </AlertDialogCancel>
                    <AlertDialogAction
                      variant="destructive-solid"
                      onClick={handleReset}
                      disabled={isResetting}
                    >
                      {isResetting ? (
                        <>
                          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                          {t('storefront.reset.resetting')}
                        </>
                      ) : (
                        t('storefront.reset.button')
                      )}
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            )}
            {!handedOver && (
              <Button onClick={handleTriggerSync} disabled={isSyncing || !storeConnection.canSync}>
                {isSyncing ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    {t('serviceCard.syncing')}
                  </>
                ) : (
                  <>
                    <RefreshCw className="mr-2 h-4 w-4" />
                    {t('serviceCard.syncNow')}
                  </>
                )}
              </Button>
            )}
          </>
        }
      />

      {/* Store panel: logo, last sync, connection state and frequency */}
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-4">
            <div className="flex h-16 w-16 shrink-0 items-center justify-center rounded-lg bg-muted">
              {storefrontInfo?.icon_url && (
                <img
                  src={`${envConfig.staticUrl}${storefrontInfo.icon_url}`}
                  alt={t('serviceCard.iconAlt', { name: displayName })}
                  loading="lazy"
                  className="h-10 w-10"
                />
              )}
            </div>
            <div className="min-w-0 space-y-1">
              <CardDescription className="flex items-center gap-2">
                <Clock className="h-4 w-4" />
                {t('serviceCard.lastSynced', {
                  time: formatRelativeTime(config.lastSyncedAt, t('serviceCard.never')),
                })}
              </CardDescription>
              {steamWithoutDlc && (
                <SteamDlcHint onOpenConnection={() => setChosenConnectionOpen(true)} />
              )}
            </div>
            {!handedOver && (
              <div className="ml-auto flex shrink-0 flex-col items-end gap-2">
                <ConnectionToggle
                  status={storeConnection.status}
                  open={connectionSectionOpen}
                  onToggle={() => setChosenConnectionOpen(!connectionSectionOpen)}
                />
                {storeConnection.canSync && (
                  <Select
                    value={effectiveFrequency}
                    onValueChange={(value) => handleFrequencyChange(value as SyncFrequency)}
                    disabled={isUpdating}
                  >
                    <SelectTrigger
                      className="w-[140px]"
                      aria-label={t('storefront.frequencyLabel')}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {Object.values(SyncFrequency).map((freq) => (
                        <SelectItem key={freq} value={freq}>
                          {t(`storefront.frequency.${freq}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </div>
            )}
          </div>
        </CardHeader>
      </Card>

      {handedOver && <BattleNetHandOverCard isSyncing={!!isSyncing} />}

      {/* Connection cards: open while the store needs attention, or as the user chose by hand */}
      <Collapsible open={connectionSectionOpen} onOpenChange={setChosenConnectionOpen}>
        <CollapsibleContent className="space-y-4">
          {storefront === SyncStorefront.STEAM && (
            <SteamConnectionCard {...cardProps} storeSignIn={connection?.storeSignIn} />
          )}
          {storefront === SyncStorefront.EPIC_GAMES_STORE && (
            <EpicGamesStoreConnectionCard {...cardProps} />
          )}
          {storefront === SyncStorefront.GOG && <GOGConnectionCard {...cardProps} />}
          {storefront === SyncStorefront.PLAYSTATION_STORE && (
            <PlaystationStoreConnectionCard {...cardProps} />
          )}
          {storefront === SyncStorefront.HUMBLE && <HumbleConnectionCard {...cardProps} />}
          {storefront === SyncStorefront.AMAZON_GAMES && (
            <AmazonGamesConnectionCard {...cardProps} />
          )}
          {storefront === SyncStorefront.ITCH_IO && <ItchIOConnectionCard {...cardProps} />}
          {storefront === SyncStorefront.MICROSOFT_STORE && (
            <MicrosoftStoreConnectionCard {...cardProps} />
          )}
          {storefront === SyncStorefront.NINTENDO_ESHOP && (
            <NintendoEShopConnectionCard {...cardProps} />
          )}
        </CollapsibleContent>
      </Collapsible>

      {/* Active Sync Progress */}
      {isSyncing && activeJob && (
        <JobProgressCard job={activeJob} onCancel={handleCancelJob} isCancelling={isCancelling} />
      )}

      {/* External Games Library */}
      <ExternalGamesSection storefront={storefront} isSyncing={!!isSyncing} />

      {/* Recent Sync Activity */}
      <RecentActivity source={storefront} />
    </div>
  );
}
