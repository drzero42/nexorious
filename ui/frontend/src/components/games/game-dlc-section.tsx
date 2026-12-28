import * as React from 'react';
import { Link } from '@tanstack/react-router';
import { Gamepad2, Loader2, PackagePlus, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { StatusLabel } from '@/components/games/status-label';
import { PlatformIconList } from '@/components/ui/platform-icon';
import { ApiErrorException } from '@/api/client';
import { useIGDBDlc } from '@/hooks';
import { useAllPlatforms } from '@/hooks/use-platforms';
import { resolveImageUrl } from '@/lib/game-utils';
import { setReturnToGame } from '@/lib/game-return';
import type { GameDlc, GameDlcInfo, IGDBGameCandidate } from '@/types';
import type { Platform } from '@/types/platform';

/** The game whose page links to another game's: the user's entry and its title. */
interface FromGame {
  userGameId: string;
  title: string;
}

/** A related game's cover on a game's page, or a placeholder without one. */
export function RelatedGameCover({ url: raw }: { url: string | null }) {
  const url = resolveImageUrl(raw);
  return (
    <div className="aspect-[3/4] w-full overflow-hidden rounded-lg bg-tile text-tile-foreground shadow-[inset_0_0_0_1px_var(--edge)]">
      {url ? (
        <img src={url} alt="" loading="lazy" className="h-full w-full object-cover object-center" />
      ) : (
        <div className="flex h-full w-full items-center justify-center">
          <Gamepad2 className="h-6 w-6" aria-hidden="true" />
        </div>
      )}
    </div>
  );
}

function DlcCard({
  dlc,
  from,
  platforms,
}: {
  dlc: GameDlc;
  from: FromGame;
  platforms: Platform[] | undefined;
}) {
  const { t } = useTranslation('games');
  const entry = dlc.library;
  // The platform icons the library's cards show, for the DLC's copies.
  const copies = dlc.platforms.flatMap((name) => {
    const details = platforms?.find((p) => p.name === name);
    return details ? [{ platform: name, platform_details: details }] : [];
  });
  return (
    <li aria-label={dlc.title} className="flex min-w-0 flex-col gap-2">
      <Link
        to="/games/$id"
        params={{ id: entry.user_game_id }}
        onClick={() => setReturnToGame(from.userGameId, from.title)}
        className="flex min-w-0 flex-col gap-2 rounded-lg"
      >
        <RelatedGameCover url={dlc.cover_art_url} />
        <span className="line-clamp-2 text-sm font-medium break-words">{dlc.title}</span>
      </Link>
      {copies.length > 0 && <PlatformIconList platforms={copies} size="sm" showTooltips />}
      {entry.is_wishlisted ? (
        <span className="text-caption text-muted-foreground">{t('card.wishlisted')}</span>
      ) : (
        <StatusLabel status={entry.play_status} className="text-caption" />
      )}
    </li>
  );
}

/**
 * The DLC of a game that the user has added, as cards linking to each DLC's
 * page with its play status. Renders nothing when the user added none.
 */
export function GameDlcSection({ info, from }: { info: GameDlcInfo; from: FromGame }) {
  const { t } = useTranslation('games');
  const { data: platforms } = useAllPlatforms();
  if (info.dlc.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('dlc.heading')}</h2>
      </CardHeader>
      <CardContent>
        <ul className="grid grid-cols-3 gap-3 sm:grid-cols-4 lg:grid-cols-5">
          {info.dlc.map((dlc) => (
            <DlcCard key={dlc.igdb_id} dlc={dlc} from={from} platforms={platforms} />
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}

function releaseYear(date: string | undefined | null): string | null {
  if (!date) return null;
  const d = new Date(date);
  return isNaN(d.getTime()) ? null : String(d.getFullYear());
}

function IGDBDlcItem({ dlc, from }: { dlc: IGDBGameCandidate; from: FromGame }) {
  const { t } = useTranslation('games');
  const year = releaseYear(dlc.release_date);
  return (
    <li aria-label={dlc.title} className="flex items-center gap-3 py-2">
      <div className="w-12 shrink-0">
        <RelatedGameCover url={dlc.cover_art_url ?? null} />
      </div>
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium break-words">{dlc.title}</p>
        {year && <p className="text-caption text-muted-foreground">{year}</p>}
      </div>
      {dlc.user_game_id ? (
        <Button asChild variant="ghost" size="sm" className="shrink-0">
          <Link
            to="/games/$id"
            params={{ id: dlc.user_game_id }}
            onClick={() => setReturnToGame(from.userGameId, from.title)}
          >
            {dlc.user_game_is_wishlisted ? t('igdbSearch.inWishlist') : t('igdbSearch.inLibrary')}
          </Link>
        </Button>
      ) : (
        <Button asChild variant="outline" size="sm" className="shrink-0">
          <Link
            to="/games/add/confirm"
            search={{ igdb_id: String(dlc.igdb_id), dlc_of: from.userGameId }}
            aria-label={t('dlc.addName', { title: dlc.title })}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('dlc.add')}
          </Link>
        </Button>
      )}
    </li>
  );
}

function IGDBDlcList({ igdbId, open, from }: { igdbId: number; open: boolean; from: FromGame }) {
  const { t } = useTranslation('games');
  // A refetch counts as loading: the old list may mark a DLC removed since.
  const { data, isFetching, error } = useIGDBDlc(igdbId, open);
  if (isFetching) {
    return (
      <p className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
        <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
        {t('dlc.lookingUp')}
      </p>
    );
  }
  if (error) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        {error instanceof ApiErrorException && error.status === 503
          ? t('igdbSearch.unavailable')
          : t('dlc.lookupFailed')}
      </p>
    );
  }
  if (!data || data.length === 0) {
    return <p className="py-6 text-sm text-muted-foreground">{t('dlc.noneOnIGDB')}</p>;
  }
  return (
    <ul className="max-h-[60vh] divide-y divide-border overflow-y-auto">
      {data.map((dlc) => (
        <IGDBDlcItem key={dlc.igdb_id} dlc={dlc} from={from} />
      ))}
    </ul>
  );
}

/**
 * The Add DLC button and its dialog, which looks the game's DLC up on IGDB
 * when opened (never before), marks the ones the user added and offers the
 * rest through the add-game flow, which starts from the parent game's copies
 * (parentUserGameId, the user's entry for the game).
 */
export function AddDlcButton({
  igdbId,
  title,
  parentUserGameId,
}: {
  igdbId: number;
  title: string;
  parentUserGameId: string;
}) {
  const { t } = useTranslation('games');
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        <PackagePlus className="h-4 w-4" />
        {t('dlc.addDlc')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{t('dlc.addDlc')}</DialogTitle>
            <DialogDescription>{t('dlc.dialogDescription', { title })}</DialogDescription>
          </DialogHeader>
          <IGDBDlcList igdbId={igdbId} open={open} from={{ userGameId: parentUserGameId, title }} />
        </DialogContent>
      </Dialog>
    </>
  );
}

/**
 * "DLC of <game>": the link from a DLC's page to its parent game, its page
 * when the parent is in the library, else adding it. Without canAdd (no IGDB)
 * a parent not in the library is named without a link. from is the DLC whose
 * page this is, which the parent's back button returns to.
 */
export function ParentGameLink({
  parent,
  canAdd,
  from,
}: {
  parent: NonNullable<GameDlcInfo['parent']>;
  canAdd: boolean;
  from: FromGame;
}) {
  const { t } = useTranslation('games');
  const title = parent.title ?? t('dlc.baseGame');
  const className = 'font-medium underline underline-offset-2 hover:text-foreground';
  let name: React.ReactNode = <span className="font-medium">{title}</span>;
  if (parent.library) {
    name = (
      <Link
        to="/games/$id"
        params={{ id: parent.library.user_game_id }}
        onClick={() => setReturnToGame(from.userGameId, from.title)}
        className={className}
      >
        {title}
      </Link>
    );
  } else if (canAdd) {
    name = (
      <Link
        to="/games/add/confirm"
        search={{ igdb_id: String(parent.igdb_id) }}
        className={className}
      >
        {title}
      </Link>
    );
  }
  return (
    <p className="text-sm text-foreground/85">
      {t('dlc.dlcOf')} {name}
    </p>
  );
}
