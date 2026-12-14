package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
	bunmigrate "github.com/uptrace/bun/migrate"

	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/db/migrations"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/restoremarker"
)

type AppState int32

const (
	AppStateDBUnavailable AppState = iota
	AppStateNeedsMigration
	AppStateMigrating
	AppStateReady
	AppStateMigrationFailed
	AppStateNeedsAdopt
	AppStateMigrationRefused
	// AppStateRestoreFailed: the restore marker says a backup restore did not
	// finish (#1341). The public schema may be half-loaded, so nothing
	// migrates it or starts River on it. Recovery is manual (admin guide).
	AppStateRestoreFailed
	// AppStateDBVersionUnsupported: the database server is older than
	// nexdb.MinServerVersion (#1625). Nothing is created in the database; the
	// probe leaves the state once the server reports a supported version.
	AppStateDBVersionUnsupported
)

func (s AppState) String() string {
	switch s {
	case AppStateDBUnavailable:
		return "db_unavailable"
	case AppStateNeedsMigration:
		return "needs_migration"
	case AppStateMigrating:
		return "migrating"
	case AppStateReady:
		return "ready"
	case AppStateMigrationFailed:
		return "migration_failed"
	case AppStateNeedsAdopt:
		return "needs_adopt"
	case AppStateMigrationRefused:
		return "migration_refused"
	case AppStateRestoreFailed:
		return "restore_failed"
	case AppStateDBVersionUnsupported:
		return "db_version_unsupported"
	default:
		return "unknown"
	}
}

// StopsAtDBError reports whether s holds every route but /db-error and the
// probes (request gate 1 in internal/api): the database is unavailable, a
// restore did not finish, or the database server is too old to run on.
func (s AppState) StopsAtDBError() bool {
	return s == AppStateDBUnavailable || s == AppStateRestoreFailed || s == AppStateDBVersionUnsupported
}

type Migrator struct {
	state             atomic.Int32
	prevState         atomic.Int32
	lastUnavailableAt atomic.Value
	needsSetup        bool
	mu                sync.RWMutex
	migrateMu         sync.Mutex
	probeInterval     time.Duration
	db                *bun.DB
	runDSN            string
	lockCheckInterval time.Duration // 0 means defaultLockCheckInterval
	migrationSet      *bunmigrate.Migrations
	bunMig            *bunmigrate.Migrator
	logCh             chan string
	logWriter         io.Writer
	lastError         atomic.Value // string; "" or absent means no failure recorded
	unavailableReason atomic.Value // string; why determineState stored DBUnavailable itself
	restoreMarker     atomic.Pointer[restoremarker.Marker]
	serverVersion     atomic.Int64 // nexdb.ServerVersion as last read; 0 before the first read
	readVersion       func(ctx context.Context, q bun.IDB) (nexdb.ServerVersion, error)
	preBackup         PreMigrationBackup
}

// NewMigrator builds the Migrator for the application's database db. db
// serves everything but a run: computing the state, the status and the
// migration page's polling keep its read timeout, which bounds them when a
// connection is dead. A run opens a handle of its own on runDSN, with no read
// timeout (see RunMigrations). An empty runDSN runs on db itself, keeping its
// read timeout and with no way to stop a statement in flight; only tests pass
// it.
func NewMigrator(db *bun.DB, runDSN string) *Migrator {
	return NewMigratorWithMigrations(db, runDSN, migrations.Migrations)
}

// NewMigratorWithMigrations is NewMigrator with an injectable migration set,
// so tests can register a synthetic migration (a post-baseline one for the
// adopt-then-catch-up path, a failing or a slow one).
func NewMigratorWithMigrations(db *bun.DB, runDSN string, set *bunmigrate.Migrations) *Migrator {
	return &Migrator{db: db, runDSN: runDSN, migrationSet: set, readVersion: nexdb.ReadServerVersion}
}

// SetServerVersionReaderForTest replaces how the server version is read, so a
// test can pose as a server it does not have.
func (mg *Migrator) SetServerVersionReaderForTest(read func(ctx context.Context, q bun.IDB) (nexdb.ServerVersion, error)) {
	mg.readVersion = read
}

