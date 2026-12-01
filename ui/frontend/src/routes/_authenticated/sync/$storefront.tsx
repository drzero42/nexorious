import { useCallback, useEffect, useRef, useState } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useQueryClient } from '@tanstack/react-query';
import {
  syncKeys,
  useSyncConfig,
  useSyncStatusWithConnections,
  useUpdateSyncConfig,
  useTriggerSync,
  useResetSyncData,
  useJob,
  useCancelJob,
  usePlaystationStoreStatus,
  useSteamConnection,
  useEpicGamesStoreConnection,
  useGOGConnection,
  useHumbleStatus,
  useAmazonGamesConnection,
  jobsKeys,
  useJobCompletionEffect,
  useStorefront,
  useDateFormat,
} from '@/hooks';
import {
  SteamConnectionCard,
  EpicGamesStoreConnectionCard,
  GOGConnectionCard,
  PlaystationStoreConnectionCard,
  HumbleConnectionCard,
  AmazonGamesConnectionCard,
  ExternalGamesSection,
} from '@/components/sync';
import { RecentActivity } from '@/components/jobs';
import { SyncStorefront, SyncFrequency, SUPPORTED_SYNC_STOREFRONTS } from '@/types';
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
import { badgeVariants } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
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
import { RefreshCw, Loader2, AlertCircle, Clock, ChevronDown } from 'lucide-react';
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
 * The status label in a store page's header, which also opens and closes the
 * connection card below it.
 */
