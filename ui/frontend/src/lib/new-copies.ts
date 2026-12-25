import type { UserGamePlatformData } from '@/api/games';
import type { PlatformDetail } from '@/components/games/platform-detail-fields';
import type { PlatformSelection } from '@/components/ui/platform-selector';
import { OwnershipStatus } from '@/types';

/** The details set so far for a game's new Copies, by the key of their selection. */
export type CopyDetails = Record<string, PlatformDetail>;

/** The details of a Copy until the user sets them. */
export const DEFAULT_COPY_DETAIL: PlatformDetail = {
  ownershipStatus: OwnershipStatus.OWNED,
  acquiredDate: '',
  hoursPlayed: 0,
};

/** The selected Copies with their details, as the API takes them. */
export function copiesToSave(
  selectedPlatforms: PlatformSelection[],
  details: CopyDetails,
): UserGamePlatformData[] {
  return selectedPlatforms.map((s) => {
    const detail = details[s.key] ?? DEFAULT_COPY_DETAIL;
    return {
      platform: s.platform,
      storefront: s.storefront,
      ownershipStatus: detail.ownershipStatus,
      acquiredDate: detail.acquiredDate || undefined,
      hoursPlayed: detail.hoursPlayed || undefined,
    };
  });
}
