import * as React from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { StatusLabel } from '@/components/games/status-label';
import { RelatedGameCover } from '@/components/games/game-dlc-section';
import { useAllPlatforms, useAllStorefronts } from '@/hooks/use-platforms';
import { setReturnToGame } from '@/lib/game-return';
import type { GameVersionEntry, GameVersionsInfo } from '@/types';

/** The game whose page links to another game's: the user's entry and its title. */
interface FromGame {
  userGameId: string;
  title: string;
}

// IGDB's game type of a remaster (internal/enum.RemakeGameTypes); a remake is 8.
const REMASTER = 9;

/** Each of an entry's copies as "Platform / Storefront", by display name. */
function useCopyLabels(entry: GameVersionEntry): string[] {
  const { t } = useTranslation('games');
  const { data: platforms } = useAllPlatforms();
  const { data: storefronts } = useAllStorefronts();
  return entry.platforms.map(({ platform, storefront }) => {
    const p = platforms?.find((x) => x.name === platform)?.display_name ?? platform;
    if (!storefront) return p;
    const sf = storefronts?.find((x) => x.name === storefront)?.display_name ?? storefront;
    return t('platformSlashStorefront', { platform: p, storefront: sf });
  });
}

function VersionCard({ entry, from }: { entry: GameVersionEntry; from: FromGame }) {
  const copies = useCopyLabels(entry);
  return (
    <li aria-label={entry.title} className="flex min-w-0 flex-col gap-2">
      <Link
        to="/games/$id"
        params={{ id: entry.user_game_id }}
        onClick={() => setReturnToGame(from.userGameId, from.title)}
        className="flex min-w-0 flex-col gap-2 rounded-lg"
      >
        <RelatedGameCover url={entry.cover_art_url} />
        <span className="line-clamp-2 text-sm font-medium break-words">{entry.title}</span>
      </Link>
      {copies.map((label, i) => (
        <span key={i} className="text-caption text-muted-foreground break-words">
          {label}
        </span>
      ))}
      <StatusLabel status={entry.play_status} className="text-caption" />
    </li>
  );
}

function VersionsCard({
  heading,
  entries,
  from,
}: {
  heading: string;
  entries: GameVersionEntry[];
  from: FromGame;
}) {
  const id = React.useId();
  if (entries.length === 0) return null;
  return (
    <Card role="region" aria-labelledby={id}>
      <CardHeader>
        <h2 id={id} className="text-heading-md">
          {heading}
        </h2>
      </CardHeader>
      <CardContent>
        <ul className="grid grid-cols-3 gap-3 sm:grid-cols-4 lg:grid-cols-5">
          {entries.map((entry) => (
            <VersionCard key={entry.user_game_id} entry={entry} from={from} />
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}

/**
 * The user's other versions of a game, and their remakes and remasters of
 * it, each as cards linking to its page with where they have it and its play
 * status (#2018). Renders nothing when there are none.
 */
export function GameVersionsSection({ info, from }: { info: GameVersionsInfo; from: FromGame }) {
  const { t } = useTranslation('games');
  if (info.other_versions.length === 0 && info.remakes.length === 0) return null;
  return (
    <>
      <VersionsCard
        heading={t('versions.otherVersions')}
        entries={info.other_versions}
        from={from}
      />
      <VersionsCard heading={t('versions.remakes')} entries={info.remakes} from={from} />
    </>
  );
}

/**
 * "Remake of <game>" or "Remaster of <game>" on a remake's page: links to the
 * user's versions of the game it remakes, or when they have none, to that
 * game's IGDB page. Renders nothing when nothing names the game.
 */
export function RemakeOfLink({
  remakeOf,
  from,
}: {
  remakeOf: NonNullable<GameVersionsInfo['remake_of']>;
  from: FromGame;
}) {
  const { t } = useTranslation('games');
  const className = 'font-medium underline underline-offset-2 hover:text-foreground';
  let names: React.ReactNode;
  if (remakeOf.versions.length > 0) {
    names = remakeOf.versions.map((v, i) => (
      <React.Fragment key={v.user_game_id}>
        {i > 0 && ', '}
        <Link
          to="/games/$id"
          params={{ id: v.user_game_id }}
          onClick={() => setReturnToGame(from.userGameId, from.title)}
          className={className}
        >
          {v.title}
        </Link>
      </React.Fragment>
    ));
  } else if (remakeOf.title && remakeOf.igdb_slug) {
    names = (
      <a
        href={`https://www.igdb.com/games/${encodeURIComponent(remakeOf.igdb_slug)}`}
        target="_blank"
        rel="noopener noreferrer"
        className={className}
      >
        {remakeOf.title}
      </a>
    );
  } else if (remakeOf.title) {
    names = <span className="font-medium">{remakeOf.title}</span>;
  } else {
    return null;
  }
  return (
    <p className="text-sm text-foreground/85">
      {remakeOf.game_type === REMASTER ? t('versions.remasterOf') : t('versions.remakeOf')} {names}
    </p>
  );
}
