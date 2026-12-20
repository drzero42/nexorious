import { describe, it, expect } from 'vitest';
import { copiesFromParent } from './parent-copies';
import type { Platform } from '@/types/platform';

const platform = (name: string) => ({ name }) as Platform;

describe('copiesFromParent', () => {
  it("selects the parent's copies on the platforms the DLC is on", () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'playstation-5', storefront: 'playstation-store' },
      ],
      [platform('pc-windows')],
    );
    expect(got.map(({ platform, storefront }) => ({ platform, storefront }))).toEqual([
      { platform: 'pc-windows', storefront: 'steam' },
    ]);
  });

  it('keeps every copy when IGDB lists no platform for the DLC', () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'playstation-5', storefront: undefined },
      ],
      [],
    );
    expect(got.map((s) => s.platform)).toEqual(['pc-windows', 'playstation-5']);
    expect(got[1].storefront).toBeUndefined();
  });

  it('gives each selection its own key and lists a copy once', () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'pc-windows', storefront: 'epic-games-store' },
      ],
      [],
    );
    expect(got).toHaveLength(2);
    expect(new Set(got.map((s) => s.key)).size).toBe(2);
  });

  it('selects nothing for a parent with no copies', () => {
    expect(copiesFromParent([], [platform('pc-windows')])).toEqual([]);
  });
});
