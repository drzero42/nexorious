import { createFileRoute, Link, useNavigate, useSearch } from '@tanstack/react-router';
import { Suspense, useCallback } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useUserGames } from '@/hooks';
import { GameGrid, GamesPagination } from '@/components/games';
import { WishlistPriceTools } from '@/components/price-tracking/wishlist-price-tools';
import { usePriceTracking } from '@/hooks/use-price-tracking';
import { parsePage, parsePerPage, useGamesListPageParams } from '@/lib/page-params';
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
  const { data: tracking } = usePriceTracking();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as Record<string, string>;
  const currentPage = parsePage(search['page']);
  const currentPerPage = parsePerPage(search['perPage']);

  // Left out while an admin has price tracking switched off.
  const onTarget = search['onTarget'] === 'true' && tracking?.enabled !== false;

  const { data, isLoading } = useUserGames({
    wishlist: true,
    onTarget,
    page: currentPage,
    perPage: currentPerPage,
  });
  const games = data?.items ?? [];

  const updateParams = useCallback(
    (updates: Record<string, string | undefined>) => {
      const params: Record<string, string> = { ...search };
      for (const [key, value] of Object.entries(updates)) {
        if (value === undefined) delete params[key];
        else params[key] = value;
      }
      navigate({ to: '/wishlist', search: params, replace: true });
    },
    [navigate, search],
  );

  // Removing the last game on the last page leaves the URL past the end: the
  // wishlist then shows loading, not its empty message, while it heads back.
  const { pastLastPage, onPageChange, onPerPageChange } = useGamesListPageParams({
    page: currentPage,
    pages: data?.pages,
    writeParams: updateParams,
  });

  const renderPagination = ({ showPerPageSelector }: { showPerPageSelector: boolean }) =>
    data && (
      <GamesPagination
        page={currentPage}
        perPage={currentPerPage}
        totalPages={data.pages}
        totalCount={data.total}
        onPageChange={onPageChange}
        onPerPageChange={onPerPageChange}
        showPerPageSelector={showPerPageSelector}
      />
    );

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('wishlist.title')}
        count={data ? t('wishlist.count', { count: data.total }) : undefined}
        actions={<WishlistAddAction />}
      />

      {tracking?.enabled && (
        <WishlistPriceTools
          tracking={tracking}
          onTarget={onTarget}
          onTargetChange={(on) =>
            updateParams({ onTarget: on ? 'true' : undefined, page: undefined })
          }
        />
      )}

      {!isLoading && !pastLastPage && games.length === 0 && onTarget ? (
        <p className="py-12 text-center text-muted-foreground">{t('wishlist.noneOnTarget')}</p>
      ) : !isLoading && !pastLastPage && games.length === 0 ? (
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
        <>
          {renderPagination({ showPerPageSelector: true })}
          <GameGrid
            games={games}
            isLoading={isLoading || pastLastPage}
            gameReturn={{ to: '/wishlist', search, label: 'wishlist' }}
            hideWishlistBadge
          />
          {renderPagination({ showPerPageSelector: false })}
        </>
      )}
    </div>
  );
}

function WishlistPageLoading() {
  const { t } = useTranslation('games');
  return (
    <div className="space-y-6">
      <PageHeader title={t('wishlist.title')} actions={<WishlistAddAction />} />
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
