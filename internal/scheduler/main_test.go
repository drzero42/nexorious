package scheduler_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/riverqueue/river"
	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/scheduler"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/testdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

var (
	testDB      *bun.DB
	testConnStr string
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	db, err := testdb.Open(context.Background(), testdb.WithRiver())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	testDB = db.DB
	testConnStr = db.DSN
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	_, err := testDB.NewRaw(`TRUNCATE TABLE
		users, user_sessions, games, external_games, platforms, storefronts,
		platform_storefronts, tags, user_games, user_game_tags, user_game_platforms,
		jobs, job_items, river_job, backup_config, user_sync_configs, rate_limiter_tokens,
		events, login_failures
		RESTART IDENTITY CASCADE`).Exec(ctx)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func insertUser(t *testing.T, ctx context.Context, _ *bun.DB) string {
	t.Helper()
	id := fmt.Sprintf("user-%d", time.Now().UnixNano())
	_, err := testDB.NewRaw(
		`INSERT INTO users (id, username, password_hash) VALUES (?, ?, ?)`,
		id, id, "hash",
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// newTestLC returns a lifecycle module with the registered kinds, inserting
// River jobs through an insert-only client on the shared test database.
func newTestLC(t *testing.T) *joblifecycle.Module {
	t.Helper()
	rc, err := river.NewClient(riverdatabasesql.New(testDB.DB), &river.Config{})
	if err != nil {
		t.Fatalf("insert-only river client: %v", err)
	}
	lc := joblifecycle.New(testDB, rc)
	tasks.RegisterLifecycleKinds(lc)
	return lc
}

// newCheckPendingSyncsWorker is the scheduled-sync worker over testDB. Its
// Connections has no storefront clients, so Epic Games Store and Amazon
// Games are disabled; it never decrypts, so it needs no encrypter.
func newCheckPendingSyncsWorker(t *testing.T) *scheduler.CheckPendingSyncsWorker {
	t.Helper()
	return &scheduler.CheckPendingSyncsWorker{
		DB: testDB, LC: newTestLC(t),
		Connections: storefront.NewConnections(testDB, nil, storefront.Clients{}),
	}
}
