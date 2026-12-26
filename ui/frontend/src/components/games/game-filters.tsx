import { useStatusLabels } from '@/hooks/use-status-labels';
import { Input } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { MultiSelectFilter, type MultiSelectOption } from '@/components/ui/multi-select-filter';
import { PlatformIcon, StorefrontIcon } from '@/components/ui/platform-icon';
import {
  useAllPlatforms,
  useAllStorefronts,
  useAllTags,
  useFilterOptions,
  usePools,
} from '@/hooks';
import { OwnershipStatus, type LibraryKind } from '@/types';
import { offeredPlatforms, offeredStorefronts } from '@/lib/offered-platforms';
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
  SlidersHorizontal,
} from 'lucide-react';
import { useRef, useState } from 'react';
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { useTranslation } from 'react-i18next';
import { SORT_FIELDS, type SortField, type SortOrder } from '@/lib/sort-options';
import {
  achievementFacetsActive,
  achievementFilterLabel,
  invalidAchievementFacet,
  type AchievementFacets,
} from '@/lib/achievements';
import { AchievementFilterSection } from '@/components/achievement-filter-section';

export interface GameFiltersProps {
  filters: {
    search: string;
    status?: string[]; // Multi-select play statuses (OR-within-facet)
    ownershipStatus?: OwnershipStatus; // Filter by ownership status (matches if ANY platform has this status)
    isLoved?: boolean; // Filter by whether the game is marked as loved
    kind?: LibraryKind; // Only DLC, or games and DLC; absent shows only games
    onePerGame?: boolean; // One entry per game, by one of its versions (#2018)
    platforms?: string[]; // New: multi-select
    storefronts?: string[]; // New
    genres?: string[]; // New
    gameModes?: string[]; // New: game modes from IGDB
    themes?: string[]; // New: themes from IGDB
    playerPerspectives?: string[]; // New: player perspectives from IGDB
    tags?: string[]; // New
    pools?: string[]; // Pool ids, and NOT_IN_ANY_POOL for games in none
    achievements?: AchievementFacets; // Absent when no achievement facet is set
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

/** The Pools facet's value for "Not in any pool". */
export const NOT_IN_ANY_POOL = 'none';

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
  const { playStatusLabel, ownershipStatusLabel } = useStatusLabels();
  const [sheetOpen, setSheetOpen] = useState(false);
  const filtersButtonRef = useRef<HTMLButtonElement>(null);
  const chipsRef = useRef<HTMLUListElement>(null);

  const { data: platforms } = useAllPlatforms();
  const { data: storefronts } = useAllStorefronts();
  const { data: filterOptions } = useFilterOptions();
  const { data: tags } = useAllTags();
  const { data: pools } = usePools();

  // Convert data to MultiSelectFilter options
  // Add "Unknown" option and sort alphabetically
  const platformOptions: MultiSelectOption[] = [
    ...offeredPlatforms(platforms ?? [], filters.platforms).map((p) => ({
      value: p.name,
      label: p.display_name,
      icon: <PlatformIcon platform={p} size="sm" decorative />,
    })),
    { value: 'unknown', label: t('unknown', { ns: 'common' }) },
  ].sort((a, b) => a.label.localeCompare(b.label));

  const storefrontOptions: MultiSelectOption[] = [
    ...offeredStorefronts(storefronts ?? [], platforms ?? [], filters.storefronts).map((s) => ({
      value: s.name,
      label: s.display_name,
      icon: <StorefrontIcon storefront={s} size="sm" decorative />,
    })),
    { value: 'unknown', label: t('unknown', { ns: 'common' }) },
  ].sort((a, b) => a.label.localeCompare(b.label));
  const genreOptions = filterOptions?.genres?.map((g) => ({ value: g, label: g })) ?? [];
  const gameModeOptions = filterOptions?.gameModes?.map((gm) => ({ value: gm, label: gm })) ?? [];
  const themeOptions = filterOptions?.themes?.map((th) => ({ value: th, label: th })) ?? [];
  const playerPerspectiveOptions =
    filterOptions?.playerPerspectives?.map((pp) => ({ value: pp, label: pp })) ?? [];
  const tagOptions = tags?.map((tag) => ({ value: tag.name, label: tag.name })) ?? [];
  // Pools in the user's pool order, then "Not in any pool"; none while the
  // user has no pools, which hides the facet.
  const notInAnyPool = { value: NOT_IN_ANY_POOL, label: t('filters.notInAnyPool') };
  const poolOptions: MultiSelectOption[] =
    pools && pools.length > 0
      ? [
          ...[...pools]
            .sort((a, b) => a.position - b.position)
            .map((p) => ({ value: p.id, label: p.name })),
          notInAnyPool,
        ]
      : [];
  const playStatusOptions = PLAY_STATUSES.map((s) => ({ value: s, label: playStatusLabel(s) }));

  const clearFilters = () => {
    onFiltersChange({
      search: '',
      status: [],
      ownershipStatus: undefined,
      isLoved: undefined,
      kind: undefined,
      onePerGame: undefined,
      platforms: [],
      storefronts: [],
      genres: [],
      gameModes: [],
      themes: [],
      playerPerspectives: [],
      tags: [],
      pools: [],
      achievements: undefined,
    });
    setTimeout(() => filtersButtonRef.current?.focus(), 0);
  };

  // One chip per active filter value (search is visible in its own input).
  type Chip = { key: string; label: string; remove: () => void };
  const chips: Chip[] = [];
  const labelOf = (options: MultiSelectOption[], value: string) =>
    options.find((o) => o.value === value)?.label ?? value;
  const multiFacet = (
    field:
      | 'status'
      | 'platforms'
      | 'storefronts'
      | 'genres'
      | 'gameModes'
      | 'themes'
      | 'playerPerspectives'
      | 'tags'
      | 'pools',
    options: MultiSelectOption[],
  ) => {
    for (const value of filters[field] ?? []) {
      chips.push({
        key: `${field}:${value}`,
        label: labelOf(options, value),
        remove: () =>
          onFiltersChange({
            ...filters,
            [field]: (filters[field] ?? []).filter((v) => v !== value),
          }),
      });
    }
  };
  multiFacet('status', playStatusOptions);
  if (filters.ownershipStatus) {
    chips.push({
      key: 'ownershipStatus',
      label: ownershipStatusLabel(filters.ownershipStatus),
      remove: () => onFiltersChange({ ...filters, ownershipStatus: undefined }),
    });
  }
  if (filters.isLoved !== undefined) {
    chips.push({
      key: 'isLoved',
      label: filters.isLoved ? t('filters.lovedOnly') : t('filters.notLoved'),
      remove: () => onFiltersChange({ ...filters, isLoved: undefined }),
    });
  }
  if (filters.kind) {
    chips.push({
      key: 'kind',
      label: filters.kind === 'dlc' ? t('filters.dlcOnly') : t('filters.gamesAndDlc'),
      remove: () => onFiltersChange({ ...filters, kind: undefined }),
    });
  }
  if (filters.onePerGame) {
    chips.push({
      key: 'onePerGame',
      label: t('filters.onePerGameChip'),
      remove: () => onFiltersChange({ ...filters, onePerGame: undefined }),
    });
  }
  multiFacet('platforms', platformOptions);
  multiFacet('storefronts', storefrontOptions);
  multiFacet('genres', genreOptions);
  multiFacet('gameModes', gameModeOptions);
  multiFacet('themes', themeOptions);
  multiFacet('playerPerspectives', playerPerspectiveOptions);
  multiFacet('tags', tagOptions);
  multiFacet('pools', poolOptions.length > 0 ? poolOptions : [notInAnyPool]);
  const achievementsLabel = achievementFilterLabel(t, filters.achievements ?? {});
  if (achievementsLabel) {
    // The library leaves out a range the server would refuse; the chip says so.
    const applied = invalidAchievementFacet(filters.achievements ?? {}) == null;
    chips.push({
      key: 'achievements',
      label: applied
        ? achievementsLabel
        : t('filters.achievements.notApplied', { label: achievementsLabel }),
      remove: () => onFiltersChange({ ...filters, achievements: undefined }),
    });
  }

  // Search text is no chip (it shows in its own box) but counts as a filter
  // towards "Clear all".
  const activeFilterCount = chips.length + (filters.search !== '' ? 1 : 0);

  // After a chip is removed, focus the chip that took its place, or the
  // previous one, or "Filters" when none remain.
  const removeChip = (index: number) => {
    chips[index].remove();
    setTimeout(() => {
      const buttons = chipsRef.current?.querySelectorAll<HTMLButtonElement>('button[data-chip]');
      const next = buttons?.[Math.min(index, (buttons?.length ?? 1) - 1)];
      (next ?? filtersButtonRef.current)?.focus();
    }, 0);
  };

  return (
    <div className="flex flex-col gap-3">
      {/* Toolbar: one row from sm; below sm the search takes its own row */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="basis-full sm:min-w-48 sm:flex-1 sm:basis-auto">
          <Input
            type="search"
            data-page-search
            clearable
            placeholder={t('filters.searchPlaceholder')}
            value={filters.search}
            onChange={(e) => onFiltersChange({ ...filters, search: e.target.value })}
            aria-label={t('filters.searchPlaceholder')}
          />
        </div>

        <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
          <SheetTrigger asChild>
            <Button ref={filtersButtonRef} variant="outline" className="gap-2">
              <SlidersHorizontal className="h-4 w-4" />
              {chips.length > 0
                ? t('filters.buttonCount', { count: chips.length })
                : t('filters.button')}
            </Button>
          </SheetTrigger>
          <SheetContent
            side="right"
            className="flex w-full flex-col gap-0 overflow-y-auto p-0 sm:max-w-sm"
            aria-describedby={undefined}
          >
            <SheetHeader className="border-b px-5 py-4">
              <SheetTitle>{t('filters.button')}</SheetTitle>
            </SheetHeader>
            <div className="flex flex-col gap-4 px-5 py-4 [&_button[role=combobox]]:w-full">
              <MultiSelectFilter
                label={t('filters.playStatus')}
                options={playStatusOptions}
                selected={filters.status ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, status: selected })}
              />
              <Select
                value={filters.ownershipStatus ?? 'all'}
                onValueChange={(value) =>
                  onFiltersChange({
                    ...filters,
                    ownershipStatus: value === 'all' ? undefined : (value as OwnershipStatus),
                  })
                }
              >
                <SelectTrigger aria-label={t('filters.ownershipPlaceholder')}>
                  <SelectValue placeholder={t('filters.ownershipPlaceholder')} />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{t('filters.allOwnership')}</SelectItem>
                  <OwnershipStatusSelectItems />
                </SelectContent>
              </Select>
              <Select
                value={filters.isLoved === undefined ? 'all' : String(filters.isLoved)}
                onValueChange={(value) =>
                  onFiltersChange({
                    ...filters,
                    isLoved: value === 'all' ? undefined : value === 'true',
                  })
                }
              >
                <SelectTrigger aria-label={t('filters.lovedPlaceholder')}>
                  <SelectValue placeholder={t('filters.lovedPlaceholder')} />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{t('filters.allGames')}</SelectItem>
                  <SelectItem value="true">{t('filters.lovedOnly')}</SelectItem>
                  <SelectItem value="false">{t('filters.notLoved')}</SelectItem>
                </SelectContent>
              </Select>
              <Select
                value={filters.kind ?? 'game'}
                onValueChange={(value) =>
                  onFiltersChange({
                    ...filters,
                    kind: value === 'game' ? undefined : (value as LibraryKind),
                  })
                }
              >
                <SelectTrigger aria-label={t('filters.kindPlaceholder')}>
                  <SelectValue placeholder={t('filters.kindPlaceholder')} />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="game">{t('filters.gamesOnly')}</SelectItem>
                  <SelectItem value="dlc">{t('filters.dlcOnly')}</SelectItem>
                  <SelectItem value="all">{t('filters.gamesAndDlc')}</SelectItem>
                </SelectContent>
              </Select>
              <MultiSelectFilter
                label={t('filters.platforms')}
                options={platformOptions}
                selected={filters.platforms ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, platforms: selected })}
              />
              <MultiSelectFilter
                label={t('filters.storefronts')}
                options={storefrontOptions}
                selected={filters.storefronts ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, storefronts: selected })}
              />
              <MultiSelectFilter
                label={t('filters.genres')}
                options={genreOptions}
                selected={filters.genres ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, genres: selected })}
              />
              <MultiSelectFilter
                label={t('filters.gameModes')}
                options={gameModeOptions}
                selected={filters.gameModes ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, gameModes: selected })}
              />
              <MultiSelectFilter
                label={t('filters.themes')}
                options={themeOptions}
                selected={filters.themes ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, themes: selected })}
              />
              <MultiSelectFilter
                label={t('filters.perspectives')}
                options={playerPerspectiveOptions}
                selected={filters.playerPerspectives ?? []}
                onChange={(selected) =>
                  onFiltersChange({ ...filters, playerPerspectives: selected })
                }
              />
              <MultiSelectFilter
                label={t('filters.tags')}
                options={tagOptions}
                selected={filters.tags ?? []}
                onChange={(selected) => onFiltersChange({ ...filters, tags: selected })}
              />
              {poolOptions.length > 0 && (
                <MultiSelectFilter
                  label={t('filters.pools')}
                  options={poolOptions}
                  selected={filters.pools ?? []}
                  onChange={(selected) => onFiltersChange({ ...filters, pools: selected })}
                />
              )}
              <AchievementFilterSection
                idPrefix="filter"
                value={filters.achievements ?? {}}
                onChange={(achievements) =>
                  onFiltersChange({
                    ...filters,
                    achievements: achievementFacetsActive(achievements) ? achievements : undefined,
                  })
                }
              />
              <div className="flex items-start gap-3">
                <Switch
                  id="filter-one-per-game"
                  checked={filters.onePerGame ?? false}
                  onCheckedChange={(checked) =>
                    onFiltersChange({ ...filters, onePerGame: checked || undefined })
                  }
                  aria-describedby="filter-one-per-game-hint"
                />
                <div className="space-y-1">
                  <Label htmlFor="filter-one-per-game">{t('filters.onePerGame')}</Label>
                  <p id="filter-one-per-game-hint" className="text-body-sm text-muted-foreground">
                    {t('filters.onePerGameHint')}
                  </p>
                </div>
              </div>
            </div>
          </SheetContent>
        </Sheet>

        {/* Sort */}
        <Select value={sortBy} onValueChange={(value) => onSortByChange(value as SortField)}>
          <SelectTrigger
            className="w-auto min-w-0 flex-1 sm:w-40 sm:flex-none"
            aria-label={t('sort.sortBy', { ns: 'common' })}
          >
            <SelectValue placeholder={t('filters.sortByPlaceholder')} />
          </SelectTrigger>
          <SelectContent>
            {SORT_FIELDS.map((f) => (
              <SelectItem key={f} value={f}>
                {t(`sort.${f}`, { ns: 'common' })}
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

        {/* View toggle */}
        <div className="ml-auto flex rounded-md border border-input p-0.5">
          <Button
            variant={viewMode === 'grid' ? 'secondary' : 'ghost'}
            size="sm"
            className="h-[30px] w-[30px] px-0"
            onClick={() => onViewModeChange('grid')}
            aria-label={t('filters.gridView')}
            aria-pressed={viewMode === 'grid'}
          >
            <Grid className="h-4 w-4" />
          </Button>
          <Button
            variant={viewMode === 'list' ? 'secondary' : 'ghost'}
            size="sm"
            className="h-[30px] w-[30px] px-0"
            onClick={() => onViewModeChange('list')}
            aria-label={t('filters.listView')}
            aria-pressed={viewMode === 'list'}
          >
            <List className="h-4 w-4" />
          </Button>
        </div>
      </div>

      {/* Active filters */}
      {chips.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <ul ref={chipsRef} className="flex flex-wrap items-center gap-2">
            {chips.map((chip, index) => (
              <li
                key={chip.key}
                className="inline-flex h-7 items-center gap-1 rounded-sm bg-secondary pl-2 pr-0.5 text-body-sm text-secondary-foreground"
              >
                <span>{chip.label}</span>
                <button
                  type="button"
                  data-chip
                  onClick={() => removeChip(index)}
                  aria-label={t('filters.removeChip', { name: chip.label })}
                  className="inline-flex h-6 w-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </li>
            ))}
          </ul>
          {activeFilterCount > 1 && (
            <Button variant="link" size="sm" className="h-7 px-1" onClick={clearFilters}>
              {t('filters.clearAll')}
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
