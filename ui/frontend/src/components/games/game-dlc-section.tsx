import { Link } from '@tanstack/react-router';
import { Gamepad2, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { StatusLabel } from '@/components/games/status-label';
import { resolveImageUrl } from '@/lib/game-utils';
import type { GameDlc, GameDlcInfo } from '@/types';

function DlcCover({ dlc }: { dlc: GameDlc }) {
  const url = resolveImageUrl(dlc.cover_art_url);
  return (
    <div className="aspect-[3/4] w-full overflow-hidden rounded-md bg-tile text-tile-foreground shadow-[inset_0_0_0_1px_var(--edge)]">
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

function DlcCard({ dlc }: { dlc: GameDlc }) {
  const { t } = useTranslation('games');
  const entry = dlc.library;
  return (
    <li aria-label={dlc.title} className="flex min-w-0 flex-col gap-2">
      {entry ? (
        <Link
          to="/games/$id"
          params={{ id: entry.user_game_id }}
          className="flex min-w-0 flex-col gap-2 rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        >
          <DlcCover dlc={dlc} />
          <span className="line-clamp-2 text-sm font-medium break-words">{dlc.title}</span>
        </Link>
      ) : (
        <>
          <DlcCover dlc={dlc} />
          <span className="line-clamp-2 text-sm font-medium break-words">{dlc.title}</span>
        </>
      )}
      {entry ? (
        entry.is_wishlisted ? (
          <span className="text-caption text-muted-foreground">{t('card.wishlisted')}</span>
        ) : (
          <StatusLabel status={entry.play_status} className="text-caption" />
        )
      ) : (
        <Button asChild variant="outline" size="sm" className="self-start">
          <Link
            to="/games/add/confirm"
            search={{ igdb_id: String(dlc.igdb_id) }}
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

/**
 * A game's DLC as cards: a DLC in the library links to its page and shows its
 * play status, one not in the library links to adding it. Renders nothing
 * when the game has no DLC.
 */
export function GameDlcSection({ info }: { info: GameDlcInfo }) {
  const { t } = useTranslation('games');
  if (info.dlc.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('dlc.heading')}</h2>
        {!info.igdb_listed && (
          <p className="text-caption text-muted-foreground">{t('dlc.libraryOnly')}</p>
        )}
      </CardHeader>
      <CardContent>
        <ul className="grid grid-cols-3 gap-3 sm:grid-cols-4 lg:grid-cols-5">
          {info.dlc.map((dlc) => (
            <DlcCard key={dlc.igdb_id} dlc={dlc} />
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}

/**
 * "DLC of <game>": the link from a DLC's page to its parent game, its page
 * when the parent is in the library, else adding it.
 */
export function ParentGameLink({ parent }: { parent: NonNullable<GameDlcInfo['parent']> }) {
  const { t } = useTranslation('games');
  const title = parent.title ?? t('dlc.baseGame');
  const className =
    'font-medium underline underline-offset-2 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none';
  return (
    <p className="text-sm text-foreground/85">
      {t('dlc.dlcOf')}{' '}
      {parent.library ? (
        <Link to="/games/$id" params={{ id: parent.library.user_game_id }} className={className}>
          {title}
        </Link>
      ) : (
        <Link
          to="/games/add/confirm"
          search={{ igdb_id: String(parent.igdb_id) }}
          className={className}
        >
          {title}
        </Link>
      )}
    </p>
  );
}
