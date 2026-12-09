package pool

import (
	"context"
	"fmt"
	"os"
	"testing"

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

func truncateAllTables(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`TRUNCATE users, games, user_games, pools, pool_games CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func execT(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	execT(t, `INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		VALUES (?, ?, 'x', false, now(), now())`, id, "u_"+id[:8])
	return id
}

// seedUserGame inserts the user's game for IGDB id gameID, with the given
// play status, and returns its id.
func seedUserGame(t *testing.T, userID string, gameID int32, status string) string {
	t.Helper()
	execT(t, `INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'G', now(), now())
		ON CONFLICT (id) DO NOTHING`, gameID)
	id := uuid.NewString()
	execT(t, `INSERT INTO user_games (id, user_id, game_id, play_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, now(), now())`, id, userID, gameID, status)
	return id
}

// seedPool inserts a pool for the user and returns its id.
func seedPool(t *testing.T, userID, name string) string {
	t.Helper()
	id := uuid.NewString()
	execT(t, `INSERT INTO pools (id, user_id, name, position, created_at, updated_at)
		VALUES (?, ?, ?, COALESCE((SELECT MAX(position)+1 FROM pools WHERE user_id = ?), 0), now(), now())`,
		id, userID, name, userID)
	return id
}

// seedMember adds a member; a nil position is a Candidate.
func seedMember(t *testing.T, poolID, ugID string, position *int) {
	t.Helper()
	execT(t, `INSERT INTO pool_games (id, pool_id, user_game_id, position, created_at)
		VALUES (gen_random_uuid()::text, ?, ?, ?, now())`, poolID, ugID, position)
}

// members returns the pool's members by user game id, with their positions
// (nil for a Candidate).
func members(t *testing.T, poolID string) map[string]*int {
	t.Helper()
	var rows []struct {
		UserGameID string `bun:"user_game_id"`
		Position   *int   `bun:"position"`
	}
	if err := testDB.NewRaw(`SELECT user_game_id, position FROM pool_games WHERE pool_id = ?`, poolID).
		Scan(context.Background(), &rows); err != nil {
		t.Fatalf("load members: %v", err)
	}
	out := make(map[string]*int, len(rows))
	for _, r := range rows {
		out[r.UserGameID] = r.Position
	}
	return out
}

func intp(i int) *int { return &i }
