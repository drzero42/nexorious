package filter

import "github.com/uptrace/bun"

// FilterBuilder accumulates JOINs and WHERE clauses for dynamic queries.
type FilterBuilder struct {
	joinAliases []string          // aliases in first-registration order
	joins       map[string]string // alias → "LEFT JOIN table AS alias ON ..."
	wheres      []func(*bun.SelectQuery) *bun.SelectQuery
}

// NewFilterBuilder creates an empty FilterBuilder.
func NewFilterBuilder() *FilterBuilder {
	return &FilterBuilder{joins: make(map[string]string)}
}

// AddJoin registers a JOIN clause, deduplicated by alias. Apply adds JOINs in
// the order their alias was first registered; registering an alias again
// replaces its clause but keeps its position.
func (f *FilterBuilder) AddJoin(alias, clause string) {
	if _, ok := f.joins[alias]; !ok {
		f.joinAliases = append(f.joinAliases, alias)
	}
	f.joins[alias] = clause
}

// AddGamesJoin joins the user game (alias ug) to its games row as alias g.
func (f *FilterBuilder) AddGamesJoin() {
	f.AddJoin("g", joinGames)
}

// AddWhere appends a WHERE clause function.
func (f *FilterBuilder) AddWhere(fn func(*bun.SelectQuery) *bun.SelectQuery) {
	f.wheres = append(f.wheres, fn)
}

// Apply applies all accumulated JOINs and WHEREs to the query.
func (f *FilterBuilder) Apply(q *bun.SelectQuery) *bun.SelectQuery {
	for _, alias := range f.joinAliases {
		q = q.Join(f.joins[alias])
	}
	for _, fn := range f.wheres {
		q = fn(q)
	}
	return q
}
