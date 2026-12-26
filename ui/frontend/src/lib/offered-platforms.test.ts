import { describe, it, expect } from 'vitest';
import { offeredPlatforms, offeredStorefronts } from './offered-platforms';

const platforms = [
  { name: 'pc-windows', display_name: 'PC (Windows)', enabled: true },
  { name: 'xbox', display_name: 'Xbox', enabled: false },
  { name: 'nintendo-64', display_name: 'Nintendo 64', enabled: false },
];
const names = (selected?: string[]) => offeredPlatforms(platforms, selected).map((p) => p.name);

describe('offeredPlatforms', () => {
  it('leaves out the platforms that are off', () => {
    expect(names()).toEqual(['pc-windows']);
  });

  it('keeps one that is off while it is selected', () => {
    expect(names(['nintendo-64'])).toEqual(['pc-windows', 'nintendo-64']);
  });
});

describe('offeredStorefronts', () => {
  const physical = { name: 'physical', display_name: 'Physical' };
  const steam = { name: 'steam', display_name: 'Steam' };
  const stadia = { name: 'stadia-store', display_name: 'Stadia Store' };
  const withStores = (stadiaOn: boolean) => [
    { ...platforms[0], storefronts: [steam, physical] },
    {
      name: 'google-stadia',
      display_name: 'Google Stadia',
      enabled: stadiaOn,
      storefronts: [stadia],
    },
  ];
  const offered = (stadiaOn: boolean, selected?: string[]) =>
    offeredStorefronts([physical, stadia, steam], withStores(stadiaOn), selected).map(
      (s) => s.name,
    );

  it('leaves out a storefront whose platforms are all off', () => {
    expect(offered(false)).toEqual(['physical', 'steam']);
    expect(offered(true)).toEqual(['physical', 'stadia-store', 'steam']);
  });

  it('keeps one that is selected', () => {
    expect(offered(false, ['stadia-store'])).toEqual(['physical', 'stadia-store', 'steam']);
  });
});
