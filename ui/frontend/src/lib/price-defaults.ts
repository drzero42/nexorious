import { parseDiscount } from '@/lib/price';
import type { PriceDefaults, PriceDefaultsInput } from '@/types/price-tracking';

/** The defaults while they are edited: the discount as typed. */
export interface DefaultsDraft {
  storefronts: string[];
  platforms: string[];
  discount: string;
}

export function draftOf(d: PriceDefaults): DefaultsDraft {
  return { storefronts: d.storefronts, platforms: d.platforms, discount: String(d.minDiscount) };
}

const sameNames = (a: string[], b: string[]) =>
  a.length === b.length && a.every((name) => b.includes(name));

/** What a draft says, or null when it can't be saved. The storefronts and platforms are left
 * out unless they differ from the defaults: saving them would count as choosing them. */
export function readDraft(
  draft: DefaultsDraft,
  defaults: PriceDefaults,
): Omit<PriceDefaultsInput, 'frequency'> | null {
  const minDiscount = parseDiscount(draft.discount);
  if (minDiscount === null || draft.storefronts.length === 0 || draft.platforms.length === 0) {
    return null;
  }
  return {
    minDiscount,
    ...(!sameNames(draft.storefronts, defaults.storefronts) && { storefronts: draft.storefronts }),
    ...(!sameNames(draft.platforms, defaults.platforms) && { platforms: draft.platforms }),
  };
}
