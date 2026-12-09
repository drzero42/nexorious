package scheduler_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/scheduler"
	"github.com/drzero42/nexorious/internal/storefront"
)

type sentQueries struct {
	mu      sync.Mutex
	queries []string
}

func (q *sentQueries) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context { return ctx }

func (q *sentQueries) AfterQuery(_ context.Context, e *bun.QueryEvent) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.queries = append(q.queries, e.Query)
}

// The scheduler asks the database whether a sign-in is stored and never reads
// one: an old Epic sign-in can be tens of megabytes (#1723). A due store with
// a sign-in still gets its sync.
func TestCheckPendingSyncs_DoesNotReadSignIn(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)
	if _, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency)
		 VALUES (?, ?, 'steam', 'stored', 'daily')`,
		uuid.NewString(), userID,
	).Exec(ctx); err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	sent := &sentQueries{}
	db := bun.NewDB(testDB.DB, pgdialect.New()).WithQueryHook(sent)
	w := &scheduler.CheckPendingSyncsWorker{
		DB: db, LC: newTestLC(t),
		Connections: storefront.NewConnections(db, nil, storefront.Clients{}),
	}
	if err := w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{}); err != nil {
		t.Fatalf("Work: %v", err)
	}

	sent.mu.Lock()
	for _, q := range sent.queries {
		if strings.Contains(strings.ReplaceAll(q, "storefront_credentials IS NOT NULL", ""), "storefront_credentials") {
			t.Errorf("query reads the stored sign-in: %s", q)
		}
	}
	sent.mu.Unlock()

	var jobs int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND source = 'steam'`, userID).
		Scan(ctx, &jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Errorf("sync jobs = %d, want 1", jobs)
	}
}
