package migrate_test

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	migrate "github.com/drzero42/nexorious/internal/migrate"
)

// lockHeld reports whether some session holds the migration lock. objsubid 2
// marks the two-key form of an advisory lock in pg_locks.
func lockHeld(t *testing.T, db *bun.DB) bool {
	t.Helper()
	return count(t, db, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = ? AND objid = ? AND objsubid = 2 AND granted`,
		migrate.RunLockClassID, migrate.RunLockObjID) > 0
}

// waitFor polls cond until it holds or 60 seconds have passed.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// startStalledRun starts a run on m whose synthetic migration sleeps for 30
// seconds, and returns once the sleep is in flight. The run's error arrives on
// the returned channel; cancel stops it.
func startStalledRun(t *testing.T, db *bun.DB, m *migrate.Migrator) (errCh <-chan error, cancel context.CancelFunc) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `CREATE TABLE sleep_gate (id int)`); err != nil {
		t.Fatalf("create sleep_gate: %v", err)
	}
	runCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ch := make(chan error, 1)
	go func() { ch <- m.RunMigrations(runCtx) }()
	waitFor(t, "the migration's statement is in flight", func() bool {
		return count(t, db, `SELECT count(*) FROM pg_stat_activity WHERE query LIKE '%pg_sleep(CASE%' AND state = 'active' AND pid <> pg_backend_pid()`) > 0
	})
	return ch, cancel
}

func receive(t *testing.T, ch <-chan error, within time.Duration) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(within):
		t.Fatalf("RunMigrations did not return within %v", within)
		return nil
	}
}

// A process killed while holding the lock leaves nothing behind: its session
// ends, and with it the lock, so the next run proceeds (#1641).
func TestRunMigrations_LockOfDroppedSessionIsFree(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	holderDB := makeBunDB(t, testDSN)
	conn, err := holderDB.Conn(ctx)
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	var taken bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(?, ?)`, migrate.RunLockClassID, migrate.RunLockObjID).Scan(&taken); err != nil || !taken {
		t.Fatalf("take the lock: taken=%v err=%v", taken, err)
	}

	// Drop the connection without an unlock, as a killed process does.
	if err := conn.Raw(func(any) error { return driver.ErrBadConn }); !errors.Is(err, driver.ErrBadConn) {
		t.Fatalf("drop the connection: %v", err)
	}
	waitFor(t, "the dropped session's lock is free", func() bool { return !lockHeld(t, db) })

	m := stateDetermined(t, db, testDSN, setWith(t, nil))
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
}

// A lock row an earlier release left does not stop a run: the run removes it
// and logs a warning (#1641).
func TestRunMigrations_RemovesEarlierReleasesLockRow(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	m := stateDetermined(t, db, testDSN, setWith(t, nil))
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO bun_migration_locks (table_name) VALUES ('bun_migrations')`); err != nil {
		t.Fatalf("insert lock row: %v", err)
	}

	logs := captureLogs(t)

	m = stateDetermined(t, db, testDSN, setWith(t, nil))
	// As when another instance migrated since this one computed its state: a
	// run starts with nothing left to apply.
	m.SetSnapshotForTest(migrate.TestSnapshot{State: migrate.AppStateNeedsMigration})
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("run with a lock row present: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM bun_migration_locks`); n != 0 {
		t.Errorf("%d lock rows left", n)
	}
	if !strings.Contains(logs.String(), "did not finish cleanly") {
		t.Errorf("no warning about the lock row; logs:\n%s", logs.String())
	}
}

// A run on a second Migrator while another holds the lock fails and says why.
func TestRunMigrations_SecondRunSaysOneIsInProgress(t *testing.T) {
	db := setupTestDB(t)
	set := setWith(t, map[string]string{synthA: stalledMigration})
	first := stateDetermined(t, db, testDSN, set)
	second := stateDetermined(t, db, testDSN, set)
	errCh, cancel := startStalledRun(t, db, first)

	err := second.RunMigrations(context.Background())
	if !errors.Is(err, migrate.ErrRunInProgress) {
		t.Errorf("err = %v, want ErrRunInProgress", err)
	}
	if err != nil && !strings.Contains(err.Error(), "another migration run is in progress") {
		t.Errorf("err = %q does not say that a run is in progress", err)
	}

	cancel()
	receive(t, errCh, 10*time.Second)
}

// A run that could not ask for the lock reports why, and never that a run is
// in progress: Bun's lock worded every failure as "already locked".
func TestAcquireRunLock_FailureToAskIsNotInProgress(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigratorWithMigrations(db, testDSN, setWith(t, nil))
	_, release, err := m.AcquireRunLockForTest(context.Background())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	defer release()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = m.AcquireRunLockForTest(ctx)
	if err == nil {
		t.Fatal("took the lock on a cancelled context")
	}
	if errors.Is(err, migrate.ErrRunInProgress) || strings.Contains(err.Error(), "in progress") {
		t.Errorf("err = %q says that a run is in progress", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want it to wrap context.Canceled", err)
	}
}

// Every connection a run opens sets the keepalive parameters and
// client_connection_check_interval, and keeps the parameters its DSN sets
// (#1641). The test container is reached over TCP, where they take effect.
func TestRunConnections_SetSessionParams(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	m := migrate.NewMigratorWithMigrations(db, testDSN+"&lock_timeout=4321", setWith(t, nil))

	want := map[string]string{"lock_timeout": "4321"}
	for k, v := range migrate.SessionParamsForTest {
		want[k] = v.(string)
	}
	// Both handles are database/sql's, so the query uses $1 placeholders.
	check := func(who string, q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}) {
		t.Helper()
		for name, v := range want {
			var got string
			if err := q.QueryRowContext(ctx, `SELECT setting FROM pg_settings WHERE name = $1`, name).Scan(&got); err != nil {
				t.Fatalf("%s: read %s: %v", who, name, err)
			}
			if got != v {
				t.Errorf("%s: %s = %s, want %s", who, name, got, v)
			}
		}
	}

	runDB, closeRunDB := m.OpenRunDBForTest(ctx)
	defer closeRunDB()
	check("run connection", runDB.DB)

	conn, release, err := m.AcquireRunLockForTest(ctx)
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	defer release()
	check("lock connection", conn)
}

