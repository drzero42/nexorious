package filter

import (
	"context"
	"testing"

	"github.com/google/uuid"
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
	if err := testdb.Empty(context.Background(), testDB,
		"users", "games", "user_games", "user_game_platforms",
	); err != nil {
		t.Fatalf("empty tables: %v", err)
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

// seedUserGame inserts the user's game for IGDB id gameID and returns its id.
func seedUserGame(t *testing.T, userID string, gameID int32) string {
	t.Helper()
	execT(t, `INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'G', now(), now())
		ON CONFLICT (id) DO NOTHING`, gameID)
	id := uuid.NewString()
	execT(t, `INSERT INTO user_games (id, user_id, game_id, created_at, updated_at)
		VALUES (?, ?, ?, now(), now())`, id, userID, gameID)
	return id
}

// seedCopy adds a Copy on PC from storefront with the given achievement
// counts; a nil count is stored as NULL.
func seedCopy(t *testing.T, ugID, storefront string, unlocked, total *int) {
	t.Helper()
	execT(t, `INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, achievements_unlocked, achievements_total, created_at, updated_at)
		VALUES (?, ?, 'pc-windows', ?, ?, ?, now(), now())`, uuid.NewString(), ugID, storefront, unlocked, total)
}

func intp(i int) *int { return &i }

// listIDs runs fb and order over the user's games and returns their ids in
// order.
func listIDs(t *testing.T, userID string, fb *FilterBuilder, order Sort) []string {
	t.Helper()
	order.AddJoins(fb)
	cols := "DISTINCT ug.id, ug.created_at"
	if c := order.SelectColumn(); c != "" {
		cols += ", " + c
	}
	q := testDB.NewSelect().TableExpr("user_games AS ug").ColumnExpr(cols).Where("ug.user_id = ?", userID)
	var rows []map[string]any
	if err := fb.Apply(q).OrderExpr(order.OrderBy()).Scan(context.Background(), &rows); err != nil {
		t.Fatalf("list: %v", err)
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i], _ = r["id"].(string)
	}
	return ids
}
