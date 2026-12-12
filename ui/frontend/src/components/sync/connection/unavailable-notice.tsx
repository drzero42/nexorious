import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Info } from 'lucide-react';
import { Alert, AlertDescription } from '@/components/ui/alert';

/**
 * What a connection card shows for a store this server cannot sync, in place
 * of its form or summary. `children` is the card's Disconnect, for a sign-in
 * stored before the store became unavailable.
 */
export function UnavailableNotice({
  service,
  children,
}: {
  service: string;
  children?: ReactNode;
}) {
  const { t } = useTranslation('sync');
  return (
    <div className="space-y-4">
      <Alert>
        <Info className="h-4 w-4" />
        <AlertDescription>{t('connection.disabled', { service })}</AlertDescription>
      </Alert>
      {children}
    </div>
  );
}
