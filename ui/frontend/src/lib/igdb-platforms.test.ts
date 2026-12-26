import { describe, it, expect } from 'vitest';
import { splitByIgdb, storedIgdbPlatformIds } from './igdb-platforms';
import type { Platform } from '@/types/platform';

const PLATFORMS: Platform[] = [
  { name: 'android', display_name: 'Android', igdb_platform_ids: [34] },
  { name: 'playstation-5', display_name: 'PlayStation 5', igdb_platform_ids: [167] },
  { name: 'xbox-series', display_name: 'Xbox Series X/S', igdb_platform_ids: [169] },
];

const names = (platforms: Platform[]) => platforms.map((p) => p.name);

describe('splitByIgdb', () => {
  it('splits the platforms by the IDs IGDB lists, each group in the given order', () => {
    const { listed, others } = splitByIgdb(PLATFORMS, [169, 167]);
    expect(names(listed)).toEqual(['playstation-5', 'xbox-series']);
    expect(names(others)).toEqual(['android']);
  });

  it.each([
    ['no IGDB platforms are known', undefined],
    ['IGDB lists none', []],
    ['IGDB lists none that Nexorious supports', [9999]],
  ])('lists no platform when %s', (_, ids) => {
    const { listed, others } = splitByIgdb(PLATFORMS, ids);
    expect(listed).toEqual([]);
    expect(names(others)).toEqual(['android', 'playstation-5', 'xbox-series']);
  });

  it.each([
    ['only on a headset the platform covers', [165]],
    ['on both the platform and its headset', [48, 165]],
  ])('lists a platform once for a game IGDB lists %s', (_, ids) => {
    const ps4 = {
      name: 'playstation-4',
      display_name: 'PlayStation 4',
      igdb_platform_ids: [48, 165],
    };
    const { listed, others } = splitByIgdb([...PLATFORMS, ps4], ids);
    expect(names(listed)).toEqual(['playstation-4']);
    expect(names(others)).toEqual(['android', 'playstation-5', 'xbox-series']);
  });

  it('never lists a platform without an IGDB ID', () => {
    const { listed } = splitByIgdb([{ name: 'other', display_name: 'Other' }], [167]);
    expect(listed).toEqual([]);
  });
});

describe('storedIgdbPlatformIds', () => {
  it('reads the JSON array stored with a game', () => {
    expect(storedIgdbPlatformIds('[169,167]')).toEqual([169, 167]);
  });

  it.each([
    ['nothing', undefined],
    ['null', null],
    ['an empty string', ''],
    ['the old comma-separated list', '169,167'],
    ['the old list with one ID', '169'],
    ['a JSON null', 'null'],
    ['a JSON object', '{"167":true}'],
  ])('counts %s as no stored platforms', (_, stored) => {
    expect(storedIgdbPlatformIds(stored)).toEqual([]);
  });
});
