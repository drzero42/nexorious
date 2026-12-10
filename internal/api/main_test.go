package api_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/testdb"
)

// testDB is the single shared *bun.DB for all api_test tests.
var testDB *bun.DB

// testEncrypter is the shared Encrypter for all api_test tests.
var testEncrypter *crypto.Encrypter

// testConnStr is the connection string for the shared test container, used by
// helpers that need to build a pgx pool (e.g. for River clients in handler
// tests that exercise the enqueue paths).
var testConnStr string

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
	testConnStr = db.DSN

	testEncrypter, err = crypto.NewEncrypter("test-db-encryption-key-32-bytes!!")
	if err != nil {
		fmt.Fprintf(os.Stderr, "crypto encrypter init: %v\n", err)
		return 1
	}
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
			api_keys,
			games,
			user_games,
			user_game_platforms,
			tags,
			user_game_tags,
			pools,
			pool_games,
			external_games,
			user_sync_configs,
			jobs,
			job_items,
			river_job,
			rate_limiter_tokens,
			login_failures
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncateAllTables: %v", err)
	}
}