export function ConnectionToggle({
  credentialsError,
  isConfigured,
  open,
  onToggle,
}: {
  credentialsError: boolean;
  isConfigured: boolean;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation('sync');
  const label = credentialsError
    ? t('serviceCard.credentialsError')
    : isConfigured
      ? t('connection.connected')
      : t('serviceCard.notConfigured');
  // A native button styled as the badge (a div badge inside a button is not
  // valid content for it).
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      className={cn(
        badgeVariants({
          variant: credentialsError ? 'destructive' : isConfigured ? 'outline' : 'muted',
        }),
        'cursor-pointer',
        !credentialsError &&
          isConfigured &&
          'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400',
      )}
    >
      {label}
      <ChevronDown
        aria-hidden="true"
        className={`ml-1 h-3 w-3 transition-transform ${open ? 'rotate-180' : ''}`}
      />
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

function SyncDetailPage() {
  const { storefront: storefrontParam } = Route.useParams();
  const storefront = storefrontParam as SyncStorefront;
  const queryClient = useQueryClient();
  const { t } = useTranslation('sync');
  const { formatRelativeTime } = useDateFormat();

  // Local state for optimistic updates
  const [localFrequency, setLocalFrequency] = useState<SyncFrequency | null>(null);

  const isValidPlatform = SUPPORTED_SYNC_STOREFRONTS.includes(storefront);

  // Fetch sync config and status
  const { data: config, isLoading: configLoading, error: configError } = useSyncConfig(storefront);
  const { data: status, isLoading: statusLoading } = useSyncStatusWithConnections(storefront);

  // Fetch PSN-specific status
  const { data: playstationStoreStatus } = usePlaystationStoreStatus();

  // Fetch Steam connection status
  const { data: steamConnection } = useSteamConnection();

  // Fetch Epic and GOG connection status
  const { data: epicGamesStoreConnection } = useEpicGamesStoreConnection();
  const { data: gogConnection } = useGOGConnection();

  // Fetch Humble Bundle status
  const { data: humbleStatus } = useHumbleStatus();

  // Fetch Amazon Games connection status
  const { data: amazonGamesConnection } = useAmazonGamesConnection();

  // Fetch job details if there's an active job
  const { data: activeJob } = useJob(status?.activeJobId ?? undefined, {
    enabled: !!status?.activeJobId,
  });

  const handleSyncComplete = useCallback(() => {
    queryClient.invalidateQueries({ queryKey: jobsKeys.recents() });
    queryClient.invalidateQueries({ queryKey: syncKeys.externalGames(storefront) });
  }, [queryClient, storefront]);
  useJobCompletionEffect(status?.activeJobId, handleSyncComplete);

  // Mutations
  const { mutateAsync: updateConfig, isPending: isUpdating } = useUpdateSyncConfig();
  const { mutateAsync: triggerSync, isPending: isTriggeringSyncPending } = useTriggerSync();
  const { mutateAsync: resetSync, isPending: isResetting } = useResetSyncData();
  const { mutateAsync: cancelJob, isPending: isCancelling } = useCancelJob();
  const [resetDialogOpen, setResetDialogOpen] = useState(false);
  const wasResettingRef = useRef(false);

  // Close the confirmation dialog once the reset mutation has settled.
  useEffect(() => {
    if (wasResettingRef.current && !isResetting) {
      setResetDialogOpen(false);
    }
    wasResettingRef.current = isResetting;
  }, [isResetting]);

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

  // Derive credentials error state from storefront-specific connection data
  const credentialsError =
    (storefront === SyncStorefront.STEAM && (steamConnection?.credentialsError ?? false)) ||
    (storefront === SyncStorefront.PLAYSTATION_STORE &&
      (playstationStoreStatus?.credentialsError ?? false)) ||
    (storefront === SyncStorefront.EPIC_GAMES_STORE &&
      (epicGamesStoreConnection?.credentialsError ?? false)) ||
    (storefront === SyncStorefront.GOG && (gogConnection?.credentialsError ?? false)) ||
    (storefront === SyncStorefront.HUMBLE && (humbleStatus?.credentialsError ?? false)) ||
    (storefront === SyncStorefront.AMAZON_GAMES &&
      (amazonGamesConnection?.credentialsError ?? false));

  const [connectionSectionOpen, setConnectionSectionOpen] = useState(false);
  const connectionOpenInitialized = useRef(false);

  useEffect(() => {
    if (!connectionOpenInitialized.current && config !== undefined) {
      connectionOpenInitialized.current = true;
      setConnectionSectionOpen(!config.isConfigured || credentialsError);
    }
  }, [config, credentialsError]);

  useEffect(() => {
    if (!connectionOpenInitialized.current) return;
    const shouldBeOpen = !config?.isConfigured || credentialsError;
    setConnectionSectionOpen(shouldBeOpen);
  }, [config?.isConfigured, credentialsError]);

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
    // Prevent Radix from auto-closing the dialog — the useEffect above
    // closes it after the mutation settles.
    event.preventDefault();
    try {
      await resetSync(storefront);
      toast.success(t('storefront.resetDone', { name: displayName }));
    } catch (err) {
      const message = errorText(err, t('storefront.resetFailed'));
      toast.error(message);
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
        <h3 className="mt-4 text-lg font-medium">{t('storefront.notFound.title')}</h3>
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
        {/* Header */}
        <div className="flex items-center gap-4">
          <Button variant="outline" asChild>
            <Link to="/sync">{t('storefront.backToSync')}</Link>
          </Button>
        </div>

        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>{t('overview.errorTitle')}</AlertTitle>
          <AlertDescription>{t('storefront.loadFailed', { name: displayName })}</AlertDescription>
        </Alert>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Navigation Header */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <nav className="flex items-center text-sm text-muted-foreground">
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

        <div className="ml-auto flex items-center gap-2">
          {config.isConfigured && (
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
                  <AlertDialogAction onClick={handleReset} disabled={isResetting}>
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
          <Button onClick={handleTriggerSync} disabled={isSyncing || !config.isConfigured}>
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
        </div>
      </div>

      {/* Platform Header */}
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
            <div className="min-w-0">
              <div className="flex flex-wrap items-baseline gap-x-2">
                <h1 className="text-2xl font-semibold leading-none tracking-tight">
                  {displayName}
                </h1>
                {(status?.externalGameCount ?? 0) > 0 && (
                  <span className="whitespace-nowrap text-base font-normal text-muted-foreground">
                    {t('serviceCard.gameCount', { count: status!.externalGameCount })}
                  </span>
                )}
              </div>
              <CardDescription className="flex items-center gap-2 mt-1">
                <Clock className="h-4 w-4" />
                {t('serviceCard.lastSynced', {
                  time: formatRelativeTime(config.lastSyncedAt, t('serviceCard.never')),
                })}
              </CardDescription>
            </div>
            <div className="ml-auto flex shrink-0 flex-col items-end gap-2">
              <ConnectionToggle
                credentialsError={credentialsError}
                isConfigured={config.isConfigured}
                open={connectionSectionOpen}
                onToggle={() => setConnectionSectionOpen((o) => !o)}
              />
              {config.isConfigured && (
                <Select
                  value={effectiveFrequency}
                  onValueChange={(value) => handleFrequencyChange(value as SyncFrequency)}
                  disabled={isUpdating}
                >
                  <SelectTrigger className="w-[140px]" aria-label={t('storefront.frequencyLabel')}>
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
          </div>
        </CardHeader>
      </Card>

      {/* Connection Cards - collapsible, open by default when not configured or credentials error */}
      <Collapsible open={connectionSectionOpen} onOpenChange={setConnectionSectionOpen}>
        <CollapsibleContent className="space-y-4">
          {/* Steam Connection Card - only show for Steam storefront */}
          {storefront === SyncStorefront.STEAM && (
            <SteamConnectionCard
              isConfigured={config.isConfigured}
              credentialsError={steamConnection?.credentialsError ?? false}
              steamUsername={steamConnection?.username}
              onConnectionChange={() => {
                // Invalidate queries to refresh data
                queryClient.invalidateQueries({ queryKey: syncKeys.config(storefront) });
                queryClient.invalidateQueries({ queryKey: syncKeys.steamConnection() });
              }}
            />
          )}

          {/* Epic Connection Card - only show for Epic storefront */}
          {storefront === SyncStorefront.EPIC_GAMES_STORE && (
            <EpicGamesStoreConnectionCard
              isConfigured={config.isConfigured}
              onConnectionChange={() => {
                queryClient.invalidateQueries({ queryKey: syncKeys.config(storefront) });
              }}
            />
          )}

          {/* GOG Connection Card - only show for GOG storefront */}
          {storefront === SyncStorefront.GOG && (
            <GOGConnectionCard
              isConfigured={!!config?.isConfigured}
              onConnectionChange={() => {
                queryClient.invalidateQueries({ queryKey: syncKeys.gogConnection() });
              }}
            />
          )}

          {/* PSN Connection Card - only show for PSN storefront */}
          {storefront === SyncStorefront.PLAYSTATION_STORE && (
            <PlaystationStoreConnectionCard
              isConfigured={config.isConfigured}
              credentialsError={playstationStoreStatus?.credentialsError ?? false}
              onlineId={playstationStoreStatus?.onlineId ?? undefined}
              onConnectionChange={() => {
                queryClient.invalidateQueries({ queryKey: syncKeys.config(storefront) });
                queryClient.invalidateQueries({ queryKey: syncKeys.playstationStoreStatus() });
              }}
            />
          )}

          {/* Humble Bundle Connection Card - only show for Humble storefront */}
          {storefront === SyncStorefront.HUMBLE && (
            <HumbleConnectionCard
              isConfigured={config.isConfigured}
              credentialsError={humbleStatus?.credentialsError ?? false}
              onConnectionChange={() => {
                queryClient.invalidateQueries({ queryKey: syncKeys.config(storefront) });
                queryClient.invalidateQueries({ queryKey: syncKeys.humbleStatus() });
              }}
            />
          )}

          {/* Amazon Games Connection Card - only show for Amazon Games storefront */}
          {storefront === SyncStorefront.AMAZON_GAMES && (
            <AmazonGamesConnectionCard
              isConfigured={config.isConfigured}
              onConnectionChange={() => {
                queryClient.invalidateQueries({ queryKey: syncKeys.config(storefront) });
              }}
            />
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
