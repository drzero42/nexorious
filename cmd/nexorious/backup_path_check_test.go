package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/migrate"
)

// Every `nexorious migrate` and `serve --migrate` run checks that BACKUP_PATH
// is writable, also when nothing is pending, so a bad path shows on the next
// deploy rather than on the next release with migrations (#1997).
func TestMigrationRun_ChecksBackupPath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	db := freshDB(t, "migrate_backup_path_check")
	if err := runStartupMigrations(context.Background(), db, migrate.NewMigrator(db, ""), 10*time.Second); err != nil {
		t.Fatalf("bring the database up to date: %v", err)
	}

	runs := map[string]func(ctx context.Context, db *bun.DB, mg *migrate.Migrator) error{
		"serve --migrate": func(ctx context.Context, db *bun.DB, mg *migrate.Migrator) error {
			return runStartupMigrations(ctx, db, mg, 10*time.Second)
		},
		"migrate": func(ctx context.Context, _ *bun.DB, mg *migrate.Migrator) error {
			return migrateDatabase(ctx, mg)
		},
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			// A path under a regular file cannot be created, whoever runs the test.
			blocker := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(blocker, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			unwritable := filepath.Join(blocker, "backups")
			writable := t.TempDir()

			migratorFor := func(backupPath string, skip bool) *migrate.Migrator {
				mg := migrate.NewMigrator(db, "")
				svc := backup.NewService(db, "", backupPath, t.TempDir(), "test")
				mg.SetPreMigrationBackup(preMigrationBackup(svc, skip))
				return mg
			}

			err := run(context.Background(), db, migratorFor(unwritable, false))
			if err == nil {
				t.Fatal("run with an unwritable BACKUP_PATH succeeded, want an error")
			}
			if !strings.Contains(err.Error(), unwritable) {
				t.Errorf("error %q does not name the path %s", err, unwritable)
			}

			if err := run(context.Background(), db, migratorFor(unwritable, true)); err != nil {
				t.Errorf("run with the backup skipped: %v, want nil", err)
			}

			if err := run(context.Background(), db, migratorFor(writable, false)); err != nil {
				t.Fatalf("run with a writable BACKUP_PATH: %v", err)
			}
			entries, err := os.ReadDir(writable)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("the check left %d entries in BACKUP_PATH, want none", len(entries))
			}
		})
	}
}

// A run that fails the check migrates nothing.
func TestMigrationRun_UnwritableBackupPathMigratesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	db := freshDB(t, "migrate_backup_path_nothing")
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	mg := migrate.NewMigrator(db, "")
	mg.SetPreMigrationBackup(preMigrationBackup(backup.NewService(db, "", filepath.Join(blocker, "backups"), t.TempDir(), "test"), false))
	if err := runStartupMigrations(context.Background(), db, mg, 10*time.Second); err == nil {
		t.Fatal("run with an unwritable BACKUP_PATH succeeded, want an error")
	}
	assertNothingMigrated(t, db)
}
