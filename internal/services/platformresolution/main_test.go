package platformresolution_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the single shared *bun.DB for all platformresolution_test tests.
var testDB *bun.DB

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	db, err := testdb.Open(context.Background())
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
	return m.Run()
}

// truncateAllTables truncates every user/application data table with RESTART
// IDENTITY CASCADE so each test starts with a clean slate.
// Reference/seed tables (platforms, storefronts, platform_storefronts,
// backup_config) are intentionally excluded — they are populated by migrations
// and tests rely on them being present.
func truncateAllTables(t *testing.T) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(), `
		TRUNCATE TABLE
			users,
			user_sessions,
			games,
			user_games,
			user_game_platforms,
			tags,
			user_game_tags,
			external_games,
			user_sync_configs,
			jobs,
			job_items
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncateAllTables: %v", err)
	}
}

// insertTestUser inserts a minimal user row for testing.
func insertTestUser(t *testing.T, db *bun.DB, userID string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO users (id, username, password_hash, is_active, is_admin)
		 VALUES (?, ?, 'testhash', true, false)`,
		userID, "user-"+userID,
	)
	if err != nil {
		t.Fatalf("insertTestUser %q: %v", userID, err)
	}
}
