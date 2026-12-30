package scheduler_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun/driver/pgdriver"

	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/loginlimit"
	"github.com/drzero42/nexorious/internal/scheduler"
)

// ---------------------------------------------------------------------------
// CleanupOldJobs
// ---------------------------------------------------------------------------

func TestCleanupOldJobs_DeletesExpiredJobs(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// Insert a job that is >30 days old and completed — should be deleted.
	_, err := testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, completed_at)
		 VALUES ('old-job-1', ?, 'export', 'manual', 'completed', 'low', now() - interval '31 days')`,
		userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert old job: %v", err)
	}

	// Insert a recent job — should remain.
	_, err = testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, completed_at)
		 VALUES ('recent-job-1', ?, 'export', 'manual', 'completed', 'low', now() - interval '1 day')`,
		userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert recent job: %v", err)
	}

	// Insert an active job with no completed_at — should never be deleted.
	_, err = testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority)
		 VALUES ('active-job-1', ?, 'import', 'manual', 'processing', 'low')`,
		userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert active job: %v", err)
	}

	scheduler.CleanupOldJobs(ctx, newTestLC(t))

	// Old job should be gone.
	var count int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE id = 'old-job-1'`).Scan(ctx, &count); err != nil {
		t.Fatalf("check old job: %v", err)
	}
	if count != 0 {
		t.Errorf("expected old job deleted, got count=%d", count)
	}

	// Recent job should remain.
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE id = 'recent-job-1'`).Scan(ctx, &count); err != nil {
		t.Fatalf("check recent job: %v", err)
	}
	if count != 1 {
		t.Errorf("expected recent job to remain, got count=%d", count)
	}

	// Active job (no completed_at) should survive cleanup.
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE id = 'active-job-1'`).Scan(ctx, &count); err != nil {
		t.Fatalf("check active job: %v", err)
	}
	if count != 1 {
		t.Errorf("expected active job to remain, got count=%d", count)
	}
}

// ---------------------------------------------------------------------------
// CleanupExpiredSessions
// ---------------------------------------------------------------------------

// The expired-session cleanup also deletes the login attempt counts whose
// window has passed, and keeps the counts still in their window.
func TestCleanupExpiredSessions_DeletesExpiredLoginFailures(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	if _, err := loginlimit.Begin(ctx, testDB, "203.0.113.1", "old-user"); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if _, err := testDB.NewRaw(`UPDATE login_failures SET window_start = now() - interval '16 minutes'`).Exec(ctx); err != nil {
		t.Fatalf("age the counts: %v", err)
	}
	if _, err := loginlimit.Begin(ctx, testDB, "203.0.113.2", "new-user"); err != nil {
		t.Fatalf("Begin: %v", err)
	}

	scheduler.CleanupExpiredSessions(ctx, testDB)

	var keys []string
	if err := testDB.NewRaw(`SELECT key FROM login_failures WHERE kind = 'address'`).Scan(ctx, &keys); err != nil {
		t.Fatalf("read counts: %v", err)
	}
	if len(keys) != 1 || keys[0] != "203.0.113.2" {
		t.Errorf("address counts left = %v, want only the one still in its window", keys)
	}
}

func TestCleanupExpiredSessions_DeletesExpiredPendingLogins(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)
	if _, err := testDB.NewRaw(`INSERT INTO pending_logins (token_hash, user_id, expires_at)
		VALUES ('old', ?, now() - interval '1 second'), ('live', ?, now() + interval '5 minutes')`, userID, userID).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	scheduler.CleanupExpiredSessions(ctx, testDB)

	var left []string
	if err := testDB.NewRaw(`SELECT token_hash FROM pending_logins`).Scan(ctx, &left); err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "live" {
		t.Errorf("pending logins left = %v, want only the live one", left)
	}
}

