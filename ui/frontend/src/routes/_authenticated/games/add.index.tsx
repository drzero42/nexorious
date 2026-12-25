import { useState } from 'react';
import { createFileRoute, Link, useNavigate, useSearch } from '@tanstack/react-router';
import { ArrowLeft } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { Button } from '@/components/ui/button';
import { PageHeader } from '@/components/layout/page-header';
import { IGDBSearch } from '@/components/games/igdb-search';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { useHealthStatus } from '@/hooks/use-health-status';
import { setGameReturn } from '@/lib/game-return';
import { loadAddGameShow, saveAddGameShow } from '@/lib/add-game-prefs';
import type { IGDBGameCandidate } from '@/types';

export const SELECTED_GAME_STORAGE_KEY = 'nexorious_selected_game';

/** The page's search: a query to fill in. The router reads a numeric title as a number. */
function parseAddGameSearch(search: Record<string, unknown>): { q?: string } {
  return search.q === undefined ? {} : { q: String(search.q) };
}

export const Route = createFileRoute('/_authenticated/games/add/')({
  head: () => ({ meta: [{ title: i18n.t('add.pageTitle', { ns: 'games' }) }] }),
  // The Command menu opens the page with its query filled in (?q=).
  validateSearch: parseAddGameSearch,
  component: AddGamePage,
});

export function AddGamePage() {
  const { t } = useTranslation('games');
  const navigate = useNavigate();
  const { data: health } = useHealthStatus();
  const igdbUnavailable = health?.igdb_status !== undefined && health.igdb_status !== 'ok';
  const { q } = useSearch({ strict: false }) as { q?: string };
  const [initialShow] = useState(loadAddGameShow);

  const handleGameSelect = (game: IGDBGameCandidate) => {
    // Already in the library or wishlist: jump straight to the detail page
    // instead of walking the user through the add flow only to reject it as a
    // duplicate (#856). For wishlisted entries the detail page hosts the
    // wishlist UI; for library entries it lets the user navigate to edit.
    if (game.user_game_id) {
      // Reset the back-referrer so a stale prior referrer doesn't leak into
      // the existing game's detail page.
      setGameReturn({ to: '/games', label: 'games' });
      navigate({ to: '/games/$id', params: { id: game.user_game_id } });
      return;
    }
    sessionStorage.setItem(SELECTED_GAME_STORAGE_KEY, JSON.stringify(game));
    navigate({ to: '/games/add/confirm', search: { igdb_id: String(game.igdb_id) } });
  };

  const search = (
    <IGDBSearch
      // Another query from the Command menu starts the search over.
      key={q}
      initialQuery={q}
      onSelect={handleGameSelect}
      autoFocus
      pageSearch
      placeholder={t('add.searchPlaceholder')}
      disabled={igdbUnavailable}
      showLibraryStatus
      initialShow={initialShow}
      onShowChange={saveAddGameShow}
    />
  );

  return (
    <div className="space-y-6">
      <PageHeader
        back={
          <Button variant="ghost" size="sm" asChild>
            <Link to="/games">
              <ArrowLeft className="h-4 w-4" />
              {t('add.backToLibrary')}
            </Link>
          </Button>
        }
        title={t('add.title')}
        description={t('add.subtitle')}
      />

      <div className="max-w-2xl">
        {igdbUnavailable ? (
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <div>{search}</div>
              </TooltipTrigger>
              <TooltipContent>{t('add.igdbNotConfigured')}</TooltipContent>
            </Tooltip>
          </TooltipProvider>
        ) : (
          search
        )}
      </div>
    </div>
  );
}
