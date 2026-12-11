import { useStatusLabels } from '@/hooks/use-status-labels';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { MultiSelectFilter, type MultiSelectOption } from '@/components/ui/multi-select-filter';
import { PlatformIcon, StorefrontIcon } from '@/components/ui/platform-icon';
import { useAllPlatforms, useAllStorefronts, useAllTags, useFilterOptions } from '@/hooks';
import { OwnershipStatus } from '@/types';
import { PLAY_STATUSES } from '@/lib/play-status';
import { OwnershipStatusSelectItems } from '@/components/status-select-items';
import {
  ArrowDownAZ,
  ArrowUpAZ,
  ArrowDown,
  ArrowUp,
  Grid,
  List,
  X,
  ChevronDown,
  ChevronUp,
} from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SORT_FIELDS, type SortField, type SortOrder } from '@/lib/sort-options';

export interface GameFiltersProps {
  filters: {
    search: string;
    status?: string[]; // Multi-select play statuses (OR-within-facet)
    ownershipStatus?: OwnershipStatus; // Filter by ownership status (matches if ANY platform has this status)
    isLoved?: boolean; // Filter by whether the game is marked as loved
    platformId?: string; // Keep for backwards compat (but will migrate to platforms)
    platforms?: string[]; // New: multi-select
    storefronts?: string[]; // New
    genres?: string[]; // New
    gameModes?: string[]; // New: game modes from IGDB
    themes?: string[]; // New: themes from IGDB
    playerPerspectives?: string[]; // New: player perspectives from IGDB
    tags?: string[]; // New
  };
  onFiltersChange: (filters: GameFiltersProps['filters']) => void;
  viewMode: 'grid' | 'list';
  onViewModeChange: (mode: 'grid' | 'list') => void;
  sortBy: SortField;
  sortOrder: SortOrder;
  onSortByChange: (sortBy: SortField) => void;
  onSortOrderToggle: () => void;
}

export type GameFiltersValue = GameFiltersProps['filters'];

