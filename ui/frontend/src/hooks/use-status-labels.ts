import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { OwnershipStatus, PlayStatus } from '@/types';

/**
 * Display labels for play and ownership statuses: the `common` catalog's
 * playStatus.<value> / ownershipStatus.<value>, in the language shown. An
 * ownership status without a label shows as its raw value.
 */
export function useStatusLabels() {
  const { t } = useTranslation('common');
  const playStatusLabel = useCallback((status: PlayStatus) => t(`playStatus.${status}`), [t]);
  const ownershipStatusLabel = useCallback(
    (status: OwnershipStatus) => t(`ownershipStatus.${status}`, { defaultValue: status }),
    [t],
  );
  return { playStatusLabel, ownershipStatusLabel };
}
