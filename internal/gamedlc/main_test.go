package gamedlc

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/services/igdb"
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

// insertGame inserts a games row; gameType and parent may be nil.
func insertGame(t *testing.T, id int32, title string, gameType *int16, parent *int32) {
	t.Helper()
	exec(t, `INSERT INTO games (id, title, igdb_game_type, igdb_parent_game_id, cover_art_url)
		VALUES (?, ?, ?, ?, ?)`, id, title, gameType, parent, "/static/cover_art/"+title+".jpg")
}

func insertUserGame(t *testing.T, id, userID string, gameID int32, status string, wishlisted bool) {
	t.Helper()
	exec(t, `INSERT INTO user_games (id, user_id, game_id, play_status, is_wishlisted) VALUES (?, ?, ?, ?, ?)`,
		id, userID, gameID, status, wishlisted)
}

// fakeIGDB is an in-memory IGDB: dlc maps a parent id to its DLC, games maps
// an id to the game GetGameByID returns.
type fakeIGDB struct {
	configured bool
	dlc        map[int][]igdb.GameMetadata
	games      map[int]igdb.GameMetadata
	err        error
	listCalls  int
}

func (f *fakeIGDB) Configured() bool { return f.configured }

func (f *fakeIGDB) ListDLC(_ context.Context, parentID int, _ []int16) ([]igdb.GameMetadata, error) {
	f.listCalls++
	if f.err != nil {
		return nil, f.err
	}
	return f.dlc[parentID], nil
}

func (f *fakeIGDB) GetGameByID(_ context.Context, id int) (*igdb.GameMetadata, error) {
	if f.err != nil {
		return nil, f.err
	}
	g, ok := f.games[id]
	if !ok {
		return nil, igdb.ErrGameNotFound
	}
	return &g, nil
}
