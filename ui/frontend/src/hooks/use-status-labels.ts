import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { OwnershipStatus, PlayStatus } from '@/types';

/**
 * Display labels for play and ownership statuses: the `common` catalog's
 * playStatus.<value> / ownershipStatus.<value>, in the language shown. A
 * status without a label shows as its raw value.
 */
export function useStatusLabels() {
  const { t } = useTranslation('common');
  const playStatusLabel = useCallback(
    (status: PlayStatus | string) => t(`playStatus.${status}`, { defaultValue: status }),
    [t],
  );
  const ownershipStatusLabel = useCallback(
    (status: OwnershipStatus | string) => t(`ownershipStatus.${status}`, { defaultValue: status }),
    [t],
  );
  return { playStatusLabel, ownershipStatusLabel };
}
