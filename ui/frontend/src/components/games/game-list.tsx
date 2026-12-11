import { useStatusLabels } from '@/hooks/use-status-labels';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Badge } from '@/components/ui/badge';
import { Checkbox } from '@/components/ui/checkbox';
import { Skeleton } from '@/components/ui/skeleton';
import { PlatformIconList } from '@/components/ui/platform-icon';
import type { UserGame } from '@/types';
import { Link } from '@tanstack/react-router';
import { setGameReturn, type GameReturn } from '@/lib/game-return';
import { cn } from '@/lib/utils';
import { Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useMediaQuery } from '@/hooks';
import { ttbTimes, formatIgdbRating, formatHoursPlayed, getCoverUrl } from '@/lib/game-utils';
import { statusColors } from '@/lib/play-status';

// Below this width the data-dense table overflows the viewport, so we render a
// stacked card layout instead. `lg` (not `md`) because the sidebar reappears at
// `md`, leaving too little room for the full table on tablets.
const COMPACT_QUERY = '(max-width: 1023px)';

// Decorative glyphs, not text: kept out of the catalog.
const FILLED_STAR = '\u2605';

export interface GameListProps {
  games: UserGame[];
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

function GameCover({ game, className }: { game: UserGame; className?: string }) {
  const { t } = useTranslation('games');
  const coverUrl = getCoverUrl(game);
  return (
    <div className={cn('relative bg-muted rounded overflow-hidden', className)}>
      {coverUrl ? (
        <img
          src={coverUrl}
          alt={game.game?.title ?? t('card.coverAlt')}
          style={{ width: '100%', height: '100%', objectFit: 'cover' }}
          loading="lazy"
        />
      ) : (
        <div className="w-full h-full flex items-center justify-center text-muted-foreground text-xs">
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
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
      <span className="flex items-center gap-1">
        <Timer className="h-3 w-3" />
        {formatHoursPlayed(game.hours_played)}
      </span>
      {game.personal_rating ? (
        <span className="flex items-center gap-1">
          <span className="text-yellow-400">{FILLED_STAR}</span>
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
  const { playStatusLabel } = useStatusLabels();
  return (
    <div
      className={cn(
        'relative flex gap-3 rounded-lg border p-3 cursor-pointer transition-colors hover:bg-muted/50 has-[a:focus-visible]:ring-2 has-[a:focus-visible]:ring-ring',
        isSelected && 'bg-muted',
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
          {game.is_loved && <span className="text-red-500 text-sm">&#9829;</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge className={cn('text-white border-0', statusColors[game.play_status])}>
            {playStatusLabel(game.play_status)}
          </Badge>
          <PlatformIconList platforms={game.platforms ?? []} size="sm" showLabels />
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

function GameTable({ games, isLoading, selectedIds, onSelectGame, gameReturn }: GameListProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          {onSelectGame && <TableHead className="w-12" />}
          <TableHead className="w-16">{t('list.column.cover')}</TableHead>
          <TableHead>{t('list.column.title')}</TableHead>
          <TableHead className="w-28">{t('list.column.status')}</TableHead>
          <TableHead className="w-36">{t('list.column.platforms')}</TableHead>
          <TableHead className="w-20">{t('list.column.hours')}</TableHead>
          <TableHead className="w-32">{t('list.column.timeToBeat')}</TableHead>
          <TableHead className="w-20">{t('list.column.rating')}</TableHead>
          <TableHead className="w-20">{t('list.column.igdb')}</TableHead>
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
                className={cn(
                  'relative cursor-pointer has-[a:focus-visible]:outline-2 has-[a:focus-visible]:outline-ring',
                  isSelected && 'bg-muted',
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
                    {game.is_loved && <span className="text-red-500 text-sm">&#9829;</span>}
                  </div>
                </TableCell>
                <TableCell>
                  <Badge className={cn('text-white border-0', statusColors[game.play_status])}>
                    {playStatusLabel(game.play_status)}
                  </Badge>
                </TableCell>
                <TableCell>
                  <PlatformIconList platforms={game.platforms ?? []} size="sm" showLabels />
                </TableCell>
                <TableCell>
                  <span className="text-sm">{formatHoursPlayed(game.hours_played)}</span>
                </TableCell>
                <TableCell>
                  {ttb ? (
                    <div className="flex items-center gap-1 text-xs text-muted-foreground">
                      <Timer className="h-3 w-3" />
                      <span>{t('ttb', ttb)}</span>
                    </div>
                  ) : (
                    <span className="text-sm text-muted-foreground">—</span>
                  )}
                </TableCell>
                <TableCell>
                  {game.personal_rating ? (
                    <div className="flex items-center gap-1">
                      <span className="text-yellow-400">{FILLED_STAR}</span>
                      <span className="text-sm font-medium">{game.personal_rating}</span>
                    </div>
                  ) : (
                    <span className="text-sm text-muted-foreground">-</span>
                  )}
                </TableCell>
                <TableCell>
                  <span className="text-sm">{formatIgdbRating(game.game?.rating_average)}</span>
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
    />
  );
}
