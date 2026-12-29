package migrate_test

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/uptrace/bun"
	bunmigrate "github.com/uptrace/bun/migrate"

	"github.com/drzero42/nexorious/internal/db/migrations"
	migrate "github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/restoremarker"
)

// Synthetic migrations sort after every real one.
const (
	synthA = "20991231000001"
	synthB = "20991231000002"
	synthC = "20991231000003"
)

// setWith returns every real migration plus the synthetic up files in extra
// (name → SQL), each with an empty down file.
func setWith(t *testing.T, extra map[string]string) *bunmigrate.Migrations {
	t.Helper()
	set := bunmigrate.NewMigrations()
	if err := set.Discover(migrations.FS); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(extra) == 0 {
		return set
	}
	fsys := fstest.MapFS{}
	for name, sql := range extra {
		fsys[name+"_synthetic.tx.up.sql"] = &fstest.MapFile{Data: []byte(sql)}
		fsys[name+"_synthetic.tx.down.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}
	}
	if err := set.Discover(fsys); err != nil {
		t.Fatalf("discover synthetic: %v", err)
	}
	return set
}

// stateDetermined returns a Migrator for set on db with its state computed.
func stateDetermined(t *testing.T, db *bun.DB, runDSN string, set *bunmigrate.Migrations) *migrate.Migrator {
	t.Helper()
	m := migrate.NewMigratorWithMigrations(db, runDSN, set)
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	return m
}

func recorded(t *testing.T, db *bun.DB, name string) bool {
	t.Helper()
	return count(t, db, `SELECT count(*) FROM bun_migrations WHERE name = ?`, name) > 0
}

func assertPending(t *testing.T, m *migrate.Migrator, want int) {
	t.Helper()
	pending, _, err := m.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if pending != want {
		t.Errorf("pending = %d, want %d", pending, want)
	}
}

// A migration that fails leaves neither its changes nor its record, and no
// later migration runs; once the cause is fixed, the next run applies it and
// carries on (#1634).
func TestRunMigrations_FailedMigrationIsRetried(t *testing.T) {
	db := setupTestDB(t)
	set := setWith(t, map[string]string{
		synthA: "CREATE TABLE retry_marker (id int);\nINSERT INTO retry_gate VALUES (1);",
		synthB: "CREATE TABLE retry_after (id int);",
	})
	m := stateDetermined(t, db, "", set)

	err := m.RunMigrations(context.Background())
	if err == nil {
		t.Fatal("first run: want the failure on retry_gate")
	}
	if errors.Is(err, migrate.ErrInterrupted) {
		t.Errorf("a failed migration was reported as interrupted: %v", err)
	}
	if m.State() != migrate.AppStateMigrationFailed {
		t.Errorf("state = %v, want migration_failed", m.State())
	}
	if recorded(t, db, synthA) {
		t.Error("the failed migration is recorded as applied")
	}
	if tableExists(t, db, "public.retry_marker") {
		t.Error("the failed migration's changes were kept")
	}
	if recorded(t, db, synthB) || tableExists(t, db, "public.retry_after") {
		t.Error("a migration after the failed one ran")
	}
	if !tableExists(t, db, "public.users") {
		t.Error("the migrations before the failed one were not applied")
	}
	assertPending(t, m, 2)
	// The server ends the lock's session a moment after the run closes it.
	waitFor(t, "the failed run's lock is free", func() bool { return !lockHeld(t, db) })

	if _, err := db.ExecContext(context.Background(), `CREATE TABLE retry_gate (id int)`); err != nil {
		t.Fatalf("fix the cause: %v", err)
	}
	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	if m.State() != migrate.AppStateReady {
		t.Errorf("state = %v, want ready", m.State())
	}
	for _, name := range []string{synthA, synthB} {
		if !recorded(t, db, name) {
			t.Errorf("%s not recorded after the second run", name)
		}
	}
	if !tableExists(t, db, "public.retry_marker") || !tableExists(t, db, "public.retry_after") {
		t.Error("the second run did not apply both migrations")
	}
	assertPending(t, m, 0)
}

// The migration and its record share one transaction: when the record cannot
// be written, the migration's changes roll back with it.
func TestRunMigrations_FailedRecordRollsBackMigration(t *testing.T) {
	db := setupTestDB(t)
	set := setWith(t, map[string]string{synthA: "CREATE TABLE record_marker (id int);"})
	m := stateDetermined(t, db, "", set)

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
CREATE FUNCTION refuse_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.name = '`+synthA+`' THEN RAISE EXCEPTION 'recording refused'; END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER refuse_record BEFORE INSERT ON bun_migrations
  FOR EACH ROW EXECUTE FUNCTION refuse_record();`); err != nil {
		t.Fatalf("install trigger: %v", err)
	}

	if err := m.RunMigrations(ctx); err == nil {
		t.Fatal("RunMigrations: want the recording failure")
	}
	if tableExists(t, db, "public.record_marker") {
		t.Error("the migration's changes were kept although its record failed")
	}
	if recorded(t, db, synthA) {
		t.Error("the migration is recorded")
	}

	if _, err := db.ExecContext(ctx, `DROP TRIGGER refuse_record ON bun_migrations`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !tableExists(t, db, "public.record_marker") || !recorded(t, db, synthA) {
		t.Error("the second run did not apply and record the migration")
	}
}

// Two runs that overlap without the lock cannot both apply a file: the record
// is a plain insert, not an upsert, so the unique index refuses the second
// record and that run rolls back. Here the file writes the row itself, as the
// run that finished first would have.
func TestRunMigrations_SecondRecordOfAMigrationFails(t *testing.T) {
	db := setupTestDB(t)
	set := setWith(t, map[string]string{
		synthA: "CREATE TABLE twice_marker (id int);\nINSERT INTO bun_migrations (name, group_id) VALUES ('" + synthA + "', 99);",
	})
	m := stateDetermined(t, db, "", set)

	if err := m.RunMigrations(context.Background()); err == nil {
		t.Fatal("RunMigrations: want the second record of the migration to fail")
	}
	if tableExists(t, db, "public.twice_marker") || recorded(t, db, synthA) {
		t.Error("the run that recorded second kept its changes")
	}
}

// stalledMigration is a file that waits 30 seconds while the table sleep_gate
// exists, after a change the test can look for.
const stalledMigration = `CREATE TABLE cancelled_marker (id int);
SELECT pg_sleep(CASE WHEN to_regclass('public.sleep_gate') IS NULL THEN 0 ELSE 30 END);`

// A cancelled run stops the statement in flight itself, without waiting for
// it: the file stays pending, the lock is released, and the next run applies
// the file (#1634).
func TestRunMigrations_CancelStopsStatementInFlight(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()
	set := setWith(t, map[string]string{synthA: stalledMigration})
	m := stateDetermined(t, db, testDSN, set)
	if _, err := db.ExecContext(ctx, `CREATE TABLE sleep_gate (id int)`); err != nil {
		t.Fatalf("create sleep_gate: %v", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- m.RunMigrations(runCtx) }()

	// Wait until the file's sleep is in flight.
	deadline := time.Now().Add(60 * time.Second)
	for count(t, db, `SELECT count(*) FROM pg_stat_activity WHERE query LIKE '%pg_sleep(CASE%' AND state = 'active' AND pid <> pg_backend_pid()`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the migration's statement never started")
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancelled := time.Now()
	cancel()

	var err error
	select {
	case err = <-errCh:
	case <-time.After(10 * time.Second):
		t.Fatal("RunMigrations did not return within 10s of the cancellation")
	}
	if took := time.Since(cancelled); took > 5*time.Second {
		t.Errorf("RunMigrations took %v to return after the cancellation", took)
	}
	if !errors.Is(err, migrate.ErrInterrupted) {
		t.Errorf("err = %v, want ErrInterrupted", err)
	}
	if recorded(t, db, synthA) || tableExists(t, db, "public.cancelled_marker") {
		t.Error("the interrupted migration was committed or recorded")
	}
	// The server ends the run's sessions a moment after the run closes them,
	// and only then frees the lock, so both are waited for.
	waitFor(t, "the interrupted run's lock is free", func() bool { return !lockHeld(t, db) })
	waitFor(t, "the interrupted run's connections are closed", func() bool {
		return count(t, db, `SELECT count(*) FROM pg_stat_activity WHERE application_name LIKE 'nexorious-migrate-%'`) == 0
	})

	if _, err := db.ExecContext(ctx, `DROP TABLE sleep_gate`); err != nil {
		t.Fatalf("drop sleep_gate: %v", err)
	}
	if err := m.RunMigrations(ctx); err != nil {
		t.Fatalf("next run: %v", err)
	}
	if !recorded(t, db, synthA) || !tableExists(t, db, "public.cancelled_marker") {
		t.Error("the next run did not apply the file")
	}
}

// A migration may run longer than the read timeout of the application's
// database connections (pgdriver's default, 10 seconds): the run's connections
// have none (#1634). Here every connection is given a one-second read timeout,
// which the run has to turn off for its two-second migration.
func TestRunMigrations_LongMigrationIsApplied(t *testing.T) {
	u, err := url.Parse(setupTestContainer(t))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("read_timeout", "1s")
	u.RawQuery = q.Encode()
	dsn := u.String()
	db := makeBunDB(t, dsn)
	set := setWith(t, map[string]string{synthA: "CREATE TABLE long_marker (id int);\nSELECT pg_sleep(2);"})
	m := stateDetermined(t, db, dsn, set)

	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if !recorded(t, db, synthA) || !tableExists(t, db, "public.long_marker") {
		t.Error("the long migration was not applied and recorded")
	}
}

func dropNameIndex(t *testing.T, db *bun.DB) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), `DROP INDEX bun_migrations_name_unique`); err != nil {
		t.Fatalf("drop index: %v", err)
	}
}

// bun_migrations replaced under a running server by a copy without the
// unique index (a backup made by an earlier release, restored or loaded by
// hand) does not break the next run: every run makes sure of the index first.
func TestRunMigrations_RecreatesMissingIndex(t *testing.T) {
	db := setupTestDB(t)
	set := setWith(t, map[string]string{
		synthA: "CREATE TABLE idx_a (id int);",
		synthB: "CREATE TABLE idx_b (id int);",
		synthC: "CREATE TABLE idx_c (id int);",
	})
	m := stateDetermined(t, db, "", set)
	if m.State() != migrate.AppStateNeedsMigration {
		t.Fatalf("state = %v, want needs_migration", m.State())
	}
	dropNameIndex(t, db)

	if err := m.RunMigrations(context.Background()); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	for _, name := range []string{synthA, synthB, synthC} {
		if !recorded(t, db, name) {
			t.Errorf("%s not applied in the one run", name)
		}
	}
}

// A database migrated by an earlier release (no unique index; the same
// names, since Bun stores only the timestamp) shows nothing pending.
func TestDetermineState_EarlierReleaseIsReady(t *testing.T) {
	db := migratedDB(t)
	dropNameIndex(t, db)

	m := migrate.NewMigrator(db, "")
	if err := m.DetermineState(); err != nil {
		t.Fatalf("DetermineState: %v", err)
	}
	if m.State() != migrate.AppStateReady {
		t.Errorf("state = %v, want ready", m.State())
	}
	assertPending(t, m, 0)
}

// A run never creates anything in a database marked as restoring, the unique
// index on bun_migrations included.
func TestRunMigrations_RestoringMarkerCreatesNoIndex(t *testing.T) {
	db := setupTestDB(t)
	m := stateDetermined(t, db, "", setWith(t, nil))
	dropNameIndex(t, db)
	setMarker(t, db, restoremarker.PhaseRestoring)

	if err := m.RunMigrations(context.Background()); err == nil {
		t.Fatal("RunMigrations: want a refusal")
	}
	if tableExists(t, db, "public.bun_migrations_name_unique") {
		t.Error("the run created the index in a database marked restoring")
	}
}