// SetServerVersionForTest records v as the server version last read.
func (mg *Migrator) SetServerVersionForTest(v nexdb.ServerVersion) {
	mg.serverVersion.Store(int64(v))
}

// ServerVersion is the database server's version as last read by
// determineState or the probe, or 0 before the first read.
func (mg *Migrator) ServerVersion() nexdb.ServerVersion {
	return nexdb.ServerVersion(mg.serverVersion.Load())
}

// UnsupportedVersionError is the refusal for a server older than
// nexdb.MinServerVersion, naming its version.
func (mg *Migrator) UnsupportedVersionError() error {
	return errors.New(nexdb.UnsupportedServerMessage(mg.ServerVersion()))
}

// readServerVersion reads the server version on q and records it.
func (mg *Migrator) readServerVersion(ctx context.Context, q bun.IDB) (nexdb.ServerVersion, error) {
	v, err := mg.readVersion(ctx, q)
	if err != nil {
		return 0, err
	}
	mg.serverVersion.Store(int64(v))
	return v, nil
}

// determineState computes the app state from the database and stores it. It is
// the one place the state is computed, so the server version (#1625) and the
// restore marker (#1341) are read here and every caller gets them:
//
//   - a server older than nexdb.MinServerVersion stores
//     AppStateDBVersionUnsupported before anything else touches the database;
//     a version that cannot be read stores DBUnavailable;
//   - a marker at restoring stores AppStateRestoreFailed, before bunMig.Init
//     (which creates tables) or any migration step can touch the database;
//   - a marker at cleanup is cleared (restoremarker.Clear) when the state would
//     be Ready, and Ready is stored only once that has committed. A failing
//     clear stores DBUnavailable with the reason, and the probe retries.
//
// A marker that cannot be read stores DBUnavailable: a database that went down
// during a failed restore must not come back as a normal one.
func (mg *Migrator) determineState() error {
	ctx := context.Background()
	mg.unavailableReason.Store("")
	v, err := mg.readServerVersion(ctx, mg.db)
	if err != nil {
		return mg.storeUnavailable(fmt.Errorf("determine state: %w", err))
	}
	if !v.Supported() {
		mg.state.Store(int32(AppStateDBVersionUnsupported))
		return nil
	}
	marker, err := restoremarker.Read(ctx, mg.db)
	if err != nil {
		return mg.storeUnavailable(fmt.Errorf("determine state: %w", err))
	}
	mg.restoreMarker.Store(marker)
	if marker != nil && marker.Restoring() {
		mg.state.Store(int32(AppStateRestoreFailed))
		return nil
	}

	if mg.bunMig == nil {
		mg.bunMig = migrations.NewMigrator(mg.db, mg.migrationSet)
		if err := mg.bunMig.Init(context.Background()); err != nil {
			return fmt.Errorf("determine state: init: %w", err)
		}
	}
	applied, err := mg.bunMig.AppliedMigrations(context.Background())
	if err != nil {
		return fmt.Errorf("determine state: applied: %w", err)
	}
	switch classify(applied) {
	case decisionAdopt:
		mg.state.Store(int32(AppStateNeedsAdopt))
		return nil
	case decisionRefuse:
		mg.state.Store(int32(AppStateMigrationRefused))
		return nil
	}
	// decisionNormal: existing logic.
	ms, err := mg.bunMig.MigrationsWithStatus(context.Background())
	if err != nil {
		return fmt.Errorf("determine state: %w", err)
	}
	if len(ms.Unapplied()) > 0 {
		mg.state.Store(int32(AppStateNeedsMigration))
		return nil
	}

	riverNeeds, err := mg.riverNeedsMigration(context.Background())
	if err != nil {
		return fmt.Errorf("determine state: river: %w", err)
	}
	if riverNeeds {
		mg.state.Store(int32(AppStateNeedsMigration))
		return nil
	}

	if marker != nil {
		cleared, err := restoremarker.Clear(ctx, mg.db)
		if errors.Is(err, restoremarker.ErrStillRestoring) {
			// The phase changed since it was read.
			return mg.determineState()
		}
		if err != nil {
			return mg.storeUnavailable(fmt.Errorf("determine state: %w", err))
		}
		mg.restoreMarker.Store(nil)
		if cleared {
			slog.InfoContext(ctx, "cleared work that was in flight when a backup restore began",
				logging.Cat(logging.CategoryDB))
		}
	}

	mg.lastError.Store("") // Ready implies no outstanding failure; clear before the state flip so an observer seeing Ready sees an empty LastError
	mg.state.Store(int32(AppStateReady))
	return nil
}

