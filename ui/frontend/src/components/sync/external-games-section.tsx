import { useEffect, useState } from 'react';
import { ChevronDown, ExternalLink, Search } from 'lucide-react';
import { useRouterState } from '@tanstack/react-router';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { cn } from '@/lib/utils';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { IGDBMatchDialog } from './igdb-match-dialog';
import { EditionChoice } from './edition-choice';
import {
  useExternalGames,
  useSkipExternalGame,
  useSkipExternalGames,
  useUnskipExternalGame,
  useUnskipExternalGames,
  useMatchExternalGame,
  useRetryFailedExternalGames,
  useRetryExternalGame,
} from '@/hooks/use-sync';
import { isOrphanActionRequired } from '@/api/sync';
import { useEditionLabel } from '@/hooks/use-edition-label';
import { useStorefront } from '@/hooks';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import type { ExternalGame, ExternalGameEdition, IGDBGameCandidate, SyncStorefront } from '@/types';

interface ExternalGamesSectionProps {
  storefront: SyncStorefront;
  isSyncing?: boolean;
}

/**
 * A Match request: to an entry's id (all editions) or to one edition's id.
 * game, edition and newTitle name what the keep-or-remove question is about.
 */
interface MatchRequest {
  id: string;
  igdbId: number;
  onlyThisEdition: boolean;
  game: ExternalGame;
  edition: ExternalGameEdition | null;
  newTitle: string;
}

/** The entry in the match dialog, and the edition chosen (null: all editions). */
interface Matching {
  game: ExternalGame;
  editionId: string | null;
}

/** A Skip or Unskip of an entry of more than one edition, waiting for the choice. */
interface EditionDecision {
  kind: 'skip' | 'unskip';
  game: ExternalGame;
}

function hasSeveralEditions(game: ExternalGame) {
  return game.editions.length > 1;
}

/**
 * OrphanQuestion names the games in the keep-or-remove question of a Rematch:
 * the library game of the current match is left with no copies, and the
 * chosen game is added either way.
 */
function OrphanQuestion({ req }: { req: MatchRequest }) {
  const { t } = useTranslation('sync');
  const editionLabel = useEditionLabel();
  const current = req.game.igdb_title ?? t('externalGames.orphan.currentFallback');
  const subject = req.edition
    ? t('externalGames.orphan.subjectWithEdition', {
        title: req.game.title,
        edition: editionLabel(req.edition),
      })
    : req.game.title;
  return (
    <AlertDialogHeader>
      <AlertDialogTitle>
        {req.game.igdb_title
          ? t('externalGames.orphan.title', { game: req.game.igdb_title })
          : t('externalGames.orphan.titleFallback')}
      </AlertDialogTitle>
      <AlertDialogDescription>
        {t('externalGames.orphan.description', { subject, newTitle: req.newTitle, current })}
        <span className="mt-2 block">
          {t('externalGames.orphan.addedEitherWay', { newTitle: req.newTitle })}
        </span>
      </AlertDialogDescription>
    </AlertDialogHeader>
  );
}

// GameTitle renders the storefront title, linking to the game's store page when
// a store URL is available so users can disambiguate same-named titles (e.g. the
// 1993 vs 2024 "Alone in the Dark"). Without one, an Epic game links to a search
// of the store for its title (#2009); otherwise it is plain text. When
// another entry has the same title, its platforms and the storefront's id of
// its representative go under the title to tell the two apart.
function GameTitle({ game, sameTitle = false }: { game: ExternalGame; sameTitle?: boolean }) {
  const { t } = useTranslation('sync');
  // The storefront's name is only needed to label a search link.
  const { data: storefront } = useStorefront(game.store_search_url ? game.storefront : undefined);
  const storefrontName = storefront?.display_name ?? game.storefront;
  const title = game.store_url ? (
    <a
      href={game.store_url}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 underline-offset-2 hover:underline"
    >
      {game.title}
      <ExternalLink className="h-3 w-3 text-muted-foreground" aria-hidden />
    </a>
  ) : game.store_search_url ? (
    <a
      href={game.store_search_url}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 underline-offset-2 hover:underline"
      aria-label={t('storeSearch', {
        ns: 'common',
        storefront: storefrontName,
        title: game.title,
      })}
    >
      {game.title}
      <Search className="h-3 w-3 text-muted-foreground" aria-hidden />
    </a>
  ) : (
    <>{game.title}</>
  );
  const editionLabel = useEditionLabel();
  if (!sameTitle) return title;
  return (
    <div>
      {title}
      <div className="text-xs text-muted-foreground">{editionLabel(game)}</div>
    </div>
  );
}

