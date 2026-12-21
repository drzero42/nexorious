// Package filter builds the WHERE clauses and the order of a user-game list
// query: the library list and a pool's matching games. A FilterBuilder collects the joins
// (deduplicated by alias) and predicates the Apply* functions add, then
// applies them to a Bun query over user_games aliased ug.
//
// A pool's saved filter is a PoolFilter: cards OR together, the facets in a
// card AND together, and the values in one facet OR together. ParsePoolFilter
// rejects unknown keys. The exclusion of finished games from a pool is not part
// of the stored filter; the caller adds it.
//
// A Game's Achievement progress is defined here, once: the counts of its
// Copy with a total above 0 that has the highest share unlocked, then the
// fewest missing, never summed across Copies and never depending on the
// Storefront. The filters and the sort read it as a subquery joined as ap;
// BestAchievementProgress is the same rule for a game already loaded, which
// the API's responses use. AchievementFilter is its facets, shared by the list
// params (ParseAchievementFilter) and a pool card; ValidateAchievements refuses an
// invalid one with an apierror code, the only facet that refuses bad input.
//
// A Sort is the list's order and owns every sort rule: the sort_by values the
// list accepts, the JOINs each one reads (added through the FilterBuilder, so
// one a filter already added is not added twice), which ones order NULLS LAST,
// and the tie-breaker that ends every order so pages stay stable.
package filter