func TestCleanupExpiredSessions_DeletesExpiredSessions(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// Insert an expired session.
	_, err := testDB.NewRaw(
		`INSERT INTO user_sessions (id, user_id, session_id_hash, expires_at, created_at)
		 VALUES (?, ?, 'abc123hash', now() - interval '1 hour', now() - interval '2 hours')`,
		uuid.NewString(), userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert expired session: %v", err)
	}

	// Insert a valid session.
	_, err = testDB.NewRaw(
		`INSERT INTO user_sessions (id, user_id, session_id_hash, expires_at, created_at)
		 VALUES (?, ?, 'def456hash', now() + interval '1 hour', now() - interval '10 minutes')`,
		uuid.NewString(), userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert valid session: %v", err)
	}

	scheduler.CleanupExpiredSessions(ctx, testDB)

	var count int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_sessions WHERE session_id_hash = 'abc123hash'`).Scan(ctx, &count); err != nil {
		t.Fatalf("check expired session: %v", err)
	}
	if count != 0 {
		t.Errorf("expected expired session deleted, got count=%d", count)
	}

	if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_sessions WHERE session_id_hash = 'def456hash'`).Scan(ctx, &count); err != nil {
		t.Fatalf("check valid session: %v", err)
	}
	if count != 1 {
		t.Errorf("expected valid session to remain, got count=%d", count)
	}
}

// ---------------------------------------------------------------------------
// CleanupExports
// ---------------------------------------------------------------------------

func TestCleanupExports_RemovesExpiredFilesAndClearsPath(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// A real file in the exports directory, to verify it gets deleted.
	storage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storage, "exports"), 0o750); err != nil {
		t.Fatal(err)
	}
	tmpPath := filepath.Join(storage, "exports", "expired.json")
	if err := os.WriteFile(tmpPath, nil, 0o600); err != nil {
		t.Fatalf("create export file: %v", err)
	}
	var err error

	// Expired export job (>24h old).
	_, err = testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, completed_at)
		 VALUES ('job-exp-export', ?, 'export', 'manual', 'completed', 'low', ?, now() - interval '25 hours')`,
		userID, tmpPath,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert expired export: %v", err)
	}

	// Recent export job (not yet expired).
	_, err = testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, completed_at)
		 VALUES ('job-fresh-export', ?, 'export', 'manual', 'completed', 'low', '/tmp/fresh.json', now() - interval '1 hour')`,
		userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert fresh export: %v", err)
	}

	scheduler.CleanupExports(ctx, testDB, storage)

	// Temp file should have been removed.
	if _, statErr := os.Stat(tmpPath); !os.IsNotExist(statErr) {
		t.Errorf("expected temp file to be removed, but it still exists")
	}

	// file_path for expired job should be NULLed.
	var filePath *string
	if err := testDB.NewRaw(`SELECT file_path FROM jobs WHERE id = 'job-exp-export'`).Scan(ctx, &filePath); err != nil {
		t.Fatalf("read file_path: %v", err)
	}
	if filePath != nil {
		t.Errorf("expected file_path=NULL after cleanup, got %v", *filePath)
	}

	// Recent job file_path should be unchanged.
	if err := testDB.NewRaw(`SELECT file_path FROM jobs WHERE id = 'job-fresh-export'`).Scan(ctx, &filePath); err != nil {
		t.Fatalf("read fresh file_path: %v", err)
	}
	if filePath == nil {
		t.Error("expected fresh export file_path to remain intact")
	}
}

// A restore loads jobs.file_path as the Backup has it, so an expired export
// may name a file that is not an export: the cleanup clears the path and
// leaves the file (GHSA-46xx-hgx4-hg96).
func TestCleanupExports_LeavesAFileOutsideTheExportsDirectory(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)
	storage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storage, "exports"), 0o750); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(storage, "keep.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{outside, filepath.Join(storage, "exports", "..", "keep.txt")} {
		if _, err := testDB.NewRaw(
			`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, completed_at)
			 VALUES (?, ?, 'export', 'manual', 'completed', 'low', ?, now() - interval '25 hours')`,
			fmt.Sprintf("job-outside-%d", i), userID, path,
		).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}

	scheduler.CleanupExports(ctx, testDB, storage)

	if _, err := os.Stat(outside); err != nil {
		t.Errorf("the cleanup removed a file outside the exports directory: %v", err)
	}
	var left int
	if err := testDB.NewRaw(`SELECT count(*) FROM jobs WHERE file_path IS NOT NULL`).Scan(ctx, &left); err != nil || left != 0 {
		t.Errorf("jobs still naming a file = %d, %v; want 0", left, err)
	}
}

