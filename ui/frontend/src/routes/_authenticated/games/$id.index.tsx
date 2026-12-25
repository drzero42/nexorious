import { useStatusLabels } from '@/hooks/use-status-labels';
import * as React from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import {
  useUserGame,
  useUserGameDlc,
  useUserGameVersions,
  useDeleteUserGame,
  useMoveToLibrary,
} from '@/hooks';
import { Button } from '@/components/ui/button';
import { StatusLabel } from '@/components/games/status-label';
import { statusColor } from '@/lib/play-status';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Skeleton } from '@/components/ui/skeleton';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogFooter,
  DialogTitle,
  DialogDescription,
} from '@/components/ui/dialog';
import {
  ArrowLeft,
  Edit,
  ListPlus,
  Trash2,
  Heart,
  Clock,
  ExternalLink,
  Gamepad2,
  Library,
  Trophy,
} from 'lucide-react';
import { AddToPoolDialog } from '@/components/pools/add-to-pool-dialog';
import { AddDlcButton, GameDlcSection, ParentGameLink } from '@/components/games/game-dlc-section';
import { GameVersionsSection, RemakeOfLink } from '@/components/games/game-versions-section';
import {
  AchievementBar,
  AchievementCount,
  AchievementCountText,
} from '@/components/games/achievement-progress';
import { achievementPercent } from '@/lib/achievements';
import { StarRating } from '@/components/ui/star-rating';
import { StorefrontLabel } from '@/components/storefront-link';
import { PlatformIcon } from '@/components/ui/platform-icon';
import {
  formatIgdbRating,
  formatHoursPlayed,
  formatTtb,
  formatPlatformLabel,
  resolveImageUrl,
} from '@/lib/game-utils';
import { OwnershipStatus } from '@/types';
import { PlatformSelector, type PlatformSelection } from '@/components/ui/platform-selector';
import { TagBadge } from '@/components/ui/tag-selector';
import {
  PlatformDetailFields,
  type PlatformDetail,
} from '@/components/games/platform-detail-fields';
import { useAllPlatforms, useSettings, useDateFormat } from '@/hooks';
import { buildDealLinks } from '@/lib/deal-links';
import { sanitizeNotes } from '@/lib/sanitize-notes';
import { navigateToGameReturn, useGameReturnBackText } from '@/lib/game-return';
import { errorText } from '@/api/error-text';
import type { UserGamePlatformData } from '@/api/games';

export const Route = createFileRoute('/_authenticated/games/$id/')({
  head: () => ({ meta: [{ title: i18n.t('detail.pageTitle', { ns: 'games' }) }] }),
  component: GameDetailPage,
});

// Deal sites' names: proper nouns, not translated.
const ITAD_NAME = 'IsThereAnyDeal';
const PSPRICES_NAME = 'PSprices';

// ============================================================================
// Move to Library dialog
// ============================================================================

