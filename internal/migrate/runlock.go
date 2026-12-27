package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/logging"
)

// The migration lock is the session-level advisory lock on this two-key pair
// (#1641). The two-key form is a key space of its own, apart from the
// single-key locks internal/dbrole and internal/joblifecycle take. pg_locks
// shows it with classid and objid set to the two keys and objsubid 2, which
// marks the two-key form.
const (
	runLockClassID = 1357
	runLockObjID   = 1641
)

// legacyLocksTable is where releases before #1641 kept the migration lock:
// Bun's lock row. A run removes a row it finds there.
const legacyLocksTable = "bun_migration_locks"

// lockQueryTimeout bounds every query on the lock's connection, connecting
// included: a query on a connection that died silently would otherwise block.
const lockQueryTimeout = 5 * time.Second

// defaultLockCheckInterval is how often a run checks that the lock's session
// is still there.
const defaultLockCheckInterval = 10 * time.Second

// ErrRunInProgress is returned by RunMigrations when another run holds the
// migration lock.
var ErrRunInProgress = errors.New("another migration run is in progress")

// ErrLostLock is returned by RunMigrations when the session holding the
// migration lock ended during the run, so another run may have taken it. The
// run stops as an interrupted run does: the next run carries on where it
// stopped.
var ErrLostLock = errors.New("the migration run lost the migration lock and stopped; the next run carries on where it stopped")

// sessionParams makes PostgreSQL end a session whose client disappeared
// without closing it (a lost node, a cut network) within about a minute, with
// its locks, instead of after the operating system's TCP keepalive (about two
// hours on Linux). client_connection_check_interval covers a session in the
// middle of a statement, which none of the others do. Any role may set them
// for its own session; over a Unix socket the keepalive settings do nothing.
var sessionParams = map[string]any{
	"tcp_keepalives_idle":              "10",
	"tcp_keepalives_interval":          "5",
	"tcp_keepalives_count":             "3",
	"tcp_user_timeout":                 "30000",
	"client_connection_check_interval": "5000",
}

// runConnector builds the connector for every connection a run opens, its
// statements' and its lock's: on dsn, named appName, setting the DSN's own
// parameters plus sessionParams (pgdriver's WithConnParams replaces the map the
// DSN filled, so the two are merged here). opts apply after those.
func runConnector(dsn, appName string, opts ...pgdriver.Option) *pgdriver.Connector {
	params := maps.Clone(pgdriver.NewConnector(pgdriver.WithDSN(dsn)).Config().ConnParams)
	if params == nil {
		params = make(map[string]any, len(sessionParams))
	}
	maps.Copy(params, sessionParams)
	return pgdriver.NewConnector(append([]pgdriver.Option{
		pgdriver.WithDSN(dsn),
		pgdriver.WithConnParams(params),
		pgdriver.WithApplicationName(appName),
	}, opts...)...)
}

// OpenLongRunning opens a handle on dsn for statements that may take longer
// than the application's queries are allowed to: no client read or write
// timeout, so the caller bounds them with a deadline on its context. Like a
// run's connections, a session whose client vanished ends within about a
// minute. The caller closes it.
func OpenLongRunning(dsn, appName string) *bun.DB {
	return bun.NewDB(sql.OpenDB(runConnector(dsn, appName,
		pgdriver.WithReadTimeout(0), pgdriver.WithWriteTimeout(0))), pgdialect.New())
}

// runLock is a held migration lock: the session-level advisory lock on a
// connection held for the whole run. PostgreSQL releases it when the session
// ends, so it cannot outlive the process that took it.
type runLock struct {
	conn  *sql.Conn // nil until the connection is open
	owned *sql.DB   // the handle conn came from when it was opened for the lock; nil on the application's
	held  bool      // pg_try_advisory_lock granted the lock on conn
}

// acquireRunLock takes the migration lock on a connection of its own. With a
// run DSN the connection is opened for the lock (application_name
// appName+"-lock", which the run's statement canceller does not match) and
// sets sessionParams; without one (tests only) it is taken from the
// application's handle.
//
// It returns ErrRunInProgress when another session holds the lock, and the
// error otherwise when it could not ask.
func (mg *Migrator) acquireRunLock(ctx context.Context, appName string) (*runLock, error) {
	l, err := mg.openLockSession(ctx, appName+"-lock")
	if err != nil {
		return nil, fmt.Errorf("ask for the migration lock: %w", err)
	}
	taken, err := l.try(ctx, "SELECT pg_try_advisory_lock($1, $2)", runLockObjID)
	if err != nil {
		l.release(ctx)
		return nil, fmt.Errorf("ask for the migration lock: %w", err)
	}
	if !taken {
		l.release(ctx)
		return nil, ErrRunInProgress
	}
	l.held = true
	return l, nil
}

