package backup_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/backup"
)

// backupsByType lists the backups in backupDir as type → IDs, newest first.
func backupsByType(t *testing.T, svc *backup.Service) map[string][]string {
	t.Helper()
	list, err := svc.ListBackups()
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	got := map[string][]string{}
	for _, b := range list {
		got[b.BackupType] = append(got[b.BackupType], b.ID)
	}
	return got
}

// TestCreatePreMigrationBackup_KeepsThreeNewest: a 4th pre-migration backup
// prunes the oldest one, whatever its age, and touches no other kind.
func TestCreatePreMigrationBackup_KeepsThreeNewest(t *testing.T) {
	requireClient(t)
	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()

	now := time.Now()
	oldest := createValidArchiveWithType(t, backupDir, "20260101-000000", backup.TypePreMigration, now.Add(-3*time.Hour))
	second := createValidArchiveWithType(t, backupDir, "20260101-010000", backup.TypePreMigration, now.Add(-2*time.Hour))
	third := createValidArchiveWithType(t, backupDir, "20260101-020000", backup.TypePreMigration, now.Add(-1*time.Hour))
	manual := createValidArchiveWithType(t, backupDir, "20250101-000000", "manual", now.Add(-400*24*time.Hour))
	preRestore := createValidArchiveWithType(t, backupDir, "20250102-000000", backup.TypePreRestore, now.Add(-300*24*time.Hour))

	svc := backup.NewService(testDB, testDSN, backupDir, storageDir, "0.1.0")
	id, path, err := svc.CreatePreMigrationBackup(context.Background())
	if err != nil {
		t.Fatalf("CreatePreMigrationBackup: %v", err)
	}
	if want := filepath.Join(backupDir, id+".tar.gz"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("archive not at the reported path: %v", err)
	}

	got := backupsByType(t, svc)
	if want := []string{id, third, second}; !slices.Equal(got[backup.TypePreMigration], want) {
		t.Errorf("pre_migration backups = %v, want %v (%s pruned)", got[backup.TypePreMigration], want, oldest)
	}
	if !slices.Equal(got["manual"], []string{manual}) || !slices.Equal(got[backup.TypePreRestore], []string{preRestore}) {
		t.Errorf("other backups = %v, want the manual and pre_restore ones untouched", got)
	}
}

// TestCreatePreMigrationBackup_FailureLeavesOthers: a failing dump reports the
// error and prunes nothing.
func TestCreatePreMigrationBackup_FailureLeavesOthers(t *testing.T) {
	requireClient(t)
	backupDir := t.TempDir()
	now := time.Now()
	for i, name := range []string{"20260101-000000", "20260101-010000", "20260101-020000"} {
		createValidArchiveWithType(t, backupDir, name, backup.TypePreMigration, now.Add(time.Duration(i-3)*time.Hour))
	}
	dumpErr := errors.New("disk full")
	backup.SetRunPgDumpForTest(t, func(backup.Client, backup.DBConnParams, string, time.Duration) error { return dumpErr })

	svc := backup.NewService(testDB, testDSN, backupDir, t.TempDir(), "0.1.0")
	if _, _, err := svc.CreatePreMigrationBackup(context.Background()); !errors.Is(err, dumpErr) {
		t.Fatalf("CreatePreMigrationBackup err = %v, want it to wrap %v", err, dumpErr)
	}
	if got := backupsByType(t, svc)[backup.TypePreMigration]; len(got) != 3 {
		t.Errorf("pre_migration backups after a failed backup = %v, want the 3 there were", got)
	}
}

