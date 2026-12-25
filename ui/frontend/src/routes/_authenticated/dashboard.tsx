import { Fragment, type ReactNode } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useCollectionStats, useSettings } from '@/hooks';
import {
  CurrentlyPlayingSection,
  CustomizeDashboard,
  DashboardFigures,
  DashboardShelf,
  StatusBreakdown,
} from '@/components/dashboard';
import { dashboardSections } from '@/lib/dashboard-sections';
import type { DashboardSectionId } from '@/types/settings';
import { Gamepad2 } from 'lucide-react';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { PageHeader } from '@/components/layout/page-header';
import { Skeleton } from '@/components/ui/skeleton';
import { Button } from '@/components/ui/button';
import { PlayStatus } from '@/types';
import { parseChangelogSearch } from '@/components/navigation/whats-new-link';

export const Route = createFileRoute('/_authenticated/dashboard')({
  head: () => ({ meta: [{ title: i18n.t('dashboard.pageTitle', { ns: 'games' }) }] }),
  // The changelog link opens the in-app changelog (WhatsNew) over the dashboard.
  validateSearch: parseChangelogSearch,
  component: DashboardPage,
});

function DashboardSkeleton() {
  return (
    <div className="space-y-6">
      {/* Figures panel */}
      <Card>
        <CardContent className="grid grid-cols-2 gap-x-6 gap-y-5 p-6 sm:grid-cols-3 lg:grid-cols-5">
          {Array.from({ length: 5 }).map((_, i) => (
            <div key={i} className="space-y-2">
              <Skeleton className="h-10 w-20" />
              <Skeleton className="h-3 w-24" />
            </div>
          ))}
        </CardContent>
      </Card>
      {/* Status breakdown */}
      <Card>
        <CardHeader>
          <Skeleton className="h-6 w-40" />
        </CardHeader>
        <CardContent className="space-y-5">
          <Skeleton className="h-3 w-full rounded-sm" />
          <div className="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 8 }).map((_, i) => (
              <div key={i} className="space-y-1">
                <Skeleton className="h-4 w-28" />
                <Skeleton className="h-3 w-20" />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

function EmptyState() {
  const { t } = useTranslation('games');
  return (
    <Card>
      <CardContent className="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center">
        <Gamepad2 className="h-8 w-8 text-muted-foreground" aria-hidden="true" />
        <h2 className="text-heading-md">{t('dashboard.emptyTitle')}</h2>
        <p className="max-w-md text-body-sm text-muted-foreground">{t('dashboard.emptyBody')}</p>
        <Button asChild className="mt-1">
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
        <h2 className="text-heading-lg">{t('dashboard.topGenres')}</h2>
      </CardHeader>
      <CardContent className="space-y-3">
        {sortedGenres.map(([genre, count]) => (
          <div key={genre} className="flex items-center justify-between gap-4">
            <span className="min-w-0 truncate text-sm font-medium">{genre}</span>
            <div className="flex shrink-0 items-center gap-2">
              <span className="text-sm text-muted-foreground tabular-nums">{count}</span>
              <div className="h-2 w-20 overflow-hidden rounded-sm bg-muted">
                <div
                  className="h-full bg-primary transition-all"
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
  const completedGames =
    (stats.completionStats[PlayStatus.COMPLETED] || 0) +
    (stats.completionStats[PlayStatus.MASTERED] || 0) +
    (stats.completionStats[PlayStatus.DOMINATED] || 0);

  // Rough estimate: all hours played spread over the finished games
  const averageCompletionTime =
    completedGames > 0 && stats.totalHoursPlayed > 0 ? stats.totalHoursPlayed / completedGames : 0;

  const rows: Array<{ label: string; value: string | number }> = [
    {
      label: t('dashboard.averageRating'),
      value:
        stats.averageRating != null && stats.averageRating > 0
          ? t('dashboard.ratingOutOfFive', { rating: stats.averageRating.toFixed(1) })
          : t('dashboard.notAvailable'),
    },
    {
      label: t('dashboard.averageHoursPerGame'),
      value: t('dashboard.averageHoursValue', {
        hours: stats.totalGames > 0 ? (stats.totalHoursPlayed / stats.totalGames).toFixed(1) : 0,
      }),
    },
    {
      label: t('dashboard.averageCompletionTime'),
      value: t('dashboard.averageHoursValue', { hours: averageCompletionTime.toFixed(1) }),
    },
    { label: t('dashboard.gamesFinished'), value: completedGames },
  ];

  return (
    <Card>
      <CardHeader>
        <h2 className="text-heading-lg">{t('dashboard.personalStats')}</h2>
      </CardHeader>
      <CardContent>
        <dl className="space-y-3">
          {rows.map(({ label, value }) => (
            <div key={label} className="flex items-center justify-between gap-4">
              <dt className="text-sm font-medium">{label}</dt>
              <dd className="text-sm text-muted-foreground tabular-nums">{value}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  );
}

type Stats = NonNullable<ReturnType<typeof useCollectionStats>['data']>;

const SECTIONS: Record<DashboardSectionId, (stats: Stats) => ReactNode> = {
  currently_playing: () => <CurrentlyPlayingSection />,
  figures: (stats) => <DashboardFigures stats={stats} />,
  status_breakdown: (stats) => <StatusBreakdown stats={stats} />,
  almost_there: () => <DashboardShelf shelf="almost_there" />,
  achievements_complete: () => <DashboardShelf shelf="achievements_complete" />,
  loved: () => <DashboardShelf shelf="loved" />,
  top_genres: (stats) => <TopGenres genreStats={stats.genreStats} />,
  personal_stats: (stats) => <PersonalStats stats={stats} />,
};

// The panels narrow enough to share a row.
const HALF_WIDTH: DashboardSectionId[] = ['top_genres', 'personal_stats'];

/** The sections as rows: two half-width ones next to each other share one. */
function sectionRows(sections: DashboardSectionId[]): DashboardSectionId[][] {
  const rows: DashboardSectionId[][] = [];
  for (const section of sections) {
    const last = rows.at(-1);
    if (HALF_WIDTH.includes(section) && last?.length === 1 && HALF_WIDTH.includes(last[0])) {
      last.push(section);
    } else {
      rows.push([section]);
    }
  }
  return rows;
}

function Sections({ sections, stats }: { sections: DashboardSectionId[]; stats: Stats }) {
  const { t } = useTranslation('games');
  if (sections.length === 0) {
    return (
      <Card>
        <CardContent className="space-y-1 py-8 text-center">
          <p>{t('dashboard.allHidden')}</p>
          <p className="text-body-sm text-muted-foreground">{t('dashboard.allHiddenHint')}</p>
        </CardContent>
      </Card>
    );
  }
  // Without genres there is no panel to share a row with.
  const hasGenres = Object.keys(stats.genreStats).length > 0;
  const rows = sectionRows(sections.filter((s) => s !== 'top_genres' || hasGenres));
  return (
    <div className="space-y-8">
      {rows.map((row) =>
        row.length === 1 ? (
          <Fragment key={row[0]}>{SECTIONS[row[0]](stats)}</Fragment>
        ) : (
          <div key={row.join()} className="grid gap-x-6 gap-y-8 lg:grid-cols-2">
            {row.map((section) => (
              <Fragment key={section}>{SECTIONS[section](stats)}</Fragment>
            ))}
          </div>
        ),
      )}
    </div>
  );
}

function DashboardPage() {
  const { t } = useTranslation('games');
  const { data: stats, isLoading, error } = useCollectionStats();
  const { data: settings, isLoading: settingsLoading } = useSettings();
  // No section shows until it is known which ones are hidden. If the settings
  // cannot be loaded, the default is better than no dashboard.
  const saved = settings?.dashboardSections ?? [];
  const visible = dashboardSections(saved)
    .filter((s) => !s.hidden)
    .map((s) => s.section);
  const hasGames = stats !== undefined && stats.totalGames > 0;

  return (
    <div>
      <PageHeader
        title={t('dashboard.title')}
        description={t('dashboard.subtitle')}
        actions={hasGames && settings && <CustomizeDashboard saved={saved} />}
      />

      {(isLoading || (hasGames && settingsLoading)) && <DashboardSkeleton />}

      {error && (
        <Card>
          <CardContent className="py-8 text-center text-destructive">
            {t('dashboard.loadFailed')}
          </CardContent>
        </Card>
      )}

      {stats && stats.totalGames === 0 && <EmptyState />}

      {hasGames && !settingsLoading && <Sections sections={visible} stats={stats} />}
    </div>
  );
}
