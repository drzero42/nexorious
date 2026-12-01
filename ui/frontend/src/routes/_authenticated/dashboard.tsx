import { createFileRoute } from '@tanstack/react-router';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useCollectionStats } from '@/hooks';
import { ProgressStatistics, CurrentlyPlayingSection } from '@/components/dashboard';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { Button } from '@/components/ui/button';
import { PlayStatus } from '@/types';

export const Route = createFileRoute('/_authenticated/dashboard')({
  head: () => ({ meta: [{ title: i18n.t('dashboard.pageTitle', { ns: 'games' }) }] }),
  component: DashboardPage,
});

function DashboardSkeleton() {
  return (
    <div className="space-y-6">
      {/* Overview Stats Skeleton */}
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
        {Array.from({ length: 5 }).map((_, i) => (
          <Card key={i}>
            <CardContent className="p-4">
              <Skeleton className="mb-2 h-4 w-24" />
              <Skeleton className="h-8 w-16" />
            </CardContent>
          </Card>
        ))}
      </div>
      {/* Progress Breakdown Skeleton */}
      <Card>
        <CardHeader>
          <Skeleton className="h-6 w-40" />
        </CardHeader>
        <CardContent className="space-y-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="space-y-2">
              <div className="flex justify-between">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-4 w-12" />
              </div>
              <Skeleton className="h-2 w-full" />
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}

function EmptyState() {
  const { t } = useTranslation('games');
  return (
    <Card>
      <CardContent className="flex flex-col items-center justify-center py-12">
        <div className="mb-4 text-6xl">🎮</div>
        <h3 className="mb-2 text-lg font-semibold">{t('dashboard.emptyTitle')}</h3>
        <p className="mb-4 text-center text-muted-foreground">{t('dashboard.emptyBody')}</p>
        <Button asChild>
          <Link to="/games/add">{t('dashboard.addFirstGame')}</Link>
        </Button>
      </CardContent>
    </Card>
  );
}

function TopGenres({ genreStats }: { genreStats: Record<string, number> }) {
  const { t } = useTranslation('games');
  const sortedGenres = Object.entries(genreStats)
    .sort(([, a], [, b]) => b - a)
    .slice(0, 5);

  if (sortedGenres.length === 0) {
    return null;
  }

  const maxCount = sortedGenres[0]?.[1] || 1;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('dashboard.topGenres')}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {sortedGenres.map(([genre, count]) => (
          <div key={genre} className="flex items-center justify-between">
            <span className="text-sm font-medium">{genre}</span>
            <div className="flex items-center gap-2">
              <span className="text-sm text-muted-foreground">{count}</span>
              <div className="h-2 w-20 overflow-hidden rounded-full bg-secondary">
                <div
                  className="h-full bg-indigo-500 transition-all"
                  style={{ width: `${(count / maxCount) * 100}%` }}
                />
              </div>
            </div>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

function PersonalStats({
  stats,
}: {
  stats: {
    averageRating: number | null;
    totalGames: number;
    totalHoursPlayed: number;
    completionStats: Record<PlayStatus, number>;
  };
}) {
  const { t } = useTranslation('games');
  // Find the most played game stats
  const completedGames =
    (stats.completionStats[PlayStatus.COMPLETED] || 0) +
    (stats.completionStats[PlayStatus.MASTERED] || 0) +
    (stats.completionStats[PlayStatus.DOMINATED] || 0);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('dashboard.personalStats')}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex items-center justify-between">
          <span className="text-sm font-medium">{t('dashboard.averageRating')}</span>
          <span className="text-sm text-muted-foreground">
            {stats.averageRating != null && stats.averageRating > 0
              ? t('dashboard.ratingOutOfFive', { rating: stats.averageRating.toFixed(1) })
              : t('dashboard.notAvailable')}
          </span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm font-medium">{t('dashboard.averageHoursPerGame')}</span>
          <span className="text-sm text-muted-foreground">
            {t('dashboard.averageHoursValue', {
              hours:
                stats.totalGames > 0 ? (stats.totalHoursPlayed / stats.totalGames).toFixed(1) : 0,
            })}
          </span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm font-medium">{t('dashboard.gamesFinished')}</span>
          <span className="text-sm text-muted-foreground">{completedGames}</span>
        </div>
      </CardContent>
    </Card>
  );
}

function DashboardPage() {
  const { t } = useTranslation('games');
  const { data: stats, isLoading, error } = useCollectionStats();

  return (
    <div>
      {/* Header */}
      <div className="mb-6">
        <h1 className="text-2xl font-bold">{t('dashboard.title')}</h1>
        <p className="text-muted-foreground">{t('dashboard.subtitle')}</p>
      </div>

      {isLoading && <DashboardSkeleton />}

      {error && (
        <Card>
          <CardContent className="py-8 text-center text-destructive">
            {t('dashboard.loadFailed')}
          </CardContent>
        </Card>
      )}

      {stats && stats.totalGames === 0 && <EmptyState />}

      {stats && stats.totalGames > 0 && (
        <>
          <CurrentlyPlayingSection />

          <ProgressStatistics stats={stats} className="mb-6" />
          <TopGenres genreStats={stats.genreStats} />
          <div className="mt-6">
            <PersonalStats stats={stats} />
          </div>
        </>
      )}
    </div>
  );
}
