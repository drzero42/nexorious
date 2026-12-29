package migrate_test

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

const syncUnmatchedMigration = "20261223000002"

// The upgrade that ends Pending review for sync (#2101): every sync item in
// Pending review ends as a game the sync left Unmatched, and a sync Job that
// waited only on those items completes, so its storefront syncs again. An
// import's items keep waiting, and a Job with other work left stays active.
func TestSyncUnmatchedMigration(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrationsBefore(syncUnmatchedMigration))
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate before: %v", err)
	}

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	job := func(id, jobType string, dispatched bool) {
		t.Helper()
		exec(`INSERT INTO jobs (id, user_id, job_type, source, status, priority, dispatch_complete)
		      VALUES (?, 'u1', ?, ?, 'processing', 'low', ?)`, id, jobType, id, dispatched)
	}
	item := func(id, jobID, status string) {
		t.Helper()
		exec(`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, status)
		      VALUES (?, ?, 'u1', ?, 'Game', ?)`, id, jobID, id, status)
	}
	job("waits", "sync", true)
	item("waits-done", "waits", "completed")
	item("waits-review", "waits", "pending_review")
	job("busy", "sync", true)
	item("busy-pending", "busy", "pending")
	item("busy-review", "busy", "pending_review")
	job("dispatching", "sync", false)
	item("dispatching-review", "dispatching", "pending_review")
	job("import", "import", true)
	item("import-review", "import", "pending_review")

	if _, err := migrations.NewMigrator(db, migrations.Migrations).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	jobs := map[string]string{"waits": "completed", "busy": "processing", "dispatching": "processing", "import": "processing"}
	for id, want := range jobs {
		var got string
		var ended bool
		if err := db.NewRaw(`SELECT status, completed_at IS NOT NULL FROM jobs WHERE id = ?`, id).Scan(ctx, &got, &ended); err != nil {
			t.Fatal(err)
		}
		if got != want || ended != (want == "completed") {
			t.Errorf("job %s = %s (completed_at set %v), want %s", id, got, ended, want)
		}
	}
	items := map[string]string{
		"waits-review": "completed", "busy-review": "completed", "dispatching-review": "completed",
		"busy-pending": "pending", "import-review": "pending_review", "waits-done": "completed",
	}
	for id, want := range items {
		var got string
		var unmatched, processed bool
		if err := db.NewRaw(`SELECT status, result @> '{"unmatched": true}', processed_at IS NOT NULL FROM job_items WHERE id = ?`, id).
			Scan(ctx, &got, &unmatched, &processed); err != nil {
			t.Fatal(err)
		}
		wasReview := id != "busy-pending" && id != "import-review" && id != "waits-done"
		if got != want || unmatched != wasReview || (wasReview && !processed) {
			t.Errorf("item %s = %s (unmatched %v, processed %v), want %s, unmatched %v", id, got, unmatched, processed, want, wasReview)
		}
	}
}
