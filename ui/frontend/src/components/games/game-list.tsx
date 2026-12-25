import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Checkbox } from '@/components/ui/checkbox';
import { Skeleton } from '@/components/ui/skeleton';
import { PlatformIconList } from '@/components/ui/platform-icon';
import type { UserGame } from '@/types';
import { Link } from '@tanstack/react-router';
import { setGameReturn, type GameReturn } from '@/lib/game-return';
import { cn } from '@/lib/utils';
import { ArrowDown, ArrowUp, Timer } from 'lucide-react';
import { Button } from '@/components/ui/button';
import type { SortField, SortOrder } from '@/lib/sort-options';
import { AchievementCount } from '@/components/games/achievement-progress';
import { useTranslation } from 'react-i18next';
import { useMediaQuery } from '@/hooks';
import { ttbTimes, formatIgdbRating, formatHoursPlayed, getCoverUrl } from '@/lib/game-utils';
import { StatusLabel } from '@/components/games/status-label';
import { PoolIndicator } from '@/components/games/pool-indicator';
import { DlcBadge } from '@/components/games/dlc-badge';
import { VersionsBadge } from '@/components/games/versions-badge';

// Below this width the data-dense table overflows the viewport, so we render a
// stacked card layout instead. `lg` (not `md`) because the sidebar reappears at
// `md`, leaving too little room for the full table on tablets.
const COMPACT_QUERY = '(max-width: 1023px)';

// Decorative glyphs, not text: kept out of the catalog.
const FILLED_STAR = '\u2605';

/** The list's sort, for the column headers that sort it. */
interface GameListSort {
  sortBy: SortField;
  sortOrder: SortOrder;
  onSortByChange: (sortBy: SortField) => void;
  onSortOrderToggle: () => void;
}

export interface GameListProps {
  games: UserGame[];
  /** Without it, no header sorts the list. */
  sort?: GameListSort;
  isLoading?: boolean;
  selectedIds?: Set<string>;
  onSelectGame?: (id: string) => void;
  /** Where the game page's Back button leads; recorded when a game is opened. */
  gameReturn?: GameReturn;
}

/**
 * The game's title as its link. The link's ::after stretches over the nearest
 * positioned ancestor (the card or the row), so a click anywhere on it opens
 * the game; the checkbox sits above it (relative z-10) as a sibling.
 */
function GameTitleLink({
  game,
  gameReturn,
  className,
}: {
  game: UserGame;
  gameReturn?: GameReturn;
  className?: string;
}) {
  const { t } = useTranslation('games');
  return (
    <Link
      to="/games/$id"
      params={{ id: game.id }}
      data-list-link
      onClick={() => {
        if (gameReturn) setGameReturn(gameReturn);
      }}
      className={cn('font-medium truncate outline-none after:absolute after:inset-0', className)}
    >
      {game.game?.title ?? t('unknownGame')}
    </Link>
  );
}

function SelectCheckbox({
  game,
  checked,
  onSelect,
}: {
  game: UserGame;
  checked?: boolean;
  onSelect: (id: string) => void;
}) {
  const { t } = useTranslation('games');
  return (
    <Checkbox
      checked={checked}
      onCheckedChange={() => onSelect(game.id)}
      aria-label={t('card.select', { title: game.game?.title ?? t('unknownGame') })}
      className="relative z-10"
    />
  );
}

/** The favourite heart beside a title; the glyph stays for screen readers. */
function LovedMark() {
  return <span className="text-sm text-destructive">&#9829;</span>;
}

function GameCover({ game, className }: { game: UserGame; className?: string }) {
  const { t } = useTranslation('games');
  const coverUrl = getCoverUrl(game);
  return (
    <div className={cn('relative overflow-hidden rounded-sm bg-tile', className)}>
      {coverUrl ? (
        <img
          src={coverUrl}
          alt={game.game?.title ?? t('card.coverAlt')}
          style={{ width: '100%', height: '100%', objectFit: 'cover' }}
          loading="lazy"
        />
      ) : (
        <div className="flex h-full w-full items-center justify-center text-caption text-tile-foreground">
          {t('list.noCover')}
        </div>
      )}
    </div>
  );
}

