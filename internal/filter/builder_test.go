package filter

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

// renderJoins applies fb to a bare user_games query and returns the SQL text.
// Rendering never connects, so no database is needed.
func renderJoins(t *testing.T, fb *FilterBuilder) string {
	t.Helper()
	db := bun.NewDB(sql.OpenDB(pgdriver.NewConnector()), pgdialect.New())
	t.Cleanup(func() { _ = db.Close() })
	return fb.Apply(db.NewSelect().TableExpr("user_games AS ug")).String()
}

func TestFilterBuilderAppliesJoinsInFirstRegistrationOrder(t *testing.T) {
	const (
		joinA = "LEFT JOIN a AS a ON a.id = ug.id"
		joinB = "LEFT JOIN b AS b ON b.id = ug.id"
		joinC = "LEFT JOIN c AS c ON c.id = ug.id"
		joinD = "LEFT JOIN d AS d ON d.id = ug.id"
		joinE = "LEFT JOIN e AS e ON e.id = ug.id"
	)
	want := `SELECT * FROM user_games AS ug ` + strings.Join([]string{joinD, joinA, joinE, joinB, joinC}, " ")

	// Map iteration order is random per range; with five aliases a map-ordered
	// Apply would match this order about once in 120 tries.
	for range 50 {
		fb := NewFilterBuilder()
		fb.AddJoin("d", joinD)
		fb.AddJoin("a", joinA)
		fb.AddJoin("e", joinE)
		fb.AddJoin("b", joinB)
		fb.AddJoin("c", joinC)
		if got := renderJoins(t, fb); got != want {
			t.Fatalf("joins out of registration order:\n got: %s\nwant: %s", got, want)
		}
	}
}

func TestFilterBuilderReRegisteredAliasKeepsPositionAndLastClause(t *testing.T) {
	fb := NewFilterBuilder()
	fb.AddJoin("g", "LEFT JOIN games AS g ON g.id = ug.game_id")
	fb.AddJoin("ugp", "LEFT JOIN user_game_platforms AS ugp ON ugp.user_game_id = ug.id")
	fb.AddJoin("g", "INNER JOIN games AS g ON g.id = ug.game_id")

	want := `SELECT * FROM user_games AS ug ` +
		`INNER JOIN games AS g ON g.id = ug.game_id ` +
		`LEFT JOIN user_game_platforms AS ugp ON ugp.user_game_id = ug.id`
	if got := renderJoins(t, fb); got != want {
		t.Fatalf("re-registered alias:\n got: %s\nwant: %s", got, want)
	}
}
