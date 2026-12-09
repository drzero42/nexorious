package scheduler_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/scheduler"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/testdb"
)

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

	db, sent := testdb.Logged(testDB)
	w := &scheduler.CheckPendingSyncsWorker{
		DB: db, LC: newTestLC(t),
		Connections: storefront.NewConnections(db, nil, storefront.Clients{}),
	}
	if err := w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{}); err != nil {
		t.Fatalf("Work: %v", err)
	}

	// The column may appear only in the test for a stored sign-in, and that
	// test must reach the database.
	const nullTest = "storefront_credentials IS NOT NULL"
	asked := false
	for _, q := range sent.Queries() {
		asked = asked || strings.Contains(q, nullTest)
		if strings.Contains(strings.ReplaceAll(q, nullTest, ""), "storefront_credentials") {
			t.Errorf("query reads the stored sign-in: %s", q)
		}
	}
	if !asked {
		t.Error("no query asks the database whether a sign-in is stored")
	}

	var jobs int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND source = 'steam'`, userID).
		Scan(ctx, &jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Errorf("sync jobs = %d, want 1", jobs)
	}
}
