package backup_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the single shared *bun.DB for all backup_test tests.
var testDB *bun.DB

// testDSN is the connection string for the shared postgres container.
// It is needed by backup.NewService which passes it to pg_dump.
var testDSN string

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
	testDSN = db.DSN
	return m.Run()
}

// truncateAllTables truncates every user/application data table with RESTART
// IDENTITY CASCADE so each test starts with a clean slate.
func truncateAllTables(t *testing.T) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(), `
		TRUNCATE TABLE
			users,
			user_sessions,
			games,
			external_games,
			platforms,
			storefronts,
			platform_storefronts,
			tags,
			user_games,
			user_game_tags,
			user_game_platforms,
			jobs,
			job_items,
			river_job,
			backup_config,
			user_sync_configs,
			rate_limiter_tokens
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncateAllTables: %v", err)
	}
}
