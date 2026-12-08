package igdbgame

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/testdb"
)

var (
	testDB      *bun.DB
	testConnStr string
)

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
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `TRUNCATE users, games, river_job CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func loadGame(t *testing.T, id int32) models.Game {
	t.Helper()
	var g models.Game
	if err := testDB.NewSelect().Model(&g).Where("id = ?", id).Scan(context.Background()); err != nil {
		t.Fatalf("load game %d: %v", id, err)
	}
	return g
}

func setCover(t *testing.T, id int32, cover *string) {
	t.Helper()
	if _, err := testDB.NewRaw(`UPDATE games SET cover_art_url = ? WHERE id = ?`, cover, id).Exec(context.Background()); err != nil {
		t.Fatalf("set cover: %v", err)
	}
}

// queuedFetches counts the immediate fetches queued for id.
func queuedFetches(t *testing.T, id int32) int {
	t.Helper()
	var n int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM river_job WHERE kind = ? AND (args->>'game_id')::int = ?`, FetchArgs{}.Kind(), id,
	).Scan(context.Background(), &n); err != nil {
		t.Fatalf("count queued fetches: %v", err)
	}
	return n
}
