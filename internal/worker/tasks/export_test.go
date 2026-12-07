package tasks_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

func TestExportJSON_Task(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	tmpDir := t.TempDir()

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	// Insert a game.
	releaseDate := time.Date(2020, 3, 15, 0, 0, 0, 0, time.UTC)
	game := &models.Game{
		ID:          42000,
		Title:       "Export Test Game",
		ReleaseDate: &releaseDate,
		LastUpdated: time.Now().UTC(),
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(game).Exec(ctx); err != nil {
		t.Fatalf("insert game: %v", err)
	}

	// Insert a user_game.
	rating := int32(8)
	status := enum.PlayStatusCompleted
	ug := &models.UserGame{
		ID:             uuid.NewString(),
		UserID:         userID,
		GameID:         42000,
		PlayStatus:     &status,
		PersonalRating: &rating,
		IsLoved:        true,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(ug).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}

	// Create export job.
	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")

	// Build and run the worker.
	w := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: jobID})); err != nil {
		t.Fatalf("worker returned error: %v", err)
	}

	// ── Verify Job is completed ────────────────────────────────────────────
	var job models.Job
	if err := testDB.NewSelect().Model(&job).Where("id = ?", jobID).Scan(ctx); err != nil {
		t.Fatalf("load job: %v", err)
	}
	if job.Status != models.JobStatusCompleted {
		t.Errorf("job.Status = %q, want %q", job.Status, models.JobStatusCompleted)
	}
	if job.CompletedAt == nil {
		t.Error("job.CompletedAt should be set")
	}
	if job.StartedAt == nil {
		t.Error("job.StartedAt should be set")
	}
	if job.FilePath == nil || *job.FilePath == "" {
		t.Fatal("job.FilePath should be set")
	}

	// ── Verify the file exists ─────────────────────────────────────────────
	filePath := *job.FilePath
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.Fatalf("export file not found at %q", filePath)
	}

	// ── Verify JSON content ────────────────────────────────────────────────
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read export file: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal export JSON: %v", err)
	}

	if payload["format"] != "nexorious-library" {
		t.Errorf("format = %v, want nexorious-library", payload["format"])
	}
	if payload["version"] != "2.1" {
		t.Errorf("version = %v, want 2.1", payload["version"])
	}
	if payload["exported_at"] == nil || payload["exported_at"] == "" {
		t.Errorf("exported_at should be set, got %v", payload["exported_at"])
	}
	games, _ := payload["games"].([]any)
	if len(games) != 1 {
		t.Fatalf("games count = %d, want 1", len(games))
	}

	g, _ := games[0].(map[string]any)
	if g["title"] != "Export Test Game" {
		t.Errorf("games[0].title = %v, want 'Export Test Game'", g["title"])
	}
	if g["play_status"] != "completed" {
		t.Errorf("games[0].play_status = %v, want 'completed'", g["play_status"])
	}
	if g["is_loved"] != true {
		t.Errorf("games[0].is_loved = %v, want true", g["is_loved"])
	}
	igdbID, _ := g["igdb_id"].(float64)
	if int(igdbID) == 0 {
		t.Errorf("games[0].igdb_id = %v, want non-zero", g["igdb_id"])
	}
	if _, ok := g["release_year"]; ok {
		t.Errorf("games[0].release_year should not be present in v2.0, got %v", g["release_year"])
	}

	// File must be inside the exports/ subdir of tmpDir.
	if !strings.HasPrefix(filePath, filepath.Join(tmpDir, "exports")) {
		t.Errorf("file path %q not under %q", filePath, filepath.Join(tmpDir, "exports"))
	}
}

