package tasks_test

// Tests for the sync's own Skip (#2100): a title the storefront adapter marks
// NotAGame by its name is skipped when IGDB has no match for it, as the
// user's Skip would, and is otherwise left to the usual rules.

import (
	"context"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/decision"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

const artTitle = "The Art of Horizon"

func markedEntry(extID string) tasks.ExternalGameEntry {
	return tasks.ExternalGameEntry{ExternalID: extID, Title: artTitle, Platforms: []string{"pc-windows"}, NotAGame: true}
}

// nagSync dispatches a sync of entries and runs its pipeline with an IGDB that
// answers every search with results (nil: no IGDB). It returns the Job.
func nagSync(t *testing.T, userID string, results []map[string]any, entries ...tasks.ExternalGameEntry) string {
	t.Helper()
	lc := newTestLC(t)
	jobID := edInsertJob(t, userID, "pending", true)
	edDispatch(t, nil, jobID, userID, entries)
	match := &tasks.IGDBMatchWorker{DB: testDB, LC: lc}
	if results != nil {
		match = edIGDBWorker(t, lc, results)
	}
	drainSync(t, match, &tasks.UserGameWorker{DB: testDB, LC: lc})
	return jobID
}

// nagItem returns the status of the game's one item in the Job.
func nagItem(t *testing.T, jobID, egID string) models.JobItemStatus {
	t.Helper()
	items := edItemsFor(t, jobID, egID)
	if len(items) != 1 {
		t.Fatalf("items of the game in the Job = %d, want 1", len(items))
	}
	s, _ := itemStatus(t, items[0])
	return s
}

func TestSync_NotAGame_NoMatch_IsSkipped(t *testing.T) {
	userID := edSetup(t)
	jobID := nagSync(t, userID, notConfident, markedEntry("ART"))

	id, eg := edGet(t, userID, "ART")
	if !eg.IsSkipped || eg.Resolved != nil {
		t.Errorf("game = skipped %v match %v, want skipped and unmatched", eg.IsSkipped, eg.Resolved)
	}
	if s := nagItem(t, jobID, id); s != models.JobItemStatusSkipped {
		t.Errorf("item = %q, want skipped", s)
	}
	if n := len(jdtest.Lines(t, testDB, jobID, enum.ChangeSkipped)); n != 1 {
		t.Errorf("skipped lines = %d, want 1", n)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusCompleted {
		t.Errorf("job = %q, want completed", got)
	}
}

// The name is only a guess: a title IGDB matches is imported as usual, and
// one the sync could not search waits in review.
func TestSync_NotAGame_OtherwiseUnchanged(t *testing.T) {
	cases := []struct {
		name      string
		entry     tasks.ExternalGameEntry
		results   []map[string]any
		wantItem  models.JobItemStatus
		wantMatch int32
	}{
		{"marked, matched", markedEntry("ART"), []map[string]any{{"id": 700, "name": artTitle, "slug": "the-art-of-horizon"}}, models.JobItemStatusCompleted, 700},
		{"marked, no IGDB", markedEntry("ART"), nil, models.JobItemStatusCompleted, 0},
		{"not marked, no match", tasks.ExternalGameEntry{ExternalID: "ART", Title: artTitle, Platforms: []string{"pc-windows"}}, notConfident, models.JobItemStatusCompleted, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID := edSetup(t)
			jobID := nagSync(t, userID, tc.results, tc.entry)

			id, eg := edGet(t, userID, "ART")
			if eg.IsSkipped || !sameInt32(eg.Resolved, tc.wantMatch) {
				t.Errorf("game = skipped %v match %v, want not skipped, match %d", eg.IsSkipped, eg.Resolved, tc.wantMatch)
			}
			if s := nagItem(t, jobID, id); s != tc.wantItem {
				t.Errorf("item = %q, want %q", s, tc.wantItem)
			}
		})
	}
}

// A game from an earlier sync: one with a Decision keeps it, an undecided one
// is skipped.
func TestSync_NotAGame_KnownGame(t *testing.T) {
	cases := []struct {
		name        string
		known       edGame
		wantSkipped bool
		wantMatch   int32
	}{
		{"matched", edGame{extID: "ART", title: artTitle, available: true, resolved: 800}, false, 800},
		{"skipped", edGame{extID: "ART", title: artTitle, available: true, skipped: true}, true, 0},
		{"undecided", edGame{extID: "ART", title: artTitle, available: true}, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID := edSetup(t)
			tc.known.age = time.Hour
			edInsertGame(t, userID, tc.known)
			nagSync(t, userID, notConfident, markedEntry("ART"))

			_, eg := edGet(t, userID, "ART")
			if eg.IsSkipped != tc.wantSkipped || !sameInt32(eg.Resolved, tc.wantMatch) {
				t.Errorf("game = skipped %v match %v, want skipped %v match %d", eg.IsSkipped, eg.Resolved, tc.wantSkipped, tc.wantMatch)
			}
		})
	}
}

// The user's Unskip of the sync's Skip stands: a later sync leaves the game
// Unmatched instead of skipping it again.
func TestSync_NotAGame_UnskipStands(t *testing.T) {
	ctx := context.Background()
	userID := edSetup(t)
	nagSync(t, userID, notConfident, markedEntry("ART"))
	id, _ := edGet(t, userID, "ART")

	if err := decision.New(testDB, newTestLC(t), nil).Unskip(ctx, userID, id, false); err != nil {
		t.Fatalf("unskip: %v", err)
	}
	if _, eg := edGet(t, userID, "ART"); eg.IsSkipped {
		t.Fatal("game still skipped after Unskip")
	}

	jobID := nagSync(t, userID, notConfident, markedEntry("ART"))
	if _, eg := edGet(t, userID, "ART"); eg.IsSkipped {
		t.Error("the next sync skipped the game again")
	}
	if s := nagItem(t, jobID, id); s != models.JobItemStatusCompleted {
		t.Errorf("item = %q, want completed", s)
	}
	if got := egState(t, id); got != models.ExternalGameUnmatched {
		t.Errorf("state = %q, want unmatched", got)
	}
}
