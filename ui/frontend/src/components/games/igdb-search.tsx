import * as React from 'react';
import { Search, Loader2, Gamepad2, Calendar, Monitor } from 'lucide-react';
import { cn } from '@/lib/utils';
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { useSearchIGDB } from '@/hooks/use-games';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { ApiErrorException } from '@/api/client';
import type { IGDBGameCandidate, IGDBSearchShow } from '@/types';

// ============================================================================
// Types
// ============================================================================

export interface IGDBSearchProps {
  /** Callback when a game is selected */
  onSelect: (game: IGDBGameCandidate) => void;
  /** Whether the search is disabled */
  disabled?: boolean;
  /** Placeholder text */
  placeholder?: string;
  /** Additional class name */
  className?: string;
  /** Auto-focus the input on mount */
  autoFocus?: boolean;
  /** Pre-fill the search field with this query */
  initialQuery?: string;
  /**
   * When true, results already present in the user's library or wishlist (i.e.
   * carrying a `user_game_id`) are marked with an "In library" or "In wishlist"
   * badge and a "Click to view" hint, and route to the game detail page instead
   * of the add flow (#856). Left off elsewhere (e.g. the sync manual-match
   * dialog) to preserve their selection behaviour.
   */
  showLibraryStatus?: boolean;
  /**
   * When set, the search is scoped to platforms IGDB tags for the given
   * external_game (issue #615). Used by the sync pending-review manual-match
   * dialog. The generic "Add game from IGDB" page leaves this undefined for
   * unfiltered behaviour.
   */
  externalGameId?: string;
  /** The Games · DLC · All choice the search starts on (#2097). */
  initialShow?: IGDBSearchShow;
  /** Called when the user changes the Games · DLC · All choice. */
  onShowChange?: (show: IGDBSearchShow) => void;
}

const SHOW_CHOICES: IGDBSearchShow[] = ['games', 'dlc', 'all'];

// ============================================================================
// Helper Functions
// ============================================================================

/**
 * Format release date to year only.
 */
function formatReleaseYear(releaseDate?: string): string | null {
  if (!releaseDate) return null;
  const date = new Date(releaseDate);
  if (isNaN(date.getTime())) return null;
  return date.getFullYear().toString();
}

/**
 * Truncate platform list for display.
 */
function formatPlatforms(platforms: string[], maxDisplay = 3): string {
  if (platforms.length === 0) return '';
  if (platforms.length <= maxDisplay) return platforms.join(', ');
  return i18n.t('igdbSearch.platformsMore', {
    ns: 'games',
    list: platforms.slice(0, maxDisplay).join(', '),
    count: platforms.length - maxDisplay,
  });
}

// ============================================================================
// Sub-Components
// ============================================================================

interface GameResultItemProps {
  game: IGDBGameCandidate;
  onSelect: () => void;
  /** Show the "In library"/"In wishlist" badge + "Click to view" hint for existing entries. */
  showLibraryStatus?: boolean;
}

function GameResultItem({ game, onSelect, showLibraryStatus }: GameResultItemProps) {
  const { t } = useTranslation('games');
  const releaseYear = formatReleaseYear(game.release_date);
  const platformsDisplay = formatPlatforms(game.platforms);
  const inLibrary = Boolean(showLibraryStatus && game.user_game_id);

  return (
    <CommandItem
      value={game.igdb_id.toString()}
      onSelect={onSelect}
      className="cursor-pointer py-3"
    >
      <div className="flex items-start gap-3 w-full">
        {/* Cover Art */}
        <div className="relative h-16 w-12 flex-shrink-0 rounded overflow-hidden bg-muted">
          {game.cover_art_url ? (
            <img
              src={game.cover_art_url}
              alt={t('igdbSearch.coverAlt', { title: game.title })}
              style={{ width: '100%', height: '100%', objectFit: 'cover' }}
              loading="lazy"
            />
          ) : (
            <div className="h-full w-full flex items-center justify-center">
              <Gamepad2 className="h-6 w-6 text-muted-foreground/50" />
            </div>
          )}
        </div>

        {/* Game Info */}
        <div className="flex-1 min-w-0 space-y-1">
          <div className="flex items-center gap-2 min-w-0">
            <span className="font-medium text-sm truncate">{game.title}</span>
            {inLibrary && (
              <Badge variant="secondary" className="flex-shrink-0">
                {game.user_game_is_wishlisted
                  ? t('igdbSearch.inWishlist')
                  : t('igdbSearch.inLibrary')}
              </Badge>
            )}
          </div>

          {inLibrary && (
            <div className="text-xs text-muted-foreground">{t('igdbSearch.clickToView')}</div>
          )}

          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
            {releaseYear && (
              <span className="flex items-center gap-1">
                <Calendar className="h-3 w-3" />
                {releaseYear}
              </span>
            )}
            {platformsDisplay && (
              <span className="flex items-center gap-1 truncate">
                <Monitor className="h-3 w-3 flex-shrink-0" />
                <span className="truncate">{platformsDisplay}</span>
              </span>
            )}
          </div>

          {game.description && (
            <p className="text-xs text-muted-foreground line-clamp-2">{game.description}</p>
          )}
        </div>
      </div>
    </CommandItem>
  );
}

// ============================================================================
// Main Component
// ============================================================================

