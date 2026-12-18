package backup_test

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the single shared *bun.DB for all backup_test tests.
var testDB *bun.DB

// testDSN is the connection string for the shared postgres container.
// It is needed by backup.NewService which passes it to pg_dump.
var testDSN string

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		testDSN = db.DSN
		return nil
	}, testdb.WithRiver())
}

// truncateAllTables empties every user/application data table, and the tables
// referencing them, so each test starts with a clean slate.
func truncateAllTables(t *testing.T) {
	t.Helper()
	err := testdb.Empty(context.Background(), testDB,
		"users", "user_sessions", "games", "external_games", "platforms",
		"storefronts", "platform_storefronts", "tags", "user_games",
		"user_game_tags", "user_game_platforms", "jobs", "job_items",
		"river_job", "backup_config", "user_sync_configs",
		"rate_limiter_tokens",
	)
	if err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}
