package migrate_test

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

const externalGameStateMigration = "20261223000001"

// The migration that stores an External game's state (#2101) fills failed_at
// by the rule the storefront view used: the game's newest item failed and
// nothing wrote the game to the library since, unless an item of it waits in
// Pending review in an active Job (that game showed as in review). Every
// game's state then follows.
func TestExternalGameStateMigration(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrationsBefore(externalGameStateMigration))
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate before the external game state: %v", err)
	}

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	exec(`INSERT INTO games (id, title) VALUES (100, 'Game')`)
	for _, status := range []string{"processing", "completed"} {
		exec(`INSERT INTO jobs (id, user_id, job_type, source, status, priority)
		      VALUES (?, 'u1', 'sync', 'steam', ?, 'low')`, status, status)
	}
	// game inserts an External game; written is how long ago the library
	// write was ("" for never).
	game := func(id string, resolved any, skipped bool, written string) {
		t.Helper()
		var at any
		if written != "" {
			at = written
		}
		exec(`INSERT INTO external_games (id, user_id, storefront, external_id, title, resolved_igdb_id, is_skipped, library_written_at)
		      VALUES (?, 'u1', 'steam', ?, 'Game', ?, ?, now() - ?::interval)`, id, id, resolved, skipped, at)
	}
	// item inserts an item of the game, created and processed ago.
	item := func(gameID, jobID, status, ago string) {
		t.Helper()
		exec(`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, status, external_game_id, created_at, processed_at)
		      VALUES (gen_random_uuid(), ?, 'u1', gen_random_uuid(), 'Game', ?, ?, now() - ?::interval, now() - ?::interval)`,
			jobID, status, gameID, ago, ago)
	}

	game("failed", nil, false, "")
	item("failed", "completed", "failed", "1 hour")

	game("failed-matched", 100, false, "2 hours")
	item("failed-matched", "completed", "failed", "1 hour")

	game("written-after", 100, false, "1 hour")
	item("written-after", "completed", "failed", "2 hours")

	game("failed-then-completed", 100, false, "1 hour")
	item("failed-then-completed", "completed", "failed", "3 hours")
	item("failed-then-completed", "completed", "completed", "2 hours")

	game("in-review", nil, false, "")
	item("in-review", "processing", "pending_review", "3 hours")
	item("in-review", "completed", "failed", "1 hour")

	game("skipped", nil, true, "")
	item("skipped", "completed", "failed", "1 hour")

	game("matched", 100, false, "1 hour")
	game("unmatched", nil, false, "")

	if _, err := migrations.NewMigrator(db, migrations.Migrations).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	want := map[string]string{
		"failed":                "failed",
		"failed-matched":        "failed",
		"written-after":         "matched",
		"failed-then-completed": "matched",
		"in-review":             "unmatched",
		"skipped":               "skipped",
		"matched":               "matched",
		"unmatched":             "unmatched",
	}
	var rows []struct {
		ID    string `bun:"id"`
		State string `bun:"state"`
	}
	if err := db.NewRaw(`SELECT id, state FROM external_games`).Scan(ctx, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(want) {
		t.Fatalf("%d games, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		if r.State != want[r.ID] {
			t.Errorf("%s: state = %q, want %q", r.ID, r.State, want[r.ID])
		}
	}

	// The down step removes both columns.
	down, err := migrations.FS.ReadFile(externalGameStateMigration + "_external_games_state.tx.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(down))
	var n int
	if err := db.NewRaw(`SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'external_games' AND column_name IN ('state', 'failed_at')`).Scan(ctx, &n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("columns left after down: %d", n)
	}
}
