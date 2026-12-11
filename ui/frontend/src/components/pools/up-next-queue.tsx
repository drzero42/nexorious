import { useTranslation } from 'react-i18next';
import { SortableContext, horizontalListSortingStrategy } from '@dnd-kit/sortable';
import { Button } from '@/components/ui/button';
import { ArrowUpToLine, ArrowDownFromLine, X } from 'lucide-react';
import { SortablePoolCard, ZoneDroppable } from './pool-dnd';
import { ZONE_DROPPABLE_ID } from '@/lib/pool-dnd';
import { demoteFromQueue, setOnDeck } from '@/lib/pool-queue';
import type { UserGame } from '@/types';
import type { GameReturn } from '@/lib/game-return';

interface UpNextQueueProps {
  queue: UserGame[];
  /** Declarative: the new ordered queue ids after any reorder/demote/on-deck op. */
  onSetQueue: (ids: string[]) => void;
  /** Remove from the pool entirely (calls removePoolGame, not setQueue). */
  onRemove: (userGameId: string) => void;
  /** Where an opened game's Back button leads. */
  gameReturn: GameReturn;
}

export function UpNextQueue({ queue, onSetQueue, onRemove, gameReturn }: UpNextQueueProps) {
  const { t } = useTranslation('collections');
  const ids = queue.map((g) => g.id);

  return (
    <ZoneDroppable id={ZONE_DROPPABLE_ID.queue} className="min-h-24 p-1">
      {queue.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('queue.empty')}</p>
      ) : (
        <SortableContext items={ids} strategy={horizontalListSortingStrategy}>
          <div className="flex gap-3 overflow-x-auto pb-2">
            {queue.map((game, i) => (
              <SortablePoolCard
                key={game.id}
                game={game}
                gameReturn={gameReturn}
                playNext={i === 0}
                className="w-40 shrink-0"
                actions={
                  <div className="flex items-center justify-between">
                    {i !== 0 && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => onSetQueue(setOnDeck(ids, game.id))}
                        aria-label={t('queue.setPlayNext')}
                      >
                        <ArrowUpToLine className="h-4 w-4" />
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => onSetQueue(demoteFromQueue(ids, game.id))}
                      aria-label={t('queue.demote')}
                    >
                      <ArrowDownFromLine className="h-4 w-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => onRemove(game.id)}
                      aria-label={t('queue.remove')}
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
