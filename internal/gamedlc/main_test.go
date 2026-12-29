package gamedlc

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	})
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if err := testdb.Empty(context.Background(), testDB, "users", "games"); err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

func exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.NewRaw(query, args...).Exec(context.Background()); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func insertUser(t *testing.T, id string) {
	t.Helper()
	exec(t, `INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, id, id)
}

// insertGame inserts a games row; gameType and parent may be nil. A row with
// a parent stores the parent's title as IGDB names it: parentTitle.
func insertGame(t *testing.T, id int32, title string, gameType *int16, parent *int32) {
	t.Helper()
	var parentTitle *string
	if parent != nil {
		parentTitle = ptr("IGDB's name for " + title + "'s parent")
	}
	exec(t, `INSERT INTO games (id, title, igdb_game_type, igdb_parent_game_id, igdb_parent_game_title, cover_art_url)
		VALUES (?, ?, ?, ?, ?, ?)`, id, title, gameType, parent, parentTitle, "/static/cover_art/"+title+".jpg")
}

func insertUserGame(t *testing.T, id, userID string, gameID int32, status string, wishlisted bool) {
	t.Helper()
	exec(t, `INSERT INTO user_games (id, user_id, game_id, play_status, is_wishlisted) VALUES (?, ?, ?, ?, ?)`,
		id, userID, gameID, status, wishlisted)
}