function TableSkeleton({ withSelection }: { withSelection: boolean }) {
  return (
    <>
      {Array.from({ length: 10 }).map((_, i) => (
        <TableRow key={i}>
          {withSelection && (
            <TableCell>
              <Skeleton className="h-4 w-4" />
            </TableCell>
          )}
          <TableCell>
            <Skeleton className="h-12 w-9" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-48" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-5 w-20" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-24" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-12" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-12" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-20" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-8" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-12" />
          </TableCell>
        </TableRow>
      ))}
    </>
  );
}

function CardSkeleton() {
  return (
    <div className="space-y-3">
      {Array.from({ length: 10 }).map((_, i) => (
        <div key={i} className="flex gap-3 rounded-lg border p-3">
          <Skeleton className="h-16 w-12 shrink-0" />
          <div className="flex-1 space-y-2">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-5 w-24" />
            <Skeleton className="h-4 w-32" />
          </div>
        </div>
      ))}
    </div>
  );
}

function GameStatRow({ game }: { game: UserGame }) {
  const { t } = useTranslation('games');
  const ttb = ttbTimes(game.game);

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-body-sm text-muted-foreground tabular-nums">
      <span className="flex items-center gap-1">
        <Timer className="h-3 w-3" />
        {formatHoursPlayed(game.hours_played)}
      </span>
      {game.achievement_progress && <AchievementCount progress={game.achievement_progress} />}
      {game.personal_rating ? (
        <span className="flex items-center gap-1">
          <span className="text-star" aria-hidden="true">
            {FILLED_STAR}
          </span>
          <span className="font-medium text-foreground">{game.personal_rating}</span>
        </span>
      ) : null}
      <span>{t('list.igdbRating', { rating: formatIgdbRating(game.game?.rating_average) })}</span>
      {ttb && <span>{t('list.ttb', ttb)}</span>}
    </div>
  );
}

function GameCard({
  game,
  isSelected,
  onSelectGame,
  gameReturn,
}: {
  game: UserGame;
  isSelected?: boolean;
  onSelectGame?: (id: string) => void;
  gameReturn?: GameReturn;
}) {
  return (
    <div
      data-user-game-id={game.id}
      className={cn(
        'relative flex scroll-m-4 gap-3 rounded-lg border bg-card p-3 cursor-pointer transition-colors hover:bg-accent has-[a:focus-visible]:outline-2 has-[a:focus-visible]:outline-offset-2 has-[a:focus-visible]:outline-ring',
        isSelected && 'border-primary bg-accent',
      )}
    >
      {onSelectGame && (
        <div className="flex items-start pt-0.5">
          <SelectCheckbox game={game} checked={isSelected} onSelect={onSelectGame} />
        </div>
      )}
      <GameCover game={game} className="h-16 w-12 shrink-0" />
      <div className="min-w-0 flex-1 space-y-1.5">
        <div className="flex items-center gap-2">
          <GameTitleLink game={game} gameReturn={gameReturn} />
          {game.is_loved && <LovedMark />}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <DlcBadge gameType={game.game?.igdb_game_type} />
          <VersionsBadge count={game.versions_owned} />
          <StatusLabel status={game.play_status} variant="chip" />
          <PlatformIconList platforms={game.platforms ?? []} size="sm" showLabels />
          <PoolIndicator pools={game.pools} />
        </div>
        <GameStatRow game={game} />
      </div>
    </div>
  );
}

function GameCardList({ games, selectedIds, onSelectGame, gameReturn }: GameListProps) {
  return (
    <div className="space-y-3">
      {games.map((game) => (
        <GameCard
          key={game.id}
          game={game}
          isSelected={selectedIds?.has(game.id)}
          onSelectGame={onSelectGame}
          gameReturn={gameReturn}
        />
      ))}
    </div>
  );
}

/**
 * The Achievements column's header. With the list's sort it sorts by
 * percentage unlocked, nearest 100% first; clicked again, it turns the order.
 */
function AchievementsHead({ sort }: { sort?: GameListSort }) {
  const { t } = useTranslation('games');
  const label = t('list.column.achievements');
  if (!sort) return <TableHead className="w-28 text-right">{label}</TableHead>;
  const active = sort.sortBy === 'achievement_pct';
  return (
    <TableHead
      className="w-28 text-right"
      aria-sort={active ? (sort.sortOrder === 'asc' ? 'ascending' : 'descending') : undefined}
    >
      <Button
        variant="ghost"
        size="sm"
        className="-mr-3 gap-1"
        onClick={() => (active ? sort.onSortOrderToggle() : sort.onSortByChange('achievement_pct'))}
      >
        {label}
        {active &&
          (sort.sortOrder === 'asc' ? (
            <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
          ) : (
            <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
          ))}
      </Button>
    </TableHead>
  );
}