export function GameFilters({
  filters,
  onFiltersChange,
  viewMode,
  onViewModeChange,
  sortBy,
  sortOrder,
  onSortByChange,
  onSortOrderToggle,
}: GameFiltersProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  const [showMoreFilters, setShowMoreFilters] = useState(false);

  const { data: platforms } = useAllPlatforms();
  const { data: storefronts } = useAllStorefronts();
  const { data: filterOptions } = useFilterOptions();
  const { data: tags } = useAllTags();

  // Convert data to MultiSelectFilter options
  // Add "Unknown" option and sort alphabetically
  const platformOptions: MultiSelectOption[] = [
    ...(platforms?.map((p) => ({
      value: p.name,
      label: p.display_name,
      icon: <PlatformIcon platform={p} size="sm" decorative />,
    })) ?? []),
    { value: 'unknown', label: t('unknown', { ns: 'common' }) },
  ].sort((a, b) => a.label.localeCompare(b.label));

  const storefrontOptions: MultiSelectOption[] = [
    ...(storefronts?.map((s) => ({
      value: s.name,
      label: s.display_name,
      icon: <StorefrontIcon storefront={s} size="sm" decorative />,
    })) ?? []),
    { value: 'unknown', label: t('unknown', { ns: 'common' }) },
  ].sort((a, b) => a.label.localeCompare(b.label));
  const genreOptions = filterOptions?.genres?.map((g) => ({ value: g, label: g })) ?? [];
  const gameModeOptions = filterOptions?.gameModes?.map((gm) => ({ value: gm, label: gm })) ?? [];
  const themeOptions = filterOptions?.themes?.map((th) => ({ value: th, label: th })) ?? [];
  const playerPerspectiveOptions =
    filterOptions?.playerPerspectives?.map((pp) => ({ value: pp, label: pp })) ?? [];
  const tagOptions = tags?.map((tag) => ({ value: tag.name, label: tag.name })) ?? [];
  const playStatusOptions = PLAY_STATUSES.map((s) => ({ value: s, label: playStatusLabel(s) }));

  // Count active filters in the "more filters" section
  const moreFiltersActiveCount = [
    filters.storefronts?.length ?? 0,
    filters.genres?.length ?? 0,
    filters.gameModes?.length ?? 0,
    filters.themes?.length ?? 0,
    filters.playerPerspectives?.length ?? 0,
    filters.tags?.length ?? 0,
  ].reduce((sum, count) => sum + (count > 0 ? 1 : 0), 0);

  const hasActiveFilters =
    filters.search ||
    (filters.status && filters.status.length > 0) ||
    filters.ownershipStatus ||
    filters.isLoved !== undefined ||
    filters.platformId ||
    (filters.platforms && filters.platforms.length > 0) ||
    (filters.storefronts && filters.storefronts.length > 0) ||
    (filters.genres && filters.genres.length > 0) ||
    (filters.gameModes && filters.gameModes.length > 0) ||
    (filters.themes && filters.themes.length > 0) ||
    (filters.playerPerspectives && filters.playerPerspectives.length > 0) ||
    (filters.tags && filters.tags.length > 0);

  const clearFilters = () => {
    onFiltersChange({
      search: '',
      status: [],
      ownershipStatus: undefined,
      isLoved: undefined,
      platformId: undefined,
      platforms: [],
      storefronts: [],
      genres: [],
      gameModes: [],
      themes: [],
      playerPerspectives: [],
      tags: [],
    });
  };

  return (
    <div className="flex flex-col gap-3">
      {/* Sort row */}
      <div className="flex flex-wrap gap-4 items-center">
        <span className="text-sm text-muted-foreground w-14">{t('filters.sortBy')}</span>

        {/* Sort dropdown */}
        <Select value={sortBy} onValueChange={(value) => onSortByChange(value as SortField)}>
          <SelectTrigger className="w-40" aria-label={t('sort.sortBy', { ns: 'common' })}>
            <SelectValue placeholder={t('filters.sortByPlaceholder')} />
          </SelectTrigger>
          <SelectContent>
            {SORT_FIELDS.map((field) => (
              <SelectItem key={field} value={field}>
                {t(`sort.${field}`, { ns: 'common' })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        {/* Sort direction toggle */}
        <Button
          variant="outline"
          size="icon"
          onClick={onSortOrderToggle}
          aria-label={
            sortOrder === 'asc'
              ? t('sort.orderAscending', { ns: 'common' })
              : t('sort.orderDescending', { ns: 'common' })
          }
          title={
            sortOrder === 'asc'
              ? t('sort.ascending', { ns: 'common' })
              : t('sort.descending', { ns: 'common' })
          }
        >
          {sortBy === 'title' ? (
            sortOrder === 'asc' ? (
              <ArrowDownAZ className="h-4 w-4" />
            ) : (
              <ArrowUpAZ className="h-4 w-4" />
            )
          ) : sortOrder === 'asc' ? (
            <ArrowUp className="h-4 w-4" />
          ) : (
            <ArrowDown className="h-4 w-4" />
          )}
        </Button>

        {/* Spacer */}
        <div className="flex-1" />

        {/* View toggle */}
        <div className="flex border rounded-md">
          <Button
            variant={viewMode === 'grid' ? 'secondary' : 'ghost'}
            size="sm"
            onClick={() => onViewModeChange('grid')}
            aria-label={t('filters.gridView')}
            aria-pressed={viewMode === 'grid'}
          >
            <Grid className="h-4 w-4" />
          </Button>
          <Button
            variant={viewMode === 'list' ? 'secondary' : 'ghost'}
            size="sm"
            onClick={() => onViewModeChange('list')}
            aria-label={t('filters.listView')}
            aria-pressed={viewMode === 'list'}
          >
            <List className="h-4 w-4" />
          </Button>
        </div>
      </div>

      {/* Primary Filters row - always visible */}
      <div className="flex flex-wrap gap-4 items-center">
        <span className="text-sm text-muted-foreground w-14">{t('filters.filters')}</span>

        {/* Search */}
        <Input
          type="search"
          placeholder={t('filters.searchPlaceholder')}
          value={filters.search}
          onChange={(e) => onFiltersChange({ ...filters, search: e.target.value })}
          aria-label={t('filters.searchPlaceholder')}
          className="w-full sm:w-64"
        />

        {/* Play Status filter (multi-select) */}
        <MultiSelectFilter
          label={t('filters.playStatus')}
          options={playStatusOptions}
          selected={filters.status ?? []}
          onChange={(selected) => onFiltersChange({ ...filters, status: selected })}
        />

        {/* Ownership Status filter */}
        <Select
          value={filters.ownershipStatus ?? 'all'}
          onValueChange={(value) =>
            onFiltersChange({
              ...filters,
              ownershipStatus: value === 'all' ? undefined : (value as OwnershipStatus),
            })
          }
        >
          <SelectTrigger className="w-44" aria-label={t('filters.ownershipPlaceholder')}>
            <SelectValue placeholder={t('filters.ownershipPlaceholder')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t('filters.allOwnership')}</SelectItem>
            <OwnershipStatusSelectItems />
          </SelectContent>
        </Select>

        {/* Loved filter */}
        <Select
          value={filters.isLoved === undefined ? 'all' : String(filters.isLoved)}
          onValueChange={(value) =>
            onFiltersChange({
              ...filters,
              isLoved: value === 'all' ? undefined : value === 'true',
            })
          }
        >
          <SelectTrigger className="w-36" aria-label={t('filters.lovedPlaceholder')}>
            <SelectValue placeholder={t('filters.lovedPlaceholder')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t('filters.allGames')}</SelectItem>
            <SelectItem value="true">{t('filters.lovedOnly')}</SelectItem>
            <SelectItem value="false">{t('filters.notLoved')}</SelectItem>
          </SelectContent>
        </Select>

        {/* Platform filter (multi-select) */}
        <MultiSelectFilter
          label={t('filters.platforms')}
          options={platformOptions}
          selected={filters.platforms ?? []}
          onChange={(selected) => onFiltersChange({ ...filters, platforms: selected })}
        />

        {/* More filters disclosure button */}
        <Button
          variant="outline"
          size="sm"
          onClick={() => setShowMoreFilters(!showMoreFilters)}
          className="gap-1"
        >
          {showMoreFilters ? (
            <ChevronUp className="h-4 w-4" />
          ) : (
            <ChevronDown className="h-4 w-4" />
          )}
          {t('filters.moreFilters')}
          {moreFiltersActiveCount > 0 && (
            <span className="ml-1 rounded-full bg-primary text-primary-foreground px-1.5 py-0.5 text-xs font-medium">
              {moreFiltersActiveCount}
            </span>
          )}
        </Button>

        {/* Clear filters */}
        {hasActiveFilters && (
          <Button variant="outline" size="sm" onClick={clearFilters}>
            <X className="h-4 w-4 mr-1" />
            {t('clear', { ns: 'common' })}
          </Button>
        )}
      </div>

      {/* Secondary Filters row - expandable */}
      {showMoreFilters && (
        <div className="flex flex-wrap gap-4 items-center pl-[4.5rem] border-l-2 border-muted ml-[1.75rem]">
          {/* Storefront filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.storefronts')}
            options={storefrontOptions}
            selected={filters.storefronts ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, storefronts: selected })}
          />

          {/* Genre filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.genres')}
            options={genreOptions}
            selected={filters.genres ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, genres: selected })}
          />

          {/* Game Mode filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.gameModes')}
            options={gameModeOptions}
            selected={filters.gameModes ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, gameModes: selected })}
          />

          {/* Theme filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.themes')}
            options={themeOptions}
            selected={filters.themes ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, themes: selected })}
          />

          {/* Player Perspective filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.perspectives')}
            options={playerPerspectiveOptions}
            selected={filters.playerPerspectives ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, playerPerspectives: selected })}
          />

          {/* Tags filter (multi-select) */}
          <MultiSelectFilter
            label={t('filters.tags')}
            options={tagOptions}
            selected={filters.tags ?? []}
            onChange={(selected) => onFiltersChange({ ...filters, tags: selected })}
          />
        </div>
      )}
    </div>
  );
}
