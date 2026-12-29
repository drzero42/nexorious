package migrate

import (
	"context"
	"database/sql"
	"time"

	"github.com/uptrace/bun"
)

// The migration lock's key pair, for tests that hold or look for it.
const (
	RunLockClassID = runLockClassID
	RunLockObjID   = runLockObjID
)

// SessionParamsForTest is what every connection a run opens sets.
var SessionParamsForTest = sessionParams

// SetLockCheckIntervalForTest sets how often a run checks the lock's session.
func (mg *Migrator) SetLockCheckIntervalForTest(d time.Duration) {
	mg.lockCheckInterval = d
}

// AcquireRunLockForTest takes the migration lock as a run does, and returns
// the lock's connection and the function that releases it.
func (mg *Migrator) AcquireRunLockForTest(ctx context.Context) (*sql.Conn, func(), error) {
	l, err := mg.acquireRunLock(ctx, "nexorious-migrate-test")
	if err != nil {
		return nil, nil, err
	}
	return l.conn, func() { l.release(context.Background()) }, nil
}

// DropReadyLockForTest frees the ready lock, as the end of a server's process
// does.
func (mg *Migrator) DropReadyLockForTest() { mg.dropReadyLock(context.Background()) }

// OpenRunDBForTest opens the handle a run executes its statements on.
func (mg *Migrator) OpenRunDBForTest(ctx context.Context) (*bun.DB, func()) {
	db, closeDB, _ := mg.openRunDB(ctx)
	return db, closeDB
}

// TestSnapshot is the part of the app state a test sets or checks.
type TestSnapshot struct {
	State     AppState
	PrevState AppState
	LastError string
}

// SetSnapshotForTest sets the state, the previous state and the error at
// once, keeping the rest of the snapshot.
func (mg *Migrator) SetSnapshotForTest(s TestSnapshot) {
	mg.apply(func(cur appSnapshot) (appSnapshot, bool) {
		cur.state, cur.prevState, cur.lastError = s.State, s.PrevState, s.LastError
		return cur, true
	})
}

// SnapshotForTest reads the state, the previous state and the error from one
// snapshot.
func (mg *Migrator) SnapshotForTest() TestSnapshot {
	snap := mg.snapshot()
	return TestSnapshot{State: snap.state, PrevState: snap.prevState, LastError: snap.lastError}
}

// ProbeUnavailableForTest applies the probe's move to DBUnavailable, as after
// a failed ping.
func (mg *Migrator) ProbeUnavailableForTest() {
	mg.apply(probeUnavailable(time.Now()))
}

// SetProbeIntervalForTest sets how often StartDBProbe pings the database.
func (mg *Migrator) SetProbeIntervalForTest(d time.Duration) {
	mg.probeInterval = d
}

// Migrator returns the Migrator h serves.
func (h *Handler) Migrator() *Migrator { return h.migrator }