func TestExportCSV_Task(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	tmpDir := t.TempDir()

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	// Insert a game.
	game := &models.Game{
		ID:          43000,
		Title:       "CSV Export Game",
		LastUpdated: time.Now().UTC(),
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(game).Exec(ctx); err != nil {
		t.Fatalf("insert game: %v", err)
	}

	// Insert a user_game.
	rating := int32(7)
	status := enum.PlayStatusInProgress
	ug := &models.UserGame{
		ID:             uuid.NewString(),
		UserID:         userID,
		GameID:         43000,
		PlayStatus:     &status,
		PersonalRating: &rating,
		IsLoved:        false,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(ug).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}

	// Create export job.
	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "csv")

	// Build and run the worker.
	w := &tasks.ExportCSVWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportCSVArgs{JobID: jobID})); err != nil {
		t.Fatalf("worker returned error: %v", err)
	}

	// ── Verify Job is completed ────────────────────────────────────────────
	var job models.Job
	if err := testDB.NewSelect().Model(&job).Where("id = ?", jobID).Scan(ctx); err != nil {
		t.Fatalf("load job: %v", err)
	}
	if job.Status != models.JobStatusCompleted {
		t.Errorf("job.Status = %q, want %q", job.Status, models.JobStatusCompleted)
	}
	if job.CompletedAt == nil {
		t.Error("job.CompletedAt should be set")
	}
	if job.FilePath == nil || *job.FilePath == "" {
		t.Fatal("job.FilePath should be set")
	}

	// ── Verify the CSV file ────────────────────────────────────────────────
	data, err := os.ReadFile(*job.FilePath)
	if err != nil {
		t.Fatalf("read CSV file: %v", err)
	}

	r := csv.NewReader(strings.NewReader(string(data)))
	records, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}

	// Should have header + 1 data row.
	if len(records) != 2 {
		t.Fatalf("CSV rows = %d, want 2 (header + 1 data)", len(records))
	}

	// Verify header columns.
	wantHeaders := []string{
		"title", "igdb_id", "play_status", "personal_rating", "is_loved",
		"hours_played", "personal_notes", "platforms", "tags",
		"created_at", "updated_at",
	}
	for i, h := range wantHeaders {
		if i >= len(records[0]) {
			t.Errorf("header missing column %q at index %d", h, i)
			continue
		}
		if records[0][i] != h {
			t.Errorf("header[%d] = %q, want %q", i, records[0][i], h)
		}
	}

	// Verify data row.
	row := records[1]
	if row[0] != "CSV Export Game" {
		t.Errorf("title = %q, want 'CSV Export Game'", row[0])
	}
	if row[1] != "43000" {
		t.Errorf("igdb_id = %q, want '43000'", row[1])
	}
	if row[2] != "in_progress" {
		t.Errorf("play_status = %q, want 'in_progress'", row[2])
	}
	if row[3] != "7" {
		t.Errorf("personal_rating = %q, want '7'", row[3])
	}
	if row[4] != "false" {
		t.Errorf("is_loved = %q, want 'false'", row[4])
	}
}

// TestExport_JobNotFound exercises the "load job not found" path for both export
// workers; each must return nil (no error, no panic) for a missing job id.
// The blocked-write markJobFailed path is covered by TestExportJSON_EmitsExportFailed
// (and TestExportCSV_MarkJobFailed_OnWriteError).
func TestExport_JobNotFound(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T) error
	}{
		{
			name: "json",
			run: func(t *testing.T) error {
				w := &tasks.ExportJSONWorker{DB: testDB, LC: newTestLC(t), StoragePath: t.TempDir()}
				return w.Work(context.Background(), riverJob(1, 1, tasks.ExportJSONArgs{JobID: "non-existent-job"}))
			},
		},
		{
			name: "csv",
			run: func(t *testing.T) error {
				w := &tasks.ExportCSVWorker{DB: testDB, LC: newTestLC(t), StoragePath: t.TempDir()}
				return w.Work(context.Background(), riverJob(1, 1, tasks.ExportCSVArgs{JobID: "non-existent-job"}))
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			if err := tc.run(t); err != nil {
				t.Fatalf("expected nil, got %v", err)
			}
		})
	}
}

func TestExportCSV_MarkJobFailed_OnWriteError(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	tmpDir := t.TempDir()
	exportsPath := filepath.Join(tmpDir, "exports")
	if err := os.WriteFile(exportsPath, []byte("block"), 0o444); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")

	w := &tasks.ExportCSVWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportCSVArgs{JobID: jobID})); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var status string
	if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(ctx, &status); err != nil {
		t.Fatalf("read job status: %v", err)
	}
	if status != "failed" {
		t.Errorf("expected job status=failed when write fails, got %q", status)
	}
}

func TestExportJSON_EmitsExportCompleted(t *testing.T) {
	truncateAllTables(t)
	notify.SetRiverClient(nil)
	ctx := context.Background()
	tmpDir := t.TempDir()

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	game := &models.Game{
		ID:          42100,
		Title:       "Notify Export Game",
		LastUpdated: time.Now().UTC(),
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(game).Exec(ctx); err != nil {
		t.Fatalf("insert game: %v", err)
	}

	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")

	w := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: jobID})); err != nil {
		t.Fatalf("worker returned error: %v", err)
	}
	runEffects(t, lc)

	dedupKey := jobID + ":" + notify.TypeExportCompleted
	var count int
	if err := testDB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM events WHERE dedup_key = ?", dedupKey,
	).Scan(&count); err != nil {
		t.Fatalf("query events: %v", err)
	}
	if count != 1 {
		t.Errorf("events count for dedup_key %q = %d, want 1", dedupKey, count)
	}
}

