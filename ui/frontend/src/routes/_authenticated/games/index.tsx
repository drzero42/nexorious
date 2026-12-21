import { createFileRoute, useNavigate, useSearch } from '@tanstack/react-router';
import { Suspense, useMemo, useCallback, useState, useEffect } from 'react';
import { Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { PageHeader, PageHeaderLinkAction } from '@/components/layout/page-header';
import { i18n } from '@/i18n';
import { useUserGames, useUserGameIds, useAllPlatforms, useAllStorefronts } from '@/hooks';
import { useDocumentTitleOverride } from '@/lib/document-title';
import { buildLibraryTitle } from '@/lib/library-title';
import { DEFAULT_SORT_ORDER, type SortField, type SortOrder } from '@/lib/sort-options';
import {
  achievementFacetsFromSearch,
  achievementFacetsToSearch,
  invalidAchievementFacet,
} from '@/lib/achievements';
import type { GameReturn } from '@/lib/game-return';
import { parsePage, parsePerPage, useGamesListPageParams } from '@/lib/page-params';
import { LIBRARY_DEFAULT_STATUSES } from '@/lib/play-status';
import {
  saveLibraryPrefs,
  loadLibraryPrefs,
  isEmptySearch,
  type LibrarySearch,
} from '@/lib/library-prefs';
import {
  GameFilters,
  GameGrid,
  GameList,
  BulkActions,
  GamesPagination,
  NOT_IN_ANY_POOL,
  type GameFiltersValue,
} from '@/components/games';
import { toast } from 'sonner';
import type { GameKind, LibraryKind, OwnershipStatus, SelectionMode } from '@/types';

/** The Pools facet's values as the API's in_pool ids and no_pool flag. */
function poolFacet(pools: string[]): { inPool?: string[]; noPool?: boolean } {
  const inPool = pools.filter((p) => p !== NOT_IN_ANY_POOL);
  return {
    inPool: inPool.length > 0 ? inPool : undefined,
    noPool: pools.includes(NOT_IN_ANY_POOL) || undefined,
  };
}

// The API's games vs. DLC facet for the library's choice: only games unless
// DLC or both are picked.
function apiKind(kind: LibraryKind | undefined): GameKind | undefined {
  if (kind === 'all') return undefined;
  return kind ?? 'game';
}

export const Route = createFileRoute('/_authenticated/games/')({
  head: () => ({ meta: [{ title: i18n.t('library.pageTitle', { ns: 'games' }) }] }),
  component: GamesPage,
});

function GamesPageContent() {
  const { t } = useTranslation(['games', 'common']);
  const navigate = useNavigate();
  const search = useSearch({ strict: false });

  // Transient UI state (not persisted in URL)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [selectionMode, setSelectionMode] = useState<SelectionMode>('manual');

  // Read filters from URL params
  const filters = useMemo(() => {
    const s = search as Record<string, string | string[]>;
    const getOne = (key: string): string | undefined => {
      const val = s[key];
      if (!val) return undefined;
      return Array.isArray(val) ? val[0] : val;
    };
    const getAll = (key: string): string[] => {
      const val = s[key];
      if (!val) return [];
      return Array.isArray(val) ? val : [val];
    };
    const ownershipParam = getOne('ownership');
    // Multi-value play status: repeated ?status= params (back-compat with a
    // single ?status=foo, which getAll returns as a one-element array).
    const status = getAll('status');
    const ownershipStatus =
      ownershipParam && ownershipParam !== 'null' ? (ownershipParam as OwnershipStatus) : undefined;
    const lovedParam = getOne('loved');
    const isLoved = lovedParam === 'true' ? true : lovedParam === 'false' ? false : undefined;
    const kindParam = getOne('kind');
    // Only games unless DLC or both are picked (?kind=game, from before games
    // became the default, is the default).
    const kind: LibraryKind | undefined =
      kindParam === 'dlc' || kindParam === 'all' ? kindParam : undefined;
    return {
      search: (s['q'] as string) ?? '',
      status,
      ownershipStatus,
      isLoved,
      kind,
      onePerGame: getOne('onePerGame') === 'true' || undefined,
      platforms: getAll('platform'),
      storefronts: getAll('storefront'),
      genres: getAll('genre'),
      gameModes: getAll('gameMode'),
      themes: getAll('theme'),
      playerPerspectives: getAll('playerPerspective'),
      tags: getAll('tag'),
      pools: getAll('inPool'),
      achievements: achievementFacetsFromSearch(getOne),
    };
  }, [search]);

  const s = search as Record<string, string>;
  const sortBy = (s['sort'] as SortField) ?? 'title';
  const sortOrder = (s['order'] as SortOrder) ?? 'asc';
  const viewMode = (s['view'] as 'grid' | 'list') ?? 'grid';
  const currentPage = parsePage(s['page']);
  const currentPerPage = parsePerPage(s['perPage']);

  // Reflect the active filters/sort in the browser tab title. Besides being
  // informative, this keeps Firefox Android from reverting the tab to the URL
  // after a filter change (see lib/document-title.tsx).
  const { data: platforms } = useAllPlatforms();
  const { data: storefronts } = useAllStorefronts();
  const documentTitle = useMemo(() => {
    const platformLabels = Object.fromEntries(
      (platforms ?? []).map((p) => [p.name, p.display_name]),
    );
    const storefrontLabels = Object.fromEntries(
      (storefronts ?? []).map((sf) => [sf.name, sf.display_name]),
    );
    return buildLibraryTitle(t, filters, sortBy, sortOrder, { platformLabels, storefrontLabels });
  }, [filters, sortBy, sortOrder, platforms, storefronts, t]);
  useDocumentTitleOverride(documentTitle);

  // Helper to update URL params
  const updateParams = useCallback(
    (updates: Record<string, string | string[] | undefined>) => {
      const currentSearch = search as Record<string, string | string[]>;
      const params: Record<string, string | string[]> = { ...currentSearch };

      Object.entries(updates).forEach(([key, value]) => {
        if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) {
          delete params[key];
        } else {
          params[key] = value;
        }
      });

      saveLibraryPrefs(params);
      navigate({ to: '/games', search: params as Record<string, string>, replace: true });
    },
    [navigate, search],
  );

  // On a fresh landing with no URL params (e.g. the sidebar "Library" link),
  // restore the last-used view from localStorage. Explicit/deep-linked params
  // always win — we only hydrate when the URL carries nothing. Runs once on
  // mount, so it never fights a user's in-session navigation.
  useEffect(() => {
    if (!isEmptySearch(search as LibrarySearch)) return;
    const saved = loadLibraryPrefs();
    if (saved && !isEmptySearch(saved)) {
      navigate({ to: '/games', search: saved as Record<string, string>, replace: true });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Shared filter fields — no pagination params
  const filterFields = useMemo(
    () => ({
      search: filters.search || undefined,
      status: filters.status.length > 0 ? filters.status : LIBRARY_DEFAULT_STATUSES,
      ownershipStatus: filters.ownershipStatus,
      isLoved: filters.isLoved,
      kind: apiKind(filters.kind),
      // Select-all takes it too, so it selects only the listed entries.
      onePerGame: filters.onePerGame,
      platform: filters.platforms.length > 0 ? filters.platforms : undefined,
      storefront: filters.storefronts.length > 0 ? filters.storefronts : undefined,
      genre: filters.genres.length > 0 ? filters.genres : undefined,
      gameMode: filters.gameModes.length > 0 ? filters.gameModes : undefined,
      theme: filters.themes.length > 0 ? filters.themes : undefined,
      playerPerspective:
        filters.playerPerspectives.length > 0 ? filters.playerPerspectives : undefined,
      tags: filters.tags.length > 0 ? filters.tags : undefined,
      ...poolFacet(filters.pools),
      // A range the server would refuse is not sent; the filter sheet says why.
      achievements:
        filters.achievements && invalidAchievementFacet(filters.achievements) == null
          ? filters.achievements
          : undefined,
    }),
    [filters],
  );

  // Passed to useUserGames — includes page + perPage
  const listQueryParams = useMemo(
    () => ({
      ...filterFields,
      page: currentPage,
      perPage: currentPerPage,
      sortBy,
      sortOrder,
    }),
    [filterFields, currentPage, currentPerPage, sortBy, sortOrder],
  );

  // Passed to useUserGameIds — no page/perPage so "select all" spans all pages
  const idsQueryParams = useMemo(
    () => ({
      ...filterFields,
      sortBy,
      sortOrder,
    }),
    [filterFields, sortBy, sortOrder],
  );

  const { data, isLoading, refetch } = useUserGames(listQueryParams);
  const games = useMemo(() => data?.items ?? [], [data?.items]);
  const totalCount = data?.total ?? 0;
  const visibleCount = games.length;

  const { pastLastPage, onPageChange, onPerPageChange } = useGamesListPageParams({
    page: currentPage,
    pages: data?.pages,
    writeParams: updateParams,
  });

  // Hook for fetching all IDs (disabled by default)
  const { refetch: fetchAllIds } = useUserGameIds(idsQueryParams, { enabled: false });

  // Wrap filter changes to also clear selection and update URL
  const handleFiltersChange = useCallback(
    (newFilters: GameFiltersValue) => {
      updateParams({
        q: newFilters.search || undefined,
        status: newFilters.status,
        ownership: newFilters.ownershipStatus,
        loved: newFilters.isLoved === undefined ? undefined : String(newFilters.isLoved),
        kind: newFilters.kind,
        onePerGame: newFilters.onePerGame ? 'true' : undefined,
        platform: newFilters.platforms,
        storefront: newFilters.storefronts,
        genre: newFilters.genres,
        gameMode: newFilters.gameModes,
        theme: newFilters.themes,
        playerPerspective: newFilters.playerPerspectives,
        tag: newFilters.tags,
        inPool: newFilters.pools,
        ...achievementFacetsToSearch(newFilters.achievements),
        page: undefined,
      });
      setSelectedIds(new Set());
      setSelectionMode('manual');
    },
    [updateParams],
  );

  const handleSortByChange = useCallback(
    (newSortBy: SortField) => {
      updateParams({ sort: newSortBy, order: DEFAULT_SORT_ORDER[newSortBy], page: undefined });
    },
    [updateParams],
  );

  const handleSortOrderToggle = useCallback(() => {
    const newOrder = sortOrder === 'asc' ? 'desc' : 'asc';
    updateParams({ order: newOrder, page: undefined });
  }, [sortOrder, updateParams]);

  const handleViewModeChange = useCallback(
    (mode: 'grid' | 'list') => {
      updateParams({ view: mode === 'grid' ? undefined : mode }); // Don't store default 'grid' in URL
    },
    [updateParams],
  );

  const handleSelectGame = useCallback((id: string) => {
    setSelectionMode('manual');
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  }, []);

  const clearSelection = useCallback(() => {
    setSelectedIds(new Set());
    setSelectionMode('manual');
  }, []);

  const handleSelectAllClick = useCallback(async () => {
    // Check if visible = total (collapsed state - only two states needed)
    const isCollapsedState = visibleCount === totalCount;

    if (selectionMode === 'manual' || (selectionMode === 'all-visible' && isCollapsedState)) {
      // Not all selected OR in collapsed state with all selected -> cycle appropriately
      if (selectedIds.size === 0 || selectionMode === 'manual') {
        // Select all visible
        const visibleIds = new Set(games.map((g) => g.id));
        setSelectedIds(visibleIds);
        setSelectionMode(isCollapsedState ? 'all-collection' : 'all-visible');
      } else if (isCollapsedState) {
        // In collapsed state, second click clears
        clearSelection();
      }
    } else if (selectionMode === 'all-visible') {
      // All visible selected -> select all in collection
      try {
        const result = await fetchAllIds();
        if (result.data) {
          setSelectedIds(new Set(result.data));
          setSelectionMode('all-collection');
        }
      } catch {
        toast.error(t('library.selectAllFailed'));
      }
    } else if (selectionMode === 'all-collection') {
      // All in collection selected -> clear
      clearSelection();
    }
  }, [
    selectionMode,
    selectedIds.size,
    games,
    visibleCount,
    totalCount,
    fetchAllIds,
    clearSelection,
    t,
  ]);

  const handlePageChange = useCallback(
    (page: number) => {
      onPageChange(page);
      clearSelection();
    },
    [onPageChange, clearSelection],
  );

  const handlePerPageChange = useCallback(
    (perPage: number) => {
      onPerPageChange(perPage);
      clearSelection();
    },
    [onPerPageChange, clearSelection],
  );

  const gameReturn: GameReturn = {
    to: '/games',
    search: search as Record<string, string>,
    label: 'games',
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('library.heading')}
        count={data ? t('library.count', { count: data.total }) : undefined}
        actions={
          <PageHeaderLinkAction
            to="/games/add"
            icon={<Plus className="h-4 w-4" />}
            label={t('library.addGame')}
          />
        }
      />

      {/* Filters */}
      <GameFilters
        filters={filters}
        onFiltersChange={handleFiltersChange}
        viewMode={viewMode}
        onViewModeChange={handleViewModeChange}
        sortBy={sortBy}
        sortOrder={sortOrder}
        onSortByChange={handleSortByChange}
        onSortOrderToggle={handleSortOrderToggle}
      />

      {/* Top pagination bar — includes per-page selector */}
      {data && (
        <GamesPagination
          page={currentPage}
          perPage={currentPerPage}
          totalPages={data.pages}
          totalCount={data.total}
          onPageChange={handlePageChange}
          onPerPageChange={handlePerPageChange}
          showPerPageSelector={true}
        />
      )}

      {/* Bulk actions */}
      <BulkActions
        selectedIds={selectedIds}
        onClearSelection={clearSelection}
        onSuccess={() => refetch()}
        selectionMode={selectionMode}
        visibleCount={visibleCount}
        totalCount={totalCount}
        onSelectAllClick={handleSelectAllClick}
      />

      {/* Games display */}
      {viewMode === 'grid' ? (
        <GameGrid
          games={games}
          isLoading={isLoading || pastLastPage}
          selectedIds={selectedIds}
          onSelectGame={handleSelectGame}
          gameReturn={gameReturn}
        />
      ) : (
        <GameList
          games={games}
          isLoading={isLoading || pastLastPage}
          selectedIds={selectedIds}
          onSelectGame={handleSelectGame}
          gameReturn={gameReturn}
          sort={{
            sortBy,
            sortOrder,
            onSortByChange: handleSortByChange,
            onSortOrderToggle: handleSortOrderToggle,
          }}
        />
      )}

      {/* Bottom pagination bar — page navigation only */}
      {data && (
        <GamesPagination
          page={currentPage}
          perPage={currentPerPage}
          totalPages={data.pages}
          totalCount={data.total}
          onPageChange={handlePageChange}
          onPerPageChange={handlePerPageChange}
          showPerPageSelector={false}
        />
      )}
    </div>
  );
}

// Loading fallback for Suspense
function GamesPageLoading() {
  const { t } = useTranslation('games');
  return (
    <div className="space-y-6">
      <PageHeader
        title={t('library.heading')}
        actions={
          <PageHeaderLinkAction
            to="/games/add"
            icon={<Plus className="h-4 w-4" />}
            label={t('library.addGame')}
          />
        }
      />
      <div className="text-muted-foreground">{t('loading', { ns: 'common' })}</div>
    </div>
  );
}

function GamesPage() {
  return (
    <Suspense fallback={<GamesPageLoading />}>
      <GamesPageContent />
    </Suspense>
  );
}