// storeUnavailable records why the state cannot be computed, stores
// DBUnavailable so the gates keep requests out and the probe retries, and
// returns err.
func (mg *Migrator) storeUnavailable(err error) error {
	mg.unavailableReason.Store(err.Error())
	mg.lastUnavailableAt.Store(time.Now())
	mg.state.Store(int32(AppStateDBUnavailable))
	return err
}

// UnavailableReason is why the state could not be computed the last time it was
// tried (an unreadable restore marker or a failing clear), or "" when the
// database is unavailable only because it does not answer.
func (mg *Migrator) UnavailableReason() string {
	v, _ := mg.unavailableReason.Load().(string)
	return v
}

// RestoreMarker is the restore marker as last read by determineState, or nil.
func (mg *Migrator) RestoreMarker() *restoremarker.Marker {
	return mg.restoreMarker.Load()
}

// riverNeedsMigration reports whether River has unapplied migrations, using
// River's own Validate (result.OK is false when migrations are pending). This
// is preferred over subtracting len(AllVersions)-len(ExistingVersions): that
// difference goes negative if the DB carries a newer River schema than the
// linked library knows about (e.g. after a binary downgrade), which a ">0"
// guard would silently misread as "up to date". Validate surfaces any drift.
func (mg *Migrator) riverNeedsMigration(ctx context.Context) (bool, error) {
	return riverNeedsMigrationOn(ctx, mg.db)
}

func (mg *Migrator) DetermineState() error {
	return mg.determineState()
}

// TransitionToFailed records the error and switches state to AppStateMigrationFailed.
// The error is stored before the state flip so any observer that reads
// AppStateMigrationFailed is guaranteed to see a non-empty LastError —
// preserve this ordering when editing.
// The stored value is always a string; never store an error value here or
// atomic.Value will panic on subsequent loads of a different concrete type.
func (mg *Migrator) TransitionToFailed(err error) {
	mg.lastError.Store(err.Error())
	mg.state.Store(int32(AppStateMigrationFailed))
}

// LastError returns the most recent migration error message, or "" if none.
func (mg *Migrator) LastError() string {
	v := mg.lastError.Load()
	if v == nil {
		return ""
	}
	return v.(string)
}

func (mg *Migrator) State() AppState {
	return AppState(mg.state.Load())
}

func (mg *Migrator) PendingCount() (int, error) {
	if mg.bunMig == nil {
		if err := mg.determineState(); err != nil {
			return 0, fmt.Errorf("pending count: init: %w", err)
		}
		if mg.bunMig == nil {
			// The server version or a restore marker stopped determineState
			// before bunMig.Init.
			return 0, fmt.Errorf("pending count: %s", mg.State())
		}
	}
	applied, err := mg.bunMig.AppliedMigrations(context.Background())
	if err != nil {
		return 0, fmt.Errorf("pending count: applied: %w", err)
	}
	switch classify(applied) {
	case decisionAdopt:
		return 1, nil
	case decisionRefuse:
		return 0, nil
	}
	// decisionNormal: fall through to the existing Unapplied()+river count.
	ms, err := mg.bunMig.MigrationsWithStatus(context.Background())
	if err != nil {
		return 0, fmt.Errorf("pending count: %w", err)
	}
	riverNeeds, err := mg.riverNeedsMigration(context.Background())
	if err != nil {
		return 0, fmt.Errorf("pending count: river: %w", err)
	}
	n := len(ms.Unapplied())
	if riverNeeds {
		n++
	}
	return n, nil
}

