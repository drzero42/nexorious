import { createFileRoute, Link } from '@tanstack/react-router';
import { Suspense } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useUserGames } from '@/hooks';
import { GameGrid } from '@/components/games';
import { Plus } from 'lucide-react';
import { PageHeader, PageHeaderLinkAction } from '@/components/layout/page-header';

export const Route = createFileRoute('/_authenticated/wishlist')({
  head: () => ({ meta: [{ title: i18n.t('wishlist.pageTitle', { ns: 'games' }) }] }),
  component: WishlistPage,
});

function WishlistAddAction() {
  const { t } = useTranslation('games');
  return (
    <PageHeaderLinkAction
      to="/games/add"
      icon={<Plus className="h-4 w-4" />}
      label={t('wishlist.addGame')}
    />
  );
}

function WishlistPageContent() {
  const { t } = useTranslation('games');
  const { data, isLoading } = useUserGames({ wishlist: true });
  const games = data?.items ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        className="mb-0"
        title={t('wishlist.title')}
        count={data ? t('wishlist.count', { count: data.total }) : undefined}
        actions={<WishlistAddAction />}
      />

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
          gameReturn={{ to: '/wishlist', label: 'wishlist' }}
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
      <PageHeader className="mb-0" title={t('wishlist.title')} actions={<WishlistAddAction />} />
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