function MoveToLibraryDialog({
  userGameId,
  open,
  onOpenChange,
}: {
  userGameId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation('games');
  const { data: allPlatforms = [] } = useAllPlatforms();
  const moveToLibrary = useMoveToLibrary();

  const [selections, setSelections] = React.useState<PlatformSelection[]>([]);
  const [detail, setDetail] = React.useState<PlatformDetail>({
    ownershipStatus: OwnershipStatus.OWNED,
    acquiredDate: '',
    hoursPlayed: 0,
  });
  const [failure, setFailure] = React.useState<unknown>(null);

  const canConfirm =
    selections.length > 0 && selections.every((s) => s.platform !== '') && !moveToLibrary.isPending;

  const handleConfirm = async () => {
    if (!canConfirm) return;
    setFailure(null);

    // Build platforms array — one PlatformDetailFields drives shared ownership/hours/acquired
    // for all selected rows; each row contributes its own platform + storefront.
    const platforms: UserGamePlatformData[] = selections.map((s) => ({
      platform: s.platform,
      storefront: s.storefront,
      ownershipStatus: detail.ownershipStatus,
      hoursPlayed: detail.hoursPlayed > 0 ? detail.hoursPlayed : undefined,
      acquiredDate: detail.acquiredDate !== '' ? detail.acquiredDate : undefined,
    }));

    try {
      await moveToLibrary.mutateAsync({ userGameId, platforms });
      onOpenChange(false);
    } catch (err) {
      setFailure(err);
    }
  };

  const firstSelection = selections[0];
  const firstPlatform = firstSelection
    ? allPlatforms.find((p) => p.name === firstSelection.platform)
    : undefined;
  const detailLabel =
    selections.length > 1
      ? t('detail.move.detailLabelMany', { count: selections.length })
      : firstSelection?.platform !== ''
        ? (firstPlatform?.display_name ?? firstSelection?.platform ?? t('detail.move.platform'))
        : t('detail.move.platform');

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('detail.move.title')}</DialogTitle>
          <DialogDescription>{t('detail.move.description')}</DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <div>
            <p className="text-sm font-medium mb-2">{t('detail.move.platform')}</p>
            <PlatformSelector
              selectedPlatforms={selections}
              availablePlatforms={allPlatforms}
              onChange={setSelections}
              disabled={moveToLibrary.isPending}
              placeholder={t('detail.move.platformPlaceholder')}
            />
          </div>

          {selections.length > 0 && selections[0].platform !== '' && (
            <PlatformDetailFields
              label={detailLabel}
              value={detail}
              onChange={setDetail}
              disabled={moveToLibrary.isPending}
            />
          )}

          {failure != null && (
            <p className="text-sm text-destructive">
              {errorText(failure, t('detail.move.failed'))}
            </p>
          )}
        </div>

        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={moveToLibrary.isPending}
          >
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button onClick={handleConfirm} disabled={!canConfirm}>
            {moveToLibrary.isPending ? t('detail.move.moving') : t('detail.move.confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

// ============================================================================
// Main detail page
// ============================================================================

export function GameDetailPage() {
  const { t } = useTranslation('games');
  const { ownershipStatusLabel } = useStatusLabels();
  const { id: gameId } = Route.useParams();
  const navigate = useNavigate();
  const [moveDialogOpen, setMoveDialogOpen] = React.useState(false);
  const [showPoolDialog, setShowPoolDialog] = React.useState(false);

  const { data: game, isLoading, error } = useUserGame(gameId);
  // The DLC section, the parent link and Add DLC come with this query, apart
  // from the page: if it fails, the page still renders without them.
  const { data: dlcInfo } = useUserGameDlc(gameId);
  const { data: versionsInfo } = useUserGameVersions(gameId);
  const deleteGame = useDeleteUserGame();
  const { data: settings } = useSettings();
  const { formatDate } = useDateFormat();

  const backLabel = useGameReturnBackText(gameId);

  const handleDelete = async () => {
    await deleteGame.mutateAsync(gameId);
    navigateToGameReturn(navigate, gameId);
  };

  if (isLoading) {
    return <GameDetailSkeleton />;
  }

  if (error || !game) {
    return (
      <div className="text-center py-12">
        <div className="mx-auto max-w-md">
          <h1 className="mt-4 text-heading-lg">{t('notFound.title')}</h1>
          <p className="mt-2 text-sm text-muted-foreground">{t('notFound.body')}</p>
          <div className="mt-6">
            <Button onClick={() => navigateToGameReturn(navigate, gameId)}>
              <ArrowLeft className="mr-2 h-4 w-4" />
              {backLabel}
            </Button>
          </div>
        </div>
      </div>
    );
  }

  const dealLinks = buildDealLinks(game.game.title, settings?.dealRegion ?? 'us');
  const coverUrl = game.game.cover_art_url ? resolveImageUrl(game.game.cover_art_url) : null;

  const hasTtb = Boolean(
    game.game.howlongtobeat_main ||
    game.game.howlongtobeat_extra ||
    game.game.howlongtobeat_completionist,
  );
  const hasLeftColumn = Boolean(game.game.description) || hasTtb;

  const aboutItems: { key: string; label: string; value: React.ReactNode }[] = [];
  if (game.game.publisher) {
    aboutItems.push({
      key: 'publisher',
      label: t('detail.publisher'),
      value: game.game.publisher,
    });
  }
  if (game.game.genre) {
    aboutItems.push({ key: 'genre', label: t('detail.genre'), value: game.game.genre });
  }
  if (game.game.release_date) {
    aboutItems.push({
      key: 'releaseDate',
      label: t('detail.releaseDate'),
      value: formatDate(game.game.release_date),
    });
  }
  if (game.game.game_modes) {
    aboutItems.push({
      key: 'gameModes',
      label: t('detail.gameModes'),
      value: game.game.game_modes,
    });
  }
  if (game.game.themes) {
    aboutItems.push({ key: 'themes', label: t('detail.themes'), value: game.game.themes });
  }
  if (game.game.player_perspectives) {
    aboutItems.push({
      key: 'perspectives',
      label: t('detail.perspectives'),
      value: game.game.player_perspectives,
    });
  }
  if (game.game.igdb_slug) {
    aboutItems.push({
      key: 'igdb',
      label: t('detail.igdb'),
      value: (
        <a
          href={`https://www.igdb.com/games/${game.game.igdb_slug}`}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 text-primary underline-offset-4 hover:underline"
        >
          {t('detail.view')}
          <ExternalLink className="h-3 w-3" aria-hidden="true" />
        </a>
      ),
    });
  }

  const descriptionPanel = game.game.description && (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('detail.description')}</h2>
      </CardHeader>
      <CardContent>
        <p className="max-w-[70ch] text-sm leading-relaxed whitespace-pre-line">
          {game.game.description}
        </p>
      </CardContent>
    </Card>
  );

  const ttbPanel = hasTtb && (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('detail.howLongToBeat')}</h2>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-3 gap-2">
          {game.game.howlongtobeat_main && (
            <div className="rounded-md bg-muted p-3 text-center">
              <dt className="text-caption text-muted-foreground">{t('detail.mainStory')}</dt>
              <dd className="mt-1 text-heading-lg tabular-nums">
                {formatTtb(game.game.howlongtobeat_main)}
              </dd>
            </div>
          )}
          {game.game.howlongtobeat_extra && (
            <div className="rounded-md bg-muted p-3 text-center">
              <dt className="text-caption text-muted-foreground">{t('detail.mainExtra')}</dt>
              <dd className="mt-1 text-heading-lg tabular-nums">
                {formatTtb(game.game.howlongtobeat_extra)}
              </dd>
            </div>
          )}
          {game.game.howlongtobeat_completionist && (
            <div className="rounded-md bg-muted p-3 text-center">
              <dt className="text-caption text-muted-foreground">{t('detail.completionist')}</dt>
              <dd className="mt-1 text-heading-lg tabular-nums">
                {formatTtb(game.game.howlongtobeat_completionist)}
              </dd>
            </div>
          )}
        </dl>
      </CardContent>
    </Card>
  );

  const yourInformationPanel = (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('detail.yourInformation')}</h2>
      </CardHeader>
      <CardContent className="space-y-4">
        <dl className="divide-y divide-border text-sm">
          <div className="flex items-center justify-between gap-4 pb-2">
            <dt className="text-muted-foreground">{t('detail.status')}</dt>
            <dd>
              <StatusLabel status={game.play_status} />
            </dd>
          </div>
          <div className="flex items-center justify-between gap-4 py-2">
            <dt className="text-muted-foreground">{t('detail.rating')}</dt>
            <dd>
              <StarRating value={game.personal_rating} readonly size="sm" />
            </dd>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-x-4 pt-2">
            <dt className="flex items-center gap-1 text-muted-foreground">
              <Clock className="h-4 w-4" aria-hidden="true" /> {t('detail.hoursPlayed')}
            </dt>
            <dd className="font-medium tabular-nums">{formatHoursPlayed(game.hours_played)}</dd>
            {/* Playtime breakdown by storefront */}
            {game.platforms.some((p) => p.hours_played > 0) && (
              <dd className="mt-2 basis-full space-y-1 text-caption text-muted-foreground">
                {game.platforms
                  .filter((p) => p.hours_played > 0)
                  .map((p) => (
                    <div key={p.id} className="flex justify-between gap-4">
                      <span>{formatPlatformLabel(p)}</span>
                      <span className="tabular-nums">{formatHoursPlayed(p.hours_played)}</span>
                    </div>
                  ))}
              </dd>
            )}
          </div>
        </dl>

        {game.tags && game.tags.length > 0 && (
          <div className="border-t pt-4">
            <h3 className="mb-2 text-sm font-medium text-muted-foreground">{t('detail.tags')}</h3>
            <div className="flex flex-wrap gap-2">
              {game.tags.map((tag) => (
                <TagBadge key={tag.id} tag={tag} size="sm" />
              ))}
            </div>
          </div>
        )}

        {game.personal_notes && (
          <div className="border-t pt-4">
            <h3 className="mb-2 text-sm font-medium text-muted-foreground">
              {t('detail.personalNotes')}
            </h3>
            <div
              className="prose prose-sm dark:prose-invert max-w-none"
              dangerouslySetInnerHTML={{ __html: sanitizeNotes(game.personal_notes) }}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );

  // Wishlist panel — shown instead of the copies when wishlisted
  const wishlistPanel = (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-2 space-y-0">
        <h2 className="text-heading-md">{t('detail.wishlist')}</h2>
        <Button size="sm" onClick={() => setMoveDialogOpen(true)}>
          <Library className="mr-2 h-4 w-4" />
          {t('detail.moveToLibrary')}
        </Button>
      </CardHeader>
      <CardContent>
        {/* Move-to-library dialog — remounts on each open so state is always fresh */}
        <MoveToLibraryDialog
          key={String(moveDialogOpen)}
          userGameId={game.id}
          open={moveDialogOpen}
          onOpenChange={setMoveDialogOpen}
        />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2">
          <a
            href={dealLinks.itad}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={t('detail.itadLabel', {
              title: game.game?.title ?? t('detail.thisGame'),
            })}
            className="flex items-center gap-3 rounded-md border p-3 transition-colors hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
          >
            <div className="flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded-md bg-tile">
              <img
                src="/logos/deals/isthereanydeal/isthereanydeal-icon.svg"
                alt=""
                className="h-6 w-6"
              />
            </div>
            <div className="min-w-0 flex-1">
              <div className="text-sm font-medium">{ITAD_NAME}</div>
              <div className="text-caption text-muted-foreground">{t('detail.pcDeals')}</div>
            </div>
            <ExternalLink className="h-4 w-4 shrink-0 text-muted-foreground" />
          </a>
          <a
            href={dealLinks.psprices}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={t('detail.pspricesLabel', {
              title: game.game?.title ?? t('detail.thisGame'),
            })}
            className="flex items-center gap-3 rounded-md border p-3 transition-colors hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
          >
            <div className="flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded-md">
              <img
                src="/logos/deals/psprices/psprices-icon.svg"
                alt=""
                className="h-full w-full object-cover"
              />
            </div>
            <div className="min-w-0 flex-1">
              <div className="text-sm font-medium">{PSPRICES_NAME}</div>
              <div className="text-caption text-muted-foreground">{t('detail.consoleDeals')}</div>
            </div>
            <ExternalLink className="h-4 w-4 shrink-0 text-muted-foreground" />
          </a>
        </div>
      </CardContent>
    </Card>
  );

  // Copies — shown only for library entries
  const copiesPanel = game.platforms && game.platforms.length > 0 && (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('detail.copies')}</h2>
      </CardHeader>
      <CardContent>
        <ul className="divide-y divide-border">
          {game.platforms.map((p) => {
            const achievements = p.achievements_total
              ? { unlocked: p.achievements_unlocked ?? 0, total: p.achievements_total }
              : null;
            return (
              <li
                key={p.id}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-2 first:pt-0 last:pb-0"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    {p.platform_details && (
                      <PlatformIcon platform={p.platform_details} size="sm" decorative />
                    )}
                    {p.platform_details?.display_name ||
                      p.platform ||
                      t('unknown', { ns: 'common' })}
                  </span>
                  {p.storefront_details && (
                    <StorefrontLabel
                      storefront={p.storefront_details}
                      storeUrl={p.store_url}
                      storeSearchUrl={p.store_search_url}
                    />
                  )}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {achievements && (
                    <div className="flex items-center gap-2 text-caption text-muted-foreground tabular-nums">
                      <AchievementCount progress={achievements} />
                      <AchievementBar progress={achievements} />
                    </div>
                  )}
                  <Badge variant="outline">
                    {ownershipStatusLabel(p.ownership_status ?? OwnershipStatus.OWNED)}
                  </Badge>
                  {p.acquired_date && (
                    <span className="text-caption text-muted-foreground">
                      {formatDate(p.acquired_date)}
                    </span>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      </CardContent>
    </Card>
  );

  const aboutPanel = aboutItems.length > 0 && (
    <Card>
      <CardHeader>
        <h2 className="text-heading-md">{t('detail.about')}</h2>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-1 gap-x-4 gap-y-3 text-sm sm:grid-cols-2">
          {aboutItems.map((item) => (
            <div key={item.key} className="min-w-0">
              <dt className="text-muted-foreground">{item.label}</dt>
              <dd className="mt-0.5 break-words">{item.value}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  );

  return (
    <div className="space-y-4">
      {/* Back to where the game was opened from */}
      <div className="-ml-1">
        <Button
          variant="ghost"
          size="sm"
          aria-label={backLabel}
          onClick={() => navigateToGameReturn(navigate, gameId)}
        >
          <ArrowLeft className="h-4 w-4" />
          {backLabel}
        </Button>
      </div>

      {/* Header band: drawn with the night tokens (`dark`) in both themes, and
          remapped to the rail's violet in daylight (`detail-band`, globals.css).
          In the night theme, from md, the cover is blurred behind a solid scrim. */}
      <section className="detail-band dark relative isolate overflow-hidden rounded-lg bg-background text-foreground md:min-h-[240px]">
        {coverUrl && (
          <img
            src={coverUrl}
            alt=""
            aria-hidden="true"
            className="absolute inset-0 -z-10 hidden h-full w-full scale-110 object-cover blur-[24px] md:block"
          />
        )}
        <div
          aria-hidden="true"
          className="absolute inset-0 -z-10 hidden bg-background/78 md:block [html:not(.dark)_&]:bg-background/85"
        />

        <div className="flex flex-col gap-4 p-4 md:min-h-[240px] md:flex-row md:items-end md:gap-6 md:p-6">
          <div className="flex min-w-0 flex-1 items-start gap-4 md:items-end md:gap-6">
            {/* Sharp cover, with the play-status spine on its left edge */}
            <div className="relative aspect-[3/4] w-24 shrink-0 overflow-hidden rounded-md bg-tile text-tile-foreground shadow-[inset_0_0_0_1px_var(--edge)] md:w-40">
              {coverUrl ? (
                <img
                  src={coverUrl}
                  alt={game.game.title}
                  loading="lazy"
                  className="h-full w-full object-cover object-center"
                />
              ) : (
                <div className="flex h-full w-full flex-col items-center justify-center gap-1 p-2 text-center">
                  <Gamepad2 className="h-6 w-6 md:h-8 md:w-8" aria-hidden="true" />
                  <p className="text-caption">{t('detail.noCover')}</p>
                </div>
              )}
              {!game.is_wishlisted && (
                <span
                  aria-hidden="true"
                  className="absolute inset-y-0 left-0 w-[5px]"
                  style={{ backgroundColor: statusColor(game.play_status) }}
                />
              )}
            </div>

            <div className="min-w-0 flex-1 space-y-2 md:space-y-3">
              <div>
                <div className="flex items-start gap-2">
                  <h1 className="min-w-0 break-words text-heading-xl">{game.game.title}</h1>
                  {game.is_loved && (
                    <Heart
                      className="mt-1 h-5 w-5 shrink-0 fill-current text-destructive md:h-6 md:w-6"
                      role="img"
                      aria-label={t('edit.loved')}
                    />
                  )}
                </div>
                {game.game.developer && (
                  <p className="mt-1 text-sm text-foreground/85">{game.game.developer}</p>
                )}
                {dlcInfo?.parent && (
                  <ParentGameLink
                    parent={dlcInfo.parent}
                    canAdd={dlcInfo.igdb_configured}
                    from={{ userGameId: game.id, title: game.game.title }}
                  />
                )}
                {versionsInfo?.remake_of && (
                  <RemakeOfLink
                    remakeOf={versionsInfo.remake_of}
                    from={{ userGameId: game.id, title: game.game.title }}
                  />
                )}
              </div>

              {/* Quick stats */}
              <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
                <StatusLabel
                  status={game.play_status}
                  className="[html:not(.dark)_&]:text-foreground!"
                />
                <StarRating
                  value={game.personal_rating}
                  readonly
                  size="sm"
                  showLabel
                  className="[&>span]:text-foreground/85"
                />
                {game.game.rating_average != null && (
                  <div className="flex items-center gap-1">
                    <Gamepad2 className="h-4 w-4 text-foreground/85" aria-hidden="true" />
                    <span className="font-medium tabular-nums">
                      {formatIgdbRating(game.game.rating_average)}
                    </span>
                    <span className="text-foreground/85">{t('detail.igdb')}</span>
                  </div>
                )}
                <div className="flex items-center gap-1">
                  <Clock className="h-4 w-4 text-foreground/85" aria-hidden="true" />
                  <span className="font-medium tabular-nums">
                    {formatHoursPlayed(game.hours_played)}
                  </span>
                  <span className="sr-only">{t('detail.hoursPlayed')}</span>
                </div>
                {game.achievement_progress && (
                  <div className="flex min-w-0 items-center gap-1">
                    <Trophy className="h-4 w-4 text-foreground/85" aria-hidden="true" />
                    <span className="font-medium tabular-nums">
                      <AchievementCountText progress={game.achievement_progress} />
                    </span>
                    <span className="text-foreground/85 tabular-nums">
                      {t('achievementProgress.percent', {
                        percent: achievementPercent(game.achievement_progress),
                      })}
                    </span>
                    <AchievementBar progress={game.achievement_progress} className="ml-1 shrink" />
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* Actions */}
          <div className="flex flex-wrap items-center gap-2 md:shrink-0 md:self-start">
            {dlcInfo?.igdb_configured && dlcInfo.has_dlc && !dlcInfo.parent && (
              <AddDlcButton
                igdbId={game.game.id}
                title={game.game.title}
                parentUserGameId={game.id}
              />
            )}
            <Button variant="outline" onClick={() => setShowPoolDialog(true)}>
              <ListPlus className="h-4 w-4" />
              {t('detail.addToPool')}
            </Button>
            <Button
              variant="outline"
              onClick={() => navigate({ to: '/games/$id/edit', params: { id: gameId } })}
            >
              <Edit className="h-4 w-4" />
              {t('edit', { ns: 'common' })}
            </Button>
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button variant="destructive" className="[html:not(.dark)_&]:text-foreground">
                  <Trash2 className="h-4 w-4" />
                  {t('remove', { ns: 'common' })}
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>{t('detail.removeTitle')}</AlertDialogTitle>
                  <AlertDialogDescription>
                    {t('detail.removeDescription', { title: game.game.title })}
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
                  <AlertDialogAction onClick={handleDelete} variant="destructive-solid">
                    {t('remove', { ns: 'common' })}
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </div>
      </section>
      <AddToPoolDialog
        userGameId={game.id}
        open={showPoolDialog}
        onOpenChange={setShowPoolDialog}
      />

      {/* Body: two columns from lg, one below */}
      <div
        className={
          hasLeftColumn
            ? 'grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]'
            : 'grid grid-cols-1 gap-4'
        }
      >
        {hasLeftColumn && (
          <div className="flex min-w-0 flex-col gap-4">
            {descriptionPanel}
            {ttbPanel}
          </div>
        )}
        <div className="flex min-w-0 flex-col gap-4">
          {yourInformationPanel}
          {game.is_wishlisted ? wishlistPanel : copiesPanel}
          {aboutPanel}
        </div>
      </div>
      {versionsInfo && (
        <GameVersionsSection
          info={versionsInfo}
          from={{ userGameId: game.id, title: game.game.title }}
        />
      )}
      {dlcInfo && (
        <GameDlcSection info={dlcInfo} from={{ userGameId: game.id, title: game.game.title }} />
      )}
    </div>
  );
}

function GameDetailSkeleton() {
  return (
    <div className="space-y-4">
      <Skeleton className="h-8 w-32" />
      <div className="flex flex-col gap-4 rounded-lg border p-4 md:min-h-[240px] md:flex-row md:items-end md:gap-6 md:p-6">
        <div className="flex flex-1 items-start gap-4 md:items-end md:gap-6">
          <Skeleton className="aspect-[3/4] w-24 shrink-0 rounded-md md:w-40" />
          <div className="flex-1 space-y-3">
            <Skeleton className="h-9 w-3/4" />
            <Skeleton className="h-4 w-1/3" />
            <div className="flex gap-2">
              <Skeleton className="h-5 w-24" />
              <Skeleton className="h-5 w-20" />
            </div>
          </div>
        </div>
        <div className="flex gap-2">
          <Skeleton className="h-9 w-24" />
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-24" />
        </div>
      </div>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Skeleton className="h-48 rounded-lg" />
        <Skeleton className="h-48 rounded-lg" />
      </div>
    </div>
  );
}
