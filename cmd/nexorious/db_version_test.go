package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
)

// oldServerMigrator is a migrator that reads PostgreSQL 14.25 as the server's
// version, whatever the test server runs.
func oldServerMigrator(db *bun.DB) *migrate.Migrator {
	m := migrate.NewMigrator(db, "")
	m.SetServerVersionReaderForTest(func(context.Context, bun.IDB) (nexdb.ServerVersion, error) {
		return 140025, nil
	})
	return m
}

// serve --migrate on a server older than PostgreSQL 15 does not migrate but
// does start, so the server can show the page that says why (#1625).
func TestRunStartupMigrations_OldServerDoesNotMigrate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	db := freshDB(t, "serve_migrate_old_server")
	migrator := oldServerMigrator(db)
	if err := runStartupMigrations(context.Background(), db, migrator, 10*time.Second); err != nil {
		t.Fatalf("runStartupMigrations: %v, want nil (serve the page)", err)
	}
	if migrator.State() != migrate.AppStateDBVersionUnsupported {
		t.Errorf("state = %v, want db_version_unsupported", migrator.State())
	}
	assertNothingMigrated(t, db)
}

// `nexorious migrate` on a server older than PostgreSQL 15 exits non-zero
// naming the server's version.
func TestMigrateDatabase_OldServer(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	db := freshDB(t, "migrate_cmd_old_server")
	err := migrateDatabase(context.Background(), oldServerMigrator(db))
	if err == nil || !strings.Contains(err.Error(), "PostgreSQL 14.25") {
		t.Errorf("migrateDatabase: err = %v, want a refusal naming PostgreSQL 14.25", err)
	}
	assertNothingMigrated(t, db)
}
