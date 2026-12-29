package migrate_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uptrace/bun"

	nexdb "github.com/drzero42/nexorious/internal/db"
	migrate "github.com/drzero42/nexorious/internal/migrate"
)

// fakeVersion makes m read the server version from v instead of the server.
func fakeVersion(m *migrate.Migrator, v *atomic.Int64) {
	m.SetServerVersionReaderForTest(func(context.Context, bun.IDB) (nexdb.ServerVersion, error) {
		return nexdb.ServerVersion(v.Load()), nil
	})
}

// On a server older than PostgreSQL 15 nothing is created or migrated, not even
// bun's own tables, and the refusal names the server's version (#1625).
func TestDetermineState_OldServerTouchesNothing(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigrator(db, "")
	var v atomic.Int64
	v.Store(140025)
	fakeVersion(m, &v)

	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	if m.State() != migrate.AppStateDBVersionUnsupported {
		t.Fatalf("state = %v, want db_version_unsupported", m.State())
	}
	if got := m.ServerVersion().String(); got != "14.25" {
		t.Errorf("ServerVersion = %s, want 14.25", got)
	}
	if msg := m.UnsupportedVersionError().Error(); !strings.Contains(msg, "PostgreSQL 14.25") {
		t.Errorf("refusal = %q, want it to name PostgreSQL 14.25", msg)
	}

	// migrate status, the lazy PendingCount and a migration run must not
	// create anything either.
	if _, _, err := m.Status(context.Background()); err != nil {
		t.Errorf("Status: %v", err)
	}
	if _, err := m.PendingCount(); err == nil {
		t.Error("PendingCount: want an error in db_version_unsupported")
	}
	if err := m.RunMigrations(context.Background()); err == nil {
		t.Error("RunMigrations: want a refusal in db_version_unsupported")
	}
	if tableExists(t, db, "public.bun_migrations") {
		t.Error("bun_migrations was created on a server older than PostgreSQL 15")
	}
}

// A run checks the version of the server its own handle reaches: the server
// may have been swapped since the state was computed.
func TestRunMigrations_RefusesOnOldServer(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigrator(db, "")
	var v atomic.Int64
	v.Store(150000)
	fakeVersion(m, &v)
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	if m.State() != migrate.AppStateNeedsMigration {
		t.Fatalf("state = %v, want needs_migration", m.State())
	}

	v.Store(140025)
	err := m.RunMigrations(context.Background())
	if err == nil || !strings.Contains(err.Error(), "PostgreSQL 14.25") {
		t.Fatalf("RunMigrations: err = %v, want a refusal naming PostgreSQL 14.25", err)
	}
	if m.State() != migrate.AppStateDBVersionUnsupported {
		t.Errorf("state = %v, want db_version_unsupported", m.State())
	}
	if tableExists(t, db, "public.users") {
		t.Error("migrations ran on a server older than PostgreSQL 15")
	}
}

// After the server is upgraded the probe leaves the state without a restart,
// although it never saw the database unavailable.
func TestStartDBProbe_LeavesUnsupportedAfterUpgrade(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigrator(db, "")
	var v atomic.Int64
	v.Store(140025)
	fakeVersion(m, &v)
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	m.SetProbeIntervalForTest(20 * time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.StartDBProbe(ctx, db, func(context.Context) error { return m.DetermineState() })

	time.Sleep(100 * time.Millisecond)
	if m.State() != migrate.AppStateDBVersionUnsupported {
		t.Fatalf("state before the upgrade = %v, want db_version_unsupported", m.State())
	}

	v.Store(150020)
	deadline := time.Now().Add(2 * time.Second)
	for m.State() == migrate.AppStateDBVersionUnsupported && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.State() != migrate.AppStateNeedsMigration {
		t.Errorf("state after the upgrade = %v, want needs_migration", m.State())
	}
}

// A version that cannot be read is an unavailable database with the reason.
func TestDetermineState_UnreadableVersionIsUnavailable(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigrator(db, "")
	m.SetServerVersionReaderForTest(func(context.Context, bun.IDB) (nexdb.ServerVersion, error) {
		return 0, errors.New("boom")
	})

	if err := m.DetermineState(); err == nil {
		t.Fatal("DetermineState: want an error")
	}
	if m.State() != migrate.AppStateDBUnavailable {
		t.Errorf("state = %v, want db_unavailable", m.State())
	}
	if !strings.Contains(m.UnavailableReason(), "boom") {
		t.Errorf("UnavailableReason = %q, want the read error", m.UnavailableReason())
	}
	if tableExists(t, db, "public.bun_migrations") {
		t.Error("bun_migrations was created although the version could not be read")
	}
}

// When the probe sees the connection drop while the server is too old (an
// in-place upgrade restarts it), it recovers through onRecovery, as on first
// start, so the setup check runs.
func TestStartDBProbe_RecoversFromUnsupportedThroughOnRecovery(t *testing.T) {
	db := setupTestDB(t)
	m := migrate.NewMigrator(db, "")
	var v atomic.Int64
	v.Store(150020)
	fakeVersion(m, &v)
	m.SetSnapshotForTest(migrate.TestSnapshot{State: migrate.AppStateDBUnavailable, PrevState: migrate.AppStateDBVersionUnsupported})
	m.SetProbeIntervalForTest(20 * time.Millisecond)

	var recovered atomic.Bool
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.StartDBProbe(ctx, db, func(context.Context) error {
		recovered.Store(true)
		return m.DetermineState()
	})

	deadline := time.Now().Add(2 * time.Second)
	for m.State() == migrate.AppStateDBUnavailable && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !recovered.Load() {
		t.Error("recovery did not go through onRecovery")
	}
	if m.State() != migrate.AppStateNeedsMigration {
		t.Errorf("state after recovery = %v, want needs_migration", m.State())
	}
}

// syncBuffer is a bytes.Buffer safe for the probe goroutine to write while the
// test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// A server that comes back older than it was while running (swapped or
// downgraded) is refused in the log, naming its version, as at startup.
func TestStartDBProbe_LogsRefusalWhenServerComesBackTooOld(t *testing.T) {
	db := setupTestDB(t)
	var logs syncBuffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	m := migrate.NewMigrator(db, "")
	var v atomic.Int64
	v.Store(140025)
	fakeVersion(m, &v)
	m.SetSnapshotForTest(migrate.TestSnapshot{State: migrate.AppStateDBUnavailable, PrevState: migrate.AppStateNeedsMigration})
	m.SetProbeIntervalForTest(20 * time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m.StartDBProbe(ctx, db, func(context.Context) error { return m.DetermineState() })

	// Wait for the refusal, not the state: the probe stores the state before
	// it logs, so the state can change while the log is still empty (#2063).
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(logs.String(), "PostgreSQL 14.25") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.State() != migrate.AppStateDBVersionUnsupported {
		t.Fatalf("state after recovery = %v, want db_version_unsupported", m.State())
	}
	if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "PostgreSQL 14.25") {
		t.Errorf("log = %q, want an error naming PostgreSQL 14.25", out)
	}
}