func TestExportJSON_EmitsExportFailed(t *testing.T) {
	truncateAllTables(t)
	notify.SetRiverClient(nil)
	ctx := context.Background()

	// Create a file where the exports dir would be — forces markJobFailed.
	tmpDir := t.TempDir()
	exportsPath := filepath.Join(tmpDir, "exports")
	if err := os.WriteFile(exportsPath, []byte("block"), 0o444); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")

	w := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: jobID})); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The blocked write must mark the job failed (folded in from the former
	// TestExportJSON_MarkJobFailed_OnWriteError, which shared this exact setup).
	var status string
	if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(ctx, &status); err != nil {
		t.Fatalf("read job status: %v", err)
	}
	if status != "failed" {
		t.Errorf("expected job status=failed when write fails, got %q", status)
	}

	// …and emit the export.failed event, as its ending effect.
	runEffects(t, lc)
	dedupKey := jobID + ":" + notify.TypeExportFailed
	var count int
	if err := testDB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM events WHERE dedup_key = ?", dedupKey,
	).Scan(&count); err != nil {
		t.Fatalf("query events: %v", err)
	}
	if count != 1 {
		t.Errorf("events count for dedup_key %q = %d, want 1", dedupKey, count)
	}
}

// An export failed by recovery has a coded failure: export.failed carries the
// code, so the notification gives the reason in the reader's language.
func TestExportRecovery_DiscardedDispatch_SendsCode(t *testing.T) {
	truncateAllTables(t)
	notify.SetRiverClient(nil)
	ctx := context.Background()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")
	if _, err := testDB.ExecContext(ctx, `UPDATE river_job SET state = 'discarded', finalized_at = now() WHERE id = ?`, rid); err != nil {
		t.Fatal(err)
	}

	if _, err := lc.Recover(ctx); err != nil {
		t.Fatalf("recover: %v", err)
	}
	runEffects(t, lc)
	var p notify.ExportFailedPayload
	storedPayload(t, jobID+":"+notify.TypeExportFailed, &p)
	if code := jobErrorCode(t, jobID); code == "" || p.Code != code || p.Error == "" {
		t.Errorf("payload code %q error %q, want the Job's code %q and its message", p.Code, p.Error, code)
	}
}

