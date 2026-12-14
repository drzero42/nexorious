package migrate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/migrate"
)

// A run that ends while the probe has the database down leaves the probe's
// state alone: the probe's recovery re-determines it.
func TestRunEnd_DroppedOverProbeUnavailable(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateMigrating)
	m.ProbeUnavailableForTest()

	m.TransitionToFailed(errors.New("boom"))

	snap := m.SnapshotForTest()
	if snap.State != migrate.AppStateDBUnavailable {
		t.Errorf("state = %v, want db_unavailable", snap.State)
	}
	if snap.PrevState != migrate.AppStateMigrating {
		t.Errorf("previous state = %v, want migrating", snap.PrevState)
	}
	if snap.LastError != "" {
		t.Errorf("error = %q, want none", snap.LastError)
	}
}

// A run does not start over a database the probe has found down.
func TestRunStart_RefusedOverUnavailable(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateMigrating)
	m.ProbeUnavailableForTest()
	before := m.SnapshotForTest()

	if err := m.RunMigrations(context.Background()); err == nil {
		t.Fatal("RunMigrations over db_unavailable: want an error, got nil")
	}
	if got := m.SnapshotForTest(); got != before {
		t.Errorf("snapshot after refused start = %+v, want %+v", got, before)
	}
}

// The probe's move to DBUnavailable does not overwrite the previous state
// when the database is already unavailable.
func TestProbeUnavailable_KeepsPreviousState(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateMigrationFailed)
	m.ProbeUnavailableForTest()
	m.ProbeUnavailableForTest()

	if got := m.SnapshotForTest().PrevState; got != migrate.AppStateMigrationFailed {
		t.Errorf("previous state = %v, want migration_failed", got)
	}
}

// The failure transition applies only to a run in progress.
func TestTransitionToFailed_OnlyWhileMigrating(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
	m.TransitionToFailed(errors.New("boom"))
	if got := m.State(); got != migrate.AppStateNeedsMigration {
		t.Errorf("state = %v, want needs_migration", got)
	}
	if got := m.LastError(); got != "" {
		t.Errorf("error = %q, want none", got)
	}
}
