import { useTranslation } from 'react-i18next';
import { Badge } from '@/components/ui/badge';

// IGDB's game types that are DLC (internal/enum.DLCGameTypes), each with its
// label; an episode counts as a game of its own.
const DLC_LABEL_KEYS = { 1: 'card.dlc', 2: 'card.expansion' } as const;

/** Marks a DLC or an expansion by its IGDB game type; nothing for a game. */
export function DlcBadge({ gameType }: { gameType: number | null | undefined }) {
  const { t } = useTranslation('games');
  const key = gameType === 1 || gameType === 2 ? DLC_LABEL_KEYS[gameType] : undefined;
  if (!key) return null;
  return (
    <Badge variant="outline" className="shrink-0">
      {t(key)}
    </Badge>
  );
}