/** A game waiting for a match: its title, and the Find match and Skip buttons. */
function FindMatchRow({
  game,
  sameTitle,
  onFindMatch,
  onSkip,
  findMatchDisabled,
  skipDisabled,
}: {
  game: ExternalGame;
  sameTitle: boolean;
  onFindMatch: () => void;
  onSkip: () => void;
  findMatchDisabled: boolean;
  skipDisabled: boolean;
}) {
  const { t } = useTranslation('sync');
  return (
    <TableRow>
      <TableCell>
        <GameTitle game={game} sameTitle={sameTitle} />
      </TableCell>
      <TableCell className="text-right space-x-2">
        <Button size="sm" variant="outline" onClick={onFindMatch} disabled={findMatchDisabled}>
          {t('externalGames.findMatch')}
        </Button>
        <Button size="sm" variant="ghost" onClick={onSkip} disabled={skipDisabled}>
          {t('externalGames.skip')}
        </Button>
      </TableCell>
    </TableRow>
  );
}

// The note a choice of one edition gets where the decision will not last: a
// game without a decision takes the oldest same-title decision when the sync
// next works on it (ADR 0008).
function editionDecisionNote(decision: EditionDecision, t: TFunction<'sync'>): string | null {
  const unmatched = decision.game.resolved_igdb_id === null;
  if (decision.kind === 'unskip' && unmatched) {
    return t('externalGames.decision.unskip.unmatchedNote');
  }
  if (decision.kind === 'skip' && unmatched) {
    return t('externalGames.decision.skip.unmatchedNote');
  }
  return null;
}

interface EditionDecisionDialogProps {
  decision: EditionDecision;
  onCancel: () => void;
  onConfirm: (editionId: string | null) => void;
}