// TestApplyRetention_SkipsPreMigrationAndPreRestore: the regular retention
// neither deletes pre-migration and pre-restore backups, at any age, nor
// counts them against the user's own.
func TestApplyRetention_SkipsPreMigrationAndPreRestore(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		value int
	}{{"count", 1}, {"days", 7}} {
		t.Run(tc.mode, func(t *testing.T) {
			backupDir := t.TempDir()
			svc := backup.NewService(nil, "", backupDir, t.TempDir(), "0.1.0")
			now := time.Now()
			preMigration := createValidArchiveWithType(t, backupDir, "20250101-000000", backup.TypePreMigration, now.Add(-90*24*time.Hour))
			preRestore := createValidArchiveWithType(t, backupDir, "20250102-000000", backup.TypePreRestore, now.Add(-30*24*time.Hour))
			newPreRestore := createValidArchiveWithType(t, backupDir, "20260103-000000", backup.TypePreRestore, now.Add(-time.Minute))
			newManual := createValidArchiveWithType(t, backupDir, "20260102-000000", "manual", now.Add(-time.Hour))
			createValidArchiveWithType(t, backupDir, "20250103-000000", "scheduled", now.Add(-20*24*time.Hour))

			if err := svc.ApplyRetention(tc.mode, tc.value); err != nil {
				t.Fatalf("ApplyRetention: %v", err)
			}

			got := backupsByType(t, svc)
			if !slices.Equal(got[backup.TypePreMigration], []string{preMigration}) ||
				!slices.Equal(got[backup.TypePreRestore], []string{newPreRestore, preRestore}) {
				t.Errorf("protected backups after retention = %v, want all kept", got)
			}
			if !slices.Equal(got["manual"], []string{newManual}) || len(got["scheduled"]) != 0 {
				t.Errorf("regular backups after retention = %v, want only %s", got, newManual)
			}
		})
	}
}

// TestPruneKind_SparesNamedBackup: the prune a restore runs after its
// pre-restore backup never deletes the archive being restored, even when it
// is an old pre-restore backup itself.
func TestPruneKind_SparesNamedBackup(t *testing.T) {
	backupDir := t.TempDir()
	svc := backup.NewService(nil, "", backupDir, t.TempDir(), "0.1.0")
	now := time.Now()
	source := createValidArchiveWithType(t, backupDir, "20260101-000000", backup.TypePreRestore, now.Add(-5*time.Hour))
	oldest := createValidArchiveWithType(t, backupDir, "20260101-010000", backup.TypePreRestore, now.Add(-4*time.Hour))
	var newer []string
	for i, name := range []string{"20260101-030000", "20260101-020000", "20260101-010001"} {
		newer = append(newer, createValidArchiveWithType(t, backupDir, name, backup.TypePreRestore, now.Add(-time.Duration(i+1)*time.Hour)))
	}

	backup.PruneKindForTest(svc, backup.TypePreRestore, source)

	got := backupsByType(t, svc)[backup.TypePreRestore]
	if want := append(newer, source); !slices.Equal(got, want) {
		t.Errorf("pre_restore backups = %v, want %v (%s pruned, the restore's source spared)", got, want, oldest)
	}
}

// TestRestore_PrunesPreRestoreBackups: a restore's pre-restore backup prunes
// the older ones down to 3, with no backup schedule configured.
func TestRestore_PrunesPreRestoreBackups(t *testing.T) {
	requireClient(t)
	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storageDir, "cover_art"), 0o755); err != nil {
		t.Fatal(err)
	}
	insertUser(t, "in-backup")
	svc := backup.NewService(testDB, testDSN, backupDir, storageDir, "0.1.0")
	id, err := svc.CreateBackup(context.Background(), "manual")
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	now := time.Now()
	createValidArchiveWithType(t, backupDir, "20260101-000000", backup.TypePreRestore, now.Add(-3*time.Hour))
	second := createValidArchiveWithType(t, backupDir, "20260101-010000", backup.TypePreRestore, now.Add(-2*time.Hour))
	third := createValidArchiveWithType(t, backupDir, "20260101-020000", backup.TypePreRestore, now.Add(-1*time.Hour))

	rsvc, _ := newRestoreService(t, backupDir, storageDir)
	res, err := rsvc.RestoreBackup(id, backup.RestoreOpts{})
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}

	got := backupsByType(t, svc)
	if want := []string{res.PreRestoreBackupID, third, second}; !slices.Equal(got[backup.TypePreRestore], want) {
		t.Errorf("pre_restore backups = %v, want %v", got[backup.TypePreRestore], want)
	}
	if !slices.Equal(got["manual"], []string{id}) {
		t.Errorf("manual backups = %v, want the restored one kept", got["manual"])
	}
}
