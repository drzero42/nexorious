import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { Suspense } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useUserGames } from '@/hooks';
import { GameGrid } from '@/components/games';
import { Button } from '@/components/ui/button';
import { setGameReturn } from '@/lib/game-return';
import type { UserGame } from '@/types';

export const Route = createFileRoute('/_authenticated/wishlist')({
  head: () => ({ meta: [{ title: i18n.t('wishlist.pageTitle', { ns: 'games' }) }] }),
  component: WishlistPage,
});

function WishlistPageContent() {
  const { t } = useTranslation('games');
  const navigate = useNavigate();
  const { data, isLoading } = useUserGames({ wishlist: true });
  const games = data?.items ?? [];

  const handleClickGame = (game: UserGame) => {
    setGameReturn({ to: '/wishlist', label: t('returnLabel.wishlist') });
    navigate({ to: '/games/$id', params: { id: game.id } });
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-4">
          <h1 className="text-2xl font-bold">{t('wishlist.title')}</h1>
          {data && (
            <span className="text-muted-foreground">
              {t('wishlist.count', { count: data.total })}
            </span>
          )}
        </div>
        <Button asChild>
          <Link to="/games/add">{t('wishlist.addGame')}</Link>
        </Button>
      </div>

      {!isLoading && games.length === 0 ? (
        <div className="text-center py-12 text-muted-foreground">
          <p className="mb-2">{t('wishlist.empty')}</p>
          <p className="text-sm">
            <Trans
              t={t}
              i18nKey="wishlist.emptyHint"
              components={{
                link: <Link to="/games/add" className="underline underline-offset-4" />,
              }}
            />
          </p>
        </div>
      ) : (
        <GameGrid
          games={games}
          isLoading={isLoading}
          onClickGame={handleClickGame}
          hideWishlistBadge
        />
      )}
    </div>
  );
}

function WishlistPageLoading() {
  const { t } = useTranslation('games');
  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">{t('wishlist.title')}</h1>
        <Button asChild>
          <Link to="/games/add">{t('wishlist.addGame')}</Link>
        </Button>
      </div>
      <div className="text-muted-foreground">{t('loading', { ns: 'common' })}</div>
    </div>
  );
}

function WishlistPage() {
  return (
    <Suspense fallback={<WishlistPageLoading />}>
      <WishlistPageContent />
    </Suspense>
  );
}
