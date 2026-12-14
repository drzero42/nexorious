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
// A Sort is the list's order and owns every sort rule: the sort_by values the
// list accepts, the JOINs each one reads (added through the FilterBuilder, so
// one a filter already added is not added twice), which ones order NULLS LAST,
// and the tie-breaker that ends every order so pages stay stable.
package filter
