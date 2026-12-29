package jobdiff_test

import (
	"context"
	"maps"
	"testing"

	"github.com/drzero42/nexorious/internal/jobdiff"
)

// Only the user's own entries that still exist have a title.
func TestEntryTitles(t *testing.T) {
	truncateAllTables(t)
	userID, other := seedUser(t), seedUser(t)
	seedGame(t, 100, "Hades")
	seedGame(t, 200, "Celeste")
	hades := seedUserGame(t, userID, 100)
	celeste := seedUserGame(t, userID, 200)
	theirs := seedUserGame(t, other, 100)
	exec(t, `DELETE FROM user_games WHERE id = ?`, celeste)

	got, err := jobdiff.EntryTitles(context.Background(), testDB, userID, []string{hades, celeste, theirs})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{hades: "Hades"}; !maps.Equal(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
}
