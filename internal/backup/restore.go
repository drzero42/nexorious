package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/restoremarker"
)

// A restore runs in the order #1341 lays down. Before anything is stopped it
// takes the service lock, validates and extracts the archive, and writes the
// restore marker; a failure there refuses the restore and changes nothing. Once
// the marker is written the restore never releases the lock or leaves
// maintenance mode: it always ends by asking the server to restart itself
// (RestoreHooks.Restart), whatever happened. The marker says what the next
// start finds: "cleanup" (the database is whole; work that was in flight is
// cleared before River starts) or "restoring" (public may be half-loaded; the
// server stays in the restore-failed state until an operator steps in).

// Errors that refuse a restore before anything was stopped. The setup ones
// are wrapped by the *apierror.Error the API answers with.
var (
	// ErrSetupNotPending: a setup-zone restore found users in the database.
	ErrSetupNotPending = errors.New("users exist")
	// ErrSetupCheckFailed: a setup-zone restore could not count the users.
	ErrSetupCheckFailed = errors.New("could not count users")
	// ErrDamagedArchive: the archive cannot be read as a backup (not gzip or
	// tar, cut short, a file missing), its contents do not match the checksums
	// in its manifest, or it is of a migration no release has. A file the server
	// could not open or read is not this error.
	ErrDamagedArchive = errors.New("the backup archive is damaged")
)

// ErrBackgroundStillRunning: background work did not stop within the limit.
// The database is untouched, but the server restarts.
var ErrBackgroundStillRunning = errors.New("background work did not stop in time; nothing was restored")

// stopTimeout bounds how long a restore waits for River to stop.
const stopTimeout = 30 * time.Second

// RestoreHooks connect a restore to the rest of the server. Unset hooks do
// nothing.
type RestoreHooks struct {
	// SetMaintenance switches maintenance mode on. Nothing switches it off:
	// the process restarts.
	SetMaintenance func()
	// StopBackground switches off the River start gate and the database probe
	// for good, then stops River, cancelling running work. It returns an error
	// when that has not finished by the deadline of ctx.
	StopBackground func(ctx context.Context) error
	// BeforeReplace is asked last, before the other connections are ended and
	// the database is replaced. An error stops the restore with nothing
	// restored. `nexorious restore` checks here that it still holds its lock.
	BeforeReplace func(ctx context.Context) error
	// DropIdleConns drops the server pool's idle connections, which the
	// restore has just terminated.
	DropIdleConns func()
	// ReinitMigrator brings the restored database up to date.
	ReinitMigrator func(ctx context.Context) error
	// Restart asks the server to restart itself once the response has been
	// written. It must not block.
	Restart func()
}

// SetRestoreHooks wires a restore to the server. Call it once, before serving.
func (s *Service) SetRestoreHooks(h RestoreHooks) {
	s.hooks = h
}

func (s *Service) setMaintenance() {
	if s.hooks.SetMaintenance != nil {
		s.hooks.SetMaintenance()
	}
}

func (s *Service) stopBackground(ctx context.Context) error {
	if s.hooks.StopBackground == nil {
		return nil
	}
	return s.hooks.StopBackground(ctx)
}

func (s *Service) dropIdleConns() {
	if s.hooks.DropIdleConns != nil {
		s.hooks.DropIdleConns()
	}
}

func (s *Service) reinitMigrator(ctx context.Context) error {
	if s.hooks.ReinitMigrator == nil {
		return nil
	}
	return s.hooks.ReinitMigrator(ctx)
}

func (s *Service) restart() {
	if s.hooks.Restart != nil {
		s.hooks.Restart()
	}
}

// RestoreOpts says where a restore comes from.
type RestoreOpts struct {
	// SetupZone marks a restore from the setup screen of a fresh install. It
	// makes no pre-restore backup; the restore establishes itself that no
	// users exist, and on a failed load leaves an empty database behind.
	SetupZone bool
}

// RestoreResult describes a restore that got past the point of no return or
// finished. A zero Restarting means the restore was refused and nothing
// changed.
type RestoreResult struct {
	// BackupID is the backup being restored (for an upload, the id it was
	// given in the backup directory).
	BackupID string
	// MigrationVersion is the backup's migration version.
	MigrationVersion string
	// PreRestoreBackupID is the backup taken before the database was replaced.
	PreRestoreBackupID string
	// Restarting is true once the restore marker was written: the server
	// restarts after the response, on success and on failure.
	Restarting bool
	// RolledBack is true when the load failed and the pre-restore backup was
	// loaded back.
	RolledBack bool
	// MigrationError is set when the restored database could not be migrated.
	// The restore stands; the next start offers the migration again.
	MigrationError error
}

