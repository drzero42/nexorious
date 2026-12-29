package tasks_test

// The sync's transitions of an External game's state (#2101): the worker or
// recovery that ends a game's item sets the game's state in the same
// transaction.

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

func egState(t *testing.T, id string) models.ExternalGameState {
	t.Helper()
	return models.ExternalGameState(egtest.State(t, testDB, id))
}

// A matched game the write stage cannot write (it has no platform rows) fails
// its item, and the game is Failed.
func TestSyncState_WriteFailureFailsTheGame(t *testing.T) {
	userID := edSetup(t)
	edEnsureGame(t, 100)
	egID := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: edStore, Title: "Horizon", ResolvedIGDBID: 100})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	itemID := edInsertItem(t, jobID, userID, egID, models.JobItemStatusPending)

	w := &tasks.UserGameWorker{DB: testDB, LC: newTestLC(t)}
	if err := w.Work(context.Background(), writeJob(t, tasks.UserGameArgs{JobItemID: itemID})); err != nil {
		t.Fatal(err)
	}
	if s, _ := itemStatus(t, itemID); s != models.JobItemStatusFailed {
		t.Fatalf("item = %q, want failed", s)
	}
	if got := egState(t, egID); got != models.ExternalGameFailed {
		t.Errorf("state = %q, want failed", got)
	}
}

// An item whose River job gave up is failed by recovery, and its game is
// Failed.
func TestSyncState_RecoveryFailsTheGame(t *testing.T) {
	ctx := context.Background()
	userID := edSetup(t)
	lc := newTestLC(t)
	egID := edInsertGame(t, userID, edGame{extID: "1", available: true})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	itemID := edInsertItem(t, jobID, userID, egID, models.JobItemStatusPending)
	if _, err := lc.Recover(ctx); err != nil { // queues the item
		t.Fatalf("recover: %v", err)
	}
	if _, err := testDB.ExecContext(ctx, `UPDATE river_job SET state = 'discarded', finalized_at = now() WHERE id = ?`, itemOwner(t, itemID)); err != nil {
		t.Fatal(err)
	}
	if _, err := lc.Recover(ctx); err != nil {
		t.Fatalf("recover: %v", err)
	}
	if s, _ := itemStatus(t, itemID); s != models.JobItemStatusFailed {
		t.Fatalf("item = %q, want failed", s)
	}
	if got := egState(t, egID); got != models.ExternalGameFailed {
		t.Errorf("state = %q, want failed", got)
	}
}

// A failed game whose next search cannot choose a match is Unmatched again.
func TestSyncState_SearchWithoutAMatchClearsAFailure(t *testing.T) {
	userID := edSetup(t)
	lc := newTestLC(t)
	egID := edInsertGame(t, userID, edGame{extID: "1", available: true, failed: true})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	itemID := edInsertItem(t, jobID, userID, egID, models.JobItemStatusPending)

	w := &tasks.IGDBMatchWorker{DB: testDB, LC: lc} // no IGDB client: the search cannot choose
	if err := w.Work(context.Background(), matchJob(t, tasks.IGDBMatchArgs{JobItemID: itemID})); err != nil {
		t.Fatal(err)
	}
	if got := egState(t, egID); got != models.ExternalGameUnmatched {
		t.Errorf("state = %q, want unmatched", got)
	}
}

// A failed game whose next search finds a confident match is Matched.
func TestSyncState_ConfidentSearchMatchesAFailedGame(t *testing.T) {
	userID := edSetup(t)
	lc := newTestLC(t)
	edEnsureGame(t, 100)
	egID := edInsertGame(t, userID, edGame{extID: "1", available: true, failed: true})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	itemID := edInsertItem(t, jobID, userID, egID, models.JobItemStatusPending)

	w := edIGDBWorker(t, lc, confident(100))
	if err := w.Work(context.Background(), matchJob(t, tasks.IGDBMatchArgs{JobItemID: itemID})); err != nil {
		t.Fatal(err)
	}
	if got := egState(t, egID); got != models.ExternalGameMatched {
		t.Errorf("state = %q, want matched", got)
	}
}

// A cancelled sync changes no game's state: its pending items are cancelled,
// not failed.
func TestSyncState_CancelledSyncKeepsTheState(t *testing.T) {
	userID := edSetup(t)
	lc := newTestLC(t)
	unmatched := edInsertGame(t, userID, edGame{extID: "1", available: true})
	failed := edInsertGame(t, userID, edGame{extID: "2", available: true, failed: true})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	edInsertItem(t, jobID, userID, unmatched, models.JobItemStatusPending)
	edInsertItem(t, jobID, userID, failed, models.JobItemStatusPending)

	if err := lc.Cancel(context.Background(), jobID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := egState(t, unmatched); got != models.ExternalGameUnmatched {
		t.Errorf("unmatched game: state = %q, want unmatched", got)
	}
	if got := egState(t, failed); got != models.ExternalGameFailed {
		t.Errorf("failed game: state = %q, want failed", got)
	}
}

// A sync whose search cannot choose a match ends the game's item, leaves the
// game Unmatched and completes: nothing waits on the user (#2101).
func TestSyncState_SearchWithoutAMatchCompletesTheSync(t *testing.T) {
	userID := edSetup(t)
	lc := newTestLC(t)
	egID := edInsertGame(t, userID, edGame{extID: "1", available: true})
	jobID := edInsertJob(t, userID, models.JobStatusProcessing, true)
	itemID := edInsertItem(t, jobID, userID, egID, models.JobItemStatusPending)

	w := edIGDBWorker(t, lc, []map[string]any{}) // IGDB finds nothing
	if err := w.Work(context.Background(), matchJob(t, tasks.IGDBMatchArgs{JobItemID: itemID})); err != nil {
		t.Fatal(err)
	}
	if s, _ := itemStatus(t, itemID); s != models.JobItemStatusCompleted {
		t.Errorf("item = %q, want completed", s)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusCompleted {
		t.Errorf("job = %q, want completed", got)
	}
	if got := egState(t, egID); got != models.ExternalGameUnmatched {
		t.Errorf("state = %q, want unmatched", got)
	}
}
