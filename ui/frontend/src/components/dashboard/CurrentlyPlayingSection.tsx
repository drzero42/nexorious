import { useTranslation } from 'react-i18next';
import { GameCard } from '@/components/games/game-card';
import { useActiveGames } from '@/hooks/use-games';

/** The "now playing" shelf: the active games' cover tiles in one scrolling row. */
export function CurrentlyPlayingSection() {
  const { t } = useTranslation('games');
  const { data, isLoading } = useActiveGames();

  // Hide section if loading or no games
  if (isLoading || !data || data.items.length === 0) {
    return null;
  }

  return (
    <section className="mb-8 space-y-3">
      <h2 className="text-heading-lg">{t('dashboard.currentlyPlaying')}</h2>

      {/* One row of fixed-width tiles; it scrolls (with snap) inside itself, so
          the page never scrolls sideways. */}
      <ul className="flex snap-x snap-mandatory gap-4 overflow-x-auto overscroll-x-contain pb-3">
        {data.items.map((game) => (
          <li key={game.id} className="w-40 shrink-0 snap-start">
            <GameCard game={game} hidePools />
          </li>
        ))}
      </ul>
    </section>
  );
}
