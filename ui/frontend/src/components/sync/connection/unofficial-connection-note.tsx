import { useTranslation } from 'react-i18next';
import { Info } from 'lucide-react';
import { Alert, AlertDescription } from '@/components/ui/alert';

/**
 * What a connection card for a store without an official API shows before the
 * user signs in: the connection is unofficial, and connecting is their choice.
 * Informational only; it never blocks or confirms the sign-in.
 */
export function UnofficialConnectionNote({ service }: { service: string }) {
  const { t } = useTranslation('sync');
  return (
    <Alert variant="info">
      <Info className="h-4 w-4" />
      <AlertDescription>{t('connection.unofficial', { service })}</AlertDescription>
    </Alert>
  );
}
