package migrate_test

import (
	"context"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/migrations"
	"github.com/drzero42/nexorious/internal/enum"
)

const playStatusCheckMigration = "20261207000001"

// playStatusFixtures inserts user u1 and returns a helper that inserts a user
// game (on its own game) with the given play_status.
func playStatusFixtures(t *testing.T, ctx context.Context, db *bun.DB) func(id, status string) error {
	t.Helper()
	if _, err := db.ExecContext(ctx, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`); err != nil {
		t.Fatal(err)
	}
	gameID := 0
	return func(id, status string) error {
		gameID++
		if _, err := db.ExecContext(ctx, `INSERT INTO games (id, title) VALUES (?, 'Game')`, gameID); err != nil {
			return err
		}
		_, err := db.ExecContext(ctx, `INSERT INTO user_games (id, user_id, game_id, play_status) VALUES (?, 'u1', ?, ?)`,
			id, gameID, status)
		return err
	}
}

// The migration that adds the play_status CHECK constraint (#1697) resets
// every value outside enum.PlayStatus to not_started and changes no other row.
func TestPlayStatusCheckMigration(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrationsBefore(playStatusCheckMigration))
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate before the play status check: %v", err)
	}
	insertUserGame := playStatusFixtures(t, ctx, db)

	cases := []struct{ id, before, want string }{
		{"not-started", "not_started", "not_started"},
		{"in-progress", "in_progress", "in_progress"},
		{"completed", "completed", "completed"},
		{"replay", "replay", "replay"},
		{"empty", "", "not_started"},
		{"mis-cased", "Completed", "not_started"},
		{"bogus", "playing", "not_started"},
	}
	for _, c := range cases {
		if err := insertUserGame(c.id, c.before); err != nil {
			t.Fatalf("insert user game %s: %v", c.id, err)
		}
	}

	if _, err := migrations.NewMigrator(db, migrations.Migrations).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	type row struct {
		ID     string `bun:"id"`
		Status string `bun:"play_status"`
	}
	var rows []row
	if err := db.NewRaw(`SELECT id, play_status FROM user_games`).Scan(ctx, &rows); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r.ID] = r.Status
	}
	for _, c := range cases {
		if got[c.id] != c.want {
			t.Errorf("user game %s: play_status = %q, want %q", c.id, got[c.id], c.want)
		}
	}
}

// The CHECK constraint accepts exactly the values of enum.PlayStatus: a status
// added to the enum without a migration that widens the constraint fails here.
func TestPlayStatusCheckMatchesEnum(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrations.Migrations)
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	insertUserGame := playStatusFixtures(t, ctx, db)

	for _, s := range enum.AllPlayStatuses() {
		if err := insertUserGame("ok-"+s, s); err != nil {
			t.Errorf("user_games.play_status %q rejected: %v", s, err)
		}
	}

	for _, bad := range []string{"", "playing"} {
		if err := insertUserGame("bad-"+bad, bad); err == nil || !strings.Contains(err.Error(), "user_games_play_status_check") {
			t.Errorf("user_games.play_status %q = %v, want a user_games_play_status_check violation", bad, err)
		}
	}

	// The down step removes the constraint.
	down, err := migrations.FS.ReadFile(playStatusCheckMigration + "_play_status_check.tx.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(down)); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := insertUserGame("bad-after-down", "playing"); err != nil {
		t.Errorf("user_games.play_status 'playing' after down: %v", err)
	}
}

const notInterestedMigration = "20261220000001_not_interested_play_status"

// Rolling back the Not Interested migration (#2020) moves every Not Interested
// game to Dropped before narrowing the constraint again, so an admin can roll
// Nexorious back; other statuses are left alone.
func TestNotInterestedMigrationDown(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrations.Migrations)
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	insertUserGame := playStatusFixtures(t, ctx, db)
	for id, s := range map[string]string{"ni": "not_interested", "done": "completed"} {
		if err := insertUserGame(id, s); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}

	down, err := migrations.FS.ReadFile(notInterestedMigration + ".tx.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(down)); err != nil {
		t.Fatalf("down: %v", err)
	}

	type row struct {
		ID     string `bun:"id"`
		Status string `bun:"play_status"`
	}
	var rows []row
	if err := db.NewRaw(`SELECT id, play_status FROM user_games`).Scan(ctx, &rows); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"ni": "dropped", "done": "completed"}
	for _, r := range rows {
		if r.Status != want[r.ID] {
			t.Errorf("user game %s: play_status = %q, want %q", r.ID, r.Status, want[r.ID])
		}
	}

	if err := insertUserGame("ni-after-down", "not_interested"); err == nil || !strings.Contains(err.Error(), "user_games_play_status_check") {
		t.Errorf("not_interested after down = %v, want a user_games_play_status_check violation", err)
	}
}
