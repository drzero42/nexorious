import * as React from 'react';
import { createFileRoute, Link, useNavigate, useSearch } from '@tanstack/react-router';
import {
  ArrowLeft,
  Calendar,
  Clock,
  Gamepad2,
  Monitor,
  Plus,
  Loader2,
  AlertCircle,
} from 'lucide-react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

import { Button } from '@/components/ui/button';
import { PageHeader } from '@/components/layout/page-header';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import type { PlatformSelection } from '@/components/ui/platform-selector';
import { CopyDetailsSection, PlatformCheckboxes } from '@/components/games/copy-picker';
import {
  useImportFromIGDB,
  useCreateUserGame,
  useIGDBGameByID,
  useUserGame,
} from '@/hooks/use-games';
import { useDateFormat } from '@/hooks';
import { useAllPlatforms } from '@/hooks/use-platforms';
import type { IGDBGameCandidate } from '@/types';
import { toGameId } from '@/types';
import { setGameReturn, setReturnToGame } from '@/lib/game-return';
import { splitByIgdb } from '@/lib/igdb-platforms';
import { copiesToSave, type CopyDetails } from '@/lib/new-copies';
import { copiesFromParent } from '@/lib/parent-copies';
import { SELECTED_GAME_STORAGE_KEY } from './add';
import { errorText } from '@/api/error-text';

export const Route = createFileRoute('/_authenticated/games/add/confirm')({
  head: () => ({ meta: [{ title: i18n.t('add.pageTitle', { ns: 'games' }) }] }),
  component: GameConfirmPage,
});

// ============================================================================
// Types
// ============================================================================

interface GamePreviewProps {
  game: IGDBGameCandidate;
}

// ============================================================================
// Helper Functions
// ============================================================================

/**
 * Format playtime hours to readable string.
 */
function formatPlaytime(hours?: number): string | null {
  if (!hours || hours <= 0) return null;
  if (hours < 1) {
    return i18n.t('confirm.minutes', { ns: 'games', count: Math.round(hours * 60) });
  }
  return i18n.t('confirm.hours', { ns: 'games', count: Math.round(hours) });
}

// ============================================================================
// Sub-Components
// ============================================================================

