package scheduler

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/exportfile"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/loginlimit"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/twofactor"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// ── CleanupOldJobs ─────────────────────────────────────────────────────────────

type CleanupOldJobsArgs struct{}

func (CleanupOldJobsArgs) Kind() string { return "cleanup_old_jobs" }

type CleanupOldJobsWorker struct {
	river.WorkerDefaults[CleanupOldJobsArgs]
	LC *joblifecycle.Module
}

func (w *CleanupOldJobsWorker) Work(ctx context.Context, _ *river.Job[CleanupOldJobsArgs]) error {
	CleanupOldJobs(ctx, w.LC)
	return nil
}

// ── CleanupExports ─────────────────────────────────────────────────────────────

type CleanupExportsArgs struct{}

func (CleanupExportsArgs) Kind() string { return "cleanup_exports" }

type CleanupExportsWorker struct {
	river.WorkerDefaults[CleanupExportsArgs]
	DB          *bun.DB
	StoragePath string
}

func (w *CleanupExportsWorker) Work(ctx context.Context, _ *river.Job[CleanupExportsArgs]) error {
	CleanupExports(ctx, w.DB, w.StoragePath)
	return nil
}

// ── CleanupCustomCovers ───────────────────────────────────────────────────────

type CleanupCustomCoversArgs struct{}

func (CleanupCustomCoversArgs) Kind() string { return "cleanup_custom_covers" }

type CleanupCustomCoversWorker struct {
	river.WorkerDefaults[CleanupCustomCoversArgs]
	DB          *bun.DB
	BackupSvc   *backup.Service
	StoragePath string
}

// Work runs CleanupCustomCovers under the backup lock: a running backup holds
// the rows as they were when it began, and may still have to copy a cover that
// has since been replaced. While the lock is held the job waits and tries again.
func (w *CleanupCustomCoversWorker) Work(ctx context.Context, _ *river.Job[CleanupCustomCoversArgs]) error {
	err := w.BackupSvc.Exclusive(func() error {
		CleanupCustomCovers(ctx, w.DB, w.StoragePath)
		return nil
	})
	if errors.Is(err, backup.ErrOperationInProgress) {
		return river.JobSnooze(10 * time.Minute)
	}
	return err
}

// ── CleanupUnreferencedGames ──────────────────────────────────────────────────

type CleanupUnreferencedGamesArgs struct{}

func (CleanupUnreferencedGamesArgs) Kind() string { return "cleanup_unreferenced_games" }

type CleanupUnreferencedGamesWorker struct {
	river.WorkerDefaults[CleanupUnreferencedGamesArgs]
	DB *bun.DB
}

func (w *CleanupUnreferencedGamesWorker) Work(ctx context.Context, _ *river.Job[CleanupUnreferencedGamesArgs]) error {
	CleanupUnreferencedGames(ctx, w.DB)
	return nil
}

// ── CleanupExpiredSessions ────────────────────────────────────────────────────

type CleanupExpiredSessionsArgs struct{}

func (CleanupExpiredSessionsArgs) Kind() string { return "cleanup_expired_sessions" }

type CleanupExpiredSessionsWorker struct {
	river.WorkerDefaults[CleanupExpiredSessionsArgs]
	DB *bun.DB
}

func (w *CleanupExpiredSessionsWorker) Work(ctx context.Context, _ *river.Job[CleanupExpiredSessionsArgs]) error {
	CleanupExpiredSessions(ctx, w.DB)
	return nil
}

// ── CheckPendingSyncs ─────────────────────────────────────────────────────────

type CheckPendingSyncsArgs struct{}

func (CheckPendingSyncsArgs) Kind() string { return "check_pending_syncs" }

// CheckPendingSyncsWorker starts the due syncs of the stores whose frequency
// is not manual. A store that cannot be synced (disabled on this server, or
// with no stored sign-in) is skipped and keeps its frequency, so its scheduled
// syncs resume once it can.
type CheckPendingSyncsWorker struct {
	river.WorkerDefaults[CheckPendingSyncsArgs]
	DB *bun.DB
	LC *joblifecycle.Module
	// Connections says which stores can be synced.
	Connections *storefront.Connections
}

