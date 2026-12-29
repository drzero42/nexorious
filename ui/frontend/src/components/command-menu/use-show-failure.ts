import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';

/** Shows the error of a change to a game when it fails. */
export function useShowFailure(): (change: Promise<unknown>) => void {
  const { t } = useTranslation('games');
  return (change) => {
    change.catch((err: unknown) => toast.error(errorText(err, t('edit.updateFailed'))));
  };
}
