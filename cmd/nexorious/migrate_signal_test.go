package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/uptrace/bun"
	bunmigrate "github.com/uptrace/bun/migrate"

	"github.com/drzero42/nexorious/internal/db/migrations"
	"github.com/drzero42/nexorious/internal/migrate"
)

// recordingExit stands in for os.Exit and records the code it was called with.
type recordingExit struct{ code atomic.Int32 }

func newRecordingExit() *recordingExit {
	e := &recordingExit{}
	e.code.Store(-1)
	return e
}

func (e *recordingExit) exit(code int) { e.code.Store(int32(code)) }

func signalSelf(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("signal: %v", err)
	}
}

func waitDone(t *testing.T, ctx context.Context) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the signal did not cancel the context")
	}
}

// A run that does not return after the signal does not hold the process: it
// exits with an error once the grace period is over (#1634).
func TestMigrationSignalContext_ExitsWhenRunDoesNotStop(t *testing.T) {
	e := newRecordingExit()
	ctx, stop := migrationSignalContext(context.Background(), 100*time.Millisecond, e.exit)
	defer stop()

	signalSelf(t)
	waitDone(t, ctx)
	deadline := time.Now().Add(2 * time.Second)
	for e.code.Load() == -1 {
		if time.Now().After(deadline) {
			t.Fatal("the process did not exit after the grace period")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := e.code.Load(); got != 1 {
		t.Errorf("exit code = %d, want 1", got)
	}
}

// A run that returns within the grace period ends normally.
func TestMigrationSignalContext_NoExitWhenRunStops(t *testing.T) {
	e := newRecordingExit()
	ctx, stop := migrationSignalContext(context.Background(), 200*time.Millisecond, e.exit)

	signalSelf(t)
	waitDone(t, ctx)
	stop()
	time.Sleep(400 * time.Millisecond)
	if got := e.code.Load(); got != -1 {
		t.Errorf("exited with %d although the run had returned", got)
	}
}

// stalledMigrator returns a fresh database named name and a Migrator on it whose
// last migration sleeps 30 seconds, and a function that blocks until that
// sleep is in flight.
func stalledMigrator(t *testing.T, name string) (db *bun.DB, m *migrate.Migrator, waitStalled func()) {
	t.Helper()
	db = freshDB(t, name)
	dsn := strings.Replace(testDSN, "/nexorious_test?", "/"+name+"?", 1)

	set := bunmigrate.NewMigrations()
	if err := set.Discover(migrations.FS); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if err := set.Discover(fstest.MapFS{
		"20991231000001_stall.tx.up.sql":   &fstest.MapFile{Data: []byte("SELECT pg_sleep(30);")},
		"20991231000001_stall.tx.down.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}); err != nil {
		t.Fatalf("discover synthetic: %v", err)
	}
	return db, migrate.NewMigratorWithMigrations(db, dsn, set), func() {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for {
			var n int
			if err := db.NewRaw(`SELECT count(*) FROM pg_stat_activity WHERE query LIKE '%pg_sleep(30)%' AND state = 'active' AND pid <> pg_backend_pid()`).Scan(context.Background(), &n); err != nil {
				t.Fatalf("pg_stat_activity: %v", err)
			}
			if n > 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the stalled migration never started")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

// assertInterrupted cancels a run once its stalled migration is in flight and
// checks that run reports the interruption under prefix, not a failed
// migration.
func assertInterrupted(t *testing.T, waitStalled func(), prefix string, run func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- run(ctx) }()
	waitStalled()
	cancel()

	var err error
	select {
	case err = <-errCh:
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not return after the cancellation")
	}
	if !errors.Is(err, migrate.ErrInterrupted) {
		t.Fatalf("err = %v, want ErrInterrupted", err)
	}
	if want := prefix + ": " + migrate.ErrInterrupted.Error(); err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
}

// serve --migrate reports a run cancelled during a migration as interrupted,
// not as a failed migration.
func TestRunStartupMigrations_ReportsInterrupted(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	db, m, waitStalled := stalledMigrator(t, "serve_migrate_interrupted")
	assertInterrupted(t, waitStalled, "serve --migrate", func(ctx context.Context) error {
		return runStartupMigrations(ctx, db, m, 10*time.Second)
	})
}

// nexorious migrate does the same.
func TestMigrateDatabase_ReportsInterrupted(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping container-backed test in -short mode")
	}
	_, m, waitStalled := stalledMigrator(t, "migrate_cmd_interrupted")
	assertInterrupted(t, waitStalled, "migrate", func(ctx context.Context) error {
		return migrateDatabase(ctx, m)
	})
}
