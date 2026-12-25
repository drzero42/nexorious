import type { ReactNode } from 'react';
import { GameCard } from '@/components/games/game-card';
import type { UserGame } from '@/types';

interface GameShelfProps {
  /** The section title (an h2) and what goes beside it. */
  header: ReactNode;
  games: UserGame[];
}

/** A dashboard section of cover tiles in one scrolling row. */
export function GameShelf({ header, games }: GameShelfProps) {
  return (
    <section className="mb-8 space-y-3">
      {header}

      {/* One row of fixed-width tiles; it scrolls (with snap) inside itself, so
          the page never scrolls sideways. */}
      <ul className="flex snap-x snap-mandatory gap-4 overflow-x-auto overscroll-x-contain pb-3">
        {games.map((game) => (
          <li key={game.id} className="w-40 shrink-0 snap-start">
            <GameCard game={game} hidePools />
          </li>
        ))}
      </ul>
    </section>
  );
}
