package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/migrate"
)

// migrationStopGrace is how long a migration run gets to stop after the first
// signal before the process exits anyway.
const migrationStopGrace = 5 * time.Second

// migrationSignalContext returns a context that SIGINT or SIGTERM cancels, for
// waiting on the database and running migrations. The first signal is logged
// and cancels the context; the run then stops its statement in flight
// (migrate.Migrator.RunMigrations). Stopping the statement needs the server
// to answer, and a run on a connection with no read timeout cannot otherwise
// be interrupted, so if stop has not been called grace after the signal, the
// process exits with exitCode 1. That leaves no migration half done: the
// server rolls back a transaction that was not committed. It does leave Bun's
// lock row (#1641), as the kill that would follow does.
//
// stop releases the signals and must be called once the run has returned;
// calling it again does nothing.
func migrationSignalContext(parent context.Context, grace time.Duration, exit func(int)) (ctx context.Context, stop func()) {
	ctx, cancel := context.WithCancel(parent)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-stopCh:
			return
		case sig := <-sigCh:
			slog.Warn("received signal; stopping the migration run", "signal", sig.String(), logging.Cat(logging.CategoryDB))
			cancel()
		}
		timer := time.NewTimer(grace)
		defer timer.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-sigCh:
				// Already stopping; the grace period still applies.
			case <-timer.C:
				slog.Error("the migration run did not stop in time; exiting. "+migrate.ErrInterrupted.Error(),
					"grace", grace.String(), logging.Cat(logging.CategoryDB))
				exit(1)
				return
			}
		}
	}()
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			signal.Stop(sigCh)
			close(stopCh)
		})
		<-done
		cancel()
	}
}
