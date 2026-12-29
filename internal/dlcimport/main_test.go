package dlcimport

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

func insertGame(t *testing.T, id int32, title string) {
	t.Helper()
	exec(t, `INSERT INTO games (id, title) VALUES (?, ?)`, id, title)
}
