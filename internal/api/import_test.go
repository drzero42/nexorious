package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/testdb"
)

// ─── Import test helpers ──────────────────────────────────────────────────────

// postMultipartFile posts a multipart/form-data request with a file field.
func postMultipartFile(t *testing.T, handler http.Handler, path string, filename string, fileContent []byte, sessionID string) *httptest.ResponseRecorder {
	t.Helper()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	if fileContent != nil {
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("createFormFile: %v", err)
		}
		if _, err := io.Copy(fw, bytes.NewReader(fileContent)); err != nil {
			t.Fatalf("copy file: %v", err)
		}
	}

	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// validExportJSON returns a valid nexorious export JSON with n game entries.
func validExportJSON(t *testing.T, n int) []byte {
	t.Helper()

	type gameEntry struct {
		IgdbID *int   `json:"igdb_id,omitempty"`
		Title  string `json:"title"`
	}

	games := make([]gameEntry, n)
	for i := range games {
		id := i + 1
		games[i] = gameEntry{IgdbID: &id, Title: fmt.Sprintf("Game %d", i+1)}
	}

	export := map[string]any{
		"format":  "nexorious-library",
		"version": "2.0",
		"games":   games,
	}

	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("marshal export: %v", err)
	}
	return data
}

// testIGDBClient builds an *igdb.Client for import handler tests.
// configured=true gives non-empty credentials so Configured()==true, with no network call at upload time.
// configured=false leaves credentials empty (Configured()==false).
func testIGDBClient(configured bool) *igdb.Client {
	cfg := &config.Config{}
	if configured {
		cfg.IGDBClientID = "test-id"
		cfg.IGDBClientSecret = "test-secret"
	}
	return igdb.NewClient(cfg, nil)
}

// newTestEchoConfiguredIGDB returns an Echo instance wired with the provided
// igdb.Client and a real River client. Used by import tests that need the
// handler's IGDB guard to pass.
func newTestEchoConfiguredIGDB(t *testing.T, db *bun.DB, cfg *config.Config, igdbClient *igdb.Client) http.Handler {
	t.Helper()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	rc := testdb.RiverClient(t, testConnStr)
	return api.New(testEncrypter, cfg, m, db, "", igdbClient, nil, "dev", "unknown", nil, api.WithRiverClient(rc))
}

// ─── Import tests ─────────────────────────────────────────────────────────────

func TestImportNexorious_NoFile(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-nofile", false)

	// Post multipart without any file field.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/import/nexorious", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
}

func TestImportNexorious_InvalidJSON(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-badjson", false)

	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", []byte("not valid json{{{"), token)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
}

func TestImportNexorious_WrongVersion(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-wrongver", false)

	legacy := map[string]any{
		"export_version": "1.2",
		"games":          []map[string]any{{"title": "Game 1"}},
	}
	data, _ := json.Marshal(legacy)

	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "unsupported_legacy_export",
		"Unsupported legacy export (version 1.2). Only Nexorious library format versions 2.0 and 2.1 are supported.",
		map[string]any{"version": "1.2"})
}

func TestImportNexorious_WrongFormat(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-wrongfmt", false)

	data := []byte(`{"format":"some-other-library","version":"2.1","games":[{"igdb_id":1,"title":"Game 1"}]}`)
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
	assertErrorBody(t, rec, "unsupported_import_file",
		"Unsupported import file. Only Nexorious library format versions 2.0 and 2.1 are supported.", nil)
}

func TestImportNexorious_NoFormatIsAccepted(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-nofmt", false)

	data := []byte(`{"version":"2.1","games":[{"igdb_id":1,"title":"Game 1"}]}`)
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
}

func TestImportNexorious_EmptyGames(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-empty", false)

	emptyGames := map[string]any{
		"format":  "nexorious-library",
		"version": "2.0",
		"games":   []map[string]any{},
	}
	data, _ := json.Marshal(emptyGames)

	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
}

func TestImportNexorious_Success(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-success", false)

	data := validExportJSON(t, 3)
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if resp["job_id"] == nil || resp["job_id"] == "" {
		t.Fatalf("expected non-empty job_id, got %v", resp["job_id"])
	}
	if resp["source"] != "nexorious" {
		t.Fatalf("source = %v, want nexorious", resp["source"])
	}
	// The Job has all its items from the start (#1267).
	if resp["status"] != "processing" {
		t.Fatalf("status = %v, want processing", resp["status"])
	}
	totalItems, ok := resp["total_items"].(float64)
	if !ok || int(totalItems) != 3 {
		t.Fatalf("total_items = %v, want 3", resp["total_items"])
	}
}

func TestImportNexorious_Conflict(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-conflict", false)

	data := validExportJSON(t, 2)

	// First upload should succeed.
	rec1 := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first upload: status = %d, want 200; body: %s", rec1.Code, rec1.Body)
	}

	// Second upload should conflict because the first job is still pending.
	rec2 := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("second upload: status = %d, want 409; body: %s", rec2.Code, rec2.Body)
	}
}

