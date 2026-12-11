package migrate_test

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/db/migrations"
)

const tagNameCaseInsensitiveMigration = "20261211000001"

// The migration that makes tag names unique per user ignoring case (#1744)
// merges each user's case-variant duplicates into the oldest tag, links every
// game once, leaves other users' tags alone, and its down step restores the
// exact-case constraint on the merged data.
func TestTagNameCaseInsensitiveMigration(t *testing.T) {
	resetPublicSchema(t)
	ctx := context.Background()
	db := makeBunDB(t, testDSN)

	mg := migrations.NewMigrator(db, migrationsBefore(tagNameCaseInsensitiveMigration))
	if err := mg.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := mg.Migrate(ctx); err != nil {
		t.Fatalf("migrate before the tag name migration: %v", err)
	}

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x'), ('u2', 'u2', 'x')`)
	exec(`INSERT INTO games (id, title) VALUES (1, 'A'), (2, 'B'), (3, 'C'), (4, 'D')`)
	exec(`INSERT INTO user_games (id, user_id, game_id) VALUES
		('ug-a', 'u1', 1), ('ug-b', 'u1', 2), ('ug-c', 'u1', 3), ('ug-d', 'u2', 4)`)
	exec(`INSERT INTO tags (id, user_id, name, created_at) VALUES
		('t-upper', 'u1', 'RPG', now() - interval '2 days'),
		('t-lower', 'u1', 'rpg', now() - interval '1 day'),
		('t-mixed', 'u1', 'Rpg', now()),
		('t-other', 'u2', 'rpg', now() - interval '3 days')`)
	// ug-a has only RPG, ug-b rpg and Rpg (two duplicates, not the kept tag),
	// ug-c RPG and rpg; u2's game has its own rpg.
	exec(`INSERT INTO user_game_tags (id, user_game_id, tag_id) VALUES
		('l1', 'ug-a', 't-upper'), ('l2', 'ug-b', 't-lower'),
		('l2b', 'ug-b', 't-mixed'),
		('l3', 'ug-c', 't-upper'), ('l4', 'ug-c', 't-lower'),
		('l5', 'ug-d', 't-other')`)

	if _, err := migrations.NewMigrator(db, migrations.Migrations).Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	type tagRow struct {
		ID   string `bun:"id"`
		Name string `bun:"name"`
	}
	var tags []tagRow
	if err := db.NewRaw(`SELECT id, name FROM tags ORDER BY id`).Scan(ctx, &tags); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != (tagRow{"t-other", "rpg"}) || tags[1] != (tagRow{"t-upper", "RPG"}) {
		t.Fatalf("tags = %+v, want t-other/rpg and t-upper/RPG", tags)
	}

	var links []string
	if err := db.NewRaw(`SELECT user_game_id || ':' || tag_id FROM user_game_tags`).Scan(ctx, &links); err != nil {
		t.Fatal(err)
	}
	sort.Strings(links)
	want := []string{"ug-a:t-upper", "ug-b:t-upper", "ug-c:t-upper", "ug-d:t-other"}
	if strings.Join(links, ",") != strings.Join(want, ",") {
		t.Fatalf("links = %v, want %v", links, want)
	}

	// A case variant of an existing name is now refused.
	if _, err := db.ExecContext(ctx, `INSERT INTO tags (id, user_id, name) VALUES ('t-new', 'u1', 'Rpg')`); err == nil {
		t.Fatal("inserting 'Rpg' next to 'RPG' succeeded, want a unique violation")
	}

	down, err := migrations.FS.ReadFile(tagNameCaseInsensitiveMigration + "_tag_name_case_insensitive.tx.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(down)); err != nil {
		t.Fatalf("down: %v", err)
	}
	// After down, case variants are allowed again and exact duplicates are not.
	exec(`INSERT INTO tags (id, user_id, name) VALUES ('t-new', 'u1', 'Rpg')`)
	if _, err := db.ExecContext(ctx, `INSERT INTO tags (id, user_id, name) VALUES ('t-dup', 'u1', 'RPG')`); err == nil {
		t.Fatal("inserting a second 'RPG' after down succeeded, want a unique violation")
	}
}
