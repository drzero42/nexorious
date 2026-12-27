package migrate_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	migrate "github.com/drzero42/nexorious/internal/migrate"
)

// backupRecorder is a pre-migration backup that records each call and what
// the database looked like when it was taken.
type backupRecorder struct {
	t    *testing.T
	db   *bun.DB
	err  error // returned by every call when set
	runs []backupCall
}

type backupCall struct {
	lockHeld     bool
	synthApplied bool
}

func (r *backupRecorder) take(context.Context) (string, string, error) {
	r.runs = append(r.runs, backupCall{lockHeld: lockHeld(r.t, r.db), synthApplied: recorded(r.t, r.db, synthA)})
	if r.err != nil {
		return "", "", r.err
	}
	id := fmt.Sprintf("nexorious-backup-test-%d", len(r.runs))
	return id, "/backups/" + id + ".tar.gz", nil
}

// withBackup sets a recorder as m's pre-migration backup and captures the
// run's log output.
func withBackup(t *testing.T, db *bun.DB, m *migrate.Migrator, skip bool) (*backupRecorder, *bytes.Buffer) {
	t.Helper()
	rec := &backupRecorder{t: t, db: db}
	m.SetPreMigrationBackup(migrate.PreMigrationBackup{Take: rec.take, Skip: skip})
	var out bytes.Buffer
	m.SetLogWriter(&out)
	return rec, &out
}

// migratedTo returns a database with every real migration applied, and a
// Migrator for set on it with its state computed.
func migratedTo(t *testing.T, set map[string]string) (*bun.DB, *migrate.Migrator) {
	t.Helper()
	db := setupTestDB(t)
	if err := stateDetermined(t, db, "", setWith(t, nil)).RunMigrations(context.Background()); err != nil {
		t.Fatalf("initial migration: %v", err)
	}
	return db, stateDetermined(t, db, testDSN, setWith(t, set))
}

// A run with something to apply on a database that is not fresh takes the
// backup under the migration lock, before the first migration, and reports
// it in its log output.
func TestPreMigrationBackup_TakenUnderLockBeforeMigrating(t *testing.T) {
	db, m := migratedTo(t, map[string]string{synthA: "CREATE TABLE pre_backup_marker (id int);"})
	rec, out := withBackup(t, db, m, false)

	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if len(rec.runs) != 1 {
		t.Fatalf("backups taken = %d, want 1", len(rec.runs))
	}
	if c := rec.runs[0]; !c.lockHeld || c.synthApplied {
		t.Errorf("backup taken with lock held = %v, pending migration applied = %v; want under the lock, before it", c.lockHeld, c.synthApplied)
	}
	if !recorded(t, db, synthA) {
		t.Error("the pending migration was not applied after the backup")
	}
	if !strings.Contains(out.String(), "nexorious-backup-test-1") || !strings.Contains(out.String(), "/backups/nexorious-backup-test-1.tar.gz") {
		t.Errorf("log output %q does not name the backup's ID and path", out)
	}
}

// A fresh database, a run with nothing pending and a restore's catch-up
// migrations take no backup.
func TestPreMigrationBackup_NoneWhenFreshNothingPendingOrRestore(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		db := setupTestDB(t)
		m := stateDetermined(t, db, "", setWith(t, nil))
		rec, _ := withBackup(t, db, m, false)
		if err := m.RunMigrations(context.Background()); err != nil {
			t.Fatalf("RunMigrations: %v", err)
		}
		if len(rec.runs) != 0 {
			t.Errorf("a fresh install took %d backups, want none", len(rec.runs))
		}
	})
	t.Run("nothing pending", func(t *testing.T) {
		db, m := migratedTo(t, nil)
		rec, _ := withBackup(t, db, m, false)
		// As when another instance migrated since this one computed its state.
		m.SetSnapshotForTest(migrate.TestSnapshot{State: migrate.AppStateNeedsMigration})
		if err := m.RunMigrations(context.Background()); err != nil {
			t.Fatalf("RunMigrations: %v", err)
		}
		if len(rec.runs) != 0 {
			t.Errorf("a run with nothing pending took %d backups, want none", len(rec.runs))
		}
	})
	t.Run("restore catch-up", func(t *testing.T) {
		db, m := migratedTo(t, map[string]string{synthA: "CREATE TABLE pre_backup_marker (id int);"})
		rec, _ := withBackup(t, db, m, false)
		if err := m.ReinitAfterRestore(context.Background(), db); err != nil {
			t.Fatalf("ReinitAfterRestore: %v", err)
		}
		if !recorded(t, db, synthA) {
			t.Fatal("the catch-up migration was not applied")
		}
		if len(rec.runs) != 0 {
			t.Errorf("a restore's catch-up took %d backups, want none", len(rec.runs))
		}
	})
}

