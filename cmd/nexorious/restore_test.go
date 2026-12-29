package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/backup"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/restoremarker"
	"github.com/drzero42/nexorious/internal/testdb"
)

// restoreCmdFixture is a migrated database with the user "live", and a backup
// holding the user "in-backup" instead.
type restoreCmdFixture struct {
	db        *bun.DB
	dsn       string
	archive   string
	backupDir string
}

func newRestoreCmdFixture(t *testing.T, name string) restoreCmdFixture {
	t.Helper()
	ctx := context.Background()
	f := restoreCmdFixture{db: freshDB(t, name), backupDir: t.TempDir()}
	f.dsn = strings.Replace(testDSN, "/nexorious_test?", "/"+name+"?", 1)
	if err := testdb.Migrate(ctx, f.db, testdb.WithRiver()); err != nil {
		t.Fatal(err)
	}
	insert := func(id string) {
		if _, err := f.db.ExecContext(ctx, "INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')", id, id); err != nil {
			t.Fatal(err)
		}
	}
	insert("in-backup")
	svc := backup.NewService(f.db, f.dsn, t.TempDir(), t.TempDir(), "test")
	id, err := svc.CreateBackup(ctx, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if f.archive, err = svc.GetBackupPath(id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}
	insert("live")

	t.Setenv("DATABASE_URL", f.dsn)
	t.Setenv("BACKUP_PATH", f.backupDir)
	t.Setenv("STORAGE_PATH", t.TempDir())
	return f
}

// run runs `nexorious restore` with args.
func (f restoreCmdFixture) run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), "test.env")
	if err := os.WriteFile(envFile, []byte("DB_ENCRYPTION_KEY=test-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"--config", envFile, "restore"}, args...))
	err := root.Execute()
	return out.String(), err
}

func (f restoreCmdFixture) assertUsers(t *testing.T, want string) {
	t.Helper()
	var ids []string
	if err := f.db.NewRaw("SELECT id FROM users ORDER BY id").Scan(context.Background(), &ids); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ids, ","); got != want {
		t.Errorf("users = %q, want %q", got, want)
	}
}

func TestRestoreCmd_RefusesWhileAServerIsReady(t *testing.T) {
	f := newRestoreCmdFixture(t, "restore_cmd_ready")
	server := migrate.NewMigrator(f.db, f.dsn)
	server.HoldReadyLock(nil)
	if err := server.DetermineState(); err != nil || server.State() != migrate.AppStateReady {
		t.Fatalf("state = %v, %v; want Ready", server.State(), err)
	}
	_, err := f.run(t, f.archive)
	if err == nil || !strings.Contains(err.Error(), "stop every server first") {
		t.Fatalf("restore beside a Ready server: %v, want it refused", err)
	}
	f.assertUsers(t, "live")
	if entries, _ := os.ReadDir(f.backupDir); len(entries) != 0 {
		t.Errorf("a refused restore made backups: %v", entries)
	}
}

// The way back after an upgrade: the server waits at the migration page, and the
// command replaces the database beside it.
func TestRestoreCmd_RunsWhileAServerWaitsAtTheMigrationPage(t *testing.T) {
	f := newRestoreCmdFixture(t, "restore_cmd_waiting")
	ctx := context.Background()
	if _, err := f.db.ExecContext(ctx, "DELETE FROM bun_migrations WHERE name = ?", migrate.LatestMigration()); err != nil {
		t.Fatal(err)
	}
	server := migrate.NewMigrator(f.db, f.dsn)
	server.HoldReadyLock(nil)
	if err := server.DetermineState(); err != nil || server.State() != migrate.AppStateNeedsMigration {
		t.Fatalf("state = %v, %v; want the migration page", server.State(), err)
	}
	out, err := f.run(t, f.archive)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	nexdb.DropIdleConns(f.db) // the restore ended them
	f.assertUsers(t, "in-backup")
	entries, _ := os.ReadDir(f.backupDir)
	if len(entries) != 1 || !strings.Contains(out, entries[0].Name()) {
		t.Errorf("output = %q, backups = %v; want one pre-restore backup, named", out, entries)
	}
	if !strings.Contains(out, migrate.LatestMigration()) {
		t.Errorf("output = %q, want it to name the migration", out)
	}
	if m, err := restoremarker.Read(ctx, f.db); err != nil || m == nil || m.Restoring() {
		t.Errorf("marker = %+v, %v; want cleanup, for the next start to clear", m, err)
	}
	// The locks are free again: a server becomes Ready.
	if err := server.DetermineState(); err != nil || server.State() != migrate.AppStateReady {
		t.Errorf("after the restore: state = %v, %v; want Ready", server.State(), err)
	}
}

func TestRestoreCmd_NoArchive(t *testing.T) {
	f := newRestoreCmdFixture(t, "restore_cmd_missing")
	if _, err := f.run(t, filepath.Join(t.TempDir(), "missing.tar.gz")); err == nil {
		t.Error("restoring a missing archive succeeded")
	}
	if _, err := f.run(t); err == nil {
		t.Error("restore without an archive succeeded")
	}
	f.assertUsers(t, "live")
}
