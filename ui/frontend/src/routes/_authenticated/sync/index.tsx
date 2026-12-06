import { useState } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import {
  useSyncConfigs,
  useTriggerSync,
  useSyncStatusRefreshingOnEnd,
  usePendingReviewCount,
} from '@/hooks';
import { SyncServiceCard } from '@/components/sync';
import { Card, CardHeader } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { AlertCircle, Info } from 'lucide-react';
import { toast } from 'sonner';
import { SUPPORTED_SYNC_STOREFRONTS, SyncStorefront, SyncFrequency } from '@/types';
import { errorText } from '@/api/error-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import type { SyncConfig } from '@/types';

export const Route = createFileRoute('/_authenticated/sync/')({
  head: () => ({ meta: [{ title: i18n.t('overview.pageTitle', { ns: 'sync' }) }] }),
  component: SyncPage,
});

function SyncPageSkeleton() {
  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <Skeleton className="h-12 w-12 rounded-lg" />
              <div className="flex-1">
                <Skeleton className="mb-2 h-5 w-24" />
                <Skeleton className="h-4 w-32" />
              </div>
            </div>
          </CardHeader>
        </Card>
      </div>
    </div>
  );
}

function SyncServiceCardWithStatus({
  config,
  onTriggerSync,
}: {
  config: SyncConfig;
  onTriggerSync: (storefront: SyncStorefront) => Promise<void>;
}) {
  // Refetches the configs when this tile's sync ends, so a sign-in the sync
  // just flagged (or healed) shows on the tile without a reload.
  const { data: status } = useSyncStatusRefreshingOnEnd(config.storefront);
  const { data: reviewData } = usePendingReviewCount();
  // This tile's own start request, so its button says it is starting while
  // the request is in flight; the server's status takes over once it answers.
  const [isStarting, setIsStarting] = useState(false);

  const pendingReviewCount = reviewData?.countsBySource?.[config.storefront] ?? 0;

  const handleTriggerSync = async () => {
    setIsStarting(true);
    try {
      await onTriggerSync(config.storefront);
    } catch {
      // The page has already shown the error; the button just becomes usable again.
    } finally {
      setIsStarting(false);
    }
  };

  return (
    <SyncServiceCard
      config={config}
      status={status}
      pendingReviewCount={pendingReviewCount}
      credentialsError={config.credentialsError}
      onTriggerSync={handleTriggerSync}
      isSyncing={isStarting}
      externalGameCount={status?.externalGameCount}
    />
  );
}

export function SyncPage() {
  const { data: configs, isLoading, error } = useSyncConfigs();
  const { mutateAsync: triggerSync } = useTriggerSync();
  const { t } = useTranslation('sync');

  // Create map of existing configs by storefront
  const configsByStorefront = new Map<SyncStorefront, SyncConfig>();
  configs?.configs.forEach((config) => {
    configsByStorefront.set(config.storefront, config);
  });

  // Create configs for all supported storefronts (will show "not configured" for missing ones)
  const allStorefrontConfigs = SUPPORTED_SYNC_STOREFRONTS.map((storefront) => {
    return (
      configsByStorefront.get(storefront) || {
        id: `placeholder-${storefront}`,
        userId: '',
        storefront,
        frequency: SyncFrequency.MANUAL,
        lastSyncedAt: null,
        createdAt: '',
        updatedAt: '',
        connected: false,
        credentialsError: false,
        disabled: false,
      }
    );
  });

  const handleTriggerSync = async (storefront: SyncStorefront) => {
    try {
      await triggerSync(storefront);
      toast.success(t('overview.syncStarted', { storefront }));
    } catch (err) {
      const message = errorText(err, t('overview.syncFailed'));
      toast.error(message);
      throw err;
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
          <span className="text-foreground">{t('overview.heading')}</span>
        </nav>
        <h1 className="text-2xl font-bold">{t('overview.heading')}</h1>
        <p className="text-muted-foreground">{t('overview.description')}</p>
      </div>

      {isLoading && <SyncPageSkeleton />}

      {error && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>{t('overview.errorTitle')}</AlertTitle>
          <AlertDescription>{t('overview.loadFailed')}</AlertDescription>
        </Alert>
      )}

      {!isLoading && !error && (
        <>
          {/* All Storefront Services Grid */}
          <div className="mb-6 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {/* Keyed by storefront: the server mints a new id on every response
                for a storefront with no row, which would remount the tile. */}
            {allStorefrontConfigs.map((config: SyncConfig) => (
              <SyncServiceCardWithStatus
                key={config.storefront}
                config={config}
                onTriggerSync={handleTriggerSync}
              />
            ))}
          </div>

          {/* Info Alert */}
          <Alert className="mb-6">
            <Info className="h-4 w-4" />
            <AlertTitle>{t('overview.about.title')}</AlertTitle>
            <AlertDescription>
              <p className="mb-2">{t('overview.about.connect')}</p>
              <p>{t('overview.about.frequency')}</p>
            </AlertDescription>
          </Alert>
        </>
      )}
    </div>
  );
}
