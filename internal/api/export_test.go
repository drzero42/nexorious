package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/config"
)

// ─── Export tests ────────────────────────────────────────────────────────────

func TestExportJSON_NoGames(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoPool(t, testDB, cfg)

	_, token := loginNewUser(t, e, "exp-nojson", false)

	rec := sessionRequest(t, e, http.MethodPost, "/api/export/json", token, nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
	}
}

func TestExport_Success(t *testing.T) {
	tests := []struct {
		name          string
		endpoint      string
		suffix        string
		gameID        int
		title         string
		ugID          string
		assertEstimat bool
	}{
		{
			name:          "json",
			endpoint:      "/api/export/json",
			suffix:        "exp-json-ok",
			gameID:        1,
			title:         "Test Game",
			ugID:          "ug1",
			assertEstimat: true,
		},
		{
			name:     "csv",
			endpoint: "/api/export/csv",
			suffix:   "exp-csv-ok",
			gameID:   2,
			title:    "Test Game 2",
			ugID:     "ug2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			cfg := testCfg()
			e := newTestEchoPool(t, testDB, cfg)

			userID, token := loginNewUser(t, e, tt.suffix, false)

			// Insert a game and user_game so the user has something to export.
			ctx := context.Background()
			if _, err := testDB.ExecContext(ctx, `INSERT INTO games (id, title) VALUES (?, ?)`, tt.gameID, tt.title); err != nil {
				t.Fatalf("insert game: %v", err)
			}
			if _, err := testDB.ExecContext(ctx,
				`INSERT INTO user_games (id, user_id, game_id, is_loved) VALUES (?, ?, ?, false)`,
				tt.ugID, userID, tt.gameID,
			); err != nil {
				t.Fatalf("insert user_game: %v", err)
			}

			rec := sessionRequest(t, e, http.MethodPost, tt.endpoint, token, nil)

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
			if resp["status"] != "pending" {
				t.Fatalf("status = %v, want pending", resp["status"])
			}
			if tt.assertEstimat {
				estimatedItems, ok := resp["estimated_items"].(float64)
				if !ok || int(estimatedItems) != 1 {
					t.Fatalf("estimated_items = %v, want 1", resp["estimated_items"])
				}
			}
		})
	}
}

// ─── Download tests ───────────────────────────────────────────────────────────

// insertCompletedExportJob inserts a completed export job with an optional file_path and completed_at.
func insertCompletedExportJob(t *testing.T, db *bun.DB, id, userID, jobType, filePath string, completedAt *time.Time) {
	t.Helper()
	ctx := context.Background()
	if filePath != "" && completedAt != nil {
		_, err := db.ExecContext(ctx,
			`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, completed_at, created_at)
			 VALUES (?, ?, ?, 'nexorious', ?, 'normal', ?, ?, now())`,
			id, userID, jobType, "completed", filePath, completedAt,
		)
		if err != nil {
			t.Fatalf("insertCompletedExportJob: %v", err)
		}
	} else if filePath != "" {
		_, err := db.ExecContext(ctx,
			`INSERT INTO jobs (id, user_id, job_type, source, status, priority, file_path, created_at)
			 VALUES (?, ?, ?, 'nexorious', ?, 'normal', ?, now())`,
			id, userID, jobType, "completed", filePath,
		)
		if err != nil {
			t.Fatalf("insertCompletedExportJob: %v", err)
		}
	} else {
		insertJob(t, db, id, userID, jobType, "nexorious", "pending")
	}
}

func TestDownload_NotFound(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoPool(t, testDB, cfg)

	_, token := loginNewUser(t, e, "dl-notfound", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/export/nonexistent-id/download", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body: %s", rec.Code, rec.Body)
	}
}

// TestDownload_BadJobState verifies a 400 for jobs that are not a completed
// export: a non-export (import) job, and an export job that hasn't completed.
func TestDownload_BadJobState(t *testing.T) {
	tests := []struct {
		name    string
		suffix  string
		jobID   string
		jobType string
		source  string
		status  string
	}{
		{
			name:    "not an export job",
			suffix:  "dl-notexport",
			jobID:   "dl-import-job",
			jobType: "import",
			source:  "steam",
			status:  "completed",
		},
		{
			name:    "export job not completed",
			suffix:  "dl-notcomplete",
			jobID:   "dl-pending-export",
			jobType: "export",
			source:  "nexorious",
			status:  "pending",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			cfg := testCfg()
			e := newTestEchoPool(t, testDB, cfg)

			userID, token := loginNewUser(t, e, tt.suffix, false)
			insertJob(t, testDB, tt.jobID, userID, tt.jobType, tt.source, tt.status)

			rec := sessionRequest(t, e, http.MethodGet, "/api/export/"+tt.jobID+"/download", token)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body)
			}
		})
	}
}

