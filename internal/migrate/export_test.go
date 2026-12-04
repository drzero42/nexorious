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

// OpenRunDBForTest opens the handle a run executes its statements on.
func (mg *Migrator) OpenRunDBForTest(ctx context.Context) (*bun.DB, func()) {
	db, closeDB, _ := mg.openRunDB(ctx)
	return db, closeDB
}