// A run whose lock session is ended stops, as an interrupted run does, and
// reports that it lost the lock; the next run applies the file (#1641).
func TestRunMigrations_LostLockStopsRun(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	m := stateDetermined(t, db, testDSN, setWith(t, map[string]string{synthA: stalledMigration}))
	m.SetLockCheckIntervalForTest(100 * time.Millisecond)
	errCh, _ := startStalledRun(t, db, m)

	if n := count(t, db, `SELECT count(*) FROM (SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name LIKE 'nexorious-migrate-%-lock') t`); n != 1 {
		t.Fatalf("terminated %d lock sessions, want 1", n)
	}

	err := receive(t, errCh, 10*time.Second)
	if !errors.Is(err, migrate.ErrLostLock) {
		t.Errorf("err = %v, want ErrLostLock", err)
	}
	if errors.Is(err, migrate.ErrInterrupted) {
		t.Errorf("err = %v reports an interrupted run, not a lost lock", err)
	}
	if recorded(t, db, synthA) || tableExists(t, db, "public.cancelled_marker") {
		t.Error("the stopped migration was committed or recorded")
	}

	if _, err := db.ExecContext(ctx, `DROP TABLE sleep_gate`); err != nil {
		t.Fatalf("drop sleep_gate: %v", err)
	}
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("next run: %v", err)
	}
	if !recorded(t, db, synthA) {
		t.Error("the next run did not apply the file")
	}
}

// unlockWarning is what release logs when its unlock fails.
const unlockWarning = "migrate: unlock the migration lock"

// captureLogs sends the default logger's output to the returned buffer until
// the test ends.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &logs
}

// tryLockFromNewSession takes the migration lock on a fresh session, once and
// without waiting, and unlocks it again; it reports whether it got it.
func tryLockFromNewSession(t *testing.T) bool {
	t.Helper()
	ctx := context.Background()
	conn, err := makeBunDB(t, testDSN).Conn(ctx)
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }) }()
	var taken bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(?, ?)`, migrate.RunLockClassID, migrate.RunLockObjID).Scan(&taken); err != nil {
		t.Fatalf("try the lock: %v", err)
	}
	if taken {
		if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_unlock(?, ?)`, migrate.RunLockClassID, migrate.RunLockObjID); err != nil {
			t.Fatalf("unlock: %v", err)
		}
	}
	return taken
}

// A released lock is free the moment release returns: release unlocks it
// before closing the session, so a run starting right after takes it (#1886).
// Closing the session alone frees it only once the server notices.
func TestRunLock_ReleaseFreesLockAtOnce(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigratorWithMigrations(db, testDSN, setWith(t, nil))
	logs := captureLogs(t)

	_, release, err := m.AcquireRunLockForTest(context.Background())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	release()

	if lockHeld(t, db) {
		t.Error("the lock is still held after release returned")
	}
	if !tryLockFromNewSession(t) {
		t.Error("a new session could not take the lock right after release")
	}
	if strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("release warned; logs:\n%s", logs.String())
	}
}

// A release whose unlock fails, because the lock's session already ended,
// logs it and still closes the connection; the lock is free (#1886).
func TestRunLock_ReleaseAfterSessionEndedStillFreesLock(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigratorWithMigrations(db, testDSN, setWith(t, nil))
	logs := captureLogs(t)

	conn, release, err := m.AcquireRunLockForTest(context.Background())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	var pid int
	if err := conn.QueryRowContext(context.Background(), `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatalf("read the lock session's pid: %v", err)
	}
	if _, err := db.ExecContext(context.Background(), `SELECT pg_terminate_backend(?)`, pid); err != nil {
		t.Fatalf("end the lock's session: %v", err)
	}
	waitFor(t, "the ended session's lock is free", func() bool { return !lockHeld(t, db) })

	done := make(chan struct{})
	go func() { release(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("release did not return")
	}

	if !strings.Contains(logs.String(), unlockWarning) {
		t.Errorf("no warning about the failed unlock; logs:\n%s", logs.String())
	}
	if !tryLockFromNewSession(t) {
		t.Error("a new session could not take the lock")
	}
}

// An acquire that another session refused never tries to unlock a lock it
// does not hold: PostgreSQL would answer false and warn (#1886).
func TestRunLock_RefusedAcquireDoesNotUnlock(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigratorWithMigrations(db, testDSN, setWith(t, nil))

	_, release, err := m.AcquireRunLockForTest(context.Background())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	defer release()

	logs := captureLogs(t)
	if _, _, err := m.AcquireRunLockForTest(context.Background()); !errors.Is(err, migrate.ErrRunInProgress) {
		t.Fatalf("err = %v, want ErrRunInProgress", err)
	}
	if strings.Contains(logs.String(), unlockWarning) {
		t.Errorf("the refused acquire tried to unlock; logs:\n%s", logs.String())
	}
	if !lockHeld(t, db) {
		t.Error("the refused acquire freed the holder's lock")
	}
}