function GameTable({
  games,
  isLoading,
  selectedIds,
  onSelectGame,
  gameReturn,
  sort,
}: GameListProps) {
  const { t } = useTranslation('games');
  return (
    <Table>
      <TableHeader>
        <TableRow>
          {onSelectGame && <TableHead className="w-12" />}
          <TableHead className="w-16">{t('list.column.cover')}</TableHead>
          <TableHead>{t('list.column.title')}</TableHead>
          <TableHead className="w-32">{t('list.column.status')}</TableHead>
          <TableHead className="w-36">{t('list.column.platforms')}</TableHead>
          <TableHead className="w-20 text-right">{t('list.column.hours')}</TableHead>
          <AchievementsHead sort={sort} />
          <TableHead className="w-36 text-right">{t('list.column.timeToBeat')}</TableHead>
          <TableHead className="w-20 text-right">{t('list.column.rating')}</TableHead>
          <TableHead className="w-20 text-right">{t('list.column.igdb')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {isLoading ? (
          <TableSkeleton withSelection={!!onSelectGame} />
        ) : (
          games.map((game) => {
            const isSelected = selectedIds?.has(game.id);
            const ttb = ttbTimes(game.game);

            return (
              <TableRow
                key={game.id}
                data-user-game-id={game.id}
                className={cn(
                  'relative scroll-m-4 cursor-pointer has-[a:focus-visible]:outline-2 has-[a:focus-visible]:-outline-offset-2 has-[a:focus-visible]:outline-ring',
                  isSelected && 'bg-accent',
                )}
              >
                {onSelectGame && (
                  <TableCell>
                    <SelectCheckbox game={game} checked={isSelected} onSelect={onSelectGame} />
                  </TableCell>
                )}
                <TableCell>
                  <GameCover game={game} className="h-12 w-9" />
                </TableCell>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <GameTitleLink game={game} gameReturn={gameReturn} className="max-w-xs" />
                    <DlcBadge gameType={game.game?.igdb_game_type} />
                    <VersionsBadge count={game.versions_owned} />
                    {game.is_loved && <LovedMark />}
                    <PoolIndicator pools={game.pools} />
                  </div>
                </TableCell>
                <TableCell>
                  <StatusLabel status={game.play_status} variant="chip" />
                </TableCell>
                <TableCell>
                  <PlatformIconList platforms={game.platforms ?? []} size="sm" showLabels />
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatHoursPlayed(game.hours_played)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {game.achievement_progress ? (
                    <AchievementCount progress={game.achievement_progress} showTrophy={false} />
                  ) : (
                    <span className="text-muted-foreground">—</span>
                  )}
                </TableCell>
                <TableCell className="text-right tabular-nums whitespace-nowrap text-body-sm text-muted-foreground">
                  {ttb ? t('ttb', ttb) : '—'}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {game.personal_rating ? (
                    <span className="inline-flex items-center gap-1">
                      <span className="text-star" aria-hidden="true">
                        {FILLED_STAR}
                      </span>
                      <span className="font-medium">{game.personal_rating}</span>
                    </span>
                  ) : (
                    <span className="text-muted-foreground">-</span>
                  )}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatIgdbRating(game.game?.rating_average)}
                </TableCell>
              </TableRow>
            );
          })
        )}
      </TableBody>
    </Table>
  );
}

export function GameList({
  games,
  isLoading,
  selectedIds,
  onSelectGame,
  gameReturn,
  sort,
}: GameListProps) {
  const { t } = useTranslation('games');
  const isCompact = useMediaQuery(COMPACT_QUERY);

  if (!isLoading && games.length === 0) {
    return (
      <div className="text-center py-12 text-muted-foreground">
        <p>{t('grid.empty')}</p>
        <p className="text-sm">{t('grid.emptyHint')}</p>
      </div>
    );
  }

  if (isCompact) {
    if (isLoading) {
      return <CardSkeleton />;
    }
    return (
      <GameCardList
        games={games}
        selectedIds={selectedIds}
        onSelectGame={onSelectGame}
        gameReturn={gameReturn}
      />
    );
  }

  return (
    <GameTable
      games={games}
      isLoading={isLoading}
      selectedIds={selectedIds}
      onSelectGame={onSelectGame}
      gameReturn={gameReturn}
      sort={sort}
    />
  );
}