// Status returns the pending migration count and the name of the most-recently
// applied migration (or "none" if no migrations have been applied yet). It is
// intended for read-only CLI use such as `nexorious migrate status` and does
// not mutate Migrator state.
func (mg *Migrator) Status(ctx context.Context) (pending int, current string, err error) {
	switch mg.State() {
	case AppStateRestoreFailed:
		// Touch nothing: bunMig.Init would create tables in a half-loaded schema.
		return 0, "unknown (restore did not finish)", nil
	case AppStateDBVersionUnsupported:
		// Touch nothing: the schema cannot be created on this server.
		return 0, "unknown (server version not supported)", nil
	}
	if mg.bunMig == nil {
		mg.bunMig = migrations.NewMigrator(mg.db, mg.migrationSet)
		if err := mg.bunMig.Init(ctx); err != nil {
			return 0, "", fmt.Errorf("status: init: %w", err)
		}
	}
	applied, err := mg.bunMig.AppliedMigrations(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("status: applied: %w", err)
	}
	switch classify(applied) {
	case decisionAdopt:
		return 1, "v0.17.1 (adopt pending)", nil
	case decisionRefuse:
		return 0, "unknown (refused)", nil
	}
	// decisionNormal: fall through to existing Applied()/Unapplied() logic.
	ms, err := mg.bunMig.MigrationsWithStatus(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("status: %w", err)
	}
	appliedMs := ms.Applied()
	current = "none"
	if len(appliedMs) > 0 {
		// Applied is sorted in descending order; index 0 is the most recent.
		current = appliedMs[0].Name
	}
	return len(ms.Unapplied()), current, nil
}

func (mg *Migrator) LogCh() <-chan string {
	mg.migrateMu.Lock()
	defer mg.migrateMu.Unlock()
	return mg.logCh
}

func (mg *Migrator) SetLogWriter(w io.Writer) {
	mg.logWriter = w
}

// ErrInterrupted is returned by RunMigrations when its context was cancelled
// during the run. Every migration is committed together with its record or
// not at all, so the next run carries on where this one stopped; which step
// was in flight is not known (a migration, Bun's recording after a commit,
// the adopt step or River's migrations).
var ErrInterrupted = errors.New("the migration run was interrupted; the next run carries on where this one stopped")

// RunMigrations applies the pending migrations: the adopt step when the
// database is an un-adopted v0.17.1 install, Bun's migrations, then River's.
//
// The run executes its statements on a handle of its own (openRunDB), with no
// client read timeout, so a migration may take longer than the application's
// queries are allowed to. When ctx is cancelled, the run stops the statement in
// flight itself (cancelOnDone): pgdriver does not act on a cancelled context.
// The run then returns an error wrapping ErrInterrupted.
//
// A run holds the migration lock, a session-level advisory lock, from before
// Init to its end (acquireRunLock). A run that finds it taken returns
// ErrRunInProgress. The lock ends with its session, so a process that exits
// during a run leaves nothing behind (#1641). The run checks that the session
// is still there (runLock.watch); when it is gone, the run stops as an
// interrupted run does and returns an error wrapping ErrLostLock.
//
// Before it applies anything, and once it holds the lock, a run with
// something to apply on a database that is not fresh takes the pre-migration
// backup (SetPreMigrationBackup). When the backup fails, nothing is migrated
// and the run fails with the reason; a run that fails after the backup names
// it.
func (mg *Migrator) RunMigrations(parent context.Context) error {
	return mg.runMigrations(parent, true)
}