// Files in the exports directory that no Job refers to and that are older than
// a day are removed (a partial file left by a kill, or a run whose transition
// was refused); a referenced file and a recent one are kept.
func TestCleanupExports_SweepsUnreferencedFiles(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)
	storage := t.TempDir()
	dir := filepath.Join(storage, "exports")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	mk := func(name string, mtime time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return p
	}
	orphan := mk("orphan_1.json", old)
	recent := mk("recent_1.json", time.Now())
	referenced := mk("kept_1.json", old)
	if _, err := testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, completed_at)
		 VALUES ('job-kept', ?, 'export', 'nexorious', 'completed', 'normal', ?, now())`,
		userID, referenced,
	).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	scheduler.CleanupExports(ctx, testDB, storage)

	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Errorf("unreferenced old file kept")
	}
	for _, p := range []string{recent, referenced} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed: %v", filepath.Base(p), err)
		}
	}
}

// A Custom cover is removed once no game refers to it, unless it is less than
// a day old.
func TestCleanupCustomCovers(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)
	if _, err := testDB.NewRaw(`INSERT INTO games (id, title, last_updated, created_at) VALUES (99811, 'G', now(), now())`).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.NewRaw(
		`INSERT INTO user_games (id, user_id, game_id, custom_cover) VALUES ('ug-cover', ?, 99811, 'used.jpg')`, userID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	storage := t.TempDir()
	dir := filepath.Join(storage, "custom_covers")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]time.Duration{"used.jpg": 48 * time.Hour, "replaced.jpg": 48 * time.Hour, "uploading.jpg": 23 * time.Hour} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	left := func() []string {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}

	// Never during a backup, which may still have to copy a replaced cover.
	svc := backup.NewService(testDB, "", t.TempDir(), storage, "test")
	w := &scheduler.CleanupCustomCoversWorker{DB: testDB, BackupSvc: svc, StoragePath: storage}
	if err := svc.Exclusive(func() error {
		var snooze *river.JobSnoozeError
		if err := w.Work(ctx, nil); !errors.As(err, &snooze) {
			t.Errorf("Work during a backup = %v, want a snooze", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := left(); len(got) != 3 {
		t.Fatalf("files after a refused cleanup = %v, want all three", got)
	}

	if err := w.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := left(); !slices.Equal(got, []string{"uploading.jpg", "used.jpg"}) {
		t.Errorf("files left = %v, want the one in use and the recent one", got)
	}
}

// ---------------------------------------------------------------------------
// CleanupUnreferencedGames
// ---------------------------------------------------------------------------

func TestCleanupUnreferencedGames_DeletesOrphans(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// games.id is IGDB ID (plain INTEGER, not auto-generated).
	const orphanID = 99901
	const referencedID = 99902

	// Insert two games with explicit IDs.
	if _, err := testDB.NewRaw(
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'Orphan Game', now(), now())`,
		orphanID,
	).Exec(ctx); err != nil {
		t.Fatalf("insert orphan game: %v", err)
	}
	if _, err := testDB.NewRaw(
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'Referenced Game', now(), now())`,
		referencedID,
	).Exec(ctx); err != nil {
		t.Fatalf("insert referenced game: %v", err)
	}

	// Link only the second game to a user.
	if _, err := testDB.NewRaw(
		`INSERT INTO user_games (id, user_id, game_id, created_at, updated_at) VALUES (?, ?, ?, now(), now())`,
		uuid.NewString(), userID, referencedID,
	).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}

	scheduler.CleanupUnreferencedGames(ctx, testDB)

	// Orphan game should be gone.
	var exists bool
	if err := testDB.NewRaw(`SELECT EXISTS(SELECT 1 FROM games WHERE id = ?)`, orphanID).Scan(ctx, &exists); err != nil {
		t.Fatalf("check orphan game: %v", err)
	}
	if exists {
		t.Error("expected orphan game to be deleted")
	}

	// Referenced game should still exist.
	if err := testDB.NewRaw(`SELECT EXISTS(SELECT 1 FROM games WHERE id = ?)`, referencedID).Scan(ctx, &exists); err != nil {
		t.Fatalf("check referenced game: %v", err)
	}
	if !exists {
		t.Error("expected referenced game to remain")
	}
}

// A game that only an External game's match points to (a Match with no
// platform rows, skipped editions, a game removed from the library, or the gap
// between a sync's match and write stages) is referenced: the cleanup keeps it
// and the match survives (#1423).
func TestCleanupUnreferencedGames_KeepsMatchedGames(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// The orphan shows the statement ran: a query that tried to delete the
	// matched game too would fail on the foreign key and delete nothing.
	const matchedID, orphanID = 99903, 99906
	for _, id := range []int{matchedID, orphanID} {
		if _, err := testDB.NewRaw(
			`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'G', now(), now())`, id,
		).Exec(ctx); err != nil {
			t.Fatalf("insert game %d: %v", id, err)
		}
	}
	egID := egtest.Insert(t, testDB, egtest.Game{
		UserID: userID, ExternalID: "123", Title: "Matched Game", ResolvedIGDBID: matchedID,
	})

	scheduler.CleanupUnreferencedGames(ctx, testDB)

	var exists bool
	if err := testDB.NewRaw(`SELECT EXISTS(SELECT 1 FROM games WHERE id = ?)`, matchedID).Scan(ctx, &exists); err != nil {
		t.Fatalf("check game: %v", err)
	}
	if !exists {
		t.Error("expected the matched game to remain")
	}
	if err := testDB.NewRaw(`SELECT EXISTS(SELECT 1 FROM games WHERE id = ?)`, orphanID).Scan(ctx, &exists); err != nil {
		t.Fatalf("check orphan: %v", err)
	}
	if exists {
		t.Error("expected the orphan game to be deleted")
	}
	var resolved *int32
	if err := testDB.NewRaw(`SELECT resolved_igdb_id FROM external_games WHERE id = ?`, egID).Scan(ctx, &resolved); err != nil {
		t.Fatalf("read match: %v", err)
	}
	if resolved == nil || *resolved != matchedID {
		t.Errorf("match = %v, want %d", resolved, matchedID)
	}
}

// Deleting a referenced game fails rather than clearing the External game's
// match or deleting the user game. This is what keeps a cleanup that races a
// sync from losing what the sync just committed (#1423).
func TestGamesForeignKeys_RefuseDeletingReferencedGames(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	const matchedID, ownedID = 99904, 99905
	for _, id := range []int{matchedID, ownedID} {
		if _, err := testDB.NewRaw(
			`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, 'G', now(), now())`, id,
		).Exec(ctx); err != nil {
			t.Fatalf("insert game %d: %v", id, err)
		}
	}
	egtest.Insert(t, testDB, egtest.Game{
		UserID: userID, ExternalID: "123", Title: "G", ResolvedIGDBID: matchedID,
	})
	if _, err := testDB.NewRaw(
		`INSERT INTO user_games (id, user_id, game_id, created_at, updated_at) VALUES (?, ?, ?, now(), now())`,
		uuid.NewString(), userID, ownedID,
	).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}

	for _, id := range []int{matchedID, ownedID} {
		_, err := testDB.NewRaw(`DELETE FROM games WHERE id = ?`, id).Exec(ctx)
		var pgErr pgdriver.Error
		if !errors.As(err, &pgErr) || pgErr.Field('C') != "23503" {
			t.Errorf("delete game %d: err = %v, want a foreign-key violation", id, err)
		}
	}
}

// ---------------------------------------------------------------------------
// CheckPendingSyncs
// ---------------------------------------------------------------------------

func TestCheckPendingSyncs_OverdueSyncDispatched(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// Insert an overdue daily sync config.
	configID := uuid.NewString()
	lastSynced := time.Now().UTC().Add(-2 * 24 * time.Hour) // 2 days ago
	_, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency, last_synced_at)
		 VALUES (?, ?, 'steam', 'stored', 'daily', ?)`,
		configID, userID, lastSynced,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	// A pending sync job should have been inserted.
	var count int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND source = 'steam' AND status = 'pending'`,
		userID,
	).Scan(ctx, &count); err != nil {
		t.Fatalf("count sync jobs: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 pending sync job, got %d", count)
	}
}

func TestCheckPendingSyncs_NotOverdue_NotDispatched(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// Synced 1 hour ago — not overdue for daily frequency.
	configID := uuid.NewString()
	lastSynced := time.Now().UTC().Add(-1 * time.Hour)
	_, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency, last_synced_at)
		 VALUES (?, ?, 'steam', 'stored', 'daily', ?)`,
		configID, userID, lastSynced,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	var count int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync'`, userID).Scan(ctx, &count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 sync jobs for non-overdue sync, got %d", count)
	}
}

