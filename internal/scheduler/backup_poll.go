package scheduler

import (
	"context"
	"log/slog"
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
	id, err := w.BackupSvc.CreateBackup(ctx, "scheduled")
	if err != nil {
		slog.ErrorContext(ctx, "scheduled backup failed", logging.KeyErr, err)
		// The poll runs every minute and a failure leaves last_backup_at as it
		// was, so the backup is retried every minute: notify once per missed
		// schedule slot, not once per attempt.
		notify.Emit(ctx, w.DB, notify.EmitParams{
			Type:     notify.TypeAdminBackupFailed,
			Scope:    notify.ScopeAdmin,
			Payload:  notify.BackupFailedPayload{Error: err.Error()},
			DedupKey: "scheduled-backup-failed:" + scheduleSlot(sched, now).Format(time.RFC3339),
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
