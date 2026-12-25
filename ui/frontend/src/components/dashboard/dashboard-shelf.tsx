import { useId } from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useSettings } from '@/hooks/use-settings';
import { useUserGames } from '@/hooks/use-games';
import { shelfLibrarySearch, shelfQuery } from '@/lib/dashboard-shelves';
import type { DashboardShelfId } from '@/types/settings';
import { GameShelf } from './game-shelf';

interface DashboardShelfProps {
  shelf: DashboardShelfId;
}

/**
 * A shelf the user can hide. Until the settings say it is not hidden, nothing
 * is shown or fetched.
 */
export function DashboardShelf({ shelf }: DashboardShelfProps) {
  const { data: settings } = useSettings();
  if (!settings || settings.hiddenDashboardSections.includes(shelf)) return null;
  return <VisibleShelf shelf={shelf} />;
}

function VisibleShelf({ shelf }: DashboardShelfProps) {
  const { t } = useTranslation('games');
  const { data } = useUserGames(shelfQuery(shelf));
  const id = useId();

  if (!data || data.items.length === 0) return null;

  return (
    <GameShelf
      header={
        <div className="flex items-baseline justify-between gap-4">
          <h2 id={`${id}-title`} className="text-heading-lg">
            {t(`dashboard.shelf.${shelf}`)}
          </h2>
          {/* Named with the shelf's title too, so the links differ when read out. */}
          <Link
            id={`${id}-all`}
            aria-labelledby={`${id}-all ${id}-title`}
            to="/games"
            search={shelfLibrarySearch(shelf) as Record<string, string>}
            className="shrink-0 py-1 text-body-sm text-primary tabular-nums hover:underline"
          >
            {t('dashboard.showAll', { total: data.total })}
          </Link>
        </div>
      }
      games={data.items}
    />
  );
}
