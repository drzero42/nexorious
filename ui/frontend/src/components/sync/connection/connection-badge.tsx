import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { badgeVariants } from '@/components/ui/badge';
import { cn } from '@/lib/utils';
import type { ConnectionStatus } from './connection-state';

const LABEL_KEYS = {
  unavailable: 'serviceCard.unavailable',
  signInError: 'serviceCard.signInError',
  connected: 'connection.connected',
  notConnected: 'serviceCard.notConnected',
} as const;

const STATUS_CLASSES: Record<ConnectionStatus, string> = {
  unavailable: badgeVariants({ variant: 'muted' }),
  signInError: badgeVariants({ variant: 'destructive' }),
  connected: cn(
    badgeVariants({ variant: 'outline' }),
    'border-success/40 bg-success-muted text-success',
  ),
  notConnected: badgeVariants({ variant: 'muted' }),
};

/**
 * A storefront Connection's state (see connectionState) as a badge: grey when
 * unavailable or not connected, destructive on a sign-in error, green when
 * connected. A span, so a button can wrap it; `children` follow the label.
 */
export function ConnectionBadge({
  status,
  children,
}: {
  status: ConnectionStatus;
  children?: ReactNode;
}) {
  const { t } = useTranslation('sync');
  return (
    <span className={STATUS_CLASSES[status]}>
      {t(LABEL_KEYS[status])}
      {children}
    </span>
  );
}
