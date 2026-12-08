package main

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the shared bun.DB backed by a single postgres container for the
// entire cmd/nexorious test binary. Tests that touch the database must call
// truncateAllTables(t) at the start to get a clean slate.
var testDB *bun.DB

// testDSN is the postgres:// connection string for the shared container.
// Tests that need a pristine, un-migrated database (e.g. the serve --migrate
// path) create their own database in the container and swap the dbname.
var testDSN string

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	// Password hashing at the production cost (12) would dominate the suite;
	// tests don't exercise the cost factor, so drop it to the cheapest setting.
	auth.BcryptCost = bcrypt.MinCost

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

// truncateAllTables resets every application table to an empty state so tests
// start from a known-clean database without restarting the container.
func truncateAllTables(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	tables := []string{
		"users",
		"user_sessions",
		"games",
		"external_games",
		"platforms",
		"storefronts",
		"platform_storefronts",
		"tags",
		"user_games",
		"user_game_tags",
		"user_game_platforms",
		"jobs",
		"job_items",
		"river_job",
		"backup_config",
		"user_sync_configs",
		"rate_limiter_tokens",
	}
	for _, table := range tables {
		if _, err := testDB.ExecContext(ctx,
			fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", table),
		); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
}
