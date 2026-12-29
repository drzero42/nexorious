package testdb_test

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/testdb"
)

// Empty empties what TRUNCATE ... CASCADE would: a table that references a
// listed one through a SET NULL key too, which a cascading DELETE would leave
// behind, and the tables referencing that one, in an order the keys accept.
func TestEmpty_EmptiesWhatTruncateCascadeWould(t *testing.T) {
	ctx := context.Background()
	ctr, err := testdb.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ctr.Close(); err != nil {
			t.Error(err)
		}
	})
	db := testdb.Connect(ctr.DSN)
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE parent (id int PRIMARY KEY);
		CREATE TABLE child (id int PRIMARY KEY, parent_id int REFERENCES parent ON DELETE SET NULL);
		CREATE TABLE grandchild (child_id int REFERENCES child);
		CREATE TABLE "Unrelated" (id int);
		INSERT INTO parent VALUES (1);
		INSERT INTO child VALUES (1, 1);
		INSERT INTO grandchild VALUES (1);
		INSERT INTO "Unrelated" VALUES (1);
	`); err != nil {
		t.Fatal(err)
	}

	if err := testdb.Empty(ctx, db, "parent"); err != nil {
		t.Fatalf("Empty: %v", err)
	}

	for table, want := range map[string]int{"parent": 0, "child": 0, "grandchild": 0, `"Unrelated"`: 1} {
		var n int
		if err := db.NewRaw("SELECT count(*) FROM "+table).Scan(ctx, &n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s has %d rows, want %d", table, n, want)
		}
	}
}
