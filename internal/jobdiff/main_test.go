package jobdiff_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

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

// truncateAllTables clears what these tests write: users cascade to jobs,
// their diff rows, user games and External games.
func truncateAllTables(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `TRUNCATE users, games CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	now := time.Now().UTC()
	exec(t, `INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		VALUES (?, ?, 'x', false, ?, ?)`, id, "u_"+id[:8], now, now)
	return id
}

func seedJob(t *testing.T, userID, jobType string) string {
	t.Helper()
	id := uuid.NewString()
	exec(t, `INSERT INTO jobs (id, user_id, job_type, source, status, priority, created_at)
		VALUES (?, ?, ?, 'steam', 'processing', 'low', now())`, id, userID, jobType)
	return id
}

func seedGame(t *testing.T, id int32, title string) {
	t.Helper()
	exec(t, `INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())
		ON CONFLICT (id) DO NOTHING`, id, title)
}

func seedUserGame(t *testing.T, userID string, gameID int32) string {
	t.Helper()
	id := uuid.NewString()
	exec(t, `INSERT INTO user_games (id, user_id, game_id, created_at, updated_at)
		VALUES (?, ?, ?, now(), now())`, id, userID, gameID)
	return id
}
