import { describe, it, expect } from 'vitest';
import { cardHasFacets, sanitizeFilter, isValidFilter } from './pool-filter';
import type { FilterCard, PoolFilter } from '@/types';

describe('pool-filter', () => {
  it('cardHasFacets is false for an empty card', () => {
    expect(cardHasFacets({})).toBe(false);
  });

  it('cardHasFacets is false for a card with only empty arrays / blank q', () => {
    expect(cardHasFacets({ genre: [], q: '' })).toBe(false);
  });

  it('cardHasFacets is true when any facet is set', () => {
    expect(cardHasFacets({ genre: ['RPG'] })).toBe(true);
    expect(cardHasFacets({ play_status: ['backlog'] })).toBe(true);
    expect(cardHasFacets({ play_status: [] })).toBe(false);
    expect(cardHasFacets({ is_loved: true })).toBe(true);
    expect(cardHasFacets({ rating_min: 7 })).toBe(true);
    expect(cardHasFacets({ q: 'witcher' })).toBe(true);
  });

  it('sanitizeFilter strips empty arrays and blank scalars, dropping empty cards', () => {
    const dirty: PoolFilter = {
      filters: [{ genre: ['RPG'], theme: [], q: '' }, {}, { platform: ['windows'] }],
    };
    expect(sanitizeFilter(dirty)).toEqual({
      filters: [{ genre: ['RPG'] }, { platform: ['windows'] }],
    });
  });

  it('isValidFilter is false when no card has facets', () => {
    expect(isValidFilter({ filters: [] })).toBe(false);
    expect(isValidFilter({ filters: [{}, { genre: [] }] })).toBe(false);
  });

  it('isValidFilter is true when at least one card has facets', () => {
    const f: PoolFilter = { filters: [{ genre: ['RPG'] }] };
    expect(isValidFilter(f)).toBe(true);
  });

  it('a card round-trips through sanitize unchanged when already clean', () => {
    const clean: FilterCard = { genre: ['RPG'], platform: ['windows'], is_loved: true };
    expect(sanitizeFilter({ filters: [clean] })).toEqual({ filters: [clean] });
  });
});

describe('achievement facets in a card', () => {
  it('count as facets, zero included', () => {
    expect(cardHasFacets({ achievements_missing_max: 0 })).toBe(true);
    expect(cardHasFacets({ has_achievements: true })).toBe(true);
    expect(cardHasFacets({ achievement_pct_min: 0 })).toBe(true);
  });

  it('survive sanitizing', () => {
    const card: FilterCard = {
      has_achievements: true,
      achievements_missing_min: 1,
      achievements_missing_max: 5,
      achievement_pct_min: 0.5,
      achievement_pct_max: 99.5,
    };
    expect(sanitizeFilter({ filters: [card] })).toEqual({ filters: [card] });
  });
});
