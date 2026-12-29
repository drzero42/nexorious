import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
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
import { useDeleteUserGame } from '@/hooks';

interface RemoveGameDialogProps {
  userGameId: string;
  title: string;
  /** Runs once the game is removed. */
  onRemoved?: () => void;
  /** The button that opens the dialog; without one, control it with `open`. */
  trigger?: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Where the focus goes when the dialog closes. */
  onCloseAutoFocus?: (event: Event) => void;
}

/** Asks before removing a game from the Collection. */
export function RemoveGameDialog({
  userGameId,
  title,
  onRemoved,
  trigger,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: RemoveGameDialogProps) {
  const { t } = useTranslation('games');
  const { mutateAsync: deleteGame } = useDeleteUserGame();

  const handleRemove = async () => {
    try {
      await deleteGame(userGameId);
    } catch (err) {
      toast.error(errorText(err, t('detail.removeFailed')));
      return;
    }
    onRemoved?.();
  };

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      {trigger && <AlertDialogTrigger asChild>{trigger}</AlertDialogTrigger>}
      <AlertDialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('detail.removeTitle')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('detail.removeDescription', { title })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction onClick={() => void handleRemove()} variant="destructive-solid">
            {t('remove', { ns: 'common' })}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