// An adopt run (a v0.17.1 database) is not fresh: it takes a backup.
func TestPreMigrationBackup_AdoptTakesOne(t *testing.T) {
	resetPublicSchema(t)
	db := makeAdoptBunDB(t)
	seedV0171(t, db)
	m := migrate.NewMigrator(db, "")
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	rec, _ := withBackup(t, db, m, false)
	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if len(rec.runs) != 1 {
		t.Errorf("an adopt run took %d backups, want 1", len(rec.runs))
	}
}

// When the backup fails nothing is migrated, and the run fails with the
// reason the way a failed migration does.
func TestPreMigrationBackup_FailureMigratesNothing(t *testing.T) {
	db, m := migratedTo(t, map[string]string{synthA: "CREATE TABLE pre_backup_marker (id int);"})
	rec, _ := withBackup(t, db, m, false)
	rec.err = errors.New("write tags.copy: no space left on device")

	err := m.RunMigrations(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no space left on device") {
		t.Fatalf("err = %v, want the backup's failure", err)
	}
	if m.State() != migrate.AppStateMigrationFailed || !strings.Contains(m.LastError(), "no space left on device") {
		t.Errorf("state = %v, last error = %q; want migration_failed with the reason", m.State(), m.LastError())
	}
	if recorded(t, db, synthA) || tableExists(t, db, "public.pre_backup_marker") {
		t.Error("a migration ran although the backup failed")
	}
}

// A run that fails after its backup names the backup, and a retry takes a
// backup of its own.
func TestPreMigrationBackup_FailureAfterBackupNamesIt(t *testing.T) {
	db, m := migratedTo(t, map[string]string{synthA: "INSERT INTO pre_backup_gate VALUES (1);"})
	rec, _ := withBackup(t, db, m, false)

	err := m.RunMigrations(context.Background())
	if err == nil {
		t.Fatal("want the migration's failure")
	}
	for _, want := range []string{"nexorious-backup-test-1", "/backups/nexorious-backup-test-1.tar.gz"} {
		if !strings.Contains(err.Error(), want) || !strings.Contains(m.LastError(), want) {
			t.Errorf("failure %q / last error %q does not name %s", err, m.LastError(), want)
		}
	}
	waitFor(t, "the failed run's lock is free", func() bool { return !lockHeld(t, db) })

	if _, err := db.ExecContext(context.Background(), "CREATE TABLE pre_backup_gate (id int)"); err != nil {
		t.Fatal(err)
	}
	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(rec.runs) != 2 {
		t.Errorf("backups taken = %d, want one per run", len(rec.runs))
	}
}

// Skipping takes no backup, migrates, and says so in the run's log output.
func TestPreMigrationBackup_Skip(t *testing.T) {
	db, m := migratedTo(t, map[string]string{synthA: "CREATE TABLE pre_backup_marker (id int);"})
	rec, out := withBackup(t, db, m, true)

	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if len(rec.runs) != 0 {
		t.Errorf("a skipped run took %d backups", len(rec.runs))
	}
	if !recorded(t, db, synthA) {
		t.Error("a skipped run did not migrate")
	}
	if !strings.Contains(out.String(), "Skipping the pre-migration backup") {
		t.Errorf("log output %q does not warn that the backup was skipped", out)
	}
}

// A run that finds the migration lock taken takes no backup: of two runs
// racing for it, only the one that holds it does.
func TestPreMigrationBackup_NoneWithoutTheLock(t *testing.T) {
	db, m := migratedTo(t, map[string]string{synthA: "CREATE TABLE pre_backup_marker (id int);"})
	rec, _ := withBackup(t, db, m, false)
	_, release, err := m.AcquireRunLockForTest(context.Background())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	defer release()

	if err := m.RunMigrations(context.Background()); !errors.Is(err, migrate.ErrRunInProgress) {
		t.Fatalf("err = %v, want ErrRunInProgress", err)
	}
	if len(rec.runs) != 0 {
		t.Errorf("a run without the lock took %d backups", len(rec.runs))
	}
}
