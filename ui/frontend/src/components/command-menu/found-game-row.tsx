import { useTranslation } from 'react-i18next';
import { Gamepad2, Heart } from 'lucide-react';
import type { FoundGame } from '@/api/search';
import { DlcBadge } from '@/components/games/dlc-badge';
import { StatusLabel } from '@/components/games/status-label';
import { Badge } from '@/components/ui/badge';
import { PlatformIconList } from '@/components/ui/platform-icon';
import { resolveImageUrl } from '@/lib/game-utils';

/** A found game: enough to tell which one it is, and on what the user has it. */
export function FoundGameRow({ game }: { game: FoundGame }) {
  const { t } = useTranslation('games');
  const cover = resolveImageUrl(game.cover_art_url);
  const year = game.release_date?.slice(0, 4);

  return (
    <>
      <span className="flex h-12 w-9 shrink-0 items-center justify-center overflow-hidden rounded-sm bg-tile text-tile-foreground">
        {cover ? (
          <img src={cover} alt="" className="h-full w-full object-cover" loading="lazy" />
        ) : (
          <Gamepad2 aria-hidden="true" />
        )}
      </span>
      <span className="min-w-0 flex-1 space-y-1">
        <span className="flex items-center gap-2">
          <span className="truncate font-medium">{game.title}</span>
          {year && <span className="text-muted-foreground tabular-nums">{year}</span>}
          <DlcBadge gameType={game.igdb_game_type} />
        </span>
        <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
          {game.play_status && <StatusLabel status={game.play_status} />}
          {game.is_wishlisted ? (
            <Badge variant="secondary" className="gap-1">
              <Heart className="size-3!" aria-hidden="true" />
              {t('card.wishlisted')}
            </Badge>
          ) : (
            game.platforms.length > 0 && (
              <PlatformIconList
                platforms={game.platforms.map((p) => ({ platform_details: p }))}
                size="sm"
                showLabels
              />
            )
          )}
        </span>
      </span>
    </>
  );
}
