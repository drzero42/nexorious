package migrate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/drzero42/nexorious/internal/logging"
)

// The ready lock is a session-level advisory lock next to the migration lock
// (runLockClassID). Every server holds it shared for as long as it is Ready, so
// any number of them can; `nexorious restore` takes it exclusively, which fails
// while any server is Ready and keeps every server from becoming Ready while
// the command runs.
const readyLockObjID = 2176

// ReadyLockPIDs is a query for the sessions on this database that hold the
// ready lock, shared or exclusive. A restore spares them when it ends the other
// connections: the lock has to outlive that.
var ReadyLockPIDs = fmt.Sprintf(`SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND granted
	AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
	AND classid = %d AND objid = %d AND objsubid = 2`, runLockClassID, readyLockObjID)

var (
	// ErrServerReady is returned by AcquireRestoreLock while a server on the
	// database is Ready.
	ErrServerReady = errors.New("a Nexorious server is running on this database")
	// errRestoreRunning keeps a server from becoming Ready.
	errRestoreRunning = errors.New("nexorious restore is running on this database")
)

// HoldReadyLock makes mg hold the ready lock while the state is Ready; call it
// once, before the state is determined. Without it (the migrate command, tests)
// mg takes no such lock.
//
// The database probe checks the lock and takes it again when its session ended.
// When a server that was Ready finds that `nexorious restore` took the lock
// meanwhile, onRestore is called: the server's background work must stop, and
// only a restart of the process does that.
func (mg *Migrator) HoldReadyLock(onRestore func()) {
	mg.readyMu.Lock()
	defer mg.readyMu.Unlock()
	mg.holdsReady = true
	mg.onRestore = onRestore
}

// ensureReadyLock makes sure the ready lock is held, taking it when it is not.
// It fails while `nexorious restore` runs.
func (mg *Migrator) ensureReadyLock(ctx context.Context) error {
	mg.readyMu.Lock()
	defer mg.readyMu.Unlock()
	if !mg.holdsReady {
		return nil
	}
	if mg.readyLock != nil {
		err := mg.readyLock.check(ctx)
		if err == nil {
			return nil
		}
		slog.WarnContext(ctx, "the session holding the ready lock ended; taking the lock again", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		mg.readyLock.close(ctx)
		mg.readyLock = nil
	}
	l, err := mg.openLockSession(ctx, "nexorious-ready")
	if err != nil {
		return fmt.Errorf("take the ready lock: %w", err)
	}
	taken, err := l.try(ctx, "SELECT pg_try_advisory_lock_shared($1, $2)", readyLockObjID)
	if err != nil {
		l.close(ctx)
		return fmt.Errorf("take the ready lock: %w", err)
	}
	if !taken {
		l.close(ctx)
		if mg.wasReady && mg.onRestore != nil {
			mg.onRestore()
		}
		return errRestoreRunning
	}
	mg.readyLock = l
	mg.wasReady = true
	return nil
}

// dropReadyLock releases the ready lock, if held.
func (mg *Migrator) dropReadyLock(ctx context.Context) {
	mg.readyMu.Lock()
	defer mg.readyMu.Unlock()
	if mg.readyLock != nil {
		mg.readyLock.unlockAll(ctx)
		mg.readyLock.close(ctx)
		mg.readyLock = nil
	}
}

// keepReadyLock is the probe's check while the state is Ready. A server that
// cannot get the lock back stops being Ready; the probe then retries as it does
// for a database that went down.
func (mg *Migrator) keepReadyLock(ctx context.Context) {
	err := mg.ensureReadyLock(ctx)
	if err == nil || ctx.Err() != nil {
		return
	}
	slog.WarnContext(ctx, "the ready lock is not held", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	mg.loseReady(err)
}

// RestoreLock is what `nexorious restore` holds while it runs: the migration
// lock and the ready lock, on one session.
type RestoreLock struct{ l *runLock }

// AcquireRestoreLock takes the locks `nexorious restore` runs under. It returns
// ErrServerReady while a server is Ready, and ErrRunInProgress while a
// migration run or another such restore works on the database.
func (mg *Migrator) AcquireRestoreLock(ctx context.Context) (*RestoreLock, error) {
	l, err := mg.openLockSession(ctx, "nexorious-restore")
	if err != nil {
		return nil, fmt.Errorf("lock the database for a restore: %w", err)
	}
	for _, step := range []struct {
		objID   int
		refused error
	}{{runLockObjID, ErrRunInProgress}, {readyLockObjID, ErrServerReady}} {
		taken, err := l.try(ctx, "SELECT pg_try_advisory_lock($1, $2)", step.objID)
		if err == nil && taken {
			continue
		}
		l.unlockAll(ctx)
		l.close(ctx)
		if err != nil {
			return nil, fmt.Errorf("lock the database for a restore: %w", err)
		}
		return nil, step.refused
	}
	return &RestoreLock{l: l}, nil
}

// Check reports whether the locks are still held: their session may have ended.
func (r *RestoreLock) Check(ctx context.Context) error {
	if err := r.l.check(ctx); err != nil {
		return fmt.Errorf("the restore lost its lock on the database: %w", err)
	}
	return nil
}

// Release frees the locks.
func (r *RestoreLock) Release(ctx context.Context) {
	r.l.unlockAll(ctx)
	r.l.close(ctx)
}
