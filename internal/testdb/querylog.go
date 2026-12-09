package testdb

import (
	"context"
	"sync"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// QueryLog records every query sent through the bun.DB Logged returns, for a
// test that checks what SQL the code under test sends.
type QueryLog struct {
	mu      sync.Mutex
	queries []string
	// Before, when set, runs before each query is sent.
	Before func(query string)
}

// Logged returns db seen through a bun.DB that records its queries in the
// returned log.
func Logged(db *bun.DB) (*bun.DB, *QueryLog) {
	log := &QueryLog{}
	return bun.NewDB(db.DB, pgdialect.New()).WithQueryHook(log), log
}

// BeforeQuery implements bun.QueryHook.
func (l *QueryLog) BeforeQuery(ctx context.Context, e *bun.QueryEvent) context.Context {
	if l.Before != nil {
		l.Before(e.Query)
	}
	return ctx
}

// AfterQuery implements bun.QueryHook.
func (l *QueryLog) AfterQuery(_ context.Context, e *bun.QueryEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queries = append(l.queries, e.Query)
}

// Queries returns the queries sent so far, oldest first.
func (l *QueryLog) Queries() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.queries...)
}

// Reset forgets the queries sent so far.
func (l *QueryLog) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queries = nil
}
