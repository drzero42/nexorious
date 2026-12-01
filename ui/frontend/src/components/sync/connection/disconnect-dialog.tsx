import { Loader2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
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

interface DisconnectDialogProps {
  /** Service name shown in the confirmation title, e.g. "Steam". */
  serviceLabel: string;
  isDisconnecting: boolean;
  onDisconnect: () => void;
}

/** Outline "Disconnect" button guarded by a confirmation dialog. */
export function DisconnectDialog({
  serviceLabel,
  isDisconnecting,
  onDisconnect,
}: DisconnectDialogProps) {
  const { t } = useTranslation('sync');
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="outline" disabled={isDisconnecting}>
          {isDisconnecting ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {t('connection.disconnect.pending')}
            </>
          ) : (
            t('connection.disconnect.button')
          )}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {t('connection.disconnect.title', { service: serviceLabel })}
          </AlertDialogTitle>
          <AlertDialogDescription>{t('connection.disconnect.description')}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction onClick={onDisconnect}>
            {t('connection.disconnect.button')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
