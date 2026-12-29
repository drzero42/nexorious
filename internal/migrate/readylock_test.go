package migrate_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uptrace/bun"

	migrate "github.com/drzero42/nexorious/internal/migrate"
)

// readyServer is a Migrator that holds the ready lock as `serve` does.
func readyServer(t *testing.T, onRestore func()) (*migrate.Migrator, *bun.DB) {
	t.Helper()
	db := makeBunDB(t, testDSN)
	m := migrate.NewMigrator(db, testDSN)
	m.HoldReadyLock(onRestore)
	t.Cleanup(m.DropReadyLockForTest)
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	if m.State() != migrate.AppStateReady {
		t.Fatalf("state = %v, want Ready", m.State())
	}
	return m, db
}

func readyLockHolders(t *testing.T, db *bun.DB) int {
	t.Helper()
	return count(t, db, "SELECT count(*) FROM ("+migrate.ReadyLockPIDs+") p")
}

// startProbe runs m's database probe, quickly, until the test ends.
func startProbe(t *testing.T, m *migrate.Migrator, db *bun.DB) {
	t.Helper()
	m.SetProbeIntervalForTest(50 * time.Millisecond)
	stop := m.StartDBProbe(context.Background(), db, func(context.Context) error { return m.DetermineState() })
	t.Cleanup(func() {
		if err := stop(context.Background()); err != nil {
			t.Errorf("stop the probe: %v", err)
		}
	})
}

// Any number of servers can be Ready; `nexorious restore` is refused until the
// last of them is gone, and no server becomes Ready while it runs.
func TestAcquireRestoreLock_ExcludesReadyServers(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	restorer := migrate.NewMigrator(db, testDSN)

	first, _ := readyServer(t, nil)
	second, _ := readyServer(t, nil)
	if n := readyLockHolders(t, db); n != 2 {
		t.Fatalf("%d sessions hold the ready lock, want 2", n)
	}
	if _, err := restorer.AcquireRestoreLock(ctx); !errors.Is(err, migrate.ErrServerReady) {
		t.Fatalf("with servers Ready: %v, want ErrServerReady", err)
	}
	if lockHeld(t, db) {
		t.Error("the refused restore kept the migration lock")
	}

	first.DropReadyLockForTest()
	if _, err := restorer.AcquireRestoreLock(ctx); !errors.Is(err, migrate.ErrServerReady) {
		t.Fatalf("with one server still Ready: %v, want ErrServerReady", err)
	}
	second.DropReadyLockForTest()

	lock, err := restorer.AcquireRestoreLock(ctx)
	if err != nil {
		t.Fatalf("with no server left: %v", err)
	}
	if err := lock.Check(ctx); err != nil {
		t.Errorf("Check: %v", err)
	}
	if _, err := restorer.AcquireRestoreLock(ctx); !errors.Is(err, migrate.ErrRunInProgress) {
		t.Errorf("a second restore: %v, want ErrRunInProgress", err)
	}

	server := migrate.NewMigrator(db, testDSN)
	server.HoldReadyLock(func() { t.Error("a server that was never Ready was told to restart") })
	t.Cleanup(server.DropReadyLockForTest)
	if err := server.DetermineState(); err == nil || server.State() != migrate.AppStateDBUnavailable {
		t.Fatalf("server started during a restore: state %v, err %v; want DBUnavailable", server.State(), err)
	}
	startProbe(t, server, db)
	lock.Release(ctx)
	waitFor(t, "the server is Ready after the restore", func() bool { return server.State() == migrate.AppStateReady })
}

// A server held at the migration page does not hold the ready lock, so
// `nexorious restore` runs next to it.
func TestAcquireRestoreLock_RunsBesideTheMigrationPage(t *testing.T) {
	db := setupTestDB(t)
	server := migrate.NewMigrator(db, testDSN)
	server.HoldReadyLock(nil)
	if err := server.DetermineState(); err != nil || server.State() != migrate.AppStateNeedsMigration {
		t.Fatalf("state = %v, %v; want the migration page", server.State(), err)
	}
	lock, err := migrate.NewMigrator(db, testDSN).AcquireRestoreLock(context.Background())
	if err != nil {
		t.Fatalf("AcquireRestoreLock: %v", err)
	}
	// The restore holds the migration lock too.
	if err := server.RunMigrations(context.Background()); !errors.Is(err, migrate.ErrRunInProgress) {
		t.Errorf("a migration during the restore: %v, want ErrRunInProgress", err)
	}
	lock.Release(context.Background())
}

// The probe takes the lock again when its session ended, and a server whose
// lock went to a restore in the meantime restarts.
func TestReadyLock_LostSession(t *testing.T) {
	db := migratedDB(t)
	ctx := context.Background()
	var restarts atomic.Int32
	server, serverDB := readyServer(t, func() { restarts.Add(1) })
	kill := func() {
		if _, err := controlDB.ExecContext(ctx, "SELECT pg_terminate_backend(pid) FROM ("+migrate.ReadyLockPIDs+") p"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the ready lock is free", func() bool { return readyLockHolders(t, db) == 0 })
	}

	kill()
	lock, err := migrate.NewMigrator(db, testDSN).AcquireRestoreLock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	startProbe(t, server, serverDB)
	waitFor(t, "the server is told to restart", func() bool { return restarts.Load() > 0 })
	if server.State() == migrate.AppStateReady {
		t.Error("the server stayed Ready beside a restore")
	}
	lock.Release(ctx)
	waitFor(t, "the server holds the lock again", func() bool { return readyLockHolders(t, db) == 1 })

	told := restarts.Load()
	pid := readyLockPID(t, db)
	if _, err := controlDB.ExecContext(ctx, "SELECT pg_terminate_backend(?)", pid); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the lock is taken again on a new session", func() bool {
		return readyLockHolders(t, db) == 1 && readyLockPID(t, db) != pid
	})
	if restarts.Load() != told {
		t.Error("a lost session with no restore running restarted the server")
	}
}

func readyLockPID(t *testing.T, db *bun.DB) int {
	t.Helper()
	return count(t, db, "SELECT COALESCE(max(pid), 0) FROM ("+migrate.ReadyLockPIDs+") p")
}
