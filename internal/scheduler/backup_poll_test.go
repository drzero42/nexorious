package scheduler_test

import (
	"context"
	"testing"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/scheduler"
)

func TestScheduleSlot(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		cron, now, want string
	}{
		{"30 2 * * *", "2026-12-04T10:00:00Z", "2026-12-04T02:30:00Z"},
		{"30 2 * * *", "2026-12-04T02:30:00Z", "2026-12-04T02:30:00Z"},
		{"30 2 * * *", "2026-12-04T02:29:59Z", "2026-12-03T02:30:00Z"},
		{"0 3 * * 1", "2026-12-04T10:00:00Z", "2026-11-30T03:00:00Z"}, // weekly, Monday
		{"0 0 1 1 *", "2026-12-04T10:00:00Z", "2026-01-01T00:00:00Z"}, // yearly
	}
	for _, tc := range cases {
		sched, err := cron.ParseStandard(tc.cron)
		if err != nil {
			t.Fatal(err)
		}
		if got := scheduler.ScheduleSlot(sched, at(tc.now)); !got.Equal(at(tc.want)) {
			t.Errorf("scheduleSlot(%q, %s) = %s, want %s", tc.cron, tc.now, got, tc.want)
		}
	}
}

// A due scheduled backup without a usable client fails with a notification,
// once per missed schedule slot although the poll retries every minute, and
// also when no backup was ever made.
func TestCheckScheduledBackup_NoClientNotifiesOncePerSlot(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	t.Cleanup(backup.OverrideClients())
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO backup_config (id, schedule_cron) VALUES (1, '0 0 * * *')`); err != nil {
		t.Fatal(err)
	}
	w := &scheduler.CheckScheduledBackupWorker{DB: testDB, BackupSvc: backup.NewService(testDB, testConnStr, t.TempDir(), t.TempDir(), "0.1.0")}
	for range 3 {
		if err := w.Work(ctx, nil); err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM events WHERE type = ?`, notify.TypeAdminBackupFailed).Scan(ctx, &n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("backup-failed events = %d, want 1", n)
	}
}
