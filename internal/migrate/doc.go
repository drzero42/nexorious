// Package migrate owns the app state machine and schema migrations. Migrator
// holds the AppState every request gate reads:
//
//	DBUnavailable ↔ NeedsMigration → Migrating → Ready
//
// plus MigrationFailed (a run failed; it can be retried), NeedsAdopt and
// MigrationRefused, which stop at the /migrate page, and RestoreFailed and
// DBVersionUnsupported, which like DBUnavailable stop at /db-error. The request
// gates in internal/api let the rest of the API through only in Ready, and River
// workers and the scheduler start only once it is reached (cmd/nexorious).
//
// DetermineState is the one place the state is worked out from the database;
// a migration run, a failure and the database probe only move it along. It
// reads the server version first: a server older than internal/db's
// MinServerVersion is DBVersionUnsupported, nothing is created in the
// database, and the probe reads the version again on a connection of its own
// until the server reports a supported one. It then reads the restore marker
// (internal/restoremarker): a restore that did not finish is RestoreFailed,
// and no migration step may touch the database.
// It then classifies bun_migrations: a database from the incremental chain
// that ended at v0.17.1 is NeedsAdopt (the next run rewrites its history to
// the squashed baseline, then migrates); any other unknown history is
// MigrationRefused. Pending Bun or River migrations are NeedsMigration, and
// Ready is stored only after a leftover restore marker has been cleared.
// restore_marker_test.go pins the marker rules
// (TestDetermineState_RestoringMarkerTouchesNothing,
// TestDetermineState_CleanupClearsBeforeReady,
// TestRunMigrations_RefusesWhenMarkerAppears).
//
// A migration run applies the Bun migrations (internal/db/migrations) and
// River's own under the migration lock: a session-level advisory lock on a
// connection the run holds, which PostgreSQL releases when the session ends,
// so a killed process leaves no lock behind (runlock.go). A second run fails
// with ErrRunInProgress; a run whose lock session ends stops with ErrLostLock.
// Each Bun migration commits together with its record or not at all, so a
// failed or interrupted run leaves the migration pending and the next run
// starts again at it. The run executes its
// statements on a handle of its own with no client read timeout (a migration
// may take longer than the application's queries may), and stops its
// statement in flight itself when its context is cancelled, returning
// ErrInterrupted; state, status and the /migrate page's polling keep the
// application's handle.
//
// Once it holds the lock, and before it applies anything, a run with
// something to apply on a database that is not fresh (an adopt run included)
// takes the pre-migration backup through the PreMigrationBackup hook the
// server and the migrate command set, so this package does not import
// internal/backup. A failed backup fails the run with nothing migrated; a
// later failure names the backup. ReinitAfterRestore's catch-up takes none.
// The migrate command and `serve --migrate` also check, through the same hook
// and on every run, that the backup could be written
// (CheckPreMigrationBackup).
//
// A server holds a second advisory lock, the ready lock, for as long as it is
// Ready, shared with every other Ready server (HoldReadyLock, readylock.go).
// `nexorious restore` takes it exclusively along with the migration lock
// (AcquireRestoreLock), so it is refused while a server is Ready, and no
// server becomes Ready and no migration runs while it works.
//
// A backup can only be restored within the migration versions this binary can
// bring up to date. BuildSchemaAt builds the schema at a backup's version for
// internal/backup to load the rows into.
package migrate
