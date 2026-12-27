package scheduler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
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

// A due scheduled backup that fails sends a notification and logs an error,
// each once per missed schedule slot although the poll retries every minute, and
// also when no backup was ever made. The retries log at Debug, and the failure
// in the next slot logs and notifies again.
func TestCheckScheduledBackup_FailureNotifiesAndLogsOncePerSlot(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	// A backup directory that cannot be made: a file is in its place.
	backupPath := filepath.Join(t.TempDir(), "backups")
	if err := os.WriteFile(backupPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO backup_config (id, schedule_cron) VALUES (1, '0 0 * * *')`); err != nil {
		t.Fatal(err)
	}
	w := &scheduler.CheckScheduledBackupWorker{DB: testDB, BackupSvc: backup.NewService(testDB, testConnStr, backupPath, t.TempDir(), "0.1.0")}
	logs := captureLogs(t)
	for range 3 {
		if err := w.Work(ctx, nil); err != nil {
			t.Fatalf("Work: %v", err)
		}
	}
	// Moving the schedule from midnight to noon moves the slot a backup due
	// now belongs to, as the clock reaching the next slot would.
	if _, err := testDB.ExecContext(ctx,
		`UPDATE backup_config SET schedule_cron = '0 12 * * *' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(ctx, nil); err != nil {
		t.Fatalf("Work: %v", err)
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM events WHERE type = ?`, notify.TypeAdminBackupFailed).Scan(ctx, &n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("backup-failed events = %d, want 2", n)
	}
	failed := logLines(t, logs, "scheduled backup failed")
	var levels []any
	for _, l := range failed {
		levels = append(levels, l["level"])
	}
	want := []any{"ERROR", "DEBUG", "DEBUG", "ERROR"}
	if !slices.Equal(levels, want) {
		t.Fatalf("scheduled backup failed levels = %v, want %v", levels, want)
	}
}

// A scheduled backup that finds the backup lock held (a manual backup is
// running) is retried by the next poll: it is not a failure, so it sends no
// notification and logs nothing above Debug.
func TestCheckScheduledBackup_LockHeldIsNotAFailure(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO backup_config (id, schedule_cron) VALUES (1, '0 0 * * *')`); err != nil {
		t.Fatal(err)
	}
	svc := backup.NewService(testDB, testConnStr, t.TempDir(), t.TempDir(), "0.1.0")
	w := &scheduler.CheckScheduledBackupWorker{DB: testDB, BackupSvc: svc}
	logs := captureLogs(t)
	if err := svc.Exclusive(func() error { return w.Work(ctx, nil) }); err != nil {
		t.Fatalf("Work: %v", err)
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM events WHERE type = ?`, notify.TypeAdminBackupFailed).Scan(ctx, &n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("backup-failed events = %d, want 0", n)
	}
	if len(logLines(t, logs, "scheduled backup deferred: a backup operation is in progress")) != 1 {
		t.Error("no Debug line says the scheduled backup was deferred")
	}
	for _, l := range logLines(t, logs, "") {
		if l["level"] != "DEBUG" {
			t.Errorf("logged %v at %v, want nothing above DEBUG", l["msg"], l["level"])
		}
	}
}

// captureLogs sends the default logger's output, from Debug up, to the
// returned buffer as JSON lines until the test ends.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// logLines parses the captured lines whose msg is msg, or every line when msg
// is empty.
func logLines(t *testing.T, buf *bytes.Buffer, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("parse log line %q: %v", line, err)
		}
		if msg == "" || m["msg"] == msg {
			out = append(out, m)
		}
	}
	return out
}
