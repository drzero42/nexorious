import { describe, it, expect } from 'vitest';
import { offeredPlatforms } from './offered-platforms';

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
