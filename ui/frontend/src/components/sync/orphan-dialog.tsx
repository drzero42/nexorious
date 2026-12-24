import { useTranslation } from 'react-i18next';
import type { OrphanAction } from '@/api/sync';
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

export interface OrphanDialogProps {
  /** The library game of the current match, when known. */
  current?: string | null;
  /** The storefront entry being rematched. */
  subject: string;
  /** The game it is matched to instead. */
  newTitle: string;
  onChoose: (action: OrphanAction) => void;
  onCancel: () => void;
}

/**
 * OrphanDialog asks keep or remove when a Rematch would leave the library game
 * of the current match with no copies; the chosen game is added either way.
 */
export function OrphanDialog({
  current,
  subject,
  newTitle,
  onChoose,
  onCancel,
}: OrphanDialogProps) {
  const { t } = useTranslation(['sync', 'common']);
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
            {current
              ? t('externalGames.orphan.title', { game: current })
              : t('externalGames.orphan.titleFallback')}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {t('externalGames.orphan.description', {
              subject,
              newTitle,
              current: current ?? t('externalGames.orphan.currentFallback'),
            })}
            <span className="mt-2 block">
              {t('externalGames.orphan.addedEitherWay', { newTitle })}
            </span>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={onCancel}>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction variant="outline" onClick={() => onChoose('keep')}>
            {t('externalGames.orphan.keep')}
          </AlertDialogAction>
          <AlertDialogAction variant="destructive-solid" onClick={() => onChoose('remove')}>
            {t('externalGames.orphan.remove')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
