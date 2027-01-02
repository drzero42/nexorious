import { describe, it, expect } from 'vitest';
import { planPlatformChanges, type PlatformDetailState } from './platform-reconcile';
import { OwnershipStatus } from '@/types';
import type { UserGamePlatform } from '@/types';

const orig = (
  id: string,
  platform: string,
  storefront: string | undefined,
  extra: Partial<UserGamePlatform> = {},
): UserGamePlatform => ({
  id,
  platform,
  storefront,
  is_available: true,
  hours_played: 0,
  ownership_status: OwnershipStatus.OWNED,
  created_at: '2024-01-01T00:00:00Z',
  ...extra,
});

const detail = (
  hoursPlayed = 0,
  ownershipStatus = OwnershipStatus.OWNED,
  acquiredDate = '',
): PlatformDetailState => ({ hoursPlayed, ownershipStatus, acquiredDate });

describe('planPlatformChanges', () => {
  it('emits an update carrying the new storefront when it changes (#847)', () => {
    const original = [
      orig('ugp-1', 'pc', 'steam', { hours_played: 10, acquired_date: '2024-01-15' }),
    ];
    const selections = [
      { key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: 'epic-games-store' },
    ];
    const details = { 'ugp-1': detail(10, OwnershipStatus.OWNED, '2024-01-15') };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs.adds).toEqual([]);
    expect(cs.removes).toEqual([]);
    expect(cs.updates).toEqual([
      {
        id: 'ugp-1',
        platform: 'pc',
        storefront: 'epic-games-store',
        hoursPlayed: 10,
        ownershipStatus: OwnershipStatus.OWNED,
        acquiredDate: '2024-01-15',
      },
    ]);
  });

  it.each([
    ['only the platform', undefined, undefined, ''],
    ['the platform and the storefront', undefined, 'rockstar-store', 'rockstar-store'],
    ['the platform under a kept storefront', 'steam', 'steam', 'steam'],
  ])(
    'updates the same copy on a change of %s, keeping its other details (#2279)',
    (_, oldStorefront, newStorefront, sent) => {
      const original = [
        orig('ugp-1', 'xbox-series', oldStorefront, {
          hours_played: 10,
          ownership_status: OwnershipStatus.BORROWED,
          acquired_date: '2024-01-15',
        }),
      ];
      const selections = [
        { key: 'ugp-1', id: 'ugp-1', platform: 'pc-windows', storefront: newStorefront },
      ];
      const details = { 'ugp-1': detail(10, OwnershipStatus.BORROWED, '2024-01-15') };

      expect(planPlatformChanges(original, selections, details)).toEqual({
        adds: [],
        removes: [],
        updates: [
          {
            id: 'ugp-1',
            platform: 'pc-windows',
            storefront: sent,
            hoursPlayed: 10,
            ownershipStatus: OwnershipStatus.BORROWED,
            acquiredDate: '2024-01-15',
          },
        ],
      });
    },
  );

  it('removes the correct row id and leaves the sibling when a duplicate is deleted (#846)', () => {
    const original = [orig('ugp-1', 'pc', 'steam'), orig('ugp-2', 'pc', undefined)];
    const selections = [{ key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: 'steam' }];
    const details = { 'ugp-1': detail(0), 'ugp-2': detail(0) };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs.removes).toEqual([{ id: 'ugp-2' }]);
    expect(cs.adds).toEqual([]);
    expect(cs.updates).toEqual([]);
  });

  it('treats a selection without an id as an add carrying its detail state (keyed by key)', () => {
    const selections = [{ key: 'new-1', platform: 'ps5', storefront: 'playstation-store' }];
    const details = { 'new-1': detail(8, OwnershipStatus.BORROWED, '2024-03-01') };

    const cs = planPlatformChanges([], selections, details);

    expect(cs.adds).toEqual([
      {
        platform: 'ps5',
        storefront: 'playstation-store',
        hoursPlayed: 8,
        ownershipStatus: OwnershipStatus.BORROWED,
        acquiredDate: '2024-03-01',
      },
    ]);
    expect(cs.removes).toEqual([]);
    expect(cs.updates).toEqual([]);
  });

  it('defaults an add’s detail fields when no detail state is present', () => {
    const selections = [{ key: 'new-1', platform: 'ps5', storefront: 'playstation-store' }];

    const cs = planPlatformChanges([], selections, {});

    expect(cs.adds).toEqual([
      {
        platform: 'ps5',
        storefront: 'playstation-store',
        hoursPlayed: 0,
        ownershipStatus: OwnershipStatus.OWNED,
        acquiredDate: undefined,
      },
    ]);
  });

  it('emits nothing when there are no changes', () => {
    const original = [
      orig('ugp-1', 'pc', 'steam', { hours_played: 10, acquired_date: '2024-01-15' }),
    ];
    const selections = [{ key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: 'steam' }];
    const details = { 'ugp-1': detail(10, OwnershipStatus.OWNED, '2024-01-15') };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs).toEqual({ adds: [], removes: [], updates: [] });
  });

  // The update carries '' rather than undefined: undefined is dropped from the
  // JSON body and the backend would keep the old storefront (#1501).
  it('emits an update carrying an empty storefront when it is cleared to none (#847, #1501)', () => {
    const original = [orig('ugp-1', 'pc', 'steam', { hours_played: 4 })];
    const selections = [{ key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: undefined }];
    const details = { 'ugp-1': detail(4) };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs.updates).toEqual([
      {
        id: 'ugp-1',
        platform: 'pc',
        storefront: '',
        hoursPlayed: 4,
        ownershipStatus: OwnershipStatus.OWNED,
        acquiredDate: '',
      },
    ]);
  });

  it('emits an update carrying an empty acquiredDate when a set date is cleared (#849)', () => {
    const original = [
      orig('ugp-1', 'pc', 'steam', { hours_played: 10, acquired_date: '2024-01-15' }),
    ];
    const selections = [{ key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: 'steam' }];
    const details = { 'ugp-1': detail(10, OwnershipStatus.OWNED, '') };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs.updates).toEqual([
      {
        id: 'ugp-1',
        platform: 'pc',
        storefront: 'steam',
        hoursPlayed: 10,
        ownershipStatus: OwnershipStatus.OWNED,
        acquiredDate: '',
      },
    ]);
  });

  it('emits an update when ownership or hours change', () => {
    const original = [orig('ugp-1', 'pc', 'steam', { hours_played: 5 })];
    const selections = [{ key: 'ugp-1', id: 'ugp-1', platform: 'pc', storefront: 'steam' }];
    const details = { 'ugp-1': detail(12, OwnershipStatus.BORROWED, '') };

    const cs = planPlatformChanges(original, selections, details);

    expect(cs.updates).toEqual([
      {
        id: 'ugp-1',
        platform: 'pc',
        storefront: 'steam',
        hoursPlayed: 12,
        ownershipStatus: OwnershipStatus.BORROWED,
        acquiredDate: '',
      },
    ]);
  });
});