// runMigrations is RunMigrations; withBackup false takes no pre-migration
// backup, for the catch-up migrations of a restore, which took its own.
func (mg *Migrator) runMigrations(parent context.Context, withBackup bool) error {
	mg.migrateMu.Lock()
	defer mg.migrateMu.Unlock()

	if AppState(mg.state.Load()) == AppStateMigrating {
		return fmt.Errorf("migrations already in progress")
	}
	if mg.bunMig == nil {
		return fmt.Errorf("migrate: state not determined (%s)", mg.State())
	}

	// ctx is cancelled with ErrLostLock as its cause when the lock's session
	// is gone, which stops the run as an interrupted run stops.
	ctx, cancelRun := context.WithCancelCause(parent)
	defer cancelRun(nil)

	ch := make(chan string, 256)
	mg.logCh = ch
	defer close(ch)
	mg.lastError.Store("") // clear any previous failure before starting
	mg.state.Store(int32(AppStateMigrating))

	// backupNote names the pre-migration backup once it is taken, so a
	// failure after it says which archive to go back to.
	backupNote := ""

	// fail records a failed step and returns its error. A step that failed
	// after ctx was cancelled was interrupted: the cancelled statement comes
	// back as an SQL error, not as context.Canceled.
	fail := func(step string, err error) error {
		if backupNote != "" {
			err = fmt.Errorf("%w (%s)", err, backupNote)
		}
		wrapped := fmt.Errorf("migrate: %s: %w", step, err)
		if cause := context.Cause(ctx); errors.Is(cause, ErrLostLock) {
			wrapped = fmt.Errorf("migrate: %w (%s: %w)", cause, step, err)
			slog.ErrorContext(ctx, "migrate: run lost the migration lock", logging.KeyErr, wrapped, logging.Cat(logging.CategoryDB))
		} else if ctx.Err() != nil {
			wrapped = fmt.Errorf("migrate: %w (%s: %w)", ErrInterrupted, step, err)
			slog.WarnContext(ctx, "migrate: run interrupted", logging.KeyErr, wrapped, logging.Cat(logging.CategoryDB))
		} else {
			slog.ErrorContext(ctx, "migrate: "+step+" failed", logging.KeyErr, wrapped, logging.Cat(logging.CategoryDB))
		}
		mg.sendLog(ch, fmt.Sprintf("migration failed: %v\n", wrapped))
		mg.TransitionToFailed(wrapped)
		return wrapped
	}

	// A restore that did not finish forbids any migration step (#1341). The
	// state gates already keep callers out; this covers a marker written since
	// the state was computed. It runs before Init and the lock, which write.
	marker, err := restoremarker.Read(ctx, mg.db)
	if err != nil {
		return fail("read restore marker", err)
	}
	if marker != nil && marker.Restoring() {
		wrapped := fmt.Errorf("migrate: a backup restore did not finish; refusing to migrate")
		mg.sendLog(ch, fmt.Sprintf("migration refused: %v\n", wrapped))
		mg.restoreMarker.Store(marker)
		mg.state.Store(int32(AppStateRestoreFailed))
		return wrapped
	}

	runDB, closeRunDB, appName := mg.openRunDB(ctx)
	defer closeRunDB()
	// The run's handle may reach another server than the one the state was
	// computed on (a cutover in between): check it before anything writes.
	v, err := mg.readServerVersion(ctx, runDB)
	if err != nil {
		return fail("read server version", err)
	}
	if !v.Supported() {
		wrapped := fmt.Errorf("migrate: %w", mg.UnsupportedVersionError())
		mg.sendLog(ch, fmt.Sprintf("migration refused: %v\n", wrapped))
		mg.state.Store(int32(AppStateDBVersionUnsupported))
		return wrapped
	}
	stopWatcher := func() {}
	if appName != "" {
		stopWatcher = mg.cancelOnDone(ctx, appName)
	}
	defer stopWatcher()
	runMig := migrations.NewMigrator(runDB, mg.migrationSet)

	lock, err := mg.acquireRunLock(ctx, appName)
	if err != nil {
		return fail("acquire lock", err)
	}
	interval := mg.lockCheckInterval
	if interval == 0 {
		interval = defaultLockCheckInterval
	}
	stopLockWatch := lock.watch(ctx, interval, func(err error) {
		cancelRun(fmt.Errorf("%w (%w)", ErrLostLock, err))
	})
	defer func() {
		// Both watchers stop before the lock's session ends: from then on
		// another run may start, and no statement of this one may still be
		// running or be cancelled under it.
		stopLockWatch()
		stopWatcher()
		lock.release(context.WithoutCancel(ctx))
	}()

	// Every run makes sure of the unique index on bun_migrations: the table
	// may have been replaced under a running server by a copy without it (a
	// backup made by an earlier release, restored or loaded by hand).
	if err := runMig.Init(ctx); err != nil {
		return fail("init", err)
	}
	if err := removeLegacyLock(ctx, runDB); err != nil {
		return fail("remove the earlier release's lock row", err)
	}

	// Re-classify UNDER the lock: a concurrently-booting instance may have
	// already adopted. Never trust the pre-lock determineState for the
	// destructive adopt.
	applied, err := runMig.AppliedMigrations(ctx)
	if err != nil {
		return fail("read applied", err)
	}
	decision := classify(applied)
	if withBackup && decision != decisionRefuse {
		needed, err := needsPreMigrationBackup(ctx, runDB, runMig, decision, applied)
		if err != nil {
			return fail("pre-migration backup", err)
		}
		if needed {
			note, err := mg.takePreMigrationBackup(ctx, ch)
			if err != nil {
				return fail("pre-migration backup, nothing was migrated", err)
			}
			backupNote = note
		}
	}
	switch decision {
	case decisionRefuse:
		wrapped := fmt.Errorf("migrate: refusing to migrate a database that is not a clean v0.17.1 or baseline install")
		mg.sendLog(ch, fmt.Sprintf("migration refused: %v\n", wrapped))
		// The error before the state, as in TransitionToFailed: a status poll
		// that sees MigrationRefused must also see why.
		mg.lastError.Store(wrapped.Error())
		mg.state.Store(int32(AppStateMigrationRefused))
		return wrapped
	case decisionAdopt:
		mg.sendLog(ch, "Adopting existing v0.17.1 schema (rewriting migration history)…\n")
		if err := adopt(ctx, runDB); err != nil {
			return fail("adopt", err)
		}
		mg.sendLog(ch, "Adopt complete; checking for newer migrations…\n")
	}
	// decisionNormal and post-adopt both fall through to Migrate(), which now
	// sees the baseline row applied and runs only post-baseline migrations.

	group, err := runMig.Migrate(ctx)
	if err != nil {
		return fail("bun", err)
	}
	if group.IsZero() {
		mg.sendLog(ch, "No new migrations to run\n")
	} else {
		mg.sendLog(ch, fmt.Sprintf("Migrated to group %s\n", group))
	}

	riverMig, err := rivermigrate.New(riverdatabasesql.New(runDB.DB), nil)
	if err != nil {
		return fail("River migrator", err)
	}
	riverRes, err := riverMig.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return fail("River", err)
	}
	if len(riverRes.Versions) == 0 {
		mg.sendLog(ch, "No new River migrations to run\n")
	} else {
		for _, v := range riverRes.Versions {
			mg.sendLog(ch, fmt.Sprintf("River migrated version %d\n", v.Version))
		}
	}
	return nil
}