func TestImportNexorious_MalformedRecord(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "imp-malformed", false)

	// Build an export where the second game entry is a JSON string, not an object.
	// The outer json.Unmarshal into []json.RawMessage succeeds (each element is a
	// valid JSON token), but json.Unmarshal into the game-fields struct fails for a
	// string value, which is the malformed-record path we want to exercise.
	data := []byte(`{"format":"nexorious-library","version":"2.0","games":[{"igdb_id":1,"title":"Good Game"},"not-an-object",{"igdb_id":3,"title":"Another Good Game"}]}`)

	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	// skipped_count must be 1 (the malformed record).
	skippedCount, ok := resp["skipped_count"].(float64)
	if !ok || int(skippedCount) != 1 {
		t.Fatalf("skipped_count = %v, want 1", resp["skipped_count"])
	}

	// total_items must reflect the 2 good records only.
	totalItems, ok := resp["total_items"].(float64)
	if !ok || int(totalItems) != 2 {
		t.Fatalf("total_items = %v, want 2", resp["total_items"])
	}

	// Only 2 job_items should exist in the DB.
	jobID, _ := resp["job_id"].(string)
	var count int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM job_items WHERE job_id = ?`, jobID,
	).Scan(context.Background(), &count); err != nil {
		t.Fatalf("count job_items: %v", err)
	}
	if count != 2 {
		t.Errorf("job_items count = %d, want 2", count)
	}
}

func TestImportNexorious_RefusesWhenIGDBNotConfigured(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	// newTestEchoPool wires a nil IGDB client, so the handler's guard fires.
	e := newTestEchoPool(t, testDB, cfg)

	_, token := loginNewUser(t, e, "imp-noigdb", false)

	data := validExportJSON(t, 1)
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}

	assertErrorBody(t, rec, "igdb_needed_for_import",
		"IGDB must be configured to import a Nexorious collection", map[string]any{"source": "Nexorious"})
}

// An unregistered source slug has no route — only registry slugs are wired in
// router.go via importer.Sources() — so the upload never reaches the generic
// handler. Echo returns 405 (not 404) for an unmatched leaf under a group that
// has sibling routes; either status proves the source was not routed/imported.
func TestImportSource_UnregisteredSlugNotRouted(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))

	_, token := loginNewUser(t, e, "import-unknown", false)

	rec := postMultipartFile(t, e, "/api/import/grouvee", "x.csv", []byte("a,b\n1,2\n"), token)

	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 404/405 for unregistered source; body: %s", rec.Code, rec.Body)
	}

	// And no import job was created for the bogus source.
	var jobCount int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM jobs WHERE source = 'grouvee'`,
	).Scan(context.Background(), &jobCount); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobCount != 0 {
		t.Errorf("jobs for unregistered source = %d, want 0", jobCount)
	}
}

