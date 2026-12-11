import { useState } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueries } from '@tanstack/react-query';
import {
  storefrontKeys,
  useSyncConfigs,
  useTriggerSync,
  useSyncStatusRefreshingOnEnd,
  usePendingReviewCount,
} from '@/hooks';
import { SyncServiceCard } from '@/components/sync';
import { Card, CardFooter, CardHeader } from '@/components/ui/card';
import { PageHeader } from '@/components/layout/page-header';
import * as platformsApi from '@/api/platforms';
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

// One placeholder tile per supported storefront, shaped like SyncServiceCard
// (logo, name, last-synced line, footer with the Sync now button), so the grid
// does not shift when the real tiles replace it.
function SyncPageSkeleton() {
  return (
    <div aria-busy="true" className="mb-6 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
      {SUPPORTED_SYNC_STOREFRONTS.map((storefront) => (
        <Card key={storefront} className="flex flex-col overflow-hidden">
          <CardHeader className="pb-4">
            <div className="flex items-center gap-3">
              <Skeleton className="h-12 w-12 rounded-lg" />
              <div className="flex-1">
                <Skeleton className="mb-2 h-5 w-32" />
                <Skeleton className="h-4 w-40" />
              </div>
            </div>
          </CardHeader>
          <CardFooter className="mt-auto flex items-center justify-end border-t bg-muted/50 px-6 py-4">
            <Skeleton className="h-8 w-28" />
          </CardFooter>
        </Card>
      ))}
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
  const { data: configs, isLoading: configsLoading, error } = useSyncConfigs();
  // Each tile shows its storefront's display name and logo from the same
  // per-storefront query it runs itself (useStorefront); the page waits for
  // those too, so no tile shows the bare slug before its name arrives.
  const storefrontsLoading = useQueries({
    queries: SUPPORTED_SYNC_STOREFRONTS.map((storefront) => ({
      queryKey: storefrontKeys.detail(storefront),
      queryFn: () => platformsApi.getStorefront(storefront),
      staleTime: Infinity,
    })),
    combine: (results) => results.some((r) => r.isPending),
  });
  const isLoading = configsLoading || storefrontsLoading;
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
      <PageHeader
        className="mb-6"
        back={
          <nav className="ml-1 flex items-center text-sm text-muted-foreground">
            <Link to="/dashboard" className="hover:text-foreground">
              {t('nav.dashboard', { ns: 'shell' })}
            </Link>
            <span className="mx-2">/</span>
            <span className="text-foreground">{t('overview.heading')}</span>
          </nav>
        }
        title={t('overview.heading')}
        description={t('overview.description')}
      />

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