// EditionDecisionDialog asks, before a Skip or Unskip of an entry of more than
// one edition, whether it is for all editions (the default) or one alone.
function EditionDecisionDialog({ decision, onCancel, onConfirm }: EditionDecisionDialogProps) {
  const { t } = useTranslation('sync');
  const [editionId, setEditionId] = useState<string | null>(null);
  const note = editionId !== null ? editionDecisionNote(decision, t) : null;
  return (
    <AlertDialog
      open
      onOpenChange={(o) => {
        if (!o) onCancel();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {t(`externalGames.decision.${decision.kind}.title`, { title: decision.game.title })}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {t(`externalGames.decision.${decision.kind}.description`)}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <EditionChoice
          name={`${decision.kind}-edition`}
          editions={decision.game.editions}
          value={editionId}
          onChange={setEditionId}
        />
        {note && <p className="text-sm text-muted-foreground">{note}</p>}
        <AlertDialogFooter>
          <AlertDialogCancel onClick={onCancel}>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction onClick={() => onConfirm(editionId)}>
            {t(`externalGames.decision.${decision.kind}.confirm`)}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

// UnskipAllDialog asks before Unskip all, saying how many of games are added
// to the library now (those with a match) and how many wait for a sync.
function UnskipAllDialog({
  games,
  onCancel,
  onConfirm,
}: {
  games: ExternalGame[];
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation('sync');
  const matchedNow = games.filter((g) => g.resolved_igdb_id !== null).length;
  const unmatchedLater = games.length - matchedNow;
  return (
    <AlertDialog
      open
      onOpenChange={(o) => {
        if (!o) onCancel();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {t('externalGames.unskipAll.title', { count: games.length })}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {matchedNow > 0 && t('externalGames.unskipAll.matchedNow', { count: matchedNow })}
            {matchedNow > 0 && unmatchedLater > 0 && ' '}
            {unmatchedLater > 0 &&
              t('externalGames.unskipAll.unmatchedLater', { count: unmatchedLater })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={onCancel}>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm}>
            {t('externalGames.unskipAll.confirm', { count: games.length })}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export function ExternalGamesSection({ storefront, isSyncing = false }: ExternalGamesSectionProps) {
  const { data: games = [], isLoading } = useExternalGames(storefront, {
    refetchInterval: isSyncing ? 5000 : undefined,
  });
  const { mutate: skip, isPending: isSkipping } = useSkipExternalGame();
  const { mutate: skipRest, isPending: isSkippingRest } = useSkipExternalGames();
  const { mutate: unskip, isPending: isUnskipping } = useUnskipExternalGame();
  const { mutate: unskipAll, isPending: isUnskippingAll } = useUnskipExternalGames();
  const { mutate: match, isPending: isMatching } = useMatchExternalGame();
  const { mutate: retryAll, isPending: isRetryingAll } = useRetryFailedExternalGames();
  const {
    mutate: retryGame,
    isPending: isRetryingGame,
    variables: retryingGame,
  } = useRetryExternalGame();
  const retryingGameId = isRetryingGame ? retryingGame?.gameId : undefined;
  const hash = useRouterState({ select: (s) => s.location.hash });
  const { t } = useTranslation('sync');

  const [matching, setMatching] = useState<Matching | null>(null);
  const [pendingMatch, setPendingMatch] = useState<MatchRequest | null>(null);
  const [editionDecision, setEditionDecision] = useState<EditionDecision | null>(null);
  // The ids of the Pending Review entries Skip the rest asks about: those
  // shown when it was clicked, not ones that arrive while the dialog is open.
  const [skipRestIds, setSkipRestIds] = useState<string[] | null>(null);
  // The Skipped entries Unskip all asks about: those shown when it was
  // clicked, not ones skipped while the dialog is open.
  const [unskipAllGames, setUnskipAllGames] = useState<ExternalGame[] | null>(null);
  const [skippedOpen, setSkippedOpen] = useState(false);
  const [matchedOpen, setMatchedOpen] = useState(false);

  const needsReview = games.filter((g) => g.sync_status === 'needs_review');
  const failed = games.filter((g) => g.sync_status === 'failed');
  const unmatched = games.filter((g) => g.sync_status === 'unmatched');
  const skipped = games.filter((g) => g.sync_status === 'skipped');
  const matched = games.filter((g) => g.sync_status === 'matched');
  const titleCounts = new Map<string, number>();
  for (const g of games) titleCounts.set(g.title, (titleCounts.get(g.title) ?? 0) + 1);
  const sameTitle = (g: ExternalGame) => (titleCounts.get(g.title) ?? 0) > 1;

  // Initial hash navigation fires before the games query resolves, so the
  // browser can't find #needs-review on first paint. Re-trigger the scroll
  // once the section has rendered.
  useEffect(() => {
    if (hash === 'needs-review' && needsReview.length > 0) {
      document.getElementById('needs-review')?.scrollIntoView();
    }
  }, [hash, needsReview.length]);

  if (isLoading || games.length === 0) return null;

  function handleRetryGame(game: ExternalGame) {
    if (!game.failed_job_item_id) return;
    retryGame({ storefront, gameId: game.id, jobItemId: game.failed_job_item_id });
  }

  // sendMatch sends a Match; when the server asks what to do with a
  // library game it would leave with no storefront link, the keep-or-remove
  // question opens and the request is repeated with the answer.
  function sendMatch(req: MatchRequest, orphanAction?: 'keep' | 'remove') {
    match(
      {
        id: req.id,
        igdbId: req.igdbId,
        orphanAction,
        onlyThisEdition: req.onlyThisEdition || undefined,
      },
      {
        onError: (err) => {
          if (isOrphanActionRequired(err)) setPendingMatch(req);
        },
      },
    );
  }

  // handleSelect always lets the server decide whether a library game would
  // be left with no link: only it knows a rematch onto the game already
  // matched unlinks nothing, and which edition keeps a shared link.
  function handleSelect({ game, editionId }: Matching, candidate: IGDBGameCandidate) {
    setMatching(null);
    sendMatch({
      id: editionId ?? game.id,
      igdbId: candidate.igdb_id,
      onlyThisEdition: editionId !== null,
      game,
      edition: game.editions.find((e) => e.id === editionId) ?? null,
      newTitle: candidate.title,
    });
  }

  function handleSkip(game: ExternalGame) {
    if (hasSeveralEditions(game)) setEditionDecision({ kind: 'skip', game });
    else skip({ id: game.id });
  }

  function handleUnskip(game: ExternalGame) {
    if (hasSeveralEditions(game)) setEditionDecision({ kind: 'unskip', game });
    else unskip({ id: game.id });
  }

  function handleEditionDecision(decision: EditionDecision, editionId: string | null) {
    setEditionDecision(null);
    const req = { id: editionId ?? decision.game.id, onlyThisEdition: editionId !== null };
    if (decision.kind === 'skip') skip(req);
    else unskip(req);
  }

  return (
    <>
      <div className="space-y-4">
        {needsReview.length > 0 && (
          <Card id="needs-review" className="scroll-mt-4">
            <CardHeader className="flex flex-row items-center justify-between py-3">
              <CardTitle className="text-base">
                {t('externalGames.pendingReview', { count: needsReview.length })}
              </CardTitle>
              <Button
                size="sm"
                variant="outline"
                onClick={() => setSkipRestIds(needsReview.map((g) => g.id))}
                disabled={isSkippingRest}
              >
                {isSkippingRest
                  ? t('externalGames.skipRest.skipping')
                  : t('externalGames.skipRest.button')}
              </Button>
            </CardHeader>
            <CardContent className="p-0">
              <Table>
                <TableBody>
                  {needsReview.map((game) => (
                    <FindMatchRow
                      key={game.id}
                      game={game}
                      sameTitle={sameTitle(game)}
                      onFindMatch={() => setMatching({ game, editionId: null })}
                      onSkip={() => handleSkip(game)}
                      findMatchDisabled={isMatching}
                      skipDisabled={isSkipping}
                    />
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}

        {failed.length > 0 && (
          <Card>
            <CardHeader className="flex flex-row items-center justify-between py-3">
              <CardTitle className="text-base">
                {t('externalGames.failed', { count: failed.length })}
              </CardTitle>
              <Button
                size="sm"
                variant="outline"
                onClick={() => retryAll(storefront)}
                disabled={isRetryingAll}
              >
                {t('externalGames.retryAll')}
              </Button>
            </CardHeader>
            <CardContent className="p-0">
              <Table>
                <TableBody>
                  {failed.map((game) => (
                    <TableRow key={game.id}>
                      <TableCell>
                        <GameTitle game={game} sameTitle={sameTitle(game)} />
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => handleRetryGame(game)}
                          disabled={retryingGameId === game.id || !game.failed_job_item_id}
                        >
                          {t('externalGames.retry')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}

        {unmatched.length > 0 && (
          <Card id="unmatched" className="scroll-mt-4">
            <CardHeader>
              <CardTitle className="text-base">
                {t('externalGames.unmatched', { count: unmatched.length })}
              </CardTitle>
              <p className="text-sm text-muted-foreground">{t('externalGames.unmatchedHint')}</p>
            </CardHeader>
            <CardContent className="p-0">
              <Table>
                <TableBody>
                  {unmatched.map((game) => (
                    <FindMatchRow
                      key={game.id}
                      game={game}
                      sameTitle={sameTitle(game)}
                      onFindMatch={() => setMatching({ game, editionId: null })}
                      onSkip={() => handleSkip(game)}
                      findMatchDisabled={isMatching}
                      skipDisabled={isSkipping}
                    />
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}

        {matched.length > 0 && (
          <Collapsible open={matchedOpen} onOpenChange={setMatchedOpen}>
            <Card>
              <CardHeader className="py-3">
                <CollapsibleTrigger className="flex w-full items-center justify-between">
                  <CardTitle className="text-base">
                    {t('externalGames.matched', { count: matched.length })}
                  </CardTitle>
                  <ChevronDown
                    className={cn(
                      'h-4 w-4 text-muted-foreground transition-transform',
                      matchedOpen && 'rotate-180',
                    )}
                  />
                </CollapsibleTrigger>
              </CardHeader>
              <CollapsibleContent>
                <CardContent className="p-0">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('externalGames.column.storefrontTitle')}</TableHead>
                        <TableHead>{t('externalGames.column.igdbTitle')}</TableHead>
                        <TableHead>{t('externalGames.column.platform')}</TableHead>
                        <TableHead />
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {matched.map((game) => (
                        <TableRow key={game.id}>
                          <TableCell>
                            <GameTitle game={game} sameTitle={sameTitle(game)} />
                          </TableCell>
                          <TableCell className="text-muted-foreground">{game.igdb_title}</TableCell>
                          <TableCell className="text-muted-foreground">
                            {game.platforms.join(', ')}
                          </TableCell>
                          <TableCell className="text-right space-x-2">
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => setMatching({ game, editionId: null })}
                              disabled={isMatching}
                            >
                              {t('externalGames.changeMatch')}
                            </Button>
                            {hasSeveralEditions(game) && (
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() => handleSkip(game)}
                                disabled={isSkipping}
                              >
                                {t('externalGames.skip')}
                              </Button>
                            )}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </CardContent>
              </CollapsibleContent>
            </Card>
          </Collapsible>
        )}

        {skipped.length > 0 && (
          <Collapsible open={skippedOpen} onOpenChange={setSkippedOpen}>
            <Card>
              <CardHeader className="flex flex-row items-center gap-4 py-3">
                <CollapsibleTrigger className="flex flex-1 items-center justify-between">
                  <CardTitle className="text-base">
                    {t('externalGames.skipped', { count: skipped.length })}
                  </CardTitle>
                  <ChevronDown
                    className={cn(
                      'h-4 w-4 text-muted-foreground transition-transform',
                      skippedOpen && 'rotate-180',
                    )}
                  />
                </CollapsibleTrigger>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setUnskipAllGames(skipped)}
                  disabled={isUnskippingAll}
                >
                  {isUnskippingAll
                    ? t('externalGames.unskipAll.unskipping')
                    : t('externalGames.unskipAll.button')}
                </Button>
              </CardHeader>
              <CollapsibleContent>
                <CardContent className="p-0">
                  <Table>
                    <TableBody>
                      {skipped.map((game) => (
                        <TableRow key={game.id}>
                          <TableCell>
                            <GameTitle game={game} sameTitle={sameTitle(game)} />
                          </TableCell>
                          <TableCell className="text-right">
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => handleUnskip(game)}
                              disabled={isUnskipping}
                            >
                              {t('externalGames.unskip')}
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </CardContent>
              </CollapsibleContent>
            </Card>
          </Collapsible>
        )}
      </div>

      {matching && (
        <IGDBMatchDialog
          open
          title={t('externalGames.matchTitle', { title: matching.game.title })}
          initialQuery={matching.game.title}
          externalGameId={matching.editionId ?? matching.game.id}
          editions={matching.game.editions}
          editionId={matching.editionId}
          onEditionChange={(editionId) => setMatching({ ...matching, editionId })}
          onClose={() => setMatching(null)}
          onSelect={(candidate) => handleSelect(matching, candidate)}
        />
      )}

      {editionDecision && (
        <EditionDecisionDialog
          decision={editionDecision}
          onCancel={() => setEditionDecision(null)}
          onConfirm={(editionId) => handleEditionDecision(editionDecision, editionId)}
        />
      )}

      {skipRestIds && (
        <AlertDialog
          open
          onOpenChange={(o) => {
            if (!o) setSkipRestIds(null);
          }}
        >
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>
                {t('externalGames.skipRest.title', { count: skipRestIds.length })}
              </AlertDialogTitle>
              <AlertDialogDescription>
                {t('externalGames.skipRest.description', { count: skipRestIds.length })}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel onClick={() => setSkipRestIds(null)}>
                {t('cancel', { ns: 'common' })}
              </AlertDialogCancel>
              <AlertDialogAction
                onClick={() => {
                  skipRest(skipRestIds);
                  setSkipRestIds(null);
                }}
              >
                {t('externalGames.skipRest.confirm', { count: skipRestIds.length })}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}

      {unskipAllGames && (
        <UnskipAllDialog
          games={unskipAllGames}
          onCancel={() => setUnskipAllGames(null)}
          onConfirm={() => {
            unskipAll(unskipAllGames.map((g) => g.id));
            setUnskipAllGames(null);
          }}
        />
      )}

      {pendingMatch && (
        <AlertDialog
          open
          onOpenChange={(o) => {
            if (!o) setPendingMatch(null);
          }}
        >
          <AlertDialogContent>
            <OrphanQuestion req={pendingMatch} />
            <AlertDialogFooter>
              <AlertDialogCancel onClick={() => setPendingMatch(null)}>
                {t('cancel', { ns: 'common' })}
              </AlertDialogCancel>
              <AlertDialogAction
                variant="outline"
                onClick={() => {
                  sendMatch(pendingMatch, 'keep');
                  setPendingMatch(null);
                }}
              >
                {t('externalGames.orphan.keep')}
              </AlertDialogAction>
              <AlertDialogAction
                variant="destructive-solid"
                onClick={() => {
                  sendMatch(pendingMatch, 'remove');
                  setPendingMatch(null);
                }}
              >
                {t('externalGames.orphan.remove')}
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </>
  );
}
