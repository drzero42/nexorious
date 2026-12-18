package tasks_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// TestSyncCompletion_EnqueuesStoreLinkRefresh verifies that a sync's completed
// effect enqueues a scoped, incremental store-link enrichment dispatch for that
// job's storefront.
func TestSyncCompletion_EnqueuesStoreLinkRefresh(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	jobID := uuid.NewString()
	if _, err := testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items, dispatch_complete, created_at)
		 VALUES (?, ?, 'sync', 'steam', 'processing', 'low', 1, true, now())`,
		jobID, userID,
	).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	itemID := uuid.NewString()
	if _, err := testDB.NewRaw(
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, source_metadata, status, result, igdb_candidates, created_at)
		 VALUES (?, ?, ?, 'x', 'x', '{}', 'pending', '{}', '[]', now())`,
		itemID, jobID, userID,
	).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	// The last item ending completes the sync; its completed effect
	// queues the store-link refresh.
	lc := newTestLC(t)
	if err := lc.EndItem(ctx, itemID, ownItem(t, itemID), joblifecycle.ItemResult{Status: models.JobItemStatusCompleted}); err != nil {
		t.Fatal(err)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusCompleted {
		t.Fatalf("job: want completed, got %q", got)
	}
	if err := runEffects(t, lc); err != nil {
		t.Fatalf("effects: %v", err)
	}

	if n := storeLinkDispatchCount(t, userID, "steam"); n != 1 {
		t.Fatalf("expected 1 store_link_refresh_dispatch river job, got %d", n)
	}
}

// A sync left waiting on the user's review queues the store-link refresh too:
// the Pending Review list shows each game's store link, and the sync only
// completes once every game is decided (#2001).
func TestSyncAwaitingReview_EnqueuesStoreLinkRefresh(t *testing.T) {
	truncateAllTables(t)
	lc := newTestLC(t)
	userID, jobID, items := syncCompletionFixture(t, "playstation-store", true, 1, models.JobItemStatusPendingReview)
	endSyncItem(t, lc, items[0], models.JobItemStatusCompleted)
	if got := jobStatus(t, jobID); got != models.JobStatusProcessing {
		t.Fatalf("job: want processing (waiting on review), got %q", got)
	}
	if err := runEffects(t, lc); err != nil {
		t.Fatalf("effects: %v", err)
	}
	if n := eventCount(t, jobID+":"+notify.TypeSyncNeedsReview); n != 1 {
		t.Fatalf("sync.needs_review events = %d, want 1", n)
	}

	if n := storeLinkDispatchCount(t, userID, "playstation-store"); n != 1 {
		t.Fatalf("expected 1 store_link_refresh_dispatch river job, got %d", n)
	}
}

// storeLinkDispatchCount is the number of store-link refresh dispatches queued
// for the user and storefront.
func storeLinkDispatchCount(t *testing.T, userID, storefront string) int {
	t.Helper()
	var n int
	if err := testDB.NewRaw(
		`SELECT count(*) FROM river_job WHERE kind = 'store_link_refresh_dispatch' AND args->>'storefront' = ? AND args->>'user_id' = ?`, storefront, userID,
	).Scan(context.Background(), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A sync queues the store-link refresh as soon as it has read the library,
// while its games are still being matched: games reach Pending Review during
// the matching, and every game's row exists once the library is read (#2001).
func TestSyncDispatched_EnqueuesStoreLinkRefresh(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID, jobID := seedBoundSync(t, "steam", nil)
	fetched := []tasks.ExternalGameEntry{{ExternalID: "1", Title: "Batman", Platforms: []string{"pc-windows"}, OwnershipStatus: "owned"}}
	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: adapterFactory(&fakeStorefrontAdapter{batches: [][]tasks.ExternalGameEntry{fetched}}), LC: newTestLC(t)}
	if err := w.Work(ctx, syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "steam"})); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusProcessing {
		t.Fatalf("job: want processing (its game still to match), got %q", got)
	}
	if n := storeLinkDispatchCount(t, userID, "steam"); n != 1 {
		t.Fatalf("expected 1 store_link_refresh_dispatch river job, got %d", n)
	}
}

// Store-link lookups run on their own queue, so they neither wait behind a
// sync's metadata fetches on the default queue nor take a worker from its
// matching (#2001).
func TestStoreLinkRefresh_RunsOnItsOwnQueue(t *testing.T) {
	for name, opts := range map[string]river.InsertOpts{
		"dispatch": tasks.StoreLinkRefreshDispatchArgs{}.InsertOpts(),
		"item":     tasks.StoreLinkRefreshItemArgs{}.InsertOpts(),
	} {
		if opts.Queue != tasks.QueueStoreLinkRefresh {
			t.Errorf("%s queue = %q, want %q", name, opts.Queue, tasks.QueueStoreLinkRefresh)
		}
	}
}
