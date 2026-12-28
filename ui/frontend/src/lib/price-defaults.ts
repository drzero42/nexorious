import { parseDiscount } from '@/lib/price';
import type { PriceDefaults } from '@/types/price-tracking';

/** The defaults while they are edited: the discount as typed. */
export interface DefaultsDraft {
  storefronts: string[];
  platforms: string[];
  discount: string;
}

export function draftOf(d: PriceDefaults): DefaultsDraft {
  return { storefronts: d.storefronts, platforms: d.platforms, discount: String(d.minDiscount) };
}

/** What a draft says, or null when it can't be saved. */
export function readDraft(
  draft: DefaultsDraft,
): Pick<PriceDefaults, 'storefronts' | 'platforms' | 'minDiscount'> | null {
  const minDiscount = parseDiscount(draft.discount);
  if (minDiscount === null || draft.storefronts.length === 0 || draft.platforms.length === 0) {
    return null;
  }
  return { storefronts: draft.storefronts, platforms: draft.platforms, minDiscount };
}