function GamePreviewCard({ game }: GamePreviewProps) {
  const { t } = useTranslation('games');
  const { formatDate } = useDateFormat();
  const releaseDate = formatDate(game.release_date, '');
  const mainPlaytime = formatPlaytime(game.howlongtobeat_main);
  const extraPlaytime = formatPlaytime(game.howlongtobeat_extra);
  const completionistPlaytime = formatPlaytime(game.howlongtobeat_completionist);

  return (
    <Card>
      <CardContent className="p-6">
        <div className="flex flex-col sm:flex-row gap-6">
          {/* Cover Art */}
          <div className="relative w-32 h-44 flex-shrink-0 mx-auto sm:mx-0 rounded-lg overflow-hidden bg-muted shadow-md">
            {game.cover_art_url ? (
              <img
                src={game.cover_art_url}
                alt={t('igdbSearch.coverAlt', { title: game.title })}
                loading="lazy"
                className="object-cover w-full h-full"
              />
            ) : (
              <div className="h-full w-full flex items-center justify-center">
                <Gamepad2 className="h-12 w-12 text-muted-foreground/50" />
              </div>
            )}
          </div>

          {/* Game Info */}
          <div className="flex-1 space-y-3 min-w-0">
            <div>
              <h2 className="text-2xl font-bold">{game.title}</h2>
              {releaseDate && (
                <div className="flex items-center gap-1.5 text-sm text-muted-foreground mt-1">
                  <Calendar className="h-4 w-4" />
                  <span>{releaseDate}</span>
                </div>
              )}
            </div>

            {/* IGDB Platforms */}
            {game.platforms.length > 0 && (
              <div className="flex items-start gap-2 text-sm">
                <Monitor className="h-4 w-4 text-muted-foreground flex-shrink-0 mt-0.5" />
                <span className="text-muted-foreground">{game.platforms.join(', ')}</span>
              </div>
            )}

            {/* HowLongToBeat Times */}
            {(mainPlaytime || extraPlaytime || completionistPlaytime) && (
              <div className="flex flex-wrap gap-3 text-sm">
                {mainPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">{t('confirm.main')}</span>
                    <span className="font-medium">{mainPlaytime}</span>
                  </div>
                )}
                {extraPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">{t('confirm.extra')}</span>
                    <span className="font-medium">{extraPlaytime}</span>
                  </div>
                )}
                {completionistPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">{t('confirm.completionist')}</span>
                    <span className="font-medium">{completionistPlaytime}</span>
                  </div>
                )}
              </div>
            )}

            {/* Description */}
            {game.description && (
              <p className="text-sm text-muted-foreground line-clamp-4">{game.description}</p>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

function ConfirmPageSkeleton() {
  return (
    <div className="space-y-6">
      {/* Header Skeleton */}
      <div className="flex items-center gap-4">
        <Skeleton className="h-10 w-10 rounded-md" />
        <div>
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-4 w-64 mt-2" />
        </div>
      </div>

      {/* Game Preview Skeleton */}
      <Card>
        <CardContent className="p-6">
          <div className="flex flex-col sm:flex-row gap-6">
            <Skeleton className="w-32 h-44 rounded-lg mx-auto sm:mx-0" />
            <div className="flex-1 space-y-3">
              <Skeleton className="h-8 w-64" />
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-4 w-80" />
              <div className="flex gap-3">
                <Skeleton className="h-6 w-24" />
                <Skeleton className="h-6 w-24" />
              </div>
              <Skeleton className="h-20 w-full" />
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Platform Selection Skeleton */}
      <Card>
        <CardHeader>
          <Skeleton className="h-6 w-48" />
        </CardHeader>
        <CardContent>
          <div className="space-y-2">
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        </CardContent>
      </Card>

      {/* Action Buttons Skeleton */}
      <div className="flex justify-end gap-3">
        <Skeleton className="h-10 w-24" />
        <Skeleton className="h-10 w-40" />
      </div>
    </div>
  );
}

function ErrorState({ message, onBack }: { message: string; onBack: () => void }) {
  const { t } = useTranslation('games');
  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader title={t('confirm.title')} />
      <div className="mx-auto max-w-md py-12 text-center">
        <AlertCircle className="h-12 w-12 text-destructive mx-auto" />
        <h2 className="mt-4 text-lg font-medium">{t('confirm.loadFailedTitle')}</h2>
        <p className="mt-2 text-sm text-muted-foreground">{message}</p>
        <div className="mt-6">
          <Button onClick={onBack}>
            <ArrowLeft className="mr-2 h-4 w-4" />
            {t('confirm.backToSearch')}
          </Button>
        </div>
      </div>
    </div>
  );
}

// ============================================================================
// Main Component
// ============================================================================

