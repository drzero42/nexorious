import { useTranslation } from 'react-i18next';
import { useActiveGames } from '@/hooks/use-games';
import { GameShelf } from './game-shelf';

/** The "now playing" shelf: the active games' cover tiles in one scrolling row. */
export function CurrentlyPlayingSection() {
  const { t } = useTranslation('games');
  const { data, isLoading } = useActiveGames();

  // Hide section if loading or no games
  if (isLoading || !data || data.items.length === 0) {
    return null;
  }

  return (
    <GameShelf
      header={<h2 className="text-heading-lg">{t('dashboard.currentlyPlaying')}</h2>}
      games={data.items}
    />
  );
}
