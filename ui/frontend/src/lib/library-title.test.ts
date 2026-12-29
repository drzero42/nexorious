import { describe, it, expect } from 'vitest';
import { i18n } from '@/i18n';
import { buildLibraryTitle as build, type LibraryTitleT } from './library-title';

// The English catalog, as the library page passes its own `t`.
const t: LibraryTitleT = i18n.getFixedT(null, ['games', 'common']);
type TitleArgs = Parameters<typeof build> extends [LibraryTitleT, ...infer Rest] ? Rest : never;
const buildLibraryTitle = (...args: TitleArgs) => build(t, ...args);

describe('buildLibraryTitle', () => {
  it('is just "Library" with no filters and default sort', () => {
    expect(buildLibraryTitle({}, 'title', 'asc')).toBe('Library | Nexorious');
  });

  it('summarises a single status filter', () => {
    expect(buildLibraryTitle({ status: ['not_started'] }, 'title', 'asc')).toBe(
      'Not Started — Library | Nexorious',
    );
  });

  it('names the achievement filter', () => {
    expect(
      buildLibraryTitle({ achievements: { achievements_missing_max: 0 } }, 'title', 'asc'),
    ).toBe('Achievements: 100% — Library | Nexorious');
  });

  it('uses platform display names from the lookup', () => {
    const title = buildLibraryTitle(
      { status: ['not_started'], platforms: ['pc-windows'] },
      'title',
      'asc',
      { platformLabels: { 'pc-windows': 'PC' } },
    );
    expect(title).toBe('Not Started, PC — Library | Nexorious');
  });

  it('falls back to a humanised value when a platform label is missing', () => {
    expect(buildLibraryTitle({ platforms: ['pc-windows'] }, 'title', 'asc')).toBe(
      'Pc Windows — Library | Nexorious',
    );
  });

  it('appends a non-default sort after the filters', () => {
    expect(buildLibraryTitle({ status: ['not_started'] }, 'rating_average', 'desc')).toBe(
      'Not Started · by IGDB Rating — Library | Nexorious',
    );
  });

  it('shows sort alone when there are no filters', () => {
    expect(buildLibraryTitle({}, 'rating_average', 'desc')).toBe(
      'by IGDB Rating — Library | Nexorious',
    );
  });

  it('omits the default sort (title/asc)', () => {
    expect(buildLibraryTitle({ status: ['completed'] }, 'title', 'asc')).toBe(
      'Completed — Library | Nexorious',
    );
  });

  it('treats a non-default direction on the default field as a sort', () => {
    expect(buildLibraryTitle({}, 'title', 'desc')).toBe('by Title — Library | Nexorious');
  });

  it('includes the loved filter', () => {
    expect(buildLibraryTitle({ isLoved: true }, 'title', 'asc')).toBe(
      'Loved — Library | Nexorious',
    );
    expect(buildLibraryTitle({ isLoved: false }, 'title', 'asc')).toBe(
      'Not loved — Library | Nexorious',
    );
  });

  it('caps the number of labels and reports the remainder', () => {
    const title = buildLibraryTitle(
      { genres: ['Action', 'RPG', 'Strategy', 'Puzzle', 'Racing', 'Sports'] },
      'title',
      'asc',
    );
    expect(title).toBe('Action, RPG, Strategy, Puzzle, +2 more — Library | Nexorious');
  });
});