func (w *CheckPendingSyncsWorker) Work(ctx context.Context, _ *river.Job[CheckPendingSyncsArgs]) error {
	configs, err := w.Connections.Schedulable(ctx, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("frequency != ?", enum.SyncManual)
	})
	if err != nil {
		slog.ErrorContext(ctx, "CheckPendingSyncs: query configs", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return nil
	}

	now := time.Now().UTC()

	for _, cfg := range configs {
		// Each config is one user's store: what this iteration logs, and
		// what the lifecycle logs while creating its Job, carries that user.
		ctx := logging.WithUserID(ctx, cfg.UserID)
		interval, known := cfg.Frequency.Interval()
		needsSync := false
		if cfg.LastSyncedAt == nil {
			needsSync = true
		} else if known {
			needsSync = now.Sub(*cfg.LastSyncedAt) >= interval
		}

		if !needsSync {
			continue
		}
		if !known {
			interval = 24 * time.Hour
		}
		if wait, backingOff := storefront.Backoff(ctx, w.DB, cfg, interval, now); backingOff {
			slog.DebugContext(ctx, "CheckPendingSyncs: store is failing; backing off", logging.KeySource, cfg.Storefront, "retry_in", wait.Round(time.Second))
			continue
		}

		// The module's duplicate check, under the (sync, storefront, user)
		// lock the manual trigger shares: an active sync is left alone.
		if _, err := w.LC.CreateWithDispatch(ctx, joblifecycle.NewJob{
			UserID: cfg.UserID, JobType: models.JobTypeSync, Source: cfg.Storefront, Priority: models.JobPriorityLow,
		}); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.ErrorContext(ctx, "CheckPendingSyncs: create job", logging.Cat(logging.CategoryDB), logging.KeyErr, err, logging.KeySource, cfg.Storefront)
		}
	}
	return nil
}

// ── CleanupDiff ──────────────────────────────────────────────────────────────

type CleanupDiffArgs struct {
	RetentionDays int `json:"retention_days"`
}

// Kind is the name River stores queued jobs under; changing it would leave
// jobs queued under the old name without a worker.
func (CleanupDiffArgs) Kind() string { return "cleanup_changes" }

type CleanupDiffWorker struct {
	river.WorkerDefaults[CleanupDiffArgs]
	DB *bun.DB
}

// Work deletes the Diff rows older than the retention period.
func (w *CleanupDiffWorker) Work(ctx context.Context, job *river.Job[CleanupDiffArgs]) error {
	n, err := jobdiff.DeleteOlderThan(ctx, w.DB, job.Args.RetentionDays)
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete old diff rows", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return nil
	}
	if n > 0 {
		slog.InfoContext(ctx, "cleanup: deleted old diff rows", "count", n)
	}
	return nil
}

// ── BuildPeriodicJobs ─────────────────────────────────────────────────────────

// mustCron parses a standard cron expression and panics on error.
// Used only at startup with hard-coded expressions.
func mustCron(expr string) cron.Schedule {
	s, err := cron.ParseStandard(expr)
	if err != nil {
		panic("scheduler: invalid cron expression " + expr + ": " + err.Error())
	}
	return s
}

// MaintenanceJobKinds returns the River job kinds for periodic, system-scheduled
// maintenance jobs. Their routine successful completions are logged at Debug by
// logging.WorkerMiddleware so they don't drown out user-initiated job outcomes.
func MaintenanceJobKinds() []string {
	return []string{
		CheckForUpdatesArgs{}.Kind(),
		CheckScheduledBackupArgs{}.Kind(),
		CleanupOldJobsArgs{}.Kind(),
		CleanupExportsArgs{}.Kind(),
		CleanupCustomCoversArgs{}.Kind(),
		CleanupUnreferencedGamesArgs{}.Kind(),
		CleanupExpiredSessionsArgs{}.Kind(),
		CheckPendingSyncsArgs{}.Kind(),
		CheckPendingPriceChecksArgs{}.Kind(),
		CleanupDiffArgs{}.Kind(),
		joblifecycle.RecoveryArgs{}.Kind(),
	}
}

