package jobdiff_test

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
)

// A Job lists a skipped game once, whichever of its editions is recorded
// first; another skipped game still gets its own line.
func TestRecordSkipped_OncePerSetOfEditions(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	jobID := seedJob(t, userID, "sync")

	skipped := func(externalID, title string) string {
		return egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "psn", ExternalID: externalID, Title: title, Skipped: true})
	}
	a, b, c := skipped("1", "Hades"), skipped("2", "Hades"), skipped("3", "Celeste")

	for _, g := range []struct{ id, title string }{{a, "Hades"}, {b, "Hades"}, {a, "Hades"}, {c, "Celeste"}} {
		if err := jobdiff.RecordSkipped(ctx, testDB, jobID, userID, g.id, g.title); err != nil {
			t.Fatalf("RecordSkipped(%s): %v", g.title, err)
		}
	}

	if got := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeSkipped)); !slices.Equal(got, []string{"Hades", "Celeste"}) {
		t.Errorf("skipped = %v, want [Hades Celeste]", got)
	}
}

// A game is listed as removed only by the sync that takes its last available
// edition away: another game that counts as the same game (an edition, or a
// same-title game without a decision) still available means no line. The
// line lists the platforms of every edition of the game.
func TestRecordRemoved_OncePerGame(t *testing.T) {
	cases := []struct {
		name      string
		other     egtest.Game // the other "Hades" (Title and UserID are set)
		wantLines int
	}{
		{"its edition left too", egtest.Game{ResolvedIGDBID: 100, Unavailable: true}, 1},
		{"its edition stays", egtest.Game{ResolvedIGDBID: 100}, 0},
		{"an undecided same-title game stays", egtest.Game{}, 0},
		{"a same-title game with another match stays", egtest.Game{ResolvedIGDBID: 200}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			jobID := seedJob(t, userID, "sync")
			seedGame(t, 100, "Hades")
			seedGame(t, 200, "Hades II")
			gone := egtest.Insert(t, testDB, egtest.Game{
				UserID: userID, ExternalID: "1", Title: "Hades", ResolvedIGDBID: 100, Unavailable: true,
				Platforms: []string{"playstation-4"},
			})
			other := tc.other
			other.UserID, other.ExternalID, other.Title, other.Platforms = userID, "2", "Hades", []string{"playstation-5"}
			egtest.Insert(t, testDB, other)

			if err := jobdiff.RecordRemoved(context.Background(), testDB, jobID, userID, gone); err != nil {
				t.Fatalf("RecordRemoved: %v", err)
			}

			removed := jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved)
			if len(removed) != tc.wantLines {
				t.Fatalf("removed lines = %+v, want %d", removed, tc.wantLines)
			}
			if tc.wantLines == 0 {
				return
			}
			want := []string{"playstation-4"}
			if tc.other.ResolvedIGDBID == 100 {
				want = []string{"playstation-4", "playstation-5"} // the set's editions
			}
			if l := removed[0]; l.Title != "Hades" || !slices.Equal(l.Platforms, want) {
				t.Errorf("removed line = %+v, want Hades on %v", l, want)
			}
		})
	}
}

// DeleteOlderThan deletes the rows past the retention period and keeps the
// rest.
func TestDeleteOlderThan(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	jobID := seedJob(t, userID, "sync")
	for _, title := range []string{"Old Game", "Mid Game", "New Game"} {
		if err := jobdiff.RecordSkipped(context.Background(), testDB, jobID, userID,
			egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: title, Skipped: true}), title); err != nil {
			t.Fatalf("RecordSkipped: %v", err)
		}
	}
	exec(t, `UPDATE changes SET created_at = now() - interval '100 days' WHERE title = 'Old Game'`)
	exec(t, `UPDATE changes SET created_at = now() - interval '50 days' WHERE title = 'Mid Game'`)

	n, err := jobdiff.DeleteOlderThan(context.Background(), testDB, 90)
	if err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	if n != 1 {
		t.Errorf("deleted %d rows, want 1", n)
	}
	if got := jdtest.Titles(jdtest.Lines(t, testDB, jobID, enum.ChangeSkipped)); !slices.Equal(got, []string{"Mid Game", "New Game"}) {
		t.Errorf("left = %v, want [Mid Game New Game]", got)
	}
}