export function IGDBSearch({
  onSelect,
  disabled = false,
  placeholder,
  className,
  autoFocus = false,
  initialQuery = '',
  externalGameId,
  showLibraryStatus = false,
  initialShow = 'games',
  onShowChange,
}: IGDBSearchProps) {
  const { t } = useTranslation('games');
  const showId = React.useId();
  const [query, setQuery] = React.useState(initialQuery);
  const [show, setShow] = React.useState<IGDBSearchShow>(initialShow);
  const debouncedQuery = useDebounce(query, 300);

  const changeShow = (next: IGDBSearchShow) => {
    setShow(next);
    onShowChange?.(next);
  };

  const {
    data: results,
    isLoading,
    isFetching,
    error,
  } = useSearchIGDB(debouncedQuery, { externalGameId, show });

  React.useEffect(() => {
    if (error instanceof ApiErrorException && error.status === 503) {
      // The global instance, not the component's `t`: with `t` as a dependency,
      // a language change would show the toast again for the same error.
      toast.error(i18n.t('igdbSearch.unavailable', { ns: 'games' }));
    }
  }, [error]);

  const showLoading = isLoading || isFetching;
  const showResults = !showLoading && results && results.length > 0;
  const showEmpty =
    !showLoading && debouncedQuery.length >= 3 && (!results || results.length === 0);
  const showMinChars = debouncedQuery.length > 0 && debouncedQuery.length < 3;

  const handleSelect = (game: IGDBGameCandidate) => {
    onSelect(game);
  };

  return (
    <div className={cn('w-full', className)}>
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5">
        <p className="text-xs text-muted-foreground">{t('igdbSearch.hint')}</p>
        <RadioGroup
          aria-label={t('igdbSearch.showLabel')}
          value={show}
          onValueChange={(v) => changeShow(v as IGDBSearchShow)}
          className="flex gap-3"
          disabled={disabled}
        >
          {SHOW_CHOICES.map((choice) => (
            <div key={choice} className="flex items-center gap-1.5">
              <RadioGroupItem id={`${showId}-${choice}`} value={choice} />
              <Label htmlFor={`${showId}-${choice}`} className="text-xs font-normal">
                {t(`igdbSearch.show.${choice}`)}
              </Label>
            </div>
          ))}
        </RadioGroup>
      </div>
      <Command shouldFilter={false} className="rounded-lg border shadow-md">
        <CommandInput
          placeholder={placeholder ?? t('igdbSearch.placeholder')}
          value={query}
          onValueChange={setQuery}
          disabled={disabled}
          autoFocus={autoFocus}
        />
        <CommandList>
          {/* Loading State */}
          {showLoading && (
            <div className="flex items-center justify-center py-6">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              <span className="ml-2 text-sm text-muted-foreground">
                {t('igdbSearch.searching')}
              </span>
            </div>
          )}

          {/* Minimum Characters Message */}
          {showMinChars && (
            <div className="flex flex-col items-center justify-center py-6 text-muted-foreground">
              <Search className="h-8 w-8 mb-2 opacity-50" />
              <p className="text-sm">{t('igdbSearch.minChars')}</p>
            </div>
          )}

          {/* Empty State */}
          {showEmpty && (
            <CommandEmpty>
              <div className="flex flex-col items-center justify-center py-6">
                <Gamepad2 className="h-8 w-8 mb-2 text-muted-foreground/50" />
                <p className="text-sm text-muted-foreground">
                  {t('igdbSearch.noResults', { query: debouncedQuery })}
                </p>
                {show === 'all' ? (
                  <p className="text-xs text-muted-foreground mt-1">
                    {t('igdbSearch.tryDifferent')}
                  </p>
                ) : (
                  <Button
                    variant="link"
                    size="sm"
                    className="mt-1 h-auto p-0 text-xs"
                    onClick={() => changeShow('all')}
                  >
                    {t('igdbSearch.showAllResults')}
                  </Button>
                )}
              </div>
            </CommandEmpty>
          )}

          {/* Results */}
          {showResults && (
            <CommandGroup heading={t('igdbSearch.found', { count: results.length })}>
              {results.map((game) => (
                <GameResultItem
                  key={game.igdb_id}
                  game={game}
                  onSelect={() => handleSelect(game)}
                  showLibraryStatus={showLibraryStatus}
                />
              ))}
            </CommandGroup>
          )}

          {/* Initial State */}
          {!query && (
            <div className="flex flex-col items-center justify-center py-8 text-muted-foreground">
              <Search className="h-10 w-10 mb-3 opacity-50" />
              <p className="text-sm font-medium">{t('igdbSearch.initialTitle')}</p>
              <p className="text-xs mt-1">{t('igdbSearch.initialHint')}</p>
            </div>
          )}
        </CommandList>
      </Command>
    </div>
  );
}

// ============================================================================
// Hooks
// ============================================================================

/**
 * Debounce hook to delay value updates.
 */
function useDebounce<T>(value: T, delay: number): T {
  const [debouncedValue, setDebouncedValue] = React.useState(value);

  React.useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedValue(value);
    }, delay);

    return () => {
      clearTimeout(timer);
    };
  }, [value, delay]);

  return debouncedValue;
}

// ============================================================================
// Exports
// ============================================================================

export type { IGDBGameCandidate };
