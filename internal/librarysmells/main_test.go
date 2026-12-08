package librarysmells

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
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(),
		`TRUNCATE users, games, user_games, user_game_platforms, smell_ignores CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	_, err := testDB.NewRaw(
		`INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		 VALUES (?, ?, 'x', false, now(), now())`,
		id, "u_"+id[:8]).Exec(context.Background())
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

func seedGame(t *testing.T, gameID int32, title string) {
	t.Helper()
	_, err := testDB.NewRaw(
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())
		 ON CONFLICT (id) DO NOTHING`, gameID, title).Exec(context.Background())
	if err != nil {
		t.Fatalf("seed game: %v", err)
	}
}

// seedUserGame inserts a user_games row (no platforms) and returns its id.
func seedUserGame(t *testing.T, userID string, gameID int32) string {
	t.Helper()
	seedGame(t, gameID, fmt.Sprintf("Game %d", gameID))
	id := uuid.NewString()
	_, err := testDB.NewRaw(
		`INSERT INTO user_games (id, user_id, game_id) VALUES (?, ?, ?)`,
		id, userID, gameID).Exec(context.Background())
	if err != nil {
		t.Fatalf("seed user_game: %v", err)
	}
	return id
}

// seedPlatform inserts a user_game_platforms row. Pass "" for a NULL platform or
// storefront. Use seeded names (pc-windows, steam) for non-null FK values.
func seedPlatform(t *testing.T, ugID, platform, storefront string) string {
	t.Helper()
	id := uuid.NewString()
	var p, s any
	if platform != "" {
		p = platform
	}
	if storefront != "" {
		s = storefront
	}
	_, err := testDB.NewRaw(
		`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront) VALUES (?, ?, ?, ?)`,
		id, ugID, p, s).Exec(context.Background())
	if err != nil {
		t.Fatalf("seed platform: %v", err)
	}
	return id
}

func ignore(t *testing.T, userID, ugID, checkID string) {
	t.Helper()
	_, err := testDB.NewRaw(
		`INSERT INTO smell_ignores (id, user_id, user_game_id, check_id) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), userID, ugID, checkID).Exec(context.Background())
	if err != nil {
		t.Fatalf("ignore: %v", err)
	}
}

func flaggedIDs(items []FlaggedItem) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it.UserGameID] = true
	}
	return m
}
