import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import type { OwnershipStatus, PlayStatus } from '@/types';

/**
 * Display labels for play and ownership statuses: the `common` catalog's
 * playStatus.<value> / ownershipStatus.<value>, in the language shown.
 */
export function useStatusLabels() {
  const { t } = useTranslation('common');
  const playStatusLabel = useCallback((status: PlayStatus) => t(`playStatus.${status}`), [t]);
  const ownershipStatusLabel = useCallback(
    (status: OwnershipStatus) => t(`ownershipStatus.${status}`),
    [t],
  );
  return { playStatusLabel, ownershipStatusLabel };
}
