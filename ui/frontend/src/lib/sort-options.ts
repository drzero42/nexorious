export type SortField =
  | 'title'
  | 'created_at'
  | 'howlongtobeat_main'
  | 'personal_rating'
  | 'release_date'
  | 'hours_played'
  | 'rating_average';

export type SortOrder = 'asc' | 'desc';

// Each sort field, in display order, with the order it sorts in when picked.
// Labels are the `common` catalog's sort.<value>, resolved when shown.
export const DEFAULT_SORT_ORDER: Record<SortField, SortOrder> = {
  title: 'asc',
  created_at: 'desc',
  howlongtobeat_main: 'asc',
  personal_rating: 'desc',
  release_date: 'desc',
  hours_played: 'desc',
  rating_average: 'desc',
};

export const SORT_FIELDS = Object.keys(DEFAULT_SORT_ORDER) as SortField[];