// BuildPeriodicJobs returns the list of River periodic jobs for the scheduler.
// staleThreshold is passed from config (already parsed).
func BuildPeriodicJobs(cfg *config.Config) []*river.PeriodicJob {
	interval, err := time.ParseDuration(cfg.MetadataRefreshInterval)
	if err != nil {
		slog.Warn("scheduler: invalid METADATA_REFRESH_INTERVAL, defaulting to 24h",
			"value", cfg.MetadataRefreshInterval, logging.KeyErr, err)
		interval = 24 * time.Hour
	}

	jobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			mustCron("0 3 * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupOldJobsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("0 4 * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupExportsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("30 4 * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupCustomCoversArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("0 5 * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupUnreferencedGamesArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("*/30 * * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupExpiredSessionsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("*/15 * * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CheckPendingSyncsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("*/15 * * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CheckPendingPriceChecksArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		// The Job lifecycle's recovery rule, for the kinds on the module
		// (startup runs it once more before River starts).
		river.NewPeriodicJob(
			mustCron("*/5 * * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return joblifecycle.RecoveryArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("0 2 * * *"),
			func() (river.JobArgs, *river.InsertOpts) {
				return CleanupDiffArgs{RetentionDays: cfg.SyncHistoryRetentionDays}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(interval),
			func() (river.JobArgs, *river.InsertOpts) { return tasks.MetadataRefreshDispatchArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Minute),
			func() (river.JobArgs, *river.InsertOpts) { return CheckScheduledBackupArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			mustCron("0 5 * * *"),
			func() (river.JobArgs, *river.InsertOpts) {
				return notify.PruneEventsArgs{RetentionDays: cfg.NotifyEventsRetentionDays}, nil
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
	}

	if cfg.UpdateCheckEnabled {
		// Unlike the other periodic jobs, RunOnStart is true so the sidebar
		// notice appears shortly after boot; the per-release dedup key keeps
		// the admin notification at once per release regardless.
		jobs = append(jobs, river.NewPeriodicJob(
			mustCron("0 */6 * * *"),
			func() (river.JobArgs, *river.InsertOpts) { return CheckForUpdatesArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		))
	}

	return jobs
}

// ── Standalone worker functions ────────────────────────────────────────────────

// jobRetention is how long an ended Job is kept after it completed.
const jobRetention = 30 * 24 * time.Hour

// CleanupOldJobs deletes ended Jobs completed longer ago than jobRetention,
// through the lifecycle module (items and changes go by CASCADE).
func CleanupOldJobs(ctx context.Context, lc *joblifecycle.Module) {
	rows, err := lc.DeleteEndedBefore(ctx, time.Now().Add(-jobRetention))
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete old jobs", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return
	}
	if rows > 0 {
		slog.InfoContext(ctx, "cleanup: deleted old jobs", "count", rows)
	}
}

// orphanAge is how old a file in storage that nothing in the database refers
// to must be before a sweep removes it: older than any export can run, or any
// upload can take to be recorded.
const orphanAge = 24 * time.Hour

// CleanupExports deletes expired export files (>24h) and clears their
// file_path, then removes files in the exports directory that no Job refers
// to and that are older than a day: a partial file left by a kill, or the file
// of a run whose transition was refused after its writer could no longer tell
// whether it had committed.
func CleanupExports(ctx context.Context, db *bun.DB, storagePath string) {
	cleanupExpiredExports(ctx, db, storagePath)
	if storagePath != "" {
		sweepDir(ctx, exportfile.Dir(storagePath), "export files", func() ([]string, error) {
			var paths []string
			err := db.NewRaw(
				`SELECT file_path FROM jobs WHERE job_type = ? AND file_path IS NOT NULL`, models.JobTypeExport,
			).Scan(ctx, &paths)
			return paths, err
		})
	}
}

// CleanupCustomCovers removes the Custom covers no user game refers to and
// that are older than a day: replaced or removed ones, and those whose game or
// user was deleted.
func CleanupCustomCovers(ctx context.Context, db *bun.DB, storagePath string) {
	sweepDir(ctx, customcover.Dir(storagePath), "custom covers", func() ([]string, error) {
		var names []string
		if err := db.NewRaw(`SELECT custom_cover FROM user_games WHERE custom_cover IS NOT NULL`).Scan(ctx, &names); err != nil {
			return nil, err
		}
		for i, name := range names {
			names[i] = customcover.Path(storagePath, name)
		}
		return names, nil
	})
}

// cleanupExpiredExports removes the files of exports that completed more than
// a day ago and clears their file_path. A path that is not in the exports
// directory is cleared and nothing is removed.
func cleanupExpiredExports(ctx context.Context, db *bun.DB, storagePath string) {
	var jobs []struct {
		ID       string  `bun:"id"`
		FilePath *string `bun:"file_path"`
	}
	err := db.NewRaw(`
		SELECT id, file_path FROM jobs
		WHERE job_type = ? AND status = ?
		  AND file_path IS NOT NULL AND completed_at < now() - interval '24 hours'`,
		models.JobTypeExport, models.JobStatusCompleted,
	).Scan(ctx, &jobs)
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to query expired exports", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	for _, j := range jobs {
		if j.FilePath != nil {
			if err := exportfile.Remove(storagePath, *j.FilePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				slog.WarnContext(ctx, "cleanup: failed to remove export file", "path", *j.FilePath, logging.KeyErr, err)
			}
		}
	}

	ids := make([]string, len(jobs))
	for i, j := range jobs {
		ids[i] = j.ID
	}
	if _, err := db.NewRaw(
		`UPDATE jobs SET file_path = NULL WHERE id IN (?)`,
		bun.List(ids),
	).Exec(ctx); err != nil {
		slog.ErrorContext(ctx, "cleanup: clear expired export file_paths failed", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
	}
	slog.InfoContext(ctx, "cleanup: cleaned expired exports", "count", len(jobs))
}

// sweepDir removes the files in dir that are older than orphanAge and not among
// the paths referenced returns. what names them in the log.
func sweepDir(ctx context.Context, dir, what string, referenced func() ([]string, error)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.WarnContext(ctx, "cleanup: read directory of "+what, "path", dir, logging.KeyErr, err)
		}
		return
	}
	paths, err := referenced()
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: query the paths of "+what, logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return
	}
	keep := make(map[string]bool, len(paths))
	for _, p := range paths {
		keep[filepath.Clean(p)] = true
	}
	removed := 0
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if keep[path] {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < orphanAge {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			slog.WarnContext(ctx, "cleanup: remove unreferenced file", "path", path, logging.KeyErr, err)
			continue
		}
		removed++
	}
	if removed > 0 {
		slog.InfoContext(ctx, "cleanup: removed unreferenced "+what, "count", removed)
	}
}

// CleanupUnreferencedGames runs igdbgame.DeleteUnreferenced and logs the
// outcome. A foreign-key violation means a game gained a reference while it
// ran; the next run deletes whatever is still unreferenced.
func CleanupUnreferencedGames(ctx context.Context, db *bun.DB) {
	rows, err := igdbgame.DeleteUnreferenced(ctx, db)
	if isForeignKeyViolation(err) {
		slog.InfoContext(ctx, "cleanup: a game gained a reference during the unreferenced-games cleanup; retrying on the next run", logging.KeyErr, err)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete unreferenced games", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return
	}
	if rows > 0 {
		slog.InfoContext(ctx, "cleanup: deleted unreferenced games", "count", rows)
	}
}

func isForeignKeyViolation(err error) bool {
	var pgErr pgdriver.Error
	return errors.As(err, &pgErr) && pgErr.Field('C') == "23503"
}

// CleanupExpiredSessions deletes expired user_sessions rows, the login attempt
// counts whose window has passed (internal/loginlimit) and the expired pending
// logins (internal/twofactor).
func CleanupExpiredSessions(ctx context.Context, db *bun.DB) {
	if n, err := loginlimit.DeleteExpired(ctx, db); err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete expired login attempt counts", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
	} else if n > 0 {
		slog.InfoContext(ctx, "cleanup: deleted expired login attempt counts", "count", n)
	}

	if n, err := twofactor.DeleteExpired(ctx, db); err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete expired pending logins", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
	} else if n > 0 {
		slog.InfoContext(ctx, "cleanup: deleted expired pending logins", "count", n)
	}

	result, err := db.NewRaw(
		`DELETE FROM user_sessions WHERE expires_at < now()`,
	).Exec(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "cleanup: failed to delete expired sessions", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return
	}
	rows, _ := result.RowsAffected() //nolint:errcheck // RowsAffected never errors for the pq driver; count is advisory
	if rows > 0 {
		slog.InfoContext(ctx, "cleanup: deleted expired sessions", "count", rows)
	}
}
