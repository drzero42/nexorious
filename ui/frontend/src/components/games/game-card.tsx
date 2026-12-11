import { useStatusLabels } from '@/hooks/use-status-labels';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Checkbox } from '@/components/ui/checkbox';
import { PlatformIconList } from '@/components/ui/platform-icon';
import type { UserGame } from '@/types';
import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Timer, Gamepad2, Trophy } from 'lucide-react';
import { cn } from '@/lib/utils';
import {
  ttbTimes,
  formatIgdbRating,
  formatHoursPlayed,
  getCoverUrl,
  bestAchievementProgress,
} from '@/lib/game-utils';
import { statusColors } from '@/lib/play-status';
import { setGameReturn, type GameReturn } from '@/lib/game-return';

// Decorative glyphs, not text: kept out of the catalog.
const FILLED_STAR = '\u2605';
const EMPTY_STAR = '\u2606';

export interface GameCardProps {
  game: UserGame;
  selected?: boolean;
  onSelect?: (id: string) => void;
  /** Where the game page's Back button leads; recorded when the game is opened. */
  gameReturn?: GameReturn;
  /** Optional action row rendered below the card body (e.g. "+ add" / "promote"). */
  actionsSlot?: ReactNode;
  /** A control shown over the cover's top-left corner (e.g. a drag handle). */
  handleSlot?: ReactNode;
  /** Render without a link to the game (e.g. the copy that follows a drag). */
  preview?: boolean;
  /** Extra classes merged onto the card root (e.g. a grab cursor for drag zones). */
  className?: string;
  /**
   * Suppress the "Wishlisted" badge. Set on the Wishlist page, where every card
   * is wishlisted so the badge is redundant noise; pools leave it on to mark
   * wishlisted-unowned members among owned games.
   */
  hideWishlistBadge?: boolean;
}

export function GameCard({
  game,
  selected,
  onSelect,
  gameReturn,
  actionsSlot,
  handleSlot,
  preview,
  className,
  hideWishlistBadge,
}: GameCardProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  const coverUrl = getCoverUrl(game);
  const achievements = bestAchievementProgress(game.platforms);
  const ttb = ttbTimes(game.game);
  const title = game.game?.title ?? t('unknownGame');

  // The title is the card's link to the game; its ::after stretches over the
  // whole card so a click anywhere opens the game. The checkbox, the handle and
  // the action row sit above it (z-10) as its siblings, never inside it.
  return (
    <Card
      className={cn(
        'relative overflow-hidden cursor-pointer transition-all hover:shadow-lg group has-[a:focus-visible]:ring-2 has-[a:focus-visible]:ring-ring',
        selected && 'ring-2 ring-primary',
        className,
      )}
    >
      {/* Cover image */}
      <div className="aspect-[3/4] relative bg-muted">
        {coverUrl ? (
          <img
            src={coverUrl}
            alt={game.game?.title ?? t('card.coverAlt')}
            style={{ width: '100%', height: '100%', objectFit: 'cover' }}
            className="object-cover group-hover:scale-105 transition-transform duration-300"
            loading="lazy"
          />
        ) : (
          <div className="w-full h-full flex items-center justify-center text-muted-foreground">
            <div className="text-center">
              <svg
                className="mx-auto h-12 w-12 text-muted-foreground/50"
                fill="none"
                viewBox="0 0 24 24"
                stroke="currentColor"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth={2}
                  d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"
                />
              </svg>
              <p className="mt-2 text-sm">{t('card.noCover')}</p>
            </div>
          </div>
        )}

        {/* Selection checkbox */}
        {onSelect && (
          <div className="absolute top-2 left-2 z-10">
            <Checkbox
              checked={selected}
              onCheckedChange={() => onSelect(game.id)}
              aria-label={t('card.select', { title })}
              className="bg-background/80 backdrop-blur-sm"
            />
          </div>
        )}

        {handleSlot && <div className="absolute top-2 left-2 z-10">{handleSlot}</div>}

        {/* Bottom-left badge: a "Wishlisted" marker for wishlisted entries (shown
            in pools among owned games; hidden on the Wishlist page), otherwise the
            play status. */}
        {game.is_wishlisted ? (
          !hideWishlistBadge && (
            <div className="absolute bottom-2 left-2">
              <Badge variant="secondary" className="text-xs">
                {t('card.wishlisted')}
              </Badge>
            </div>
          )
        ) : (
          <div className="absolute bottom-2 left-2">
            <Badge className={cn('text-white border-0', statusColors[game.play_status])}>
              {playStatusLabel(game.play_status)}
            </Badge>
          </div>
        )}

        {/* Loved indicator */}
        {game.is_loved && (
          <div className="absolute top-2 right-2 z-10">
            <span className="inline-flex items-center justify-center w-6 h-6 rounded-full bg-red-100 text-red-600 dark:bg-red-950 dark:text-red-400 text-sm">
              &#9829;
            </span>
          </div>
        )}
      </div>

      <CardContent className="p-3">
        <h3 className="font-medium truncate" title={title}>
          {preview ? (
            title
          ) : (
            <Link
              to="/games/$id"
              params={{ id: game.id }}
              onClick={() => {
                if (gameReturn) setGameReturn(gameReturn);
              }}
              className="cursor-[inherit] outline-none after:absolute after:inset-0"
            >
              {title}
            </Link>
          )}
        </h3>
        {game.platforms && game.platforms.length > 0 && (
          <div className="relative z-10 mt-1 w-fit">
            <PlatformIconList platforms={game.platforms} size="sm" showTooltips />
          </div>
        )}
        <div className="flex items-center justify-between mt-2">
          {game.personal_rating ? (
            <div className="flex items-center space-x-1">
              <span className="text-yellow-400">{FILLED_STAR}</span>
              <span className="text-sm font-medium">{game.personal_rating}</span>
            </div>
          ) : (
            <div className="flex items-center space-x-1 text-muted-foreground">
              <span>{EMPTY_STAR}</span>
            </div>
          )}
          {game.game?.rating_average != null && (
            <div className="flex items-center gap-1 text-muted-foreground">
              <Gamepad2 className="h-3 w-3" />
              <span className="text-sm font-medium text-foreground">
                {formatIgdbRating(game.game.rating_average)}
              </span>
            </div>
          )}
          <span className="text-sm text-muted-foreground">
            {formatHoursPlayed(game.hours_played)}
          </span>
        </div>
        {ttb && (
          <div className="flex items-center gap-1 text-xs text-muted-foreground mt-1">
            <Timer className="h-3 w-3" />
            <span>{t('ttb', ttb)}</span>
          </div>
        )}
        {achievements && (
          <div className="flex items-center gap-1 text-xs text-muted-foreground mt-1">
            <Trophy className="h-3 w-3" />
            <span>
              {achievements.unlocked}/{achievements.total}
            </span>
          </div>
        )}

        {/* Actions slot (e.g. promote / remove buttons) */}
        {actionsSlot && <div className="relative z-10 mt-2">{actionsSlot}</div>}
      </CardContent>
    </Card>
  );
}
