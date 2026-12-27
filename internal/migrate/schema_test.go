package migrate_test

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	migrate "github.com/drzero42/nexorious/internal/migrate"
)

const baseline = "20260620000001"

func appliedVersion(t *testing.T, db *bun.DB) string {
	t.Helper()
	var v string
	if err := db.QueryRowContext(context.Background(), "SELECT max(name) FROM bun_migrations").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The schema is built up to the backup's version and no further. A backup of
// v0.17.1, whose own migrations are gone, is of the baseline's schema with the
// history of v0.17.1.
func TestBuildSchemaAt_StopsAtTheVersion(t *testing.T) {
	for version, want := range map[string]string{
		baseline:                       baseline,
		migrate.MinRestorableMigration: migrate.MinRestorableMigration,
		migrate.LatestMigration():      migrate.LatestMigration(),
	} {
		db := setupTestDB(t)
		if err := migrate.BuildSchemaAt(context.Background(), db, version); err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		if got := appliedVersion(t, db); got != want {
			t.Errorf("built at %s: applied %s, want %s", version, got, want)
		}
		if !tableExists(t, db, "public.river_job") {
			t.Errorf("built at %s without River's tables", version)
		}
	}
}

// A version between two migrations is of another history: nothing is built.
func TestBuildSchemaAt_UnknownVersion(t *testing.T) {
	for _, version := range []string{"", "20260620000002x", "20260101000001", "99999999999999"} {
		db := setupTestDB(t)
		if migrate.CanBuildSchemaAt(version) {
			t.Errorf("CanBuildSchemaAt(%q) = true", version)
		}
		if err := migrate.BuildSchemaAt(context.Background(), db, version); err == nil {
			t.Errorf("BuildSchemaAt(%q) succeeded", version)
		}
		if tableExists(t, db, "public.bun_migrations") {
			t.Errorf("BuildSchemaAt(%q) created tables", version)
		}
	}
}

// The history written for v0.17.1 is the one a later release adopts.
func TestBuildSchemaAt_V0171IsAdoptable(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	if err := migrate.BuildSchemaAt(ctx, db, migrate.MinRestorableMigration); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, "SELECT count(*) FROM bun_migrations"); n != 23 {
		t.Errorf("%d migrations recorded, want v0.17.1's 23", n)
	}
	m := migrate.NewMigrator(db, "")
	if err := m.DetermineState(); err != nil || m.State() != migrate.AppStateNeedsAdopt {
		t.Fatalf("state = %v, %v; want NeedsAdopt", m.State(), err)
	}
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if got := appliedVersion(t, db); got != migrate.LatestMigration() {
		t.Errorf("applied %s, want %s", got, migrate.LatestMigration())
	}
}
