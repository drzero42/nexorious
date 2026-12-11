import type { KeyboardEventHandler, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useSortable } from '@dnd-kit/sortable';
import { useDroppable } from '@dnd-kit/core';
import { CSS } from '@dnd-kit/utilities';
import { GripVertical } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { GameCard } from '@/components/games/game-card';
import { cn } from '@/lib/utils';
import type { UserGame } from '@/types';
import type { GameReturn } from '@/lib/game-return';

interface SortablePoolCardProps {
  game: UserGame;
  /** Where the game page's Back button leads; recorded when the game is opened. */
  gameReturn: GameReturn;
  /** Per-card action row (promote / demote / remove / add). */
  actions?: ReactNode;
  /** Marks the on-deck card in the queue with a "Play Next" badge. */
  playNext?: boolean;
  /** Extra classes for the draggable wrapper (e.g. a fixed width in the queue). */
  className?: string;
}

/**
 * A draggable game card. A pointer or touch drag can start anywhere on the card
 * (the grab cursor signals it); a plain click still opens the game because the
 * DndContext's sensors only start a drag after a small move / press-and-hold.
 *
 * The wrapper only listens for pointer and touch events and is no control
 * itself. The drag handle (keyboard drag, dnd-kit's button role and
 * instructions), the link to the game and the actions are siblings, so no
 * interactive element sits inside another.
 */
export function SortablePoolCard({
  game,
  gameReturn,
  actions,
  playNext,
  className,
}: SortablePoolCardProps) {
  const { t } = useTranslation(['collections', 'games']);
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: game.id });
  // Keyboard drags start from the handle only: on the wrapper, Enter on the
  // game's link would start one instead of opening the game.
  const { onKeyDown, ...pointerListeners } = listeners ?? {};
  const handleKeyDown = onKeyDown as KeyboardEventHandler<HTMLButtonElement> | undefined;
  const title = game.game?.title ?? t('unknownGame', { ns: 'games' });
  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn(isDragging && 'opacity-50', className)}
      {...pointerListeners}
    >
      {playNext && (
        <Badge className="mb-1 w-full justify-center" variant="default">
          {t('queue.playNext')}
        </Badge>
      )}
      <GameCard
        game={game}
        gameReturn={gameReturn}
        actionsSlot={actions}
        handleSlot={
          <button
            type="button"
            ref={setActivatorNodeRef}
            {...attributes}
            onKeyDown={handleKeyDown}
            aria-label={t('poolDetail.moveGame', { title })}
            className="flex h-7 w-7 cursor-grab items-center justify-center rounded-md bg-background/80 text-foreground backdrop-blur-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing"
          >
            <GripVertical className="h-4 w-4" />
          </button>
        }
        className="cursor-grab active:cursor-grabbing"
      />
    </div>
  );
}

interface ZoneDroppableProps {
  id: string;
  className?: string;
  children: ReactNode;
}

/** Drop target wrapping a zone's content; highlights while a drag hovers it. */
export function ZoneDroppable({ id, className, children }: ZoneDroppableProps) {
  const { setNodeRef, isOver } = useDroppable({ id });
  return (
    <div
      ref={setNodeRef}
      className={cn(
        'rounded-md transition-colors',
        isOver && 'bg-accent/40 ring-2 ring-primary/40',
        className,
      )}
    >
      {children}
    </div>
  );
}
