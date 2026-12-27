import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '@/api/error-text';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { useChangePriceTracking } from '@/hooks/use-price-tracking';
import type { GamePriceTracking } from '@/types/price-tracking';
import { PlatformList } from './platform-list';

interface WantedPlatformsDialogProps {
  userGameId: string;
  game: GamePriceTracking;
  onClose: () => void;
}

/** Chooses the platforms one wishlisted game is wanted on. Mount it to open it. */
export function WantedPlatformsDialog({ userGameId, game, onClose }: WantedPlatformsDialogProps) {
  const { t } = useTranslation('games');
  const [selected, setSelected] = useState(game.platforms);
  const change = useChangePriceTracking(userGameId);

  const save = (platforms: string[] | null) =>
    change.mutate({ kind: 'platforms', platforms }, { onSuccess: onClose });

  return (
    <Dialog open onOpenChange={(open) => !open && !change.isPending && onClose()}>
      <DialogContent className="flex flex-col overflow-hidden sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('priceTracking.platforms.title')}</DialogTitle>
          <DialogDescription>{t('priceTracking.platforms.description')}</DialogDescription>
        </DialogHeader>
        <PlatformList
          label={t('priceTracking.platforms.title')}
          selected={selected}
          onChange={setSelected}
          disabled={change.isPending}
        />
        {change.isError && (
          <p className="text-sm text-destructive">
            {errorText(change.error, t('priceTracking.failed'))}
          </p>
        )}
        <DialogFooter>
          {game.platformsChosen && (
            <Button
              variant="outline"
              className="sm:mr-auto"
              onClick={() => save(null)}
              disabled={change.isPending}
            >
              {t('priceTracking.platforms.useDefault')}
            </Button>
          )}
          <Button variant="outline" onClick={onClose} disabled={change.isPending}>
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button
            onClick={() => save(selected)}
            disabled={selected.length === 0 || change.isPending}
          >
            {change.isPending ? t('priceTracking.platforms.saving') : t('priceTracking.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
