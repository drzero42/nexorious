import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '@/api/error-text';
import type { UserGamePlatformData } from '@/api/games';
import {
  PlatformDetailFields,
  type PlatformDetail,
} from '@/components/games/platform-detail-fields';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { PlatformSelector, type PlatformSelection } from '@/components/ui/platform-selector';
import { useAllPlatforms, useMoveToLibrary } from '@/hooks';
import { OwnershipStatus } from '@/types';

interface MoveToLibraryDialogProps {
  userGameId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where the focus goes when the dialog closes. */
  onCloseAutoFocus?: (event: Event) => void;
}

/** Asks for the copies of a Wishlist game and moves it to the library. */
export function MoveToLibraryDialog({
  userGameId,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: MoveToLibraryDialogProps) {
  const { t } = useTranslation('games');
  const { data: allPlatforms = [] } = useAllPlatforms();
  const moveToLibrary = useMoveToLibrary();

  const [selections, setSelections] = useState<PlatformSelection[]>([]);
  const [detail, setDetail] = useState<PlatformDetail>({
    ownershipStatus: OwnershipStatus.OWNED,
    acquiredDate: '',
    hoursPlayed: 0,
  });
  const [failure, setFailure] = useState<unknown>(null);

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

  // Kept open while it saves: a failure shows here.
  const handleOpenChange = (isOpen: boolean) => {
    if (!moveToLibrary.isPending) onOpenChange(isOpen);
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
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-lg" onCloseAutoFocus={onCloseAutoFocus}>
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