// skipBackupWarning is what a run that skips its pre-migration backup says.
const skipBackupWarning = "Skipping the pre-migration backup (SKIP_PRE_MIGRATION_BACKUP or --skip-backup); this migration has no way back but a backup you took yourself"

// takePreMigrationBackup takes the run's pre-migration backup, or skips it
// when told to, and reports either in the run's log output and the server
// log. It returns the note a later failure names the backup with, "" when
// skipped.
func (mg *Migrator) takePreMigrationBackup(ctx context.Context, ch chan string) (string, error) {
	if mg.preBackup.Skip {
		slog.WarnContext(ctx, "migrate: "+skipBackupWarning, logging.Cat(logging.CategoryConfig))
		mg.sendLog(ch, "WARNING: "+skipBackupWarning+"\n")
		return "", nil
	}
	if mg.preBackup.Take == nil {
		return "", nil
	}
	mg.sendLog(ch, "Taking the pre-migration backup…\n")
	id, path, err := mg.preBackup.Take(ctx)
	if err != nil {
		return "", err
	}
	slog.InfoContext(ctx, "migrate: took the pre-migration backup", "backup_id", id, "path", path)
	mg.sendLog(ch, fmt.Sprintf("Took the pre-migration backup %s at %s\n", id, path))
	return fmt.Sprintf("pre-migration backup %s at %s", id, path), nil
}

