import { useStatusLabels } from '@/hooks/use-status-labels';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { StatusLabel } from '@/components/games/status-label';
import { formatHoursPlayed } from '@/lib/game-utils';
import { statusColor } from '@/lib/play-status';
import { cn } from '@/lib/utils';
import { PlayStatus } from '@/types';

interface CollectionStats {
  totalGames: number;
  completionStats: Record<PlayStatus, number>;
  ownershipStats: Record<string, number>;
  platformStats: Record<string, number>;
  genreStats: Record<string, number>;
  pileOfShame: number;
  completionRate: number;
  averageRating: number | null;
  totalHoursPlayed: number;
}

interface ProgressStatisticsProps {
  stats: CollectionStats;
  className?: string;
}

// Order of play statuses in the bar and its legend
const statusOrder: PlayStatus[] = [
  PlayStatus.NOT_STARTED,
  PlayStatus.IN_PROGRESS,
  PlayStatus.COMPLETED,
  PlayStatus.MASTERED,
  PlayStatus.DOMINATED,
  PlayStatus.SHELVED,
  PlayStatus.DROPPED,
  PlayStatus.NOT_INTERESTED,
  PlayStatus.REPLAY,
];

/** The dashboard's figures panel and its status breakdown (one stacked bar and a legend). */
export function ProgressStatistics({ stats, className }: ProgressStatisticsProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  const { totalGames, completionStats, completionRate, totalHoursPlayed, pileOfShame } = stats;

  // Calculate active games (in progress + replay)
  const activeGames =
    (completionStats[PlayStatus.IN_PROGRESS] || 0) + (completionStats[PlayStatus.REPLAY] || 0);

  const figures: Array<{ label: string; value: string | number }> = [
    { label: t('dashboard.totalGames'), value: totalGames },
    {
      label: t('dashboard.completionRate'),
      value: t('dashboard.percent', { value: completionRate.toFixed(1) }),
    },
    { label: t('dashboard.totalHours'), value: formatHoursPlayed(totalHoursPlayed) },
    { label: t('dashboard.activeGames'), value: activeGames },
    { label: t('dashboard.pileOfShame'), value: pileOfShame },
  ];

  const counts = statusOrder.map((status) => ({
    status,
    count: completionStats[status] || 0,
  }));
  const segments = counts.filter(({ count }) => count > 0);
  const barLabel = t('dashboard.statusBarLabel', {
    list: counts
      .map(({ status, count }) =>
        t('dashboard.statusBarItem', { status: playStatusLabel(status), count }),
      )
      .join(', '),
  });

  return (
    <div className={cn('space-y-6', className)}>
      {/* Figures: numbers in the foreground colour, never coloured */}
      <Card>
        <CardContent className="p-6">
          <dl className="grid grid-cols-2 gap-x-6 gap-y-5 sm:grid-cols-3 lg:grid-cols-5">
            {figures.map(({ label, value }) => (
              <div key={label} className="flex min-w-0 flex-col-reverse gap-1">
                <dt className="text-caption text-muted-foreground">{label}</dt>
                <dd className="truncate text-display text-foreground tabular-nums">{value}</dd>
              </div>
            ))}
          </dl>
        </CardContent>
      </Card>

      {/* Status breakdown */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-lg">{t('dashboard.progressBreakdown')}</h2>
        </CardHeader>
        <CardContent className="space-y-5">
          <div
            role="img"
            aria-label={barLabel}
            className={cn(
              'flex h-3 w-full gap-px overflow-hidden rounded-sm',
              segments.length === 0 ? 'bg-muted' : 'bg-card',
            )}
          >
            {segments.map(({ status, count }) => (
              <span
                key={status}
                className="h-full min-w-[3px]"
                style={{ flexGrow: count, flexBasis: 0, backgroundColor: statusColor(status) }}
              />
            ))}
          </div>

          <ul className="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2 lg:grid-cols-4">
            {counts.map(({ status, count }) => (
              <li key={status} className="flex min-w-0 flex-col">
                <StatusLabel status={status} />
                <span className="text-body-sm text-muted-foreground tabular-nums">
                  {t('dashboard.statusShare', {
                    count,
                    percent: (totalGames > 0 ? (count / totalGames) * 100 : 0).toFixed(1),
                  })}
                </span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </div>
  );
}
