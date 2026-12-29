package usergame

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	}, testdb.WithRiver())
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	// Empty the tables these operation tests touch, and the tables referencing
	// them.
	err := testdb.Empty(context.Background(), testDB,
		"users", "games", "user_games", "user_game_platforms", "tags",
		"user_game_tags", "pools", "pool_games", "changes",
	)
	if err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	now := time.Now().UTC()
	_, err := testDB.NewRaw(
		`INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		 VALUES (?, ?, 'x', false, ?, ?)`,
		id, "u_"+id[:8], now, now).Exec(context.Background())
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
	ug := &models.UserGame{ID: uuid.NewString(), UserID: userID, GameID: gameID}
	if _, err := testDB.NewInsert().Model(ug).Exec(context.Background()); err != nil {
		t.Fatalf("seed user_game: %v", err)
	}
	return ug.ID
}

func TestHarnessUp(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	if u == "" {
		t.Fatal("expected user id")
	}
}