func TestCheckPendingSyncs_NeverSynced_Dispatched(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// last_synced_at is NULL (never synced) — should always dispatch.
	configID := uuid.NewString()
	_, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency)
		 VALUES (?, ?, 'steam', 'stored', 'weekly')`,
		configID, userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	var count int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND status = 'pending'`,
		userID,
	).Scan(ctx, &count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 pending sync job for never-synced config, got %d", count)
	}
}

func TestCheckPendingSyncs_AlreadyRunning_NotDuplicated(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// Insert an overdue config.
	configID := uuid.NewString()
	lastSynced := time.Now().UTC().Add(-2 * 24 * time.Hour)
	_, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency, last_synced_at)
		 VALUES (?, ?, 'steam', 'stored', 'daily', ?)`,
		configID, userID, lastSynced,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	// Pre-insert a processing sync job — should prevent a second dispatch.
	_, err = testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority)
		 VALUES (?, ?, 'sync', 'steam', 'processing', 'low')`,
		uuid.NewString(), userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert running job: %v", err)
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	var count int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync'`, userID).Scan(ctx, &count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 1 {
		t.Errorf("expected exactly 1 sync job (no duplicate), got %d", count)
	}
}

func TestCheckPendingSyncs_ManualFrequency_Skipped(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	// manual frequency — should never be auto-dispatched.
	configID := uuid.NewString()
	_, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency)
		 VALUES (?, ?, 'steam', 'stored', 'manual')`,
		configID, userID,
	).Exec(ctx)
	if err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	var count int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync'`, userID).Scan(ctx, &count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 sync jobs for manual frequency, got %d", count)
	}
}

