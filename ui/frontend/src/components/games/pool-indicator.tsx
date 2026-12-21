import { useRef, useState, type PointerEvent } from 'react';
import { Link } from '@tanstack/react-router';
import { ListChecks } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { cn } from '@/lib/utils';
import type { UserGamePool } from '@/types';

export interface PoolIndicatorProps {
  pools?: UserGamePool[];
  className?: string;
  /** Which edge of the icon the popover lines up with. */
  align?: 'start' | 'end';
}

/**
 * A pool icon for a game in at least one pool; nothing for a game in none.
 * It opens a popover listing the game's pools in pool order with its place in
 * each (Play Next, Queue #n or Candidate), each linking to its pool. It sits
 * above the card's stretched title link, so a click opens the popover, never
 * the game. A mouse hovering the icon opens it too, and it stays open while the
 * pointer moves into it; touch opens it by tapping only.
 */
export function PoolIndicator({ pools, className, align = 'start' }: PoolIndicatorProps) {
  const { t } = useTranslation('games');
  const [open, setOpen] = useState(false);
  const closeTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  // Opened by hovering, not yet clicked: a click then keeps it open rather
  // than toggling it shut under the pointer.
  const openedByHover = useRef(false);
  if (!pools || pools.length === 0) return null;

  const hoverOpen = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse') return;
    clearTimeout(closeTimer.current);
    if (!open) openedByHover.current = true;
    setOpen(true);
  };
  const hoverClose = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse') return;
    clearTimeout(closeTimer.current);
    if (!openedByHover.current) return;
    closeTimer.current = setTimeout(() => setOpen(false), 150);
  };

  const placeLabel = (pool: UserGamePool) =>
    pool.queue_position == null
      ? t('card.pools.candidate')
      : pool.queue_position === 1
        ? t('card.pools.playNext')
        : t('card.pools.queuePlace', { place: pool.queue_position });

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (!next) openedByHover.current = false;
        setOpen(next);
      }}
    >
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          aria-label={t('card.pools.label', { count: pools.length })}
          onPointerEnter={hoverOpen}
          onPointerLeave={hoverClose}
          onClick={(e) => {
            if (openedByHover.current) {
              openedByHover.current = false;
              e.preventDefault();
            }
          }}
          className={cn('relative z-10 h-6 w-6 shrink-0', className)}
        >
          <ListChecks className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align={align}
        className="w-64 p-3"
        onPointerEnter={hoverOpen}
        onPointerLeave={hoverClose}
      >
        <p className="mb-2 text-body-sm font-medium">{t('card.pools.heading')}</p>
        <ul className="space-y-1.5">
          {pools.map((pool) => (
            <li key={pool.id} className="flex items-center gap-2 text-body-sm">
              {pool.color && (
                <span
                  aria-hidden="true"
                  className="h-2.5 w-2.5 shrink-0 rounded-full border"
                  style={{ backgroundColor: pool.color }}
                />
              )}
              <Link
                to="/pools/$id"
                params={{ id: pool.id }}
                className="min-w-0 flex-1 truncate hover:underline"
              >
                {pool.name}
              </Link>
              <span className="shrink-0 text-muted-foreground">{placeLabel(pool)}</span>
            </li>
          ))}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