func TestBuildJSONDoc_ScalarFieldsAndVersion(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO platforms (name, display_name) VALUES ('pc-windows', 'PC (Windows)') ON CONFLICT (name) DO NOTHING`); err != nil {
		t.Fatalf("seed platform: %v", err)
	}
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	g := &models.Game{ID: 4242, Title: "Wishlist Game", LastUpdated: time.Now(), CreatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(g).Exec(ctx); err != nil {
		t.Fatalf("insert game: %v", err)
	}
	ug := &models.UserGame{
		ID: uuid.NewString(), UserID: userID, GameID: 4242, IsWishlisted: true,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if _, err := testDB.NewInsert().Model(ug).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}
	plat := "pc-windows"
	ugp := &models.UserGamePlatform{
		ID: uuid.NewString(), UserGameID: ug.ID, Platform: &plat, IsAvailable: false,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if _, err := testDB.NewInsert().Model(ugp).Exec(ctx); err != nil {
		t.Fatalf("insert ugp: %v", err)
	}

	ugs, err := tasks.LoadUserGamesWithRelationsForTest(ctx, testDB, userID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	doc := tasks.BuildJSONDocForTest(ugs, nil)

	if doc.Version != "2.1" {
		t.Errorf("version = %q, want 2.1", doc.Version)
	}
	if len(doc.Games) != 1 {
		t.Fatalf("games = %d, want 1", len(doc.Games))
	}
	if !doc.Games[0].IsWishlisted {
		t.Errorf("is_wishlisted = false, want true")
	}
	if len(doc.Games[0].Platforms) != 1 {
		t.Fatalf("platforms = %d, want 1", len(doc.Games[0].Platforms))
	}
	if doc.Games[0].Platforms[0].IsAvailable {
		t.Errorf("is_available = true, want false")
	}
}

func TestLoadPoolsForExport_TranslatesMembershipToIGDBID(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	for _, id := range []int32{5001, 5002} {
		g := &models.Game{ID: id, Title: "G", LastUpdated: time.Now(), CreatedAt: time.Now()}
		if _, err := testDB.NewInsert().Model(g).Exec(ctx); err != nil {
			t.Fatalf("insert game: %v", err)
		}
	}
	ug1 := &models.UserGame{ID: uuid.NewString(), UserID: userID, GameID: 5001, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	ug2 := &models.UserGame{ID: uuid.NewString(), UserID: userID, GameID: 5002, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(ug1).Exec(ctx); err != nil {
		t.Fatalf("insert ug1: %v", err)
	}
	if _, err := testDB.NewInsert().Model(ug2).Exec(ctx); err != nil {
		t.Fatalf("insert ug2: %v", err)
	}
	poolID := uuid.NewString()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pools (id, user_id, name, color, position, filter) VALUES (?, ?, 'Backlog', '#abc', 0, '{"loved":true}')`,
		poolID, userID); err != nil {
		t.Fatalf("insert pool: %v", err)
	}
	// ug1 = Candidate (NULL position); ug2 = queued at position 0.
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pool_games (id, pool_id, user_game_id, position) VALUES (?, ?, ?, NULL)`,
		uuid.NewString(), poolID, ug1.ID); err != nil {
		t.Fatalf("insert pg1: %v", err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pool_games (id, pool_id, user_game_id, position) VALUES (?, ?, ?, 0)`,
		uuid.NewString(), poolID, ug2.ID); err != nil {
		t.Fatalf("insert pg2: %v", err)
	}

	pools, err := tasks.LoadPoolsForExportForTest(ctx, testDB, userID)
	if err != nil {
		t.Fatalf("loadPoolsForExport: %v", err)
	}
	doc := tasks.BuildJSONDocForTest(nil, pools)
	if len(doc.Pools) != 1 {
		t.Fatalf("pools = %d, want 1", len(doc.Pools))
	}
	p := doc.Pools[0]
	if p.Name != "Backlog" {
		t.Errorf("name = %q, want Backlog", p.Name)
	}
	if len(p.Games) != 2 {
		t.Fatalf("members = %d, want 2", len(p.Games))
	}
	// Queued member (position set) sorts before the Candidate (NULL position last).
	if p.Games[0].IGDBID != 5002 || p.Games[0].Position == nil || *p.Games[0].Position != 0 {
		t.Errorf("member0 = %+v, want igdb 5002 @ pos 0", p.Games[0])
	}
	if p.Games[1].IGDBID != 5001 || p.Games[1].Position != nil {
		t.Errorf("member1 = %+v, want igdb 5001 candidate", p.Games[1])
	}
}

// createExportJob creates an export Job with its dispatch (the export River
// job) through the lifecycle module, as the export handler does.
func createExportJob(t *testing.T, lc *joblifecycle.Module, userID, source string) (string, int64) {
	t.Helper()
	c, err := lc.CreateWithDispatch(context.Background(), joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeExport, Source: source, Priority: models.JobPriorityNormal,
	})
	if err != nil {
		t.Fatalf("create export job: %v", err)
	}
	return c.JobID, dispatchOwner(t, c.JobID)
}

// runEffects runs every queued ending-effects River job.
func runEffects(t *testing.T, lc *joblifecycle.Module) {
	t.Helper()
	var rows []struct {
		ID   int64           `bun:"id"`
		Args json.RawMessage `bun:"args"`
	}
	if err := testDB.NewRaw(`SELECT id, args FROM river_job WHERE kind = ? AND state = 'available' ORDER BY id`, joblifecycle.EffectsArgs{}.Kind()).Scan(context.Background(), &rows); err != nil {
		t.Fatalf("list effects jobs: %v", err)
	}
	w := &joblifecycle.EffectsWorker{Module: lc}
	for _, r := range rows {
		var args joblifecycle.EffectsArgs
		if err := json.Unmarshal(r.Args, &args); err != nil {
			t.Fatal(err)
		}
		if err := w.Work(context.Background(), riverJob(r.ID, 1, args)); err != nil {
			t.Fatalf("effects: %v", err)
		}
	}
}

