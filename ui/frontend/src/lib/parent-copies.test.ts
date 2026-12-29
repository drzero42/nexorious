import { describe, it, expect } from 'vitest';
import { copiesFromParent } from './parent-copies';
import type { Platform } from '@/types/platform';

const PLATFORMS = [
  { name: 'pc-windows', default_storefront: 'steam' },
  { name: 'playstation-5', default_storefront: 'playstation-store' },
  { name: 'playstation-2', default_storefront: 'physical' },
  { name: 'nintendo-switch', default_storefront: 'nintendo-eshop' },
] as Platform[];
const on = (...names: string[]) => PLATFORMS.filter((p) => names.includes(p.name));
const copies = (got: { platform: string; storefront?: string }[]) =>
  got.map(({ platform, storefront }) => ({ platform, storefront }));

describe('copiesFromParent', () => {
  it("selects the game's only copy on the DLC's platforms", () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'playstation-5', storefront: 'playstation-store' },
      ],
      on('pc-windows'),
      PLATFORMS,
    );
    expect(copies(got.selected)).toEqual([{ platform: 'pc-windows', storefront: 'steam' }]);
    expect(copies(got.owned)).toEqual([{ platform: 'pc-windows', storefront: 'steam' }]);
  });

  it('selects nothing when the game has several copies on the DLC’s platforms', () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'playstation-5', storefront: 'physical' },
      ],
      on('pc-windows', 'playstation-5'),
      PLATFORMS,
    );
    expect(got.selected).toEqual([]);
    expect(copies(got.owned)).toEqual([
      { platform: 'pc-windows', storefront: 'steam' },
      { platform: 'playstation-5', storefront: 'playstation-store' },
    ]);
  });

  it('counts two stores on one platform as several copies', () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'pc-windows', storefront: 'gog' },
      ],
      on('pc-windows'),
      PLATFORMS,
    );
    expect(got.selected).toEqual([]);
    expect(got.owned).toHaveLength(2);
  });

  it("starts a physical copy's DLC in the platform's default store", () => {
    const got = copiesFromParent(
      [{ platform: 'nintendo-switch', storefront: 'physical' }],
      on('nintendo-switch'),
      PLATFORMS,
    );
    expect(copies(got.selected)).toEqual([
      { platform: 'nintendo-switch', storefront: 'nintendo-eshop' },
    ]);
  });

  it('leaves the store empty when the default store is physical too', () => {
    const got = copiesFromParent(
      [{ platform: 'playstation-2', storefront: 'physical' }],
      on('playstation-2'),
      PLATFORMS,
    );
    expect(copies(got.selected)).toEqual([{ platform: 'playstation-2', storefront: undefined }]);
  });

  it('lists a copy once, also when a physical copy becomes one already owned', () => {
    const got = copiesFromParent(
      [
        { platform: 'playstation-5', storefront: 'physical' },
        { platform: 'playstation-5', storefront: 'playstation-store' },
        { platform: 'playstation-5', storefront: 'playstation-store' },
      ],
      on('playstation-5'),
      PLATFORMS,
    );
    expect(copies(got.selected)).toEqual([
      { platform: 'playstation-5', storefront: 'playstation-store' },
    ]);
    expect(new Set(got.owned.map((s) => s.key)).size).toBe(got.owned.length);
  });

  it('keeps every copy when IGDB lists no platform for the DLC', () => {
    const got = copiesFromParent(
      [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'playstation-5', storefront: undefined },
      ],
      [],
      PLATFORMS,
    );
    expect(copies(got.owned)).toEqual([
      { platform: 'pc-windows', storefront: 'steam' },
      { platform: 'playstation-5', storefront: undefined },
    ]);
    expect(got.selected).toEqual([]);
  });

  it('selects nothing for a game with no copies', () => {
    expect(copiesFromParent([], on('pc-windows'), PLATFORMS)).toEqual({
      owned: [],
      selected: [],
    });
  });
});