func (mg *Migrator) sendLog(ch chan string, line string) {
	if mg.logWriter != nil {
		_, _ = fmt.Fprint(mg.logWriter, line)
		return
	}
	select {
	case ch <- line:
	default:
	}
}

func NewMigratorForTest(s AppState) *Migrator {
	mg := &Migrator{}
	mg.state.Store(int32(s))
	return mg
}

func (mg *Migrator) NeedsSetup() bool {
	mg.mu.RLock()
	defer mg.mu.RUnlock()
	return mg.needsSetup
}

func (mg *Migrator) SetNeedsSetup(v bool) {
	mg.mu.Lock()
	defer mg.mu.Unlock()
	mg.needsSetup = v
}

func (mg *Migrator) InitNeedsSetup(ctx context.Context, db *bun.DB) error {
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return fmt.Errorf("InitNeedsSetup: %w", err)
	}
	mg.SetNeedsSetup(count == 0)
	return nil
}

// ReinitAfterRestore re-detects migration state after a database restore and,
// when the restored database is behind, brings it up to date so the restore
// leaves the operator on a working schema rather than parking on the /migrate
// page. A restored pre-baseline backup (e.g. a v0.17.1 dump: the 23 manifest
// rows, no baseline) comes back AppStateNeedsAdopt; a backup older than this
// binary may need catch-up migrations (AppStateNeedsMigration). Both are run
// here (adopt and/or migrate, plus River). An un-adoptable database cannot
// reach this point — the backup restore floor gate rejects it before applying —
// so RunMigrations never refuses here. Intended to be the restore
// orchestration's ReinitMigrator hook.
func (mg *Migrator) ReinitAfterRestore(ctx context.Context, db *bun.DB) error {
	if err := mg.determineState(); err != nil {
		return err
	}
	switch mg.State() {
	case AppStateNeedsAdopt, AppStateNeedsMigration:
		// No pre-migration backup: the restore took its pre-restore backup.
		if err := mg.runMigrations(ctx, false); err != nil {
			return err
		}
		// RunMigrations leaves state at AppStateMigrating; re-detect to settle
		// on Ready (or surface a failure) before the setup check.
		if err := mg.determineState(); err != nil {
			return err
		}
	}
	return mg.InitNeedsSetup(ctx, db)
}

func (mg *Migrator) LastUnavailableAt() time.Time {
	v := mg.lastUnavailableAt.Load()
	if v == nil {
		return time.Time{}
	}
	return v.(time.Time)
}

// StartDBProbe pings the database every few seconds, moving to DBUnavailable
// when it stops answering and re-determining the state when it answers again.
// It runs until ctx is done or stop is called. stop switches the probe off for
// good and waits, up to the deadline of its ctx, until a recovery the probe is
// in the middle of has finished: a restore calls it so the probe does not react
// to the restore terminating its connections (#1341).
func (mg *Migrator) StartDBProbe(ctx context.Context, db *bun.DB, onRecovery func(context.Context) error) (stop func(context.Context) error) {
	interval := mg.probeInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := db.PingContext(pingCtx)
			cancel()
			if ctx.Err() != nil {
				// Stopped while pinging: the failed ping says nothing.
				return
			}

			if err != nil {
				if AppState(mg.state.Load()) != AppStateDBUnavailable {
					mg.prevState.Store(mg.state.Load())
					mg.state.Store(int32(AppStateDBUnavailable))
					mg.lastUnavailableAt.Store(time.Now())
					slog.WarnContext(ctx, "database unavailable", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
				}
			} else {
				switch AppState(mg.state.Load()) {
				case AppStateDBUnavailable:
					prev := AppState(mg.prevState.Load())
					if err := mg.recoverFromUnavailable(ctx, db, prev, onRecovery); err != nil {
						slog.ErrorContext(ctx, "db probe: recovery failed, remaining in DBUnavailable", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
					}
				case AppStateDBVersionUnsupported:
					if err := mg.recheckServerVersion(ctx, db, onRecovery); err != nil {
						slog.WarnContext(ctx, "db probe: server version check failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
					}
				}
			}
		}
	}()
	return func(waitCtx context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-waitCtx.Done():
			return fmt.Errorf("database probe did not stop: %w", waitCtx.Err())
		}
	}
}