// RestoreBackup restores the stored backup backupID.
func (s *Service) RestoreBackup(backupID string, opts RestoreOpts) (RestoreResult, error) {
	archivePath, err := s.GetBackupPath(backupID)
	if err != nil {
		return RestoreResult{}, err
	}
	return s.restore(archivePath, backupID, nil, opts)
}

// RestoreFromUpload receives an uploaded archive and restores it, under one
// hold of the service lock: receive, which stores the upload and returns its
// path, is called only once the lock is taken. While another operation holds
// the lock it is not called and the error is ErrOperationInProgress, so an
// upload that cannot be restored is never received. An error from receive is
// returned as it is.
//
// The archive is moved into the backup directory, under a new id, only once
// the restore has passed the point where it can still be refused; a refused
// upload is left where receive put it.
func (s *Service) RestoreFromUpload(receive func() (archivePath string, err error), opts RestoreOpts) (RestoreResult, error) {
	return s.restore("", "", receive, opts)
}

// RestoreFromArchive restores an archive that already lives at its final
// location, without renaming or moving it. The setup-zone disk restore uses it
// so the operator's curated on-disk backup is not mutated. The backup id is
// the file name without .tar.gz.
func (s *Service) RestoreFromArchive(archivePath string, opts RestoreOpts) (RestoreResult, error) {
	id := strings.TrimSuffix(filepath.Base(archivePath), ".tar.gz")
	return s.restore(archivePath, id, nil, opts)
}

