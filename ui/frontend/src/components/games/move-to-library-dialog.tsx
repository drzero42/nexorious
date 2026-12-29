import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '@/api/error-text';
import { CopyDetailsSection, PlatformCheckboxes } from '@/components/games/copy-picker';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import type { PlatformSelection } from '@/components/ui/platform-selector';
import { Skeleton } from '@/components/ui/skeleton';
import { useAllPlatforms, useMoveToLibrary } from '@/hooks';
import { storedIgdbPlatformIds } from '@/lib/igdb-platforms';
import { copiesToSave, type CopyDetails } from '@/lib/new-copies';
import type { UserGame } from '@/types';

interface MoveToLibraryDialogProps {
  game: UserGame;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where the focus goes when the dialog closes. */
  onCloseAutoFocus?: (event: Event) => void;
}

/** Asks for the copies of a Wishlist game and moves it to the library. */
export function MoveToLibraryDialog({
  game,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: MoveToLibraryDialogProps) {
  const { t } = useTranslation('games');
  const { data: platforms = [], isLoading } = useAllPlatforms();
  const moveToLibrary = useMoveToLibrary();
  const igdbPlatformIds = useMemo(
    () => storedIgdbPlatformIds(game.game.igdb_platform_ids),
    [game.game.igdb_platform_ids],
  );

  const [selections, setSelections] = useState<PlatformSelection[]>([]);
  const [details, setDetails] = useState<CopyDetails>({});
  const [failure, setFailure] = useState<unknown>(null);

  const canConfirm = selections.length > 0 && !moveToLibrary.isPending;

  const handleConfirm = async () => {
    if (!canConfirm) return;
    setFailure(null);
    try {
      await moveToLibrary.mutateAsync({
        userGameId: game.id,
        platforms: copiesToSave(selections, details),
      });
      onOpenChange(false);
    } catch (err) {
      setFailure(err);
    }
  };

  // Kept open while it saves: a failure shows here.
  const handleOpenChange = (isOpen: boolean) => {
    if (!moveToLibrary.isPending) onOpenChange(isOpen);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      {/* Only the platforms scroll: the buttons stay in view below them. */}
      <DialogContent
        className="flex flex-col overflow-hidden sm:max-w-lg"
        onCloseAutoFocus={onCloseAutoFocus}
      >
        <DialogHeader>
          <DialogTitle>{t('detail.move.title')}</DialogTitle>
          <DialogDescription>{t('detail.move.description')}</DialogDescription>
        </DialogHeader>

        <div className="-mx-6 min-h-0 space-y-6 overflow-y-auto px-6 py-2">
          {isLoading ? (
            <Skeleton className="h-14 w-full" />
          ) : (
            <PlatformCheckboxes
              platforms={platforms}
              igdbPlatformIds={igdbPlatformIds}
              selectedPlatforms={selections}
              onChange={setSelections}
              disabled={moveToLibrary.isPending}
            />
          )}

          {selections.length > 0 && (
            <CopyDetailsSection
              platforms={platforms}
              selectedPlatforms={selections}
              details={details}
              onChange={setDetails}
              disabled={moveToLibrary.isPending}
            />
          )}
        </div>

        {failure != null && (
          <p className="text-sm text-destructive">{errorText(failure, t('detail.move.failed'))}</p>
        )}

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