// exportStorage gives cfg a storage directory of its own and returns its
// exports directory.
func exportStorage(t *testing.T, cfg *config.Config) string {
	t.Helper()
	cfg.StoragePath = t.TempDir()
	dir := filepath.Join(cfg.StoragePath, "exports")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDownload_Success(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	dir := exportStorage(t, cfg)
	e := newTestEchoPool(t, testDB, cfg)

	userID, token := loginNewUser(t, e, "dl-success", false)

	filePath := filepath.Join(dir, "export.json")
	if err := os.WriteFile(filePath, []byte(`{"games":[]}`), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	now := time.Now()
	insertCompletedExportJob(t, testDB, "dl-success-job", userID, "export", filePath, &now)

	rec := sessionRequest(t, e, http.MethodGet, "/api/export/dl-success-job/download", token)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"games":[]}` {
		t.Fatalf("status = %d, want 200 with the file; body: %s", rec.Code, rec.Body)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "json") {
		t.Fatalf("Content-Type = %q, want it to contain 'json'", ct)
	}
}

// A restore loads jobs.file_path as the Backup has it, so the path is not
// always one the server wrote: a download neither serves nor, once the export
// has expired, removes a file outside the exports directory
// (GHSA-46xx-hgx4-hg96).
func TestDownload_APathOutsideTheExportsDirectoryIsNeitherServedNorRemoved(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	dir := exportStorage(t, cfg)
	e := newTestEchoPool(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "dl-outside", false)

	const secret = "not an export"
	outside := filepath.Join(cfg.StoragePath, "secret.json")
	nested := filepath.Join(dir, "sub", "secret.json")
	if err := os.MkdirAll(filepath.Dir(nested), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{outside, nested} {
		if err := os.WriteFile(p, []byte(secret), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	fresh, expired := time.Now(), time.Now().Add(-25*time.Hour)
	paths := []string{outside, filepath.Join(dir, "..", "secret.json"), nested, dir}
	for i, path := range paths {
		for j, completedAt := range []*time.Time{&fresh, &expired} {
			id := fmt.Sprintf("dl-outside-%d-%d", i, j)
			insertCompletedExportJob(t, testDB, id, userID, "export", path, completedAt)
			rec := sessionRequest(t, e, http.MethodGet, "/api/export/"+id+"/download", token)
			if rec.Code != http.StatusGone || strings.Contains(rec.Body.String(), secret) {
				t.Errorf("download of %q = %d %q, want 410", path, rec.Code, rec.Body)
			}
		}
	}
	for _, p := range []string{outside, nested} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s did not survive the downloads: %v", p, err)
		}
	}
}

// The export worker stores the path as STORAGE_PATH gives it, which is
// relative by default ("storage/exports/<file>"): such a path is served when it
// names a file in the exports directory, and refused when it climbs out of it.
func TestDownload_ARelativeStoragePath(t *testing.T) {
	truncateAllTables(t)
	t.Chdir(t.TempDir())
	cfg := testCfg()
	cfg.StoragePath = "storage"
	if err := os.MkdirAll(filepath.Join("storage", "exports"), 0o750); err != nil {
		t.Fatal(err)
	}
	e := newTestEchoPool(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "dl-relative", false)

	if err := os.WriteFile(filepath.Join("storage", "exports", "export.json"), []byte(`{"games":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("secret.json", []byte("not an export"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for id, tc := range map[string]struct {
		path string
		want int
	}{
		"dl-rel-export":  {"storage/exports/export.json", http.StatusOK},
		"dl-rel-climb":   {"storage/exports/../../secret.json", http.StatusGone},
		"dl-rel-outside": {"secret.json", http.StatusGone},
		"dl-rel-bare":    {"export.json", http.StatusGone},
	} {
		insertCompletedExportJob(t, testDB, id, userID, "export", tc.path, &now)
		rec := sessionRequest(t, e, http.MethodGet, "/api/export/"+id+"/download", token)
		if rec.Code != tc.want || strings.Contains(rec.Body.String(), "not an export") {
			t.Errorf("download of %q = %d %q, want %d", tc.path, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestDownload_WrongOwner(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEchoPool(t, testDB, cfg)

	// user2 owns the job; user1 makes the request.
	userID2 := "u-dl-owner2"
	insertAuthTestUser(t, testDB, userID2, "dlowner2", "pass123", true, false)
	now := time.Now()
	insertCompletedExportJob(t, testDB, "dl-wrong-owner-job", userID2, "export", "/tmp/fake.json", &now)

	_, token1 := loginNewUser(t, e, "dl-wrongowner", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/export/dl-wrong-owner-job/download", token1)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body: %s", rec.Code, rec.Body)
	}
}
