export type SortField =
  | 'title'
  | 'created_at'
  | 'howlongtobeat_main'
  | 'personal_rating'
  | 'release_date'
  | 'hours_played'
  | 'rating_average';

export type SortOrder = 'asc' | 'desc';

// Labels are the `common` catalog's sort.<value>, resolved when shown.
export const SORT_FIELDS: SortField[] = [
  'title',
  'created_at',
  'howlongtobeat_main',
  'personal_rating',
  'release_date',
  'hours_played',
  'rating_average',
];
