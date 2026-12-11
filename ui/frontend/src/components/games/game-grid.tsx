import { GameCard } from './game-card';
import { Skeleton } from '@/components/ui/skeleton';
import { useTranslation } from 'react-i18next';
import type { UserGame } from '@/types';
import type { GameReturn } from '@/lib/game-return';

const gridClasses =
  'grid grid-cols-2 gap-x-3 gap-y-5 sm:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] sm:gap-x-4 sm:gap-y-6';

export interface GameGridProps {
  games: UserGame[];
  isLoading?: boolean;
  selectedIds?: Set<string>;
  onSelectGame?: (id: string) => void;
  /** Where the game page's Back button leads; recorded when a game is opened. */
  gameReturn?: GameReturn;
  /** Forwarded to each card; set on the Wishlist page to drop the redundant badge. */
  hideWishlistBadge?: boolean;
}

function GameCardSkeleton() {
  return (
    <div className="space-y-3">
      <Skeleton className="aspect-[3/4] w-full" />
      <Skeleton className="h-4 w-3/4" />
      <Skeleton className="h-3 w-1/2" />
    </div>
  );
}

export function GameGrid({
  games,
  isLoading,
  selectedIds,
  onSelectGame,
  gameReturn,
  hideWishlistBadge,
}: GameGridProps) {
  const { t } = useTranslation('games');
  if (isLoading) {
    return (
      <div className={gridClasses}>
        {Array.from({ length: 12 }).map((_, i) => (
          <GameCardSkeleton key={i} />
        ))}
      </div>
    );
  }

  if (games.length === 0) {
    return (
      <div className="text-center py-12 text-muted-foreground">
        <p>{t('grid.empty')}</p>
        <p className="text-sm">{t('grid.emptyHint')}</p>
      </div>
    );
  }

  return (
    <div className={gridClasses}>
      {games.map((game) => (
        <GameCard
          key={game.id}
          game={game}
          selected={selectedIds?.has(game.id)}
          onSelect={onSelectGame}
          gameReturn={gameReturn}
          hideWishlistBadge={hideWishlistBadge}
        />
      ))}
    </div>
  );
}