func TestImportNexorious_AcceptsVersion21(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))
	_, token := loginNewUser(t, e, "imp-v21", false)

	export := map[string]any{
		"format":  "nexorious-library",
		"version": "2.1",
		"games":   []map[string]any{{"igdb_id": 1, "title": "Game 1"}},
	}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestImportNexorious_CreatesPoolsItemHiddenFromListing(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))
	_, token := loginNewUser(t, e, "imp-pools", false)

	export := map[string]any{
		"format":  "nexorious-library",
		"version": "2.1",
		"games":   []map[string]any{{"igdb_id": 1, "title": "Game 1"}},
		"pools": []map[string]any{{
			"name":     "Backlog",
			"position": 0,
			"games":    []map[string]any{{"igdb_id": 1, "position": nil}},
		}},
	}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	jobID, _ := resp["job_id"].(string)
	if jobID == "" {
		t.Fatal("no job_id in response")
	}
	// total_items counts games only, not the synthetic pools item.
	if got := resp["total_items"]; got != float64(1) {
		t.Errorf("total_items = %v, want 1", got)
	}
	// The synthetic __pools__ item exists in the DB...
	var raw int
	if err := testDB.NewRaw(
		`SELECT COUNT(*) FROM job_items WHERE job_id = ? AND item_key = '__pools__'`, jobID,
	).Scan(context.Background(), &raw); err != nil {
		t.Fatalf("count raw: %v", err)
	}
	if raw != 1 {
		t.Errorf("synthetic pools items = %d, want 1", raw)
	}
	// ...but it is hidden from the per-job item listing.
	listReq := httptest.NewRequest(http.MethodGet, "/api/jobs/"+jobID+"/items", nil)
	listReq.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	listRec := httptest.NewRecorder()
	e.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list items status = %d, want 200; body=%s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list resp: %v", err)
	}
	if listResp.Total != 1 {
		t.Errorf("listed total = %d, want 1 (synthetic pools item excluded)", listResp.Total)
	}
	for _, it := range listResp.Items {
		if it["item_key"] == "__pools__" {
			t.Errorf("listing leaked synthetic __pools__ item")
		}
		// An item's metadata is private to the module that created it.
		if _, ok := it["source_metadata"]; ok {
			t.Errorf("listing sent an item's source_metadata")
		}
	}
	// ...and from the Job's progress counts (#1343).
	jobReq := httptest.NewRequest(http.MethodGet, "/api/jobs/"+jobID, nil)
	jobReq.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	jobRec := httptest.NewRecorder()
	e.ServeHTTP(jobRec, jobReq)
	if jobRec.Code != http.StatusOK {
		t.Fatalf("get job status = %d, want 200; body=%s", jobRec.Code, jobRec.Body.String())
	}
	var jobResp struct {
		Progress map[string]any `json:"progress"`
	}
	if err := json.Unmarshal(jobRec.Body.Bytes(), &jobResp); err != nil {
		t.Fatalf("decode job resp: %v", err)
	}
	if got := jobResp.Progress["total"]; got != float64(1) {
		t.Errorf("progress.total = %v, want 1 (synthetic pools item excluded)", got)
	}
	if got := jobResp.Progress["completed"]; got != float64(0) {
		t.Errorf("progress.completed = %v, want 0 (synthetic pools item excluded)", got)
	}
}

// assertImportItemOrder checks the exact order job items will be listed and
// ensures their timestamps start with the job's timestamp and then increase.
func assertImportItemOrder(t *testing.T, jobID string, wantKeys []string) {
	t.Helper()
	var rows []struct {
		ItemKey string    `bun:"item_key"`
		ItemAt  time.Time `bun:"item_at"`
		JobAt   time.Time `bun:"job_at"`
	}
	if err := testDB.NewRaw(
		`SELECT ji.item_key, ji.created_at AS item_at, j.created_at AS job_at
		 FROM job_items ji JOIN jobs j ON j.id = ji.job_id
		 WHERE ji.job_id = ? ORDER BY ji.created_at, ji.id`, jobID,
	).Scan(context.Background(), &rows); err != nil {
		t.Fatalf("read job items: %v", err)
	}
	gotKeys := make([]string, len(rows))
	for i, r := range rows {
		gotKeys[i] = r.ItemKey
		if want := r.JobAt.Add(time.Duration(i) * time.Microsecond); r.ItemAt.Year() < 2000 || !r.ItemAt.Equal(want) {
			t.Errorf("item %s created_at = %v, want %v", r.ItemKey, r.ItemAt, want)
		}
	}
	if !slices.Equal(gotKeys, wantKeys) {
		t.Errorf("item order = %v, want %v", gotKeys, wantKeys)
	}
}

func TestImportNexorious_ItemsFollowFileOrder(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoConfiguredIGDB(t, testDB, cfg, testIGDBClient(true))
	_, token := loginNewUser(t, e, "imp-createdat", false)

	export := map[string]any{
		"format":  "nexorious-library",
		"version": "2.1",
		"games": []map[string]any{
			{"igdb_id": 1, "title": "Game 1"},
			{"igdb_id": 2, "title": "Game 2"},
			{"igdb_id": 3, "title": "Game 3"},
		},
		"pools": []map[string]any{{
			"name":     "Backlog",
			"position": 0,
			"games":    []map[string]any{{"igdb_id": 1, "position": nil}},
		}},
	}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := postMultipartFile(t, e, "/api/import/nexorious", "export.json", data, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	jobID, _ := resp["job_id"].(string)
	if jobID == "" {
		t.Fatal("no job_id in response")
	}
	assertImportItemOrder(t, jobID, []string{"__pools__", "game_0", "game_1", "game_2"})
}
