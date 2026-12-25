import { describe, it, expect } from 'vitest';
import { i18n } from '@/i18n';
import {
  ACHIEVEMENT_PRESETS,
  achievementFilterLabel,
  achievementPercent,
  achievementFacetsFromSearch,
  achievementFacetsToSearch,
  achievementFacetsActive,
  invalidAchievementFacet,
  matchingPreset,
  sortByAchievements,
} from './achievements';
import type { UserGame } from '@/types';

const game = (id: string, progress: { unlocked: number; total: number } | null) =>
  ({ id, achievement_progress: progress }) as UserGame;

describe('sortByAchievements', () => {
  const games = [
    game('none', null),
    game('half', { unlocked: 5, total: 10 }),
    game('done', { unlocked: 20, total: 20 }),
    game('started', { unlocked: 1, total: 50 }),
  ];
  const ids = (gs: UserGame[]) => gs.map((g) => g.id);

  it('sorts by percentage unlocked, games without progress last both ways', () => {
    expect(ids(sortByAchievements(games, 'achievement_pct', 'asc'))).toEqual([
      'started',
      'half',
      'done',
      'none',
    ]);
    expect(ids(sortByAchievements(games, 'achievement_pct', 'desc'))).toEqual([
      'done',
      'half',
      'started',
      'none',
    ]);
  });

  it('sorts by achievements missing, games without progress last both ways', () => {
    // done 0, half 5, started 49 missing
    expect(ids(sortByAchievements(games, 'achievements_missing', 'asc'))).toEqual([
      'done',
      'half',
      'started',
      'none',
    ]);
    expect(ids(sortByAchievements(games, 'achievements_missing', 'desc'))).toEqual([
      'started',
      'half',
      'done',
      'none',
    ]);
  });
});

describe('achievementPercent', () => {
  it('rounds down, so only a game with every achievement is at 100%', () => {
    expect(achievementPercent({ unlocked: 199, total: 200 })).toBe(99);
    expect(achievementPercent({ unlocked: 200, total: 200 })).toBe(100);
    expect(achievementPercent({ unlocked: 0, total: 12 })).toBe(0);
    // 0.29 * 100 is 28.999… in floating point.
    expect(achievementPercent({ unlocked: 29, total: 100 })).toBe(29);
  });
});

describe('presets', () => {
  it('fill the facets the issue names', () => {
    expect(Object.fromEntries(ACHIEVEMENT_PRESETS.map((p) => [p.id, p.facets]))).toEqual({
      complete: { achievements_missing_max: 0 },
      almostThere: { achievements_missing_min: 1, achievements_missing_max: 5 },
      barelyStarted: { achievement_pct_max: 10 },
    });
  });

  it('a filter equal to a preset matches it; anything else matches none', () => {
    expect(matchingPreset({ achievements_missing_min: 1, achievements_missing_max: 5 })?.id).toBe(
      'almostThere',
    );
    expect(
      matchingPreset({ achievements_missing_max: 0, has_achievements: true })?.id,
    ).toBeUndefined();
    expect(matchingPreset({})).toBeUndefined();
  });
});

describe('achievementFacetsActive', () => {
  it('is true when any facet is set, zero included', () => {
    expect(achievementFacetsActive({})).toBe(false);
    expect(achievementFacetsActive({ achievements_missing_max: 0 })).toBe(true);
    expect(achievementFacetsActive({ has_achievements: true })).toBe(true);
  });
});

describe('invalidAchievementFacet', () => {
  it('accepts valid facets, bounds included', () => {
    expect(invalidAchievementFacet({})).toBeNull();
    expect(
      invalidAchievementFacet({
        achievements_missing_min: 0,
        achievements_missing_max: 0,
        achievement_pct_min: 0,
        achievement_pct_max: 100,
      }),
    ).toBeNull();
  });

  it('names the facet the server would refuse', () => {
    expect(invalidAchievementFacet({ achievements_missing_min: -1 })).toBe(
      'achievements_missing_min',
    );
    expect(invalidAchievementFacet({ achievements_missing_max: 1.5 })).toBe(
      'achievements_missing_max',
    );
    expect(
      invalidAchievementFacet({ achievements_missing_min: 6, achievements_missing_max: 5 }),
    ).toBe('achievements_missing_min');
    expect(invalidAchievementFacet({ achievement_pct_max: 100.5 })).toBe('achievement_pct_max');
    expect(invalidAchievementFacet({ achievement_pct_min: 50, achievement_pct_max: 10 })).toBe(
      'achievement_pct_min',
    );
  });
});

describe('achievementFilterLabel', () => {
  const t = i18n.getFixedT(null, 'games');
  it('names a preset, else the ranges, else "has data"', () => {
    expect(achievementFilterLabel(t, {})).toBeNull();
    expect(achievementFilterLabel(t, { achievements_missing_max: 0 })).toBe('Achievements: 100%');
    expect(
      achievementFilterLabel(t, { achievements_missing_min: 2, achievement_pct_min: 50 }),
    ).toBe('Achievements: 2+ missing, ≥ 50%');
    expect(
      achievementFilterLabel(t, { achievements_missing_min: 2, achievements_missing_max: 3 }),
    ).toBe('Achievements: 2–3 missing');
    expect(achievementFilterLabel(t, { achievement_pct_max: 20 })).toBe('Achievements: ≤ 20%');
    expect(achievementFilterLabel(t, { has_achievements: true })).toBe('Games with achievements');
  });
});

describe('achievement facets in the library URL', () => {
  it('round-trip, zero included', () => {
    const f = {
      has_achievements: true as const,
      achievements_missing_min: 0,
      achievements_missing_max: 5,
      achievement_pct_min: 12.5,
      achievement_pct_max: 100,
    };
    const search = achievementFacetsToSearch(f);
    expect(search).toEqual({
      hasAchievements: 'true',
      achievementsMissingMin: '0',
      achievementsMissingMax: '5',
      achievementPctMin: '12.5',
      achievementPctMax: '100',
    });
    expect(achievementFacetsFromSearch((k) => search[k])).toEqual(f);
  });

  it('clears every key when unset, and ignores what is not a number', () => {
    expect(achievementFacetsToSearch(undefined)).toEqual({
      hasAchievements: undefined,
      achievementsMissingMin: undefined,
      achievementsMissingMax: undefined,
      achievementPctMin: undefined,
      achievementPctMax: undefined,
    });
    const from = { hasAchievements: 'false', achievementPctMax: 'lots' } as Record<string, string>;
    expect(achievementFacetsFromSearch((k) => from[k])).toBeUndefined();
  });
});