// restore runs a restore. archivePath is read; backupID names it in the marker.
// A non-nil receive makes it the restore of an upload: receive is called under
// the lock for the archive's path, and the archive is moved into the backup
// directory under a new id.
func (s *Service) restore(archivePath, backupID string, receive func() (string, error), opts RestoreOpts) (res RestoreResult, err error) {
	if !s.mu.TryLock() {
		return res, ErrOperationInProgress
	}
	// Released only when the restore is refused before the marker is written.
	// From then on the process restarts holding it, so no backup, deletion or
	// second restore can start before the process is replaced.
	pastPointOfNoReturn := false
	defer func() {
		if !pastPointOfNoReturn {
			s.mu.Unlock()
		}
	}()
	ctx := context.Background()

	upload := receive != nil
	if upload {
		if archivePath, err = receive(); err != nil {
			return res, err
		}
	}

	// 1. Validate the archive and extract it, verifying its checksums.
	if _, err := os.Stat(archivePath); errors.Is(err, fs.ErrNotExist) {
		return res, fmt.Errorf("restore %s: %w", backupID, ErrNotFound)
	}
	manifest, err := s.ValidateArchive(archivePath, false, s.maxMigration, s.minMigration)
	if err != nil {
		var incompat *IncompatibleBackupError
		var ioErr *fs.PathError
		if !errors.As(err, &incompat) && !errors.As(err, &ioErr) {
			err = fmt.Errorf("%w: %w", ErrDamagedArchive, err)
		}
		return res, fmt.Errorf("restore: validate: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "nexorious-restore-*")
	if err != nil {
		return res, fmt.Errorf("restore: create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	extracted, err := extractBackup(archivePath, filepath.Join(tmpDir, "restore"))
	if err != nil {
		return res, fmt.Errorf("restore: %w", err)
	}
	if err := verifyExtracted(extracted, manifest); err != nil {
		return res, fmt.Errorf("restore: %w: checksum verification failed: %w", ErrDamagedArchive, err)
	}
	data, err := readDatabaseRows(extracted, manifest)
	if err != nil {
		return res, fmt.Errorf("restore: %w: %w", ErrDamagedArchive, err)
	}

	// A setup-zone restore is unauthenticated: establish here, under the lock,
	// that there are no users. A count that fails counts as "users exist".
	if opts.SetupZone {
		var users int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&users); err != nil {
			slog.ErrorContext(ctx, "restore: count users", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return res, apierror.New(apierror.SetupRestoreCheckFailed).Wrap(ErrSetupCheckFailed)
		}
		if users > 0 {
			return res, apierror.New(apierror.SetupRestoreNotPending).Wrap(ErrSetupNotPending)
		}
	}

	// 2. What the restore replaces decides what it can go back to.
	current, marker, err := s.inspectDatabase(ctx)
	if err != nil {
		return res, fmt.Errorf("restore refused: %w", err)
	}

	if upload {
		if backupID, err = newBackupID(); err != nil {
			return res, err
		}
	}

	// 3. Write the marker. A database user that may not create the schema
	// cannot restore. What it says until the drop is what stays true when the
	// restore stops before it.
	marker.BackupID = backupID
	phaseBefore := marker.Phase
	if err := restoremarker.Set(ctx, s.db, marker); err != nil {
		return res, fmt.Errorf("restore refused: %w", err)
	}

	// From here on the process always ends by restarting itself, also after a
	// panic (deferred calls run while it unwinds).
	pastPointOfNoReturn = true
	res.Restarting = true
	res.BackupID = backupID
	res.MigrationVersion = manifest.MigrationVersion
	defer s.restart()
	slog.InfoContext(ctx, "restore started", "backup_id", backupID, "setup_zone", opts.SetupZone)

	if upload {
		if err := os.MkdirAll(s.backupPath, 0o750); err != nil {
			return res, fmt.Errorf("create backup dir: %w", err)
		}
		if err := moveNoReplace(archivePath, filepath.Join(s.backupPath, backupID+".tar.gz")); err != nil {
			return res, fmt.Errorf("move uploaded archive: %w", err)
		}
	}

	// 4. Maintenance mode.
	s.setMaintenance()

	// 5. Stop the start gate, the probe and River. No graceful drain.
	stopCtx, cancel := context.WithTimeout(ctx, stopTimeout)
	err = s.stopBackground(stopCtx)
	cancel()
	if err != nil {
		return res, fmt.Errorf("%w: %v", ErrBackgroundStillRunning, err)
	}

	// 6. Pre-restore backup.
	if !opts.SetupZone && current == databaseWhole {
		pid, err := s.createBackupLocked(ctx, TypePreRestore)
		if err != nil {
			return res, fmt.Errorf("pre-restore backup failed, nothing was restored: %w", err)
		}
		// The archive being restored may be an old pre-restore backup itself.
		s.pruneKindLocked(ctx, TypePreRestore, backupID)
		res.PreRestoreBackupID = pid
		marker.PreRestoreBackupID = pid
		if err := restoremarker.Set(ctx, s.db, marker); err != nil {
			return res, fmt.Errorf("nothing was restored: %w", err)
		}
	}

	// 7a. Terminate the other connections, and drop the idle ones of our own
	// pool: they were just killed.
	if s.hooks.BeforeReplace != nil {
		if err := s.hooks.BeforeReplace(ctx); err != nil {
			return res, fmt.Errorf("nothing was restored: %w", err)
		}
	}
	if err := s.terminateOthers(ctx); err != nil {
		return res, fmt.Errorf("terminate connections, nothing was restored: %w", err)
	}
	s.dropIdleConns()

	// 7b. From here until a load succeeds, public may be half-loaded.
	marker.Phase = restoremarker.PhaseRestoring
	if err := restoremarker.Set(ctx, s.db, marker); err != nil {
		return res, fmt.Errorf("nothing was restored: %w", err)
	}

	// 7c. Drop and recreate public.
	var loadErr error
	if err := dropPublic(ctx, s); err != nil {
		intact, checkErr := s.hasSchema(ctx)
		switch {
		case checkErr != nil:
			slog.ErrorContext(ctx, "restore: dropping the schema failed and whether it is still there cannot be checked; the restore marker stays at restoring",
				logging.KeyErr, err, "check_err", checkErr, logging.Cat(logging.CategoryDB))
			return res, fmt.Errorf("drop schema: %w", err)
		case intact:
			marker.Phase = phaseBefore
			if setErr := s.setMarkerRetrying(ctx, marker); setErr != nil {
				slog.ErrorContext(ctx, "restore: the schema was not dropped, but the restore marker could not be set back",
					logging.KeyErr, setErr, logging.Cat(logging.CategoryDB))
			}
			return res, fmt.Errorf("drop schema, nothing was restored: %w", err)
		default:
			loadErr = fmt.Errorf("drop schema: %w", err)
		}
	}

	// 7d, 7e. Load the backup and mark the database whole.
	if loadErr == nil {
		loadErr = s.loadAndSettle(ctx, extracted, data, marker)
	}
	if loadErr == nil {
		// 8. Migrate. A failure does not undo the restore.
		res.MigrationError = s.reinitMigrator(ctx)
		if res.MigrationError != nil {
			slog.ErrorContext(ctx, "restore: migrating the restored database failed; the next start offers the migration again",
				logging.KeyErr, res.MigrationError, logging.Cat(logging.CategoryDB))
		}
		slog.InfoContext(ctx, "restore completed", "backup_id", backupID)
		return res, nil
	}

	// 9. The load failed.
	slog.ErrorContext(ctx, "restore: loading the backup failed", logging.KeyErr, loadErr, logging.Cat(logging.CategoryDB))
	switch {
	case res.PreRestoreBackupID != "":
		if err := s.rollback(ctx, res.PreRestoreBackupID, tmpDir, marker, &res); err != nil {
			slog.ErrorContext(ctx, "restore: rolling back to the pre-restore backup failed; the restore marker stays at restoring",
				logging.KeyErr, err, "pre_restore_backup_id", res.PreRestoreBackupID, logging.Cat(logging.CategoryDB))
			return res, fmt.Errorf("restore failed: %w; rolling back to pre-restore backup %s failed too: %v", loadErr, res.PreRestoreBackupID, err)
		}
		res.RolledBack = true
		return res, fmt.Errorf("restore failed: %w (rolled back to pre-restore backup %s)", loadErr, res.PreRestoreBackupID)
	case opts.SetupZone || current == databaseEmpty:
		if err := s.resetToEmpty(ctx, marker, &res); err != nil {
			slog.ErrorContext(ctx, "restore: emptying the database after a failed restore failed; the restore marker stays at restoring",
				logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return res, fmt.Errorf("restore failed: %w; emptying the database failed too: %v", loadErr, err)
		}
		return res, fmt.Errorf("restore failed: %w (the database was left empty)", loadErr)
	default:
		return res, fmt.Errorf("restore failed with nothing to roll back to: %w", loadErr)
	}
}

// databaseCondition is what a restore finds in the database it replaces.
type databaseCondition int

const (
	databaseWhole databaseCondition = iota
	// databaseEmpty: nothing to keep, as on a new server at the migration page.
	databaseEmpty
	// databaseUnfinished: an earlier restore did not finish. A backup of it
	// would be worthless, and would push out one that is not.
	databaseUnfinished
)

// inspectDatabase reads the database's condition and returns the marker the
// restore starts with. An unfinished restore's marker stays at restoring and
// keeps naming the pre-restore backup taken before that one. A database whose
// public schema holds tables that are not Nexorious's is refused: the restore
// would drop them, and no backup holds them.
func (s *Service) inspectDatabase(ctx context.Context) (databaseCondition, restoremarker.Marker, error) {
	marker := restoremarker.Marker{Phase: restoremarker.PhaseCleanup}
	found, err := restoremarker.Read(ctx, s.db)
	if err != nil {
		return 0, marker, err
	}
	if found != nil && found.Restoring() {
		marker.Phase = restoremarker.PhaseRestoring
		marker.PreRestoreBackupID = found.PreRestoreBackupID
		return databaseUnfinished, marker, nil
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return 0, marker, err
	}
	defer func() { _ = conn.Close() }()
	_, foreign, err := readTables(ctx, conn)
	if err != nil {
		return 0, marker, err
	}
	if len(foreign) > 0 {
		return 0, marker, apierror.New(apierror.RestoreForeignTables, apierror.P("tables", strings.Join(foreign, ", ")))
	}
	migrated, err := s.hasSchema(ctx)
	if err != nil {
		return 0, marker, err
	}
	if migrated {
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM public.bun_migrations)").Scan(&migrated); err != nil {
			return 0, marker, err
		}
	}
	if migrated {
		return databaseWhole, marker, nil
	}
	return databaseEmpty, marker, nil
}

// loadAndSettle loads data into the freshly created public schema, replaces the
// cover art and the Custom covers with the ones extracted in dir, and sets the
// marker to cleanup (7d and 7e). A backup from before there were Custom covers
// leaves none.
//
// Cover copy failures are logged, not returned: the database is the source
// of truth, and a missing image must not undo an otherwise good restore.
func (s *Service) loadAndSettle(ctx context.Context, dir string, data *databaseRows, marker restoremarker.Marker) error {
	if err := loadDatabase(ctx, s, data); err != nil {
		return fmt.Errorf("load the backup: %w", err)
	}
	for _, name := range []string{"cover_art", customcover.DirName} {
		src, dst := filepath.Join(dir, name), filepath.Join(s.storagePath, name)
		if err := os.RemoveAll(dst); err != nil {
			slog.WarnContext(ctx, "restore: failed to remove the old covers", "dir", name, logging.KeyErr, err)
		}
		if _, err := os.Stat(src); err == nil {
			if _, _, err := copyDir(src, dst); err != nil {
				slog.WarnContext(ctx, "restore: failed to restore covers (best-effort)", "dir", name, logging.KeyErr, err)
			}
		}
	}
	s.dropIdleConns()

	marker.Phase = restoremarker.PhaseCleanup
	if err := s.setMarkerRetrying(ctx, marker); err != nil {
		return fmt.Errorf("mark the restored database whole: %w", err)
	}
	return nil
}

// rollback loads the pre-restore backup back (7c to 7e and 8 with it). Any
// failure before the marker is back at cleanup leaves it at restoring.
func (s *Service) rollback(ctx context.Context, preRestoreID, tmpDir string, marker restoremarker.Marker, res *RestoreResult) error {
	slog.WarnContext(ctx, "restore: rolling back to the pre-restore backup", "pre_restore_backup_id", preRestoreID)
	archivePath, err := s.GetBackupPath(preRestoreID)
	if err != nil {
		return err
	}
	extracted, err := extractBackup(archivePath, filepath.Join(tmpDir, "rollback"))
	if err != nil {
		return err
	}
	manifest, err := readManifestFromArchive(archivePath)
	if err != nil {
		return err
	}
	data, err := readDatabaseRows(extracted, manifest)
	if err != nil {
		return err
	}
	if err := dropPublic(ctx, s); err != nil {
		return fmt.Errorf("drop schema: %w", err)
	}
	if err := s.loadAndSettle(ctx, extracted, data, marker); err != nil {
		return err
	}
	res.MigrationError = s.reinitMigrator(ctx)
	return nil
}

// resetToEmpty leaves an empty database after a failed restore into one that
// was empty to begin with, so nothing is lost. After a setup-zone restore the
// migrator then migrates it, and the server comes back at the setup screen.
//
// The marker goes to cleanup before the migration, not after: while it says
// restoring, the migrator refuses to touch the database. An empty schema is a
// whole database; if the migration fails, the next start offers it again.
func (s *Service) resetToEmpty(ctx context.Context, marker restoremarker.Marker, res *RestoreResult) error {
	if err := dropPublic(ctx, s); err != nil {
		return fmt.Errorf("drop schema: %w", err)
	}
	s.dropIdleConns()
	marker.Phase = restoremarker.PhaseCleanup
	if err := s.setMarkerRetrying(ctx, marker); err != nil {
		return err
	}
	res.MigrationError = s.reinitMigrator(ctx)
	return nil
}

// setMarkerRetrying writes the marker, retrying after dropping idle
// connections: it is the write that turns a good load into a good restore.
func (s *Service) setMarkerRetrying(ctx context.Context, m restoremarker.Marker) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			s.dropIdleConns()
			time.Sleep(time.Duration(attempt) * time.Second)
		}
		if err = restoremarker.Set(ctx, s.db, m); err == nil {
			return nil
		}
		slog.WarnContext(ctx, "restore: writing the restore marker failed", "attempt", attempt+1, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
	return err
}

// hasSchema reports whether the public schema holds the app's tables, or at
// least the first thing a migration run makes there.
func (s *Service) hasSchema(ctx context.Context) (bool, error) {
	var present bool
	err := s.db.QueryRowContext(ctx, "SELECT to_regclass('public.bun_migrations') IS NOT NULL").Scan(&present)
	return present, err
}

// extractBackup extracts archivePath into destDir and returns the backup
// directory inside it.
func extractBackup(archivePath, destDir string) (string, error) {
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return "", fmt.Errorf("create extract dir: %w", err)
	}
	if err := ExtractTarGz(archivePath, destDir); err != nil {
		return "", fmt.Errorf("extract archive: %w", err)
	}
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return "", fmt.Errorf("read extracted archive: %w", err)
	}
	if len(entries) == 0 {
		return "", errors.New("empty archive")
	}
	return filepath.Join(destDir, entries[0].Name()), nil
}