func insertExportableGame(t *testing.T, userID string, gameID int32) {
	t.Helper()
	ctx := context.Background()
	if _, err := testDB.NewInsert().Model(&models.Game{ID: gameID, Title: "G", LastUpdated: time.Now().UTC(), CreatedAt: time.Now().UTC()}).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.NewInsert().Model(&models.UserGame{ID: uuid.NewString(), UserID: userID, GameID: gameID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}).Exec(ctx); err != nil {
		t.Fatal(err)
	}
}

func exportFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "exports"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// A cancelled export never becomes completed, and leaves no file.
func TestExport_CancelledDoesNotComplete(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	tmpDir := t.TempDir()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	insertExportableGame(t, userID, 47001)
	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "nexorious")
	if err := lc.Cancel(ctx, jobID); err != nil {
		t.Fatal(err)
	}
	w := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: jobID})); err != nil {
		t.Fatalf("Work: %v", err)
	}
	if s := jobStatus(t, jobID); s != models.JobStatusCancelled {
		t.Fatalf("job = %s, want cancelled", s)
	}
	if files := exportFiles(t, tmpDir); len(files) != 0 {
		t.Fatalf("cancelled export left files: %v", files)
	}
}

// An export interrupted by a shutdown records nothing and is completed when
// River runs it again after the restart.
func TestExport_InterruptedIsCompletedAfterRestart(t *testing.T) {
	truncateAllTables(t)
	tmpDir := t.TempDir()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	insertExportableGame(t, userID, 47002)
	lc := newTestLC(t)
	jobID, rid := createExportJob(t, lc, userID, "csv")
	w := &tasks.ExportCSVWorker{DB: testDB, LC: lc, StoragePath: tmpDir}

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Work(stopped, riverJob(rid, 1, tasks.ExportCSVArgs{JobID: jobID})); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted Work = %v, want context.Canceled", err)
	}
	if s := jobStatus(t, jobID); s != models.JobStatusPending {
		t.Fatalf("interrupted export = %s, want pending", s)
	}
	if err := w.Work(context.Background(), riverJob(rid, 1, tasks.ExportCSVArgs{JobID: jobID})); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	if s := jobStatus(t, jobID); s != models.JobStatusCompleted {
		t.Fatalf("re-run export = %s, want completed", s)
	}
}

// Two exports started in the same second write different files.
func TestExport_SameSecondExportsGetDifferentFiles(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	tmpDir := t.TempDir()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	insertExportableGame(t, userID, 47003)
	lc := newTestLC(t)
	w := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: tmpDir}
	var paths []string
	for range 2 {
		jobID, rid := createExportJob(t, lc, userID, "nexorious")
		if err := w.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: jobID})); err != nil {
			t.Fatal(err)
		}
		var job models.Job
		if err := testDB.NewSelect().Model(&job).Where("id = ?", jobID).Scan(ctx); err != nil {
			t.Fatal(err)
		}
		if job.FilePath == nil {
			t.Fatalf("job %s has no file", jobID)
		}
		paths = append(paths, *job.FilePath)
	}
	if paths[0] == paths[1] {
		t.Fatalf("both exports wrote %s", paths[0])
	}
	if files := exportFiles(t, tmpDir); len(files) != 2 {
		t.Fatalf("files = %v, want 2", files)
	}
}

// Both export kinds can be retried after a hard kill, and given time for a
// large library: River's defaults (1 attempt here, a one-minute timeout) are
// overridden.
func TestExport_AttemptsAndTimeout(t *testing.T) {
	if got := (tasks.ExportJSONArgs{}).InsertOpts().MaxAttempts; got != 5 {
		t.Errorf("json MaxAttempts = %d, want 5", got)
	}
	if got := (tasks.ExportCSVArgs{}).InsertOpts().MaxAttempts; got != 5 {
		t.Errorf("csv MaxAttempts = %d, want 5", got)
	}
	if got := (&tasks.ExportJSONWorker{}).Timeout(nil); got <= time.Minute {
		t.Errorf("json Timeout = %v, want more than a minute", got)
	}
	if got := (&tasks.ExportCSVWorker{}).Timeout(nil); got <= time.Minute {
		t.Errorf("csv Timeout = %v, want more than a minute", got)
	}
	if got := (&tasks.MetadataRefreshDispatchWorker{}).Timeout(nil); got <= time.Minute {
		t.Errorf("metadata dispatch Timeout = %v, want more than a minute", got)
	}
	if got := (&tasks.StoreLinkRefreshDispatchWorker{}).Timeout(nil); got <= time.Minute {
		t.Errorf("store-link dispatch Timeout = %v, want more than a minute", got)
	}
}