// TestCheckPendingSyncs_SkipsStoresThatCannotSync checks that a due store
// with no stored sign-in, or one this server cannot reach (Amazon Games with
// no nile), gets no Job and keeps its frequency (#1488).
func TestCheckPendingSyncs_SkipsStoresThatCannotSync(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := insertUser(t, ctx, nil)

	for _, row := range []struct {
		storefront string
		creds      *string
	}{
		{"steam", nil},
		{"amazon-games", new("stored")},
	} {
		if _, err := testDB.NewRaw(
			`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency)
			 VALUES (?, ?, ?, ?, 'daily')`,
			uuid.NewString(), userID, row.storefront, row.creds,
		).Exec(ctx); err != nil {
			t.Fatalf("insert sync config: %v", err)
		}
	}

	w := newCheckPendingSyncsWorker(t)
	_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

	var jobs int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync'`, userID).Scan(ctx, &jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 0 {
		t.Errorf("sync jobs = %d, want 0", jobs)
	}
	var daily int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_sync_configs WHERE user_id = ? AND frequency = 'daily'`, userID).Scan(ctx, &daily); err != nil {
		t.Fatalf("count configs: %v", err)
	}
	if daily != 2 {
		t.Errorf("configs still daily = %d, want 2", daily)
	}
}

// TestCheckPendingSyncs_BacksOffAfterFailures checks the retry delay after
// failed syncs (#1344): 15 minutes after the first failure, doubling per
// failure, capped at the sync interval. Failures from before the last
// successful fetch do not count, even after Reset sync data has cleared
// last_synced_at (#1405).
func TestCheckPendingSyncs_BacksOffAfterFailures(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		frequency  string
		lastSynced time.Duration   // ago
		failedAgo  []time.Duration // completed_at of each failed sync, ago
		reset      bool            // Reset sync data has cleared last_synced_at
		wantSync   bool
	}{
		{"first failure, inside 15 min", "daily", 48 * time.Hour, []time.Duration{10 * time.Minute}, false, false},
		{"first failure, past 15 min", "daily", 48 * time.Hour, []time.Duration{20 * time.Minute}, false, true},
		{"third failure, inside 1 h", "daily", 48 * time.Hour, []time.Duration{3 * time.Hour, 2 * time.Hour, 50 * time.Minute}, false, false},
		{"third failure, past 1 h", "daily", 48 * time.Hour, []time.Duration{3 * time.Hour, 2 * time.Hour, 70 * time.Minute}, false, true},
		{"many failures, daily cap not reached", "daily", 72 * time.Hour, repeatAgo(10, 23*time.Hour), false, false},
		{"many failures, hourly cap reached", "hourly", 72 * time.Hour, repeatAgo(10, 61*time.Minute), false, true},
		{"failures before the last success", "daily", 48 * time.Hour, []time.Duration{50 * time.Hour, 49 * time.Hour}, false, true},
		{"failure before the last success, then a reset", "daily", 5 * time.Minute, []time.Duration{10 * time.Minute}, true, true},
		{"failure after the last success, then a reset", "daily", 48 * time.Hour, []time.Duration{10 * time.Minute}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := insertUser(t, ctx, nil)
			now := time.Now().UTC()
			lastFetched := now.Add(-tc.lastSynced)
			var lastSynced *time.Time
			if !tc.reset {
				lastSynced = &lastFetched
			}
			if _, err := testDB.NewRaw(
				`INSERT INTO user_sync_configs (id, user_id, storefront, storefront_credentials, frequency, last_synced_at, last_fetched_at)
				 VALUES (?, ?, 'steam', 'stored', ?, ?, ?)`,
				uuid.NewString(), userID, tc.frequency, lastSynced, lastFetched,
			).Exec(ctx); err != nil {
				t.Fatalf("insert sync config: %v", err)
			}
			for _, ago := range tc.failedAgo {
				if _, err := testDB.NewRaw(
					`INSERT INTO jobs (id, user_id, job_type, source, status, priority, error_message, created_at, completed_at)
					 VALUES (?, ?, 'sync', 'steam', 'failed', 'low', 'storefront unavailable', ?, ?)`,
					uuid.NewString(), userID, now.Add(-ago-time.Minute), now.Add(-ago),
				).Exec(ctx); err != nil {
					t.Fatalf("insert failed job: %v", err)
				}
			}

			w := newCheckPendingSyncsWorker(t)
			_ = w.Work(ctx, &river.Job[scheduler.CheckPendingSyncsArgs]{})

			var pending int
			if err := testDB.NewRaw(
				`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND status = 'pending'`, userID,
			).Scan(ctx, &pending); err != nil {
				t.Fatalf("count pending jobs: %v", err)
			}
			if got := pending == 1; got != tc.wantSync {
				t.Errorf("sync started = %v, want %v", got, tc.wantSync)
			}
		})
	}
}

// repeatAgo returns n completion offsets, the newest newest ago and each
// earlier one an hour before the next.
func repeatAgo(n int, newest time.Duration) []time.Duration {
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = newest + time.Duration(n-1-i)*time.Hour
	}
	return out
}

// ---------------------------------------------------------------------------
// BuildPeriodicJobs — guard branches for invalid config durations
// ---------------------------------------------------------------------------

func TestBuildPeriodicJobs_InvalidMetadataRefreshInterval_DefaultsTo24h(t *testing.T) {
	cfg := &config.Config{MetadataRefreshInterval: "not-a-duration"}
	// Should not panic; falls back to 24h.
	jobs := scheduler.BuildPeriodicJobs(cfg)
	if len(jobs) == 0 {
		t.Fatal("expected non-empty periodic jobs slice")
	}
}
