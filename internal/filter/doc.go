// Package filter builds the WHERE clauses of a user-game list query: the
// library list and a pool's matching games. A FilterBuilder collects the joins
// (deduplicated by alias) and predicates the Apply* functions add, then
// applies them to a Bun query over user_games aliased ug.
//
// A pool's saved filter is a PoolFilter: cards OR together, the facets in a
// card AND together, and the values in one facet OR together. ParsePoolFilter
// rejects unknown keys. The exclusion of finished games from a pool is not part
// of the stored filter; the caller adds it.
package filter