function GameConfirmPage() {
  const { t } = useTranslation('games');
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as Record<string, string>;

  // Get IGDB ID from query params
  const igdbIdParam = search['igdb_id'];
  const igdbId = React.useMemo(() => {
    if (!igdbIdParam) return null;
    try {
      return toGameId(igdbIdParam);
    } catch {
      return null;
    }
  }, [igdbIdParam]);

  // A DLC added from its game's Add DLC dialog: dlc_of is the user's entry for
  // the game, whose copies and wishlist state the DLC starts with.
  const dlcOf = search['dlc_of'] || undefined;
  const { data: parentGame, isLoading: isParentLoading } = useUserGame(dlcOf);

  // Destination toggle: add to Library (default) or Wishlist. Null until the
  // user picks one: a DLC follows its game until then.
  const [chosenDestination, setDestination] = React.useState<'library' | 'wishlist' | null>(null);
  const destination = chosenDestination ?? (parentGame?.is_wishlisted ? 'wishlist' : 'library');

  // State for platform selection and game data. Null until the user changes
  // it: a DLC starts with its game's copies until then.
  const [chosenPlatforms, setSelectedPlatforms] = React.useState<PlatformSelection[] | null>(null);
  // Optional per-platform ownership/acquired/hours, keyed by the selection row key.
  const [platformDetails, setPlatformDetails] = React.useState<CopyDetails>({});
  const [isSubmitting, setIsSubmitting] = React.useState(false);

  // Read game data from sessionStorage on first render — lazy initializer avoids an effect.
  // igdbId is already computed by useMemo above, so it is in scope here.
  const [game] = React.useState<IGDBGameCandidate | null>(() => {
    if (!igdbId) return null;
    try {
      const storedGame = sessionStorage.getItem(SELECTED_GAME_STORAGE_KEY);
      if (storedGame) {
        const parsedGame = JSON.parse(storedGame) as IGDBGameCandidate;
        // Use Number() to ensure consistent comparison (JSON parse gives plain number)
        if (Number(parsedGame.igdb_id) === Number(igdbId)) {
          sessionStorage.removeItem(SELECTED_GAME_STORAGE_KEY);
          return parsedGame;
        }
      }
    } catch {
      // fall through — gameLoadError will report the issue
    }
    return null;
  });

  // Fallback: fetch from API when sessionStorage is empty (e.g. page reload)
  const { data: igdbResults, isLoading: isIGDBLoading } = useIGDBGameByID(
    game === null && igdbId !== null ? Number(igdbId) : null,
  );
  const resolvedGame = game ?? igdbResults?.[0] ?? null;

  // Derive the load failure rather than storing it in state
  const gameLoadError = React.useMemo<'noGameId' | 'gameDataNotFound' | null>(() => {
    if (!igdbId) return 'noGameId';
    if (!isIGDBLoading && !resolvedGame) return 'gameDataNotFound';
    return null;
  }, [igdbId, isIGDBLoading, resolvedGame]);

  // Fetch available platforms
  const { data: platforms, isLoading: isPlatformsLoading } = useAllPlatforms();

  // Mutations
  const importFromIGDB = useImportFromIGDB();
  const createUserGame = useCreateUserGame();

  const parentCopies = React.useMemo(
    () =>
      parentGame && resolvedGame && platforms
        ? copiesFromParent(
            parentGame.platforms,
            splitByIgdb(platforms, resolvedGame.platform_ids).listed,
            platforms,
          )
        : { owned: [], selected: [] },
    [parentGame, resolvedGame, platforms],
  );
  const selectedPlatforms = chosenPlatforms ?? parentCopies.selected;
  // The platforms of the game's copies, named in the hint when there are
  // several and none is selected.
  const ownedPlatformNames = React.useMemo(() => {
    const names = [
      ...new Set(
        parentCopies.owned.map(
          (c) => platforms?.find((p) => p.name === c.platform)?.display_name ?? c.platform,
        ),
      ),
    ];
    return new Intl.ListFormat(i18n.language, { type: 'conjunction' }).format(names);
  }, [parentCopies.owned, platforms]);

  // Show loading while platforms, game data or the DLC's game are still being fetched
  const isLoading = isPlatformsLoading || isIGDBLoading || isParentLoading;

  const handleBack = () => {
    navigate({ to: '/games/add' });
  };

  const handleSubmit = async () => {
    if (!igdbId || !resolvedGame) {
      toast.error(t('confirm.noGameSelected'));
      return;
    }

    setIsSubmitting(true);

    try {
      // Step 1: Import the game from IGDB (this ensures it exists in our database)
      const importedGame = await importFromIGDB.mutateAsync({ igdbId });

      if (destination === 'wishlist') {
        // Wishlist path: no platforms, set isWishlisted flag
        await createUserGame.mutateAsync({
          gameId: importedGame.id,
          isWishlisted: true,
        });

        toast.success(t('confirm.addedToWishlist', { title: resolvedGame.title }));
        navigate({ to: '/wishlist' });
      } else {
        // Library path: existing behavior unchanged
        const userGame = await createUserGame.mutateAsync({
          gameId: importedGame.id,
          platforms: copiesToSave(selectedPlatforms, platformDetails),
        });

        toast.success(t('confirm.addedToLibrary', { title: resolvedGame.title }));

        // Navigate to the newly created user game. Reset the back-referrer to
        // the games list, or for a DLC to its game, so a stale prior referrer
        // doesn't leak into the new game's detail page.
        if (parentGame) setReturnToGame(parentGame.id, parentGame.game.title);
        else setGameReturn({ to: '/games', label: 'games' });
        navigate({ to: '/games/$id', params: { id: userGame.id } });
      }
    } catch (error) {
      const message = errorText(error, t('confirm.addFailed'));
      toast.error(message);
      setIsSubmitting(false);
    }
  };

  // Loading state (includes hydration)
  if (isLoading) {
    return <ConfirmPageSkeleton />;
  }

  // Error state - game not found
  if (gameLoadError || !resolvedGame) {
    return (
      <ErrorState
        message={gameLoadError ? t(`confirm.${gameLoadError}`) : t('confirm.gameNotFound')}
        onBack={handleBack}
      />
    );
  }

  return (
    <div className="space-y-6 max-w-3xl mx-auto">
      {/* Page header with back button */}
      <PageHeader
        back={
          <Button variant="ghost" size="sm" asChild>
            <Link to="/games/add">
              <ArrowLeft className="h-4 w-4" />
              {t('confirm.backToSearchLabel')}
            </Link>
          </Button>
        }
        title={t('confirm.title')}
        description={
          destination === 'library' ? t('confirm.subtitleLibrary') : t('confirm.subtitleWishlist')
        }
      />

      {/* Game Preview Card */}
      <GamePreviewCard game={resolvedGame} />

      {/* Destination toggle */}
      <div className="flex gap-2" role="group" aria-label={t('confirm.destination')}>
        <Button
          type="button"
          variant={destination === 'library' ? 'default' : 'outline'}
          onClick={() => setDestination('library')}
          disabled={isSubmitting}
          aria-pressed={destination === 'library'}
        >
          {t('confirm.library')}
        </Button>
        <Button
          type="button"
          variant={destination === 'wishlist' ? 'default' : 'outline'}
          onClick={() => setDestination('wishlist')}
          disabled={isSubmitting}
          aria-pressed={destination === 'wishlist'}
        >
          {t('confirm.wishlist')}
        </Button>
      </div>

      {destination === 'library' ? (
        <>
          {parentGame && chosenPlatforms === null && parentCopies.selected.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {t('confirm.copiesFromParent', { title: parentGame.game.title })}
            </p>
          )}
          {parentGame && chosenPlatforms === null && parentCopies.owned.length > 1 && (
            <p className="text-sm text-muted-foreground">
              {t('confirm.severalParentCopies', {
                title: parentGame.game.title,
                platforms: ownedPlatformNames,
              })}
            </p>
          )}

          {/* Platform Selection */}
          <Card>
            <CardHeader>
              <CardTitle className="text-lg flex items-center gap-2">
                <Monitor className="h-5 w-5" />
                {t('confirm.selectPlatforms')}
              </CardTitle>
              <p className="text-sm text-muted-foreground">{t('confirm.selectPlatformsHint')}</p>
            </CardHeader>
            <CardContent>
              <PlatformCheckboxes
                platforms={platforms ?? []}
                igdbPlatformIds={resolvedGame.platform_ids}
                selectedPlatforms={selectedPlatforms}
                onChange={setSelectedPlatforms}
                disabled={isSubmitting}
              />
            </CardContent>
          </Card>

          {/* Optional ownership/playtime details per Copy */}
          {selectedPlatforms.length > 0 && (
            <Card>
              <CardContent className="p-6">
                <CopyDetailsSection
                  platforms={platforms ?? []}
                  selectedPlatforms={selectedPlatforms}
                  details={platformDetails}
                  onChange={setPlatformDetails}
                  disabled={isSubmitting}
                />
              </CardContent>
            </Card>
          )}
        </>
      ) : (
        <p className="text-sm text-muted-foreground">{t('confirm.wishlistHint')}</p>
      )}

      {/* Action Buttons */}
      <div className="flex justify-end gap-3 pt-2">
        <Button variant="outline" onClick={handleBack} disabled={isSubmitting}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button onClick={handleSubmit} disabled={isSubmitting}>
          {isSubmitting ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {destination === 'wishlist'
                ? t('confirm.addingToWishlist')
                : t('confirm.addingToLibrary')}
            </>
          ) : (
            <>
              <Plus className="mr-2 h-4 w-4" />
              {destination === 'wishlist' ? t('confirm.addToWishlist') : t('confirm.addToLibrary')}
            </>
          )}
        </Button>
      </div>
    </div>
  );
}
