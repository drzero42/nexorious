package migrate

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/logging"
)

// cancelInterval is how often cancelOnDone repeats its cancel request while
// the run has not returned: a statement that started just as the context was
// cancelled may not have reached the server when the first request did.
const cancelInterval = time.Second

// cancelTimeout bounds one cancel request on the application's pool.
const cancelTimeout = 3 * time.Second

// openRunDB opens the handle a run executes its statements on, and returns it
// with the function that closes it and the application_name its connections
// carry. It has no client read timeout: a migration may run longer than the
// application's queries are allowed to, and with the timeout it would be
// reported as failed (and rolled back) although the server completes it.
// The timeout is set to zero in code; read_timeout=0 in the DSN turns into a
// deadline in the past in pgdriver.
//
// Its connections are opened for the run and closed after it, so none of them
// outlives a restore (#1284). They set sessionParams, so a session whose
// client vanished in the middle of a migration ends, with its table locks,
// within about a minute (#1641). With no run DSN (tests only) the run uses the
// application's handle, and the application_name is empty.
func (mg *Migrator) openRunDB(ctx context.Context) (db *bun.DB, closeDB func(), appName string) {
	if mg.runDSN == "" {
		return mg.db, func() {}, ""
	}
	appName = "nexorious-migrate-" + rand.Text()
	sqldb := sql.OpenDB(pgdriver.NewConnector(
		pgdriver.WithDSN(mg.runDSN),
		pgdriver.WithConnParams(runConnParams(mg.runDSN)),
		pgdriver.WithReadTimeout(0),
		pgdriver.WithApplicationName(appName),
	))
	db = bun.NewDB(sqldb, pgdialect.New())
	return db, func() {
		if err := db.Close(); err != nil {
			slog.WarnContext(ctx, "migrate: close run connections", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}, appName
}

// cancelOnDone stops the run's statement in flight when ctx is cancelled,
// which pgdriver does not do on its own: it cancels, from the application's
// pool, every backend whose application_name is appName, and repeats that
// until stop is called. pg_cancel_backend works for a role that is not a
// superuser on its own backends. The cancelled statement fails and its
// transaction rolls back, so nothing half done is committed.
//
// stop must be called before the run's last statement (the lock release) and
// at the latest when the run returns; it waits for the watcher to end, so it
// cannot cancel a later statement. Calling it again does nothing.
func (mg *Migrator) cancelOnDone(ctx context.Context, appName string) (stop func()) {
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() { //nolint:gosec // G118: the cancel requests must run after ctx is cancelled, so they cannot use it
		defer close(done)
		select {
		case <-stopCh:
			return
		case <-ctx.Done():
		}
		for {
			cancelCtx, cancel := context.WithTimeout(context.Background(), cancelTimeout)
			_, err := mg.db.ExecContext(cancelCtx,
				"SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name = ? AND pid <> pg_backend_pid()",
				appName)
			cancel()
			if err != nil {
				slog.WarnContext(ctx, "migrate: stop the run's statement", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			}
			select {
			case <-stopCh:
				return
			case <-time.After(cancelInterval):
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stopCh) })
		<-done
	}
}
