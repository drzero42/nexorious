import { Check } from 'lucide-react';
import { useTranslation } from 'react-i18next';

interface ConnectedSummaryProps {
  name?: string;
}

/** The "Connected as …" box shown when a storefront is connected. */
export function ConnectedSummary({ name }: ConnectedSummaryProps) {
  const { t } = useTranslation('sync');
  return (
    <div className="flex items-center gap-3 rounded-lg border border-success/40 bg-success-muted p-4">
      <Check className="h-5 w-5 shrink-0 text-success" aria-hidden="true" />
      <div>
        <p className="font-medium">
          {name ? t('connection.connectedAs', { name }) : t('connection.connected')}
        </p>
      </div>
    </div>
  );
}