// openLockSession opens the connection a lock is held on, with no lock taken
// yet; appName is its application_name.
func (mg *Migrator) openLockSession(ctx context.Context, appName string) (*runLock, error) {
	ctx, cancel := context.WithTimeout(ctx, lockQueryTimeout)
	defer cancel()
	l := &runLock{}
	src := mg.db.DB
	if mg.runDSN != "" {
		l.owned = sql.OpenDB(runConnector(mg.runDSN, appName, pgdriver.WithTimeout(lockQueryTimeout)))
		src = l.owned
	}
	conn, err := src.Conn(ctx)
	if err != nil {
		l.close(ctx)
		return nil, err
	}
	l.conn = conn
	return l, nil
}

// try runs query, which asks for the advisory lock on the pair of
// runLockClassID and objID without waiting, and reports whether it was granted.
func (l *runLock) try(ctx context.Context, query string, objID int) (taken bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, lockQueryTimeout)
	defer cancel()
	err = l.conn.QueryRowContext(ctx, query, runLockClassID, objID).Scan(&taken)
	return taken, err
}

// check reports whether the lock's session, and with it the lock, is still
// there.
func (l *runLock) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, lockQueryTimeout)
	defer cancel()
	_, err := l.conn.ExecContext(ctx, "SELECT 1")
	return err
}

// end frees every lock the session holds and ends it. release does the same for
// a session that holds only the migration lock, and reports one it lost.
func (l *runLock) end(ctx context.Context) {
	l.unlockAll(ctx)
	l.close(ctx)
}

func (l *runLock) unlockAll(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lockQueryTimeout)
	defer cancel()
	if _, err := l.conn.ExecContext(ctx, "SELECT pg_advisory_unlock_all()"); err != nil {
		slog.WarnContext(ctx, "migrate: unlock; closing the session frees the locks", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}

// release unlocks a held lock and ends the lock's session. The unlock frees
// the lock at once (#1886): closing the connection only closes the socket, and
// PostgreSQL frees the lock when the session's server process notices, which
// a run starting in between would see as a run in progress. An unlock that
// fails is logged; ending the session still frees the lock.
//
// The connection is closed, never handed back to a pool: an unlock that
// failed would hand back a connection still holding the lock.
func (l *runLock) release(ctx context.Context) {
	if l.held {
		l.unlock(ctx)
		l.held = false
	}
	l.close(ctx)
}

// close ends the lock's session.
func (l *runLock) close(ctx context.Context) {
	// An error from Raw's function makes database/sql close the connection
	// instead of returning it to the pool; ErrBadConn is the one it expects.
	if l.conn != nil {
		if err := l.conn.Raw(func(any) error { return driver.ErrBadConn }); err != nil && !errors.Is(err, driver.ErrBadConn) {
			slog.WarnContext(ctx, "migrate: close the lock's connection", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}
	if l.owned != nil {
		if err := l.owned.Close(); err != nil {
			slog.WarnContext(ctx, "migrate: close the lock's handle", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}
}

// unlock runs pg_advisory_unlock on the lock's connection, with a deadline of
// its own: the caller's context may already be cancelled.
func (l *runLock) unlock(ctx context.Context) {
	unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lockQueryTimeout)
	defer cancel()
	var unlocked bool
	err := l.conn.QueryRowContext(unlockCtx, "SELECT pg_advisory_unlock($1, $2)", runLockClassID, runLockObjID).Scan(&unlocked)
	if err == nil && !unlocked {
		err = errors.New("the session did not hold the lock")
	}
	if err != nil {
		slog.WarnContext(ctx, "migrate: unlock the migration lock; closing its session frees it", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
}

// watch checks at intervals that the lock's session is still there, and calls
// lost when a check fails: the session may have been ended (a firewall's idle
// timeout, idle_session_timeout, an administrator) while the run carried on,
// and another run may then have taken the lock. Each check has a deadline.
//
// stop ends the watcher and waits for it, so no check runs on the connection
// after it returns. Calling it again does nothing.
func (l *runLock) watch(ctx context.Context, interval time.Duration, lost func(error)) (stop func()) {
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			case <-time.After(interval):
			}
			if err := l.check(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}
				lost(err)
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stopCh) })
		<-done
	}
}

// removeLegacyLock deletes Bun's lock row, which a run of a release before
// #1641 that did not end cleanly leaves behind, so the row cannot block such a
// release after a downgrade. The caller holds the migration lock, and Init
// has created the table.
func removeLegacyLock(ctx context.Context, db *bun.DB) error {
	res, err := db.ExecContext(ctx, "DELETE FROM "+legacyLocksTable)
	if err != nil {
		return fmt.Errorf("delete from %s: %w", legacyLocksTable, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete from %s: rows affected: %w", legacyLocksTable, err)
	}
	if n > 0 {
		slog.WarnContext(ctx, "migrate: removed the migration lock row an earlier release left; a migration run by an earlier release did not finish cleanly",
			logging.Cat(logging.CategoryDB))
	}
	return nil
}
