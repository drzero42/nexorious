package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/riverqueue/river"
	"github.com/robfig/cron/v3"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
)

type CheckScheduledBackupArgs struct{}

func (CheckScheduledBackupArgs) Kind() string { return "check_scheduled_backup" }

type CheckScheduledBackupWorker struct {
	river.WorkerDefaults[CheckScheduledBackupArgs]
	DB        *bun.DB
	BackupSvc *backup.Service

	// loggedMu guards loggedSlot, the schedule slot whose failure was last
	// logged above Debug.
	loggedMu   sync.Mutex
	loggedSlot time.Time
}

func (w *CheckScheduledBackupWorker) Work(ctx context.Context, _ *river.Job[CheckScheduledBackupArgs]) error {
	var cfg models.BackupConfig
	if err := w.DB.NewSelect().Model(&cfg).Where("id = 1").Scan(ctx); err != nil || cfg.ScheduleCron == "" {
		return nil
	}
	sched, err := cron.ParseStandard(cfg.ScheduleCron)
	if err != nil {
		slog.WarnContext(ctx, "check_scheduled_backup: invalid cron expression", "cron", cfg.ScheduleCron, logging.KeyErr, err)
		return nil
	}
	now := time.Now().UTC()
	if cfg.LastBackupAt != nil && now.Before(sched.Next(*cfg.LastBackupAt)) {
		return nil
	}
	id, err := w.BackupSvc.CreateBackup(ctx, backup.TypeScheduled)
	if errors.Is(err, backup.ErrOperationInProgress) {
		// Another backup, restore or deletion holds the lock: the next poll
		// retries a minute later, so this is no failure.
		slog.DebugContext(ctx, "scheduled backup deferred: a backup operation is in progress")
		return nil
	}
	if err != nil {
		// The poll runs every minute and a failure leaves last_backup_at as it
		// was, so the backup is retried every minute: log and notify once per
		// missed schedule slot, not once per attempt.
		slot := scheduleSlot(sched, now)
		w.logFailure(ctx, slot, err)
		notify.Emit(ctx, w.DB, notify.EmitParams{
			Type:     notify.TypeAdminBackupFailed,
			Scope:    notify.ScopeAdmin,
			Payload:  notify.BackupFailedPayload{Error: err.Error()},
			DedupKey: "scheduled-backup-failed:" + slot.Format(time.RFC3339),
		})
		return nil
	}
	slog.InfoContext(ctx, "scheduled backup created", "id", id)
	notify.Emit(ctx, w.DB, notify.EmitParams{
		Type:    notify.TypeAdminBackupCompleted,
		Scope:   notify.ScopeAdmin,
		Payload: notify.BackupCompletedPayload{BackupID: id},
	})
	if err := w.BackupSvc.ApplyRetention(cfg.RetentionMode, cfg.RetentionValue); err != nil {
		slog.WarnContext(ctx, "scheduled backup retention cleanup failed", logging.KeyErr, err)
	}
	if _, err := w.DB.NewRaw(
		`UPDATE backup_config SET last_backup_at = now(), updated_at = now() WHERE id = 1`,
	).Exec(context.Background()); err != nil {
		slog.ErrorContext(ctx, "check_scheduled_backup: update last_backup_at failed", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
	}
	return nil
}

// logFailure logs a failed scheduled backup: the first failure in slot at Warn
// when no client matches the database server (the health warning and the
// notification tell the admin what to do) and at Error otherwise, and every
// retry in the same slot at Debug. The slot last logged is kept in memory, so
// a restart logs the current slot's failure once more.
func (w *CheckScheduledBackupWorker) logFailure(ctx context.Context, slot time.Time, err error) {
	w.loggedMu.Lock()
	first := !slot.Equal(w.loggedSlot)
	w.loggedSlot = slot
	w.loggedMu.Unlock()

	const msg = "scheduled backup failed"
	var noClient *backup.NoClientError
	switch {
	case !first:
		slog.DebugContext(ctx, msg, logging.KeyErr, err)
	case errors.As(err, &noClient):
		slog.WarnContext(ctx, msg, logging.KeyErr, err, logging.Cat(logging.CategoryConfig))
	default:
		slog.ErrorContext(ctx, msg, logging.KeyErr, err)
	}
}

// slotLookbackStart and slotLookbackMax bound how far back scheduleSlot looks
// for a schedule time: it starts at a day and doubles up to about two years,
// enough for any schedule the UI writes (daily, weekly) and for monthly or
// yearly ones written by hand.
const (
	slotLookbackStart = 24 * time.Hour
	slotLookbackMax   = 800 * 24 * time.Hour
)

// scheduleSlot is the latest time at or before now that sched fires at: the
// slot a backup due now belongs to. It depends on the schedule alone, so it
// exists when no backup was ever made. A schedule that never fired within
// slotLookbackMax yields now truncated to the minute.
func scheduleSlot(sched cron.Schedule, now time.Time) time.Time {
	for back := slotLookbackStart; back <= slotLookbackMax; back *= 2 {
		var slot time.Time
		for t := sched.Next(now.Add(-back)); !t.After(now); t = sched.Next(t) {
			slot = t
		}
		if !slot.IsZero() {
			return slot
		}
	}
	return now.Truncate(time.Minute)
}