// recheckServerVersion reads the server version on a connection of its own and,
// when the server now runs a supported version, leaves
// AppStateDBVersionUnsupported through onRecovery. The connection is new so it
// reaches the server DATABASE_URL names now: a cutover or a restart behind a
// pooler never shows the probe the database as unavailable, and the pool's
// idle connections may still lead to the old server. Those are dropped before
// the state is computed again.
func (mg *Migrator) recheckServerVersion(ctx context.Context, db *bun.DB, onRecovery func(context.Context) error) error {
	v, err := mg.readServerVersionFresh(ctx)
	if err != nil {
		return err
	}
	if !v.Supported() {
		return nil
	}
	nexdb.DropIdleConns(db)
	mg.bunMig = nil
	if err := onRecovery(ctx); err != nil {
		return err
	}
	slog.InfoContext(ctx, "db probe: the database server now runs a supported PostgreSQL version",
		"server_version", v.String(), "state", mg.State())
	return nil
}

// versionReadTimeout bounds the probe's server version read on a connection of
// its own, connecting included.
const versionReadTimeout = 5 * time.Second

// readServerVersionFresh reads the server version on a connection opened for
// the read and closed after it. With no run DSN (tests only) it reads on the
// application's handle.
func (mg *Migrator) readServerVersionFresh(ctx context.Context) (nexdb.ServerVersion, error) {
	if mg.runDSN == "" {
		return mg.readServerVersion(ctx, mg.db)
	}
	sqldb := sql.OpenDB(pgdriver.NewConnector(
		pgdriver.WithDSN(mg.runDSN),
		pgdriver.WithTimeout(versionReadTimeout),
	))
	db := bun.NewDB(sqldb, pgdialect.New())
	defer func() {
		if err := db.Close(); err != nil {
			slog.WarnContext(ctx, "db probe: close version check connection", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}()
	readCtx, cancel := context.WithTimeout(ctx, versionReadTimeout)
	defer cancel()
	return mg.readServerVersion(readCtx, db)
}

func (mg *Migrator) recoverFromUnavailable(ctx context.Context, db *bun.DB, prev AppState, onRecovery func(context.Context) error) error {
	switch prev {
	case AppStateDBUnavailable, AppStateDBVersionUnsupported:
		// Recover as on first start: the setup check runs, and a server that
		// is still too old is refused in the log again. A run refused on a
		// swapped server leaves bunMig set up for that server: start over.
		mg.bunMig = nil
		if err := onRecovery(ctx); err != nil {
			return err
		}
		slog.InfoContext(ctx, "db probe: recovery complete (first init)")

	case AppStateMigrating:
		if err := mg.determineState(); err != nil {
			return err
		}
		slog.InfoContext(ctx, "db probe: recovery complete (re-determined state after migrating)", "state", mg.State())

	default:
		mg.lastError.Store("") // clear any failure inherited via DBUnavailable
		if mg.bunMig != nil {
			mg.bunMig = nil
		}
		if err := mg.determineState(); err != nil {
			return err
		}
		if prev == AppStateReady && mg.NeedsSetup() {
			if err := mg.InitNeedsSetup(ctx, db); err != nil {
				mg.state.Store(int32(AppStateDBUnavailable))
				return fmt.Errorf("re-check needsSetup: %w", err)
			}
		}
		slog.InfoContext(ctx, "db probe: recovery complete (re-determined state)", "state", mg.State())
	}
	if prev != AppStateDBUnavailable && prev != AppStateDBVersionUnsupported && mg.State() == AppStateDBVersionUnsupported {
		// The server came back older than it was (swapped or downgraded while
		// running). On the first branch onRecovery logs the refusal itself.
		slog.ErrorContext(ctx, "db probe: "+mg.UnsupportedVersionError().Error(),
			"server_version", mg.ServerVersion().String(), logging.Cat(logging.CategoryDB))
	}
	return nil
}
