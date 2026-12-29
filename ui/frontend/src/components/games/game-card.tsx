import { Checkbox } from '@/components/ui/checkbox';
import { PlatformIconList } from '@/components/ui/platform-icon';
import type { UserGame } from '@/types';
import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Timer, Gamepad2, Heart } from 'lucide-react';
import { cn } from '@/lib/utils';
import { ttbTimes, formatIgdbRating, formatHoursPlayed, getCoverUrl } from '@/lib/game-utils';
import { StatusLabel } from '@/components/games/status-label';
import { AchievementCount } from '@/components/games/achievement-progress';
import { statusColor } from '@/lib/play-status';
import { setGameReturn, type GameReturn } from '@/lib/game-return';
import { PoolIndicator } from '@/components/games/pool-indicator';
import { DlcBadge } from '@/components/games/dlc-badge';
import { WishlistPrice } from '@/components/price-tracking/wishlist-price';
import { VersionsBadge } from '@/components/games/versions-badge';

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
  /**
   * Suppress the pool icon. Set on a pool's own page, which already shows each
   * game's place, and on the dashboard.
   */
  hidePools?: boolean;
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
  hidePools,
}: GameCardProps) {
  const { t } = useTranslation('games');
  const coverUrl = getCoverUrl(game);
  const achievements = game.achievement_progress;
  const ttb = ttbTimes(game.game);
  const title = game.game?.title ?? t('unknownGame');
  const showWishlisted = game.is_wishlisted && !hideWishlistBadge;
  const pools = hidePools ? undefined : game.pools;
  const hasPlatforms = game.platforms && game.platforms.length > 0;

  // The title is the tile's link to the game; its ::after stretches over the
  // whole tile so a click anywhere opens the game. The checkbox, the handle and
  // the action row sit above it (z-10) as its siblings, never inside it.
  return (
    <div
      data-user-game-id={game.id}
      className={cn(
        'group relative flex min-w-0 scroll-m-4 flex-col gap-2 cursor-pointer',
        className,
      )}
    >
      {/* Cover, with the play-status spine on its left edge */}
      <div
        className={cn(
          'relative aspect-[3/4] overflow-hidden rounded-lg bg-tile shadow-[inset_0_0_0_1px_var(--edge)]',
          'group-has-[a:focus-visible]:outline-2 group-has-[a:focus-visible]:outline-offset-2 group-has-[a:focus-visible]:outline-ring',
          selected && 'ring-2 ring-primary ring-offset-2 ring-offset-background',
        )}
      >
        {coverUrl ? (
          <img
            src={coverUrl}
            alt={game.game?.title ?? t('card.coverAlt')}
            style={{ width: '100%', height: '100%', objectFit: 'cover' }}
            className="object-cover"
            loading="lazy"
          />
        ) : (
          <NoCoverTile title={title} />
        )}

        {!game.is_wishlisted && (
          <span
            aria-hidden="true"
            className="absolute inset-y-0 left-0 w-[5px]"
            style={{ backgroundColor: statusColor(game.play_status) }}
          />
        )}

        {/* Selection checkbox: shown on hover, on focus and once selected; on
            touch screens (no hover) always. */}
        {onSelect && (
          <div
            className={cn(
              'absolute top-2 left-2.5 z-10 flex h-6 w-6 items-center justify-center rounded-md bg-background/85 backdrop-blur-sm transition-opacity',
              selected
                ? 'opacity-100'
                : 'opacity-0 group-hover:opacity-100 focus-within:opacity-100 [@media(hover:none)]:opacity-100',
            )}
          >
            <Checkbox
              checked={selected}
              onCheckedChange={() => onSelect(game.id)}
              aria-label={t('card.select', { title })}
            />
          </div>
        )}

        {handleSlot && <div className="absolute top-2 left-2.5 z-10">{handleSlot}</div>}

        {/* Favourite: decorative, the link's name says it */}
        {game.is_loved && (
          <span
            aria-hidden="true"
            className="absolute top-2 right-2 inline-flex h-6 w-6 items-center justify-center rounded-full bg-background/85 text-destructive backdrop-blur-sm"
          >
            <Heart className="h-3.5 w-3.5 fill-current" />
            <span className="sr-only">&#9829;</span>
          </span>
        )}
      </div>

      <div className="min-w-0 space-y-1">
        <h3 className="line-clamp-2 text-sm font-semibold leading-5" title={title}>
          {preview ? (
            title
          ) : (
            <Link
              to="/games/$id"
              params={{ id: game.id }}
              data-list-link
              aria-label={game.is_loved ? t('card.favouriteName', { title }) : undefined}
              onClick={() => {
                if (gameReturn) setGameReturn(gameReturn);
              }}
              className="cursor-[inherit] outline-none focus-visible:shadow-none after:absolute after:inset-0 group-hover:underline"
            >
              {title}
            </Link>
          )}
        </h3>
        {(hasPlatforms || (pools && pools.length > 0)) && (
          // The row spans the card, so it lets clicks through to the title link
          // except on its icons; the pool icon sits apart from the platforms.
          <div className="pointer-events-none relative z-10 flex items-center gap-1">
            {hasPlatforms && (
              <PlatformIconList
                platforms={game.platforms}
                size="sm"
                showTooltips
                className="pointer-events-auto"
              />
            )}
            <PoolIndicator pools={pools} align="end" className="pointer-events-auto ml-auto" />
          </div>
        )}

        {/* Meta row 1: status (or the wishlist marker) and hours */}
        <div className="flex items-center justify-between gap-2 text-body-sm text-muted-foreground tabular-nums">
          <span className="flex min-w-0 items-center gap-1.5">
            <DlcBadge gameType={game.game?.igdb_game_type} />
            <VersionsBadge count={game.versions_owned} />
            {game.is_wishlisted ? (
              showWishlisted && (
                <span className="font-medium text-foreground">{t('card.wishlisted')}</span>
              )
            ) : (
              <StatusLabel status={game.play_status} className="min-w-0 truncate" />
            )}
          </span>
          <span className="shrink-0">{formatHoursPlayed(game.hours_played)}</span>
        </div>

        {/* Meta row 2: personal rating, IGDB rating, main-story time to beat */}
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-body-sm text-muted-foreground tabular-nums">
          {game.personal_rating ? (
            <span className="flex items-center gap-1">
              <span className="text-star" aria-hidden="true">
                {FILLED_STAR}
              </span>
              <span className="font-medium text-foreground">{game.personal_rating}</span>
            </span>
          ) : (
            <span>
              <span aria-hidden="true">{EMPTY_STAR}</span>
              <span className="sr-only">{t('card.notRated')}</span>
            </span>
          )}
          {game.game?.rating_average != null && (
            <span className="flex items-center gap-1">
              <Gamepad2 className="h-3 w-3" aria-hidden="true" />
              <span className="font-medium text-foreground">
                {formatIgdbRating(game.game.rating_average)}
              </span>
            </span>
          )}
          {ttb && (
            <span className="flex items-center gap-1">
              <Timer className="h-3 w-3" aria-hidden="true" />
              <span>{t('ttb', ttb)}</span>
            </span>
          )}
          {achievements && <AchievementCount progress={achievements} />}
        </div>

        {game.price_summary && <WishlistPrice summary={game.price_summary} />}

        {/* Actions slot (e.g. promote / remove buttons) */}
        {actionsSlot && <div className="relative z-10 pt-1">{actionsSlot}</div>}
      </div>
    </div>
  );
}

// The logo's eight star dots, in its 100x100 coordinates.
const TILE_STARS: Array<[number, number, number]> = [
  [16, 18, 1.8],
  [34, 12, 1.4],
  [60, 16, 1.8],
  [82, 22, 1.4],
  [14, 44, 1.4],
  [86, 46, 1.8],
  [22, 60, 1.2],
  [78, 58, 1.2],
];

/** A night tile with the logo's stars and the title, for a game without a cover. */
function NoCoverTile({ title }: { title: string }) {
  return (
    <div className="relative h-full w-full bg-tile text-tile-foreground" aria-hidden="true">
      <svg
        className="absolute inset-0 h-full w-full"
        viewBox="0 0 100 133"
        preserveAspectRatio="xMidYMid slice"
      >
        <g fill="white" opacity="0.5">
          {TILE_STARS.map(([cx, cy, r]) => (
            <circle key={`${cx}-${cy}`} cx={cx} cy={cy} r={r} />
          ))}
        </g>
      </svg>
      <p className="absolute inset-x-3 bottom-3 line-clamp-4 break-words pl-1 text-heading-lg">
        {title}
      </p>
    </div>
  );
}
