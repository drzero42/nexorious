import { Card, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Loader2, RefreshCw } from 'lucide-react';
import { Link } from '@tanstack/react-router';
import { config as envConfig } from '@/lib/env';
import { useStorefront, useDateFormat } from '@/hooks';
import { useTranslation } from 'react-i18next';
import { ConnectionBadge, connectionState } from './connection';
import { isHandedOver } from '@/types';
import type { SyncConfig, SyncStatus } from '@/types';

interface SyncServiceCardProps {
  config: SyncConfig;
  status?: SyncStatus;
  pendingReviewCount?: number;
  onTriggerSync: () => Promise<void>;
  isSyncing?: boolean;
  externalGameCount?: number;
}

export function SyncServiceCard({
  config,
  status,
  pendingReviewCount,
  onTriggerSync,
  isSyncing = false,
  externalGameCount,
}: SyncServiceCardProps) {
  const { t } = useTranslation('sync');
  const { formatRelativeTime } = useDateFormat();
  const { data: storefront } = useStorefront(config.storefront);
  const displayName = storefront?.display_name ?? config.storefront;
  const isCurrentlySyncing = isSyncing || status?.isSyncing;
  const connection = connectionState(config);
  // No Connection to show, and its sync starts on its own page, from a hand-over.
  const handedOver = isHandedOver(config.storefront);

  return (
    <Card className="flex flex-col overflow-hidden">
      <CardHeader className="pb-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-3">
            <div className="flex h-12 w-12 items-center justify-center rounded-lg bg-muted">
              {storefront?.icon_url && (
                <img
                  src={`${envConfig.staticUrl}${storefront.icon_url}`}
                  alt={t('serviceCard.iconAlt', { name: displayName })}
                  width={28}
                  height={28}
                  className="h-7 w-7"
                  loading="lazy"
                />
              )}
            </div>
            <div>
              <CardTitle className="text-lg">
                <Link
                  to="/sync/$storefront"
                  params={{ storefront: config.storefront }}
                  className="hover:underline"
                >
                  {displayName}
                </Link>
              </CardTitle>
              <p className="text-sm text-muted-foreground">
                {t('serviceCard.lastSynced', {
                  time: formatRelativeTime(config.lastSyncedAt, t('serviceCard.never')),
                })}
              </p>
              {externalGameCount !== undefined && externalGameCount > 0 && (
                <p className="text-sm text-muted-foreground">
                  {t('serviceCard.gameCount', { count: externalGameCount })}
                </p>
              )}
            </div>
          </div>
          <div className="flex items-center gap-2">
            {pendingReviewCount !== undefined && pendingReviewCount > 0 && (
              <Link
                to="/sync/$storefront"
                params={{ storefront: config.storefront }}
                hash="needs-review"
              >
                <Badge variant="destructive">{pendingReviewCount}</Badge>
              </Link>
            )}
            {!handedOver && <ConnectionBadge status={connection.status} />}
          </div>
        </div>
      </CardHeader>

      <CardFooter className="mt-auto flex items-center justify-end border-t bg-muted/50 px-6 py-4">
        {handedOver && !isCurrentlySyncing ? (
          <Button asChild size="sm">
            <Link to="/sync/$storefront" params={{ storefront: config.storefront }}>
              <RefreshCw className="mr-2 h-4 w-4" />
              {t('serviceCard.handOver')}
            </Link>
          </Button>
        ) : (
          <Button
            onClick={onTriggerSync}
            disabled={isCurrentlySyncing || !connection.canSync}
            size="sm"
          >
            {isCurrentlySyncing ? (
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
      </CardFooter>
    </Card>
  );
}
