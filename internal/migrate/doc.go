// Package migrate owns the app state machine and schema migrations. Migrator
// holds the AppState every request gate reads:
//
//	DBUnavailable ↔ NeedsMigration → Migrating → Ready
//
// plus MigrationFailed (a run failed; it can be retried), NeedsAdopt and
// MigrationRefused, which stop at the /migrate page, and RestoreFailed, which
// like DBUnavailable stops at /db-error. The request gates in internal/api let
// the rest of the API through only in Ready; River workers and the scheduler
// start only once it is reached.
//
// DetermineState is the one place the state is computed. It reads the restore
// marker (internal/restoremarker) first: a restore that did not finish is
// RestoreFailed, and no migration step may touch the database. It then
// classifies bun_migrations: a database from the incremental chain (exactly
// the frozen v0.17.1 manifest) is NeedsAdopt, which rewrites its history to
// the squashed baseline before migrating; any other unknown history is
// MigrationRefused. Pending Bun or River migrations are NeedsMigration, and
// Ready is stored only after a leftover restore marker has been cleared.
//
// RunMigrations applies the Bun migrations (internal/db/migrations) and River's
// own under Bun's migration lock, streaming log lines to the /migrate page
// (Handler); a failure is TransitionToFailed. StartDBProbe moves to and from
// DBUnavailable when the database goes away and comes back. Restore bounds a
// backup's version with MinRestorableMigration and LatestMigration.
package migrate
