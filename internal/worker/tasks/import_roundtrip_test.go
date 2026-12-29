package tasks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

func TestImport_RoundTripPreservesUserData(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()

	// Source user with one fully-populated game.
	srcUser := uuid.NewString()
	insertTestUser(t, testDB, srcUser)

	game := &models.Game{ID: 7777, Title: "Round Trip", LastUpdated: time.Now(), CreatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(game).Exec(ctx); err != nil {
		t.Fatalf("insert game: %v", err)
	}

	status := enum.PlayStatusCompleted
	rating := int32(4)
	notes := "loved it"
	ug := &models.UserGame{
		ID: uuid.NewString(), UserID: srcUser, GameID: 7777,
		PlayStatus: &status, PersonalRating: &rating, IsLoved: true, PersonalNotes: &notes,
		CreatedAt: time.Now().UTC().Truncate(time.Second), UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}
	if _, err := testDB.NewInsert().Model(ug).Exec(ctx); err != nil {
		t.Fatalf("insert user_game: %v", err)
	}

	plat := "pc-windows"
	store := "steam"
	own := enum.OwnershipOwned
	hours := 12.5
	acq := time.Date(2024, 12, 25, 0, 0, 0, 0, time.UTC)
	ugp := &models.UserGamePlatform{
		ID: uuid.NewString(), UserGameID: ug.ID, Platform: &plat, Storefront: &store,
		OwnershipStatus: &own, HoursPlayed: &hours, AcquiredDate: &acq, IsAvailable: false,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if _, err := testDB.NewInsert().Model(ugp).Exec(ctx); err != nil {
		t.Fatalf("insert ugp: %v", err)
	}

	color := "#7C3AED"
	tag := &models.Tag{ID: uuid.NewString(), UserID: srcUser, Name: "metroidvania", Color: &color, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(tag).Exec(ctx); err != nil {
		t.Fatalf("insert tag: %v", err)
	}
	if _, err := testDB.NewInsert().Model(&models.UserGameTag{ID: uuid.NewString(), UserGameID: ug.ID, TagID: tag.ID, CreatedAt: time.Now()}).Exec(ctx); err != nil {
		t.Fatalf("insert user_game_tag: %v", err)
	}

	// Second game, plus a platform-less wishlisted game.
	game2 := &models.Game{ID: 7778, Title: "Queued", LastUpdated: time.Now(), CreatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(game2).Exec(ctx); err != nil {
		t.Fatalf("insert game2: %v", err)
	}
	ug2 := &models.UserGame{ID: uuid.NewString(), UserID: srcUser, GameID: 7778, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(ug2).Exec(ctx); err != nil {
		t.Fatalf("insert ug2: %v", err)
	}
	gameW := &models.Game{ID: 7779, Title: "Wished", LastUpdated: time.Now(), CreatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(gameW).Exec(ctx); err != nil {
		t.Fatalf("insert gameW: %v", err)
	}
	ugW := &models.UserGame{ID: uuid.NewString(), UserID: srcUser, GameID: 7779, IsWishlisted: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if _, err := testDB.NewInsert().Model(ugW).Exec(ctx); err != nil {
		t.Fatalf("insert ugW: %v", err)
	}
	// Pool: ug (7777) Candidate, ug2 (7778) queued at 0.
	poolID := uuid.NewString()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pools (id, user_id, name, color, position, filter) VALUES (?, ?, 'Backlog', '#abc', 0, '{"filters":[{"is_loved":true}]}')`,
		poolID, srcUser); err != nil {
		t.Fatalf("insert pool: %v", err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pool_games (id, pool_id, user_game_id, position) VALUES (?, ?, ?, NULL)`, uuid.NewString(), poolID, ug.ID); err != nil {
		t.Fatalf("insert pg candidate: %v", err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO pool_games (id, pool_id, user_game_id, position) VALUES (?, ?, ?, 0)`, uuid.NewString(), poolID, ug2.ID); err != nil {
		t.Fatalf("insert pg queued: %v", err)
	}

	// Export through the JSON export worker, to a file.
	lc := newTestLC(t)
	file := exportLibrary(t, lc, srcUser)

	// Upload the file through the import handler as a fresh user.
	dstUser := uuid.NewString()
	insertTestUser(t, testDB, dstUser)
	importJobID := uploadNexoriousExport(t, lc, dstUser, file)

	// Work each game item the handler created, then the ending effects,
	// which apply the pools.
	var itemIDs []string
	if err := importer.GameItemsOnly(testDB.NewSelect().TableExpr("job_items").Column("id").
		Where("job_id = ?", importJobID)).OrderExpr("created_at").Scan(ctx, &itemIDs); err != nil {
		t.Fatalf("list import items: %v", err)
	}
	if len(itemIDs) != 3 {
		t.Fatalf("import items = %d, want 3", len(itemIDs))
	}
	for _, itemID := range itemIDs {
		if kind := ownerKind(t, itemID); kind != (tasks.ImportMatchArgs{}).Kind() {
			t.Fatalf("export item queued on %s, want the shared import's match", kind)
		}
		if err := workImportItem(t, lc, itemID); err != nil {
			t.Fatalf("import work: %v", err)
		}
	}
	if err := runEffects(t, lc); err != nil {
		t.Fatalf("effects: %v", err)
	}
	if s := jobStatus(t, importJobID); s != models.JobStatusCompleted {
		t.Fatalf("import job status = %s, want completed", s)
	}

	// Assert destination user-owned data.
	var got models.UserGame
	if err := testDB.NewSelect().Model(&got).Where("user_id = ? AND game_id = ?", dstUser, int32(7777)).Scan(ctx); err != nil {
		t.Fatalf("dst user_game not found: %v", err)
	}
	if got.PlayStatus == nil || *got.PlayStatus != "completed" {
		t.Errorf("play_status = %v, want completed", got.PlayStatus)
	}
	if got.PersonalRating == nil || *got.PersonalRating != 4 {
		t.Errorf("personal_rating = %v, want 4", got.PersonalRating)
	}
	if !got.IsLoved {
		t.Errorf("is_loved = false, want true")
	}
	if got.PersonalNotes == nil || *got.PersonalNotes != "loved it" {
		t.Errorf("personal_notes = %v, want 'loved it'", got.PersonalNotes)
	}

	var gotP models.UserGamePlatform
	if err := testDB.NewSelect().Model(&gotP).Where("user_game_id = ?", got.ID).Scan(ctx); err != nil {
		t.Fatalf("dst platform not found: %v", err)
	}
	if gotP.Platform == nil || *gotP.Platform != "pc-windows" {
		t.Errorf("platform = %v, want pc-windows", gotP.Platform)
	}
	if gotP.Storefront == nil || *gotP.Storefront != "steam" {
		t.Errorf("storefront = %v, want steam", gotP.Storefront)
	}
	if gotP.OwnershipStatus == nil || *gotP.OwnershipStatus != "owned" {
		t.Errorf("ownership = %v, want owned", gotP.OwnershipStatus)
	}
	if gotP.HoursPlayed == nil || *gotP.HoursPlayed != 12.5 {
		t.Errorf("hours = %v, want 12.5", gotP.HoursPlayed)
	}
	if gotP.AcquiredDate == nil || gotP.AcquiredDate.Format("2006-01-02") != "2024-12-25" {
		t.Errorf("acquired_date = %v, want 2024-12-25", gotP.AcquiredDate)
	}
	if gotP.IsAvailable {
		t.Errorf("is_available = true, want false (round-trip)")
	}

	// Platform-less wishlisted game keeps its flag.
	var gotW models.UserGame
	if err := testDB.NewSelect().Model(&gotW).Where("user_id = ? AND game_id = ?", dstUser, int32(7779)).Scan(ctx); err != nil {
		t.Fatalf("dst wishlist game not found: %v", err)
	}
	if !gotW.IsWishlisted {
		t.Errorf("is_wishlisted = false, want true")
	}

	// Pool restored with its color, filter and members: 7778 queued first,
	// 7777 a Candidate.
	var gotPool struct {
		ID     string  `bun:"id"`
		Color  *string `bun:"color"`
		Filter *string `bun:"filter"`
	}
	if err := testDB.NewRaw(
		`SELECT id, color, filter::text AS filter FROM pools WHERE user_id = ? AND name = 'Backlog'`, dstUser,
	).Scan(ctx, &gotPool); err != nil {
		t.Fatalf("dst pool not found: %v", err)
	}
	if gotPool.Color == nil || *gotPool.Color != "#abc" {
		t.Errorf("pool color = %v, want #abc", gotPool.Color)
	}
	if gotPool.Filter == nil {
		t.Error("pool filter = nil, want the exported filter")
	}
	var gotMembers []struct {
		GameID   int32 `bun:"game_id"`
		Position *int  `bun:"position"`
	}
	if err := testDB.NewRaw(
		`SELECT ug.game_id AS game_id, pg.position AS position FROM pool_games pg
		 JOIN user_games ug ON ug.id = pg.user_game_id
		 WHERE pg.pool_id = ? ORDER BY ug.game_id`, gotPool.ID,
	).Scan(ctx, &gotMembers); err != nil {
		t.Fatalf("pool members: %v", err)
	}
	if len(gotMembers) != 2 ||
		gotMembers[0].GameID != 7777 || gotMembers[0].Position != nil ||
		gotMembers[1].GameID != 7778 || gotMembers[1].Position == nil || *gotMembers[1].Position != 0 {
		t.Errorf("pool members = %+v, want 7777 Candidate and 7778 queued at 0", gotMembers)
	}

	var tagCount int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM user_game_tags ugt JOIN tags tg ON tg.id = ugt.tag_id
		 WHERE ugt.user_game_id = ? AND LOWER(tg.name) = 'metroidvania'`, got.ID).Scan(ctx, &tagCount); err != nil {
		t.Fatalf("count tags: %v", err)
	}
	if tagCount != 1 {
		t.Errorf("tag count = %d, want 1", tagCount)
	}
}

// exportLibrary exports the user's library through the JSON export worker and
// returns the file.
func exportLibrary(t *testing.T, lc *joblifecycle.Module, userID string) []byte {
	t.Helper()
	ctx := context.Background()
	exportJobID, rid := createExportJob(t, lc, userID, "nexorious")
	ew := &tasks.ExportJSONWorker{DB: testDB, LC: lc, StoragePath: t.TempDir()}
	if err := ew.Work(ctx, riverJob(rid, 1, tasks.ExportJSONArgs{JobID: exportJobID})); err != nil {
		t.Fatalf("export work: %v", err)
	}
	var filePath string
	if err := testDB.NewRaw(`SELECT file_path FROM jobs WHERE id = ?`, exportJobID).Scan(ctx, &filePath); err != nil {
		t.Fatalf("export file path: %v", err)
	}
	file, err := os.ReadFile(filePath) //nolint:gosec // the export worker's own file under t.TempDir()
	if err != nil {
		t.Fatalf("read export file: %v", err)
	}
	return file
}

// uploadNexoriousExport posts file to the Nexorious import handler as userID
// and returns the import Job it created.
func uploadNexoriousExport(t *testing.T, lc *joblifecycle.Module, userID string, file []byte) string {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "export.json")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := fw.Write(file); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import/nexorious", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.Set("user_id", userID)

	// Credentials make the handler's IGDB check pass; the upload calls no IGDB.
	igdbClient := igdb.NewClient(&config.Config{IGDBClientID: "test-id", IGDBClientSecret: "test-secret"}, nil)
	if err := api.NewImportHandler(lc, igdbClient).HandleImportNexorious(c); err != nil {
		t.Fatalf("upload refused: %v", err)
	}
	var resp struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.JobID == "" {
		t.Fatalf("upload response %d %s: %v", rec.Code, rec.Body.String(), err)
	}
	return resp.JobID
}
