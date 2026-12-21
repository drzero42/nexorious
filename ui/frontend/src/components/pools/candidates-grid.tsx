import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { SortableContext, rectSortingStrategy } from '@dnd-kit/sortable';
import { Button } from '@/components/ui/button';
import { ArrowUpToLine, X } from 'lucide-react';
import { SortablePoolCard, ZoneDroppable } from './pool-dnd';
import { ZONE_DROPPABLE_ID } from '@/lib/pool-dnd';
import type { UserGame } from '@/types';
import type { GameReturn } from '@/lib/game-return';
import type { SortField, SortOrder } from '@/lib/sort-options';
import { sortByAchievements } from '@/lib/achievements';

interface CandidatesGridProps {
  candidates: UserGame[];
  sortBy: SortField;
  sortOrder: SortOrder;
  onPromote: (userGameId: string) => void;
  onRemove: (userGameId: string) => void;
  /** Where an opened game's Back button leads. */
  gameReturn: GameReturn;
}

/** Mirror the library's field semantics for the client-side sort. */
function compare(a: UserGame, b: UserGame, field: SortField): number {
  switch (field) {
    case 'title':
      return (a.game?.title ?? '').localeCompare(b.game?.title ?? '');
    case 'created_at':
      return new Date(a.created_at).getTime() - new Date(b.created_at).getTime();
    case 'howlongtobeat_main':
      return (a.game?.howlongtobeat_main ?? 0) - (b.game?.howlongtobeat_main ?? 0);
    case 'personal_rating':
      return (a.personal_rating ?? 0) - (b.personal_rating ?? 0);
    case 'release_date':
      return (
        new Date(a.game?.release_date ?? 0).getTime() -
        new Date(b.game?.release_date ?? 0).getTime()
      );
    case 'hours_played':
      return a.hours_played - b.hours_played;
    case 'rating_average':
      return (a.game?.rating_average ?? 0) - (b.game?.rating_average ?? 0);
    case 'achievement_pct':
    case 'achievements_missing':
      // Sorted by sortByAchievements, which keeps games without progress last.
      return 0;
  }
}

export function CandidatesGrid({
  candidates,
  sortBy,
  sortOrder,
  onPromote,
  onRemove,
  gameReturn,
}: CandidatesGridProps) {
  const { t } = useTranslation('collections');
  const sorted = useMemo(() => {
    if (sortBy === 'achievement_pct' || sortBy === 'achievements_missing') {
      return sortByAchievements(candidates, sortBy, sortOrder);
    }
    const arr = [...candidates];
    arr.sort((a, b) => {
      const c = compare(a, b, sortBy);
      return sortOrder === 'asc' ? c : -c;
    });
    return arr;
  }, [candidates, sortBy, sortOrder]);

  return (
    <ZoneDroppable id={ZONE_DROPPABLE_ID.candidates} className="min-h-24 p-1">
      {candidates.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('candidates.empty')}</p>
      ) : (
        <SortableContext items={sorted.map((g) => g.id)} strategy={rectSortingStrategy}>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
            {sorted.map((game) => (
              <SortablePoolCard
                key={game.id}
                game={game}
                gameReturn={gameReturn}
                actions={
                  <div className="flex items-center justify-between">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => onPromote(game.id)}
                      aria-label={t('candidates.promote')}
                    >
                      <ArrowUpToLine className="h-4 w-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => onRemove(game.id)}
                      aria-label={t('candidates.remove')}
                    >
                      <X className="h-4 w-4 text-destructive" />
                    </Button>
                  </div>
                }
              />
            ))}
          </div>
        </SortableContext>
      )}
    </ZoneDroppable>
  );
}
