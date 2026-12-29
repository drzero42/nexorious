import { useTranslation } from 'react-i18next';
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
import { useChangeUserGameCopies } from '@/hooks/use-games';
import { formatPlatformLabel } from '@/lib/game-utils';
import type { UserGame, UserGamePlatform } from '@/types';
import { useShowFailure } from './use-show-failure';

interface RemoveCopyDialogProps {
  game: UserGame;
  copy: UserGamePlatform;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where the focus goes when the dialog closes. */
  onCloseAutoFocus: (event: Event) => void;
}

/** Asks before removing a Copy of a game, which stays in the Library. */
export function RemoveCopyDialog({
  game,
  copy,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: RemoveCopyDialogProps) {
  const { t } = useTranslation(['shell', 'common']);
  const { changeCopies } = useChangeUserGameCopies(game.id);
  const showFailure = useShowFailure();

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('commandMenu.game.removeCopyConfirm')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('commandMenu.game.removeCopyDescription', {
              copy: formatPlatformLabel(copy),
              title: game.game.title,
            })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction
            onClick={() => showFailure(changeCopies({ remove: copy.id }))}
            variant="destructive-solid"
          >
            {t('remove', { ns: 'common' })}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
