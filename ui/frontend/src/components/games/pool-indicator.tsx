import { Link } from '@tanstack/react-router';
import { ListChecks } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { cn } from '@/lib/utils';
import type { UserGamePool } from '@/types';

export interface PoolIndicatorProps {
  pools?: UserGamePool[];
  className?: string;
}

/**
 * A pool icon for a game in at least one pool; nothing for a game in none.
 * It opens a popover listing the game's pools in pool order with its place in
 * each (Play Next, Queue #n or Candidate), each linking to its pool. It sits
 * above the card's stretched title link, so a click opens the popover, never
 * the game.
 */
export function PoolIndicator({ pools, className }: PoolIndicatorProps) {
  const { t } = useTranslation('games');
  if (!pools || pools.length === 0) return null;

  const placeLabel = (pool: UserGamePool) =>
    pool.queue_position == null
      ? t('card.pools.candidate')
      : pool.queue_position === 1
        ? t('card.pools.playNext')
        : t('card.pools.queuePlace', { place: pool.queue_position });

  return (
    <Popover>
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label={t('card.pools.label', { count: pools.length })}
          title={t('card.pools.label', { count: pools.length })}
          className={cn(
            'relative z-10 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground',
            className,
          )}
        >
          <ListChecks className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-64 p-3">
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
