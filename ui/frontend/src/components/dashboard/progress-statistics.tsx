import { useStatusLabels } from '@/hooks/use-status-labels';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatHoursPlayed } from '@/lib/game-utils';
import { PlayStatus } from '@/types';
import { StatusProgress } from './status-progress';
import { statusIcons } from './status-progress-data';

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

// Order of play statuses in the progress journey
const statusOrder: PlayStatus[] = [
  PlayStatus.NOT_STARTED,
  PlayStatus.IN_PROGRESS,
  PlayStatus.COMPLETED,
  PlayStatus.MASTERED,
  PlayStatus.DOMINATED,
  PlayStatus.SHELVED,
  PlayStatus.DROPPED,
  PlayStatus.REPLAY,
];

// Background colors for journey icons
const statusBgColors: Record<PlayStatus, string> = {
  [PlayStatus.NOT_STARTED]: 'bg-gray-100 dark:bg-gray-800',
  [PlayStatus.IN_PROGRESS]: 'bg-blue-100 dark:bg-blue-950',
  [PlayStatus.COMPLETED]: 'bg-green-100 dark:bg-green-950',
  [PlayStatus.MASTERED]: 'bg-purple-100 dark:bg-purple-950',
  [PlayStatus.DOMINATED]: 'bg-yellow-100 dark:bg-yellow-950',
  [PlayStatus.SHELVED]: 'bg-orange-100 dark:bg-orange-950',
  [PlayStatus.DROPPED]: 'bg-red-100 dark:bg-red-950',
  [PlayStatus.REPLAY]: 'bg-cyan-100 dark:bg-cyan-950',
};

// Journey statuses (main progression). Each one's line is the `games`
// catalog's dashboard.journey.<status>.
const journeyStatuses = [
  PlayStatus.NOT_STARTED,
  PlayStatus.IN_PROGRESS,
  PlayStatus.COMPLETED,
  PlayStatus.MASTERED,
  PlayStatus.DOMINATED,
] as const;

export function ProgressStatistics({ stats, className }: ProgressStatisticsProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  const { totalGames, completionStats, completionRate, totalHoursPlayed } = stats;

  const { pileOfShame } = stats;

  // Calculate active games (in progress + replay)
  const activeGames =
    (completionStats[PlayStatus.IN_PROGRESS] || 0) + (completionStats[PlayStatus.REPLAY] || 0);

  // Calculate time metrics
  const averageHoursPerGame = totalGames > 0 ? totalHoursPlayed / totalGames : 0;

  // Calculate completed games with hours for average completion time
  const completedCount =
    (completionStats[PlayStatus.COMPLETED] || 0) +
    (completionStats[PlayStatus.MASTERED] || 0) +
    (completionStats[PlayStatus.DOMINATED] || 0);

  // Estimate average completion time (rough approximation)
  const averageCompletionTime =
    completedCount > 0 && totalHoursPlayed > 0 ? totalHoursPlayed / completedCount : 0;

  return (
    <div className={className}>
      {/* Overview Stats */}
      <div className="mb-6 grid grid-cols-2 gap-4 lg:grid-cols-5">
        <Card>
          <CardContent className="p-4">
            <div className="text-sm font-medium text-muted-foreground">
              {t('dashboard.totalGames')}
            </div>
            <div className="mt-1 text-2xl font-bold">{totalGames}</div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4">
            <div className="text-sm font-medium text-muted-foreground">
              {t('dashboard.completionRate')}
            </div>
            <div className="mt-1 text-2xl font-bold text-green-600 dark:text-green-400">
              {t('dashboard.percent', { value: completionRate.toFixed(1) })}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4">
            <div className="text-sm font-medium text-muted-foreground">
              {t('dashboard.totalHours')}
            </div>
            <div className="mt-1 text-2xl font-bold text-blue-600 dark:text-blue-400">
              {formatHoursPlayed(totalHoursPlayed)}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4">
            <div className="text-sm font-medium text-muted-foreground">
              {t('dashboard.activeGames')}
            </div>
            <div className="mt-1 text-2xl font-bold text-purple-600 dark:text-purple-400">
              {activeGames}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="p-4">
            <div className="text-sm font-medium text-muted-foreground">
              {t('dashboard.pileOfShame')}
            </div>
            <div className="mt-1 text-2xl font-bold text-amber-600 dark:text-amber-400">
              {pileOfShame}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Progress Breakdown */}
      <Card className="mb-6">
        <CardHeader>
          <CardTitle>{t('dashboard.progressBreakdown')}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {statusOrder.map((status) => (
            <StatusProgress
              key={status}
              status={status}
              count={completionStats[status] || 0}
              total={totalGames}
              showDescription
            />
          ))}
        </CardContent>
      </Card>

      {/* Completion Journey */}
      <Card className="mb-6">
        <CardHeader>
          <CardTitle>{t('dashboard.completionJourney')}</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="relative">
            <div className="absolute bottom-0 left-8 top-8 w-0.5 bg-border"></div>
            <div className="space-y-6">
              {journeyStatuses.map((status) => (
                <div key={status} className="flex items-center gap-4">
                  <div
                    className={`relative z-10 flex h-16 w-16 items-center justify-center rounded-full text-2xl ${statusBgColors[status]}`}
                    role="img"
                    aria-label={playStatusLabel(status)}
                  >
                    {statusIcons[status]}
                  </div>
                  <div className="flex-1">
                    <h4 className="font-medium">{playStatusLabel(status)}</h4>
                    <p className="text-sm text-muted-foreground">
                      {t(`dashboard.journey.${status}`, { count: completionStats[status] || 0 })}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Time Investment */}
      {totalHoursPlayed > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.timeInvestment')}</CardTitle>
          </CardHeader>
          <CardContent>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
              <div className="text-center">
                <div className="text-3xl font-bold text-blue-600 dark:text-blue-400">
                  {formatHoursPlayed(totalHoursPlayed)}
                </div>
                <div className="mt-1 text-sm text-muted-foreground">
                  {t('dashboard.totalHoursPlayed')}
                </div>
              </div>
              <div className="text-center">
                <div className="text-3xl font-bold text-green-600 dark:text-green-400">
                  {averageHoursPerGame.toFixed(1)}
                </div>
                <div className="mt-1 text-sm text-muted-foreground">
                  {t('dashboard.averageHoursPerGame')}
                </div>
              </div>
              <div className="text-center">
                <div className="text-3xl font-bold text-purple-600 dark:text-purple-400">
                  {averageCompletionTime.toFixed(1)}
                </div>
                <div className="mt-1 text-sm text-muted-foreground">
                  {t('dashboard.averageCompletionTime')}
                </div>
              </div>
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
