package tasks_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/testdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// testDB is the shared database connection for all external package tests.
var testDB *bun.DB

// testEncrypter is the shared Encrypter for all tasks_test tests.
var testEncrypter *crypto.Encrypter

// testConnStr is the DSN of the shared test container, exposed for tests that
// need a pgxpool (e.g. to create a non-started River client).
var testConnStr string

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

	testEncrypter, err = crypto.NewEncrypter("test-db-encryption-key-32-bytes!!")
	if err != nil {
		fmt.Fprintf(os.Stderr, "crypto encrypter init: %v\n", err)
		return 1
	}
	return m.Run()
}

// truncateAllTables resets all application tables between tests.
//
// Reference/seed tables (platforms, storefronts, platform_storefronts) are
// intentionally excluded — they are populated by migrations and are referenced
// by foreign keys (e.g. external_game_platforms.platform -> platforms.name), so
// wiping them would leave the schema unable to satisfy those FKs. This mirrors
// the convention in internal/api's truncateAllTables.
func truncateAllTables(t *testing.T) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(), `
		TRUNCATE TABLE
			users, user_sessions, games, external_games, external_game_platforms,
			tags, user_games, user_game_tags, user_game_platforms,
			jobs, job_items, river_job, backup_config,
			user_sync_configs, rate_limiter_tokens,
			events, changes
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncateAllTables: %v", err)
	}
}

// ─── Shared test helpers ──────────────────────────────────────────────────────

func insertTestUser(t *testing.T, db *bun.DB, userID string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	_, err = db.ExecContext(context.Background(),
		"INSERT INTO users (id, username, password_hash, is_active, is_admin) VALUES (?, ?, ?, true, false)",
		userID, "user_"+userID, string(hash),
	)
	if err != nil {
		t.Fatalf("insertTestUser: %v", err)
	}
}

func insertTestJob(t *testing.T, db *bun.DB, jobID, userID string, totalItems int) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items)
		 VALUES (?, ?, 'import', 'nexorious', 'processing', 'normal', ?)`,
		jobID, userID, totalItems,
	)
	if err != nil {
		t.Fatalf("insertTestJob: %v", err)
	}
}

func insertTestJobItem(t *testing.T, db *bun.DB, jobID, userID string, gameData map[string]any) string {
	t.Helper()
	itemID := uuid.NewString()
	sourceMetadata := mustMarshal(t, map[string]any{"data": gameData})
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, source_metadata, status, result, igdb_candidates, river_job_id)
		 VALUES (?, ?, ?, ?, ?, ?, 'pending', '{}', '[]', ?)`,
		itemID, jobID, userID, uuid.NewString(), "Test Game", sourceMetadata, nextFakeOwner(),
	)
	if err != nil {
		t.Fatalf("insertTestJobItem: %v", err)
	}
	return itemID
}

func insertTestPoolsItem(t *testing.T, db *bun.DB, jobID, userID string, pools any) {
	t.Helper()
	sourceMetadata := mustMarshal(t, map[string]any{"item_type": "pools", "data": pools})
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, source_metadata, status, result, igdb_candidates)
		 VALUES (?, ?, ?, ?, ?, ?, 'completed', '{}', '[]')`,
		uuid.NewString(), jobID, userID, tasks.PoolsItemKey, "(pools)", sourceMetadata,
	)
	if err != nil {
		t.Fatalf("insertTestPoolsItem: %v", err)
	}
}

func mustMarshal(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("mustMarshal: %v", err)
	}
	return b
}
