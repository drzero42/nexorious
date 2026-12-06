package api_test

// Tests for backup API handlers.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/backup"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/migrate"
)

// testServerVersion is the shared test server's version.
func testServerVersion(t *testing.T) nexdb.ServerVersion {
	t.Helper()
	v, err := nexdb.ReadServerVersion(context.Background(), testDB)
	if err != nil {
		t.Fatalf("read server version: %v", err)
	}
	return v
}

// useMatchingClient makes the test server's major version have a usable
// client, so a handler gets past its client check whatever is installed. The
// client is never run: a test that loads a dump uses the backup package's.
func useMatchingClient(t *testing.T) {
	t.Helper()
	major := testServerVersion(t).Major()
	t.Cleanup(backup.OverrideClients(backup.Client{Dir: "/nonexistent/pg" + fmt.Sprint(major),
		Version: backup.ClientVersion{Major: major, Minor: 99}}))
}

// useNoMatchingClient leaves only a client of a newer major version than the
// test server, which is never used for it.
func useNoMatchingClient(t *testing.T) {
	t.Helper()
	major := testServerVersion(t).Major() + 1
	t.Cleanup(backup.OverrideClients(backup.Client{Dir: "/opt/pg" + fmt.Sprint(major) + "/bin",
		Version: backup.ClientVersion{Major: major, Minor: 0}}))
}

// assertNoClientRefusal checks an answer refusing for want of a client: the
// admin's names the server's version and the clients found, the setup zone's
// names neither.
func assertNoClientRefusal(t *testing.T, rec *httptest.ResponseRecorder, setupZone bool) {
	t.Helper()
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	server := testServerVersion(t).String()
	if setupZone {
		if body.Code != "pg_client_unavailable_setup" {
			t.Errorf("code = %q, want pg_client_unavailable_setup", body.Code)
		}
		if strings.Contains(rec.Body.String(), server) || strings.Contains(rec.Body.String(), "/opt/pg") {
			t.Errorf("setup-zone refusal names the server version or a client directory: %s", rec.Body.String())
		}
		return
	}
	if body.Code != "pg_client_unavailable" {
		t.Errorf("code = %q, want pg_client_unavailable", body.Code)
	}
	if !strings.Contains(rec.Body.String(), server) || !strings.Contains(rec.Body.String(), "/opt/pg") {
		t.Errorf("refusal does not name the server version %s and the clients found: %s", server, rec.Body.String())
	}
}

// newTestEchoBackup creates an Echo instance with a real backup service.
func newTestEchoBackup(t *testing.T, db *bun.DB, svc *backup.Service) interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
} {
	t.Helper()
	cfg := testCfg()
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	return api.New(testEncrypter, cfg, m, db, "", nil, svc, "dev", "unknown", nil)
}

// writeManifestArchive writes a minimal .tar.gz containing just a manifest.json
// with the given migration_version. Enough to drive ValidateArchive's
// version-compatibility checks (which run before the database.sql/checksum
// checks).
func writeManifestArchive(t *testing.T, dir, filename, migrationVersion string) {
	t.Helper()
	manifest := `{"version":1,"created_at":"2026-01-01T00:00:00Z","app_version":"0.15.0","migration_version":"` + migrationVersion + `","backup_type":"manual","database_file":"database.sql"}`
	f, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	defer func() { _ = f.Close() }()
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	body := []byte(manifest)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "backup-x/manifest.json", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatalf("write header: %v", err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatalf("write body: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
}

// TestHandleSetupRestoreFromDisk_PreV0171ShowsMessage is the regression test for
// the swallowed-message bug: a pre-v0.17.1 backup must be rejected with a clear,
// actionable 400 (not a generic "restore failed"), and the database must be left
// untouched so setup can be retried.
func TestHandleSetupRestoreFromDisk_PreV0171ShowsMessage(t *testing.T) {
	useMatchingClient(t)
	truncateAllTables(t) // no users → requireNoUsers gate open

	backupDir := t.TempDir()
	writeManifestArchive(t, backupDir, "old.tar.gz", "20260601000001") // below the floor

	svc := backup.NewService(testDB, "", backupDir, "", "0.90.0")
	svc.SetMigrationWindow("20260620000001", "20260612000001")
	e := newTestEchoBackup(t, testDB, svc)

	body, _ := json.Marshal(map[string]string{"filename": "old.tar.gz"})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore/disk", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "v0.17.1") {
		t.Errorf("body should explain the v0.17.1 requirement, got: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "restore failed") {
		t.Errorf("body should not be the generic 'restore failed', got: %s", rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// HandleGetConfig
// ---------------------------------------------------------------------------

func TestHandleGetConfig_Success(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-getcfg")

	req := httptest.NewRequest(http.MethodGet, "/api/admin/backups/config", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if _, ok := body["schedule"]; !ok {
		t.Error("response missing 'schedule' field")
	}
}

// ---------------------------------------------------------------------------
// HandleUpdateConfig
// ---------------------------------------------------------------------------

func TestHandleUpdateConfig_InvalidSchedule(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-sch")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "biweekly",
		"schedule_time":   "02:00",
		"schedule_day":    0,
		"retention_mode":  "days",
		"retention_value": 7,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
	assertCode(t, rec, "invalid_schedule")
}

// A weekly schedule on a day outside 0–6 is refused with its code, not
// answered through the cron builder's plain error.
func TestHandleUpdateConfig_InvalidScheduleDay(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-day")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "weekly",
		"schedule_time":   "02:00",
		"schedule_day":    7,
		"retention_mode":  "days",
		"retention_value": 7,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
	assertCode(t, rec, "invalid_schedule_day")
}

func TestHandleUpdateConfig_InvalidRetentionMode(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-ret")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "daily",
		"schedule_time":   "02:00",
		"schedule_day":    0,
		"retention_mode":  "all_time",
		"retention_value": 7,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
	assertCode(t, rec, "invalid_retention_mode")
}

func TestHandleUpdateConfig_InvalidRetentionValue(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-retval")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "daily",
		"schedule_time":   "02:00",
		"schedule_day":    0,
		"retention_mode":  "days",
		"retention_value": 0,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestHandleUpdateConfig_InvalidCronTime(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-cron")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "weekly",
		"schedule_time":   "invalid",
		"schedule_day":    0,
		"retention_mode":  "days",
		"retention_value": 7,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleUpdateConfig_Success(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoBackup(t, testDB, backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0"))
	_, tok := setupAdminUser(t, testDB, e, "backup-ucfg-ok")

	body, _ := json.Marshal(map[string]any{
		"schedule":        "daily",
		"schedule_time":   "03:00",
		"schedule_day":    0,
		"retention_mode":  "count",
		"retention_value": 5,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// HandleListBackups
// ---------------------------------------------------------------------------

func TestHandleListBackups_EmptyList(t *testing.T) {
	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-list-empty")

	req := httptest.NewRequest(http.MethodGet, "/api/admin/backups", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["total"] != float64(0) {
		t.Errorf("expected total=0, got %v", body["total"])
	}
}

// ---------------------------------------------------------------------------
// HandleDeleteBackup
// ---------------------------------------------------------------------------

func TestHandleDeleteBackup_NotFound(t *testing.T) {
	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-del-notfound")

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/backups/nonexistent-backup", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A delete that fails answers a fixed message: the cause names the backup's
// path on disk, so it goes to the log, never the response (#1553).
func TestHandleDeleteBackup_FailureDoesNotLeakCause(t *testing.T) {
	truncateAllTables(t)
	backupDir := t.TempDir()
	// A non-empty directory where the archive should be makes os.Remove fail
	// with an error carrying the path.
	if err := os.MkdirAll(filepath.Join(backupDir, "stuck.tar.gz", "inner"), 0o750); err != nil {
		t.Fatal(err)
	}
	svc := backup.NewService(testDB, "", backupDir, t.TempDir(), "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-del-fail")

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/backups/stuck", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body["error"] != "failed to delete backup" {
		t.Errorf("error = %q, want %q", body["error"], "failed to delete backup")
	}
}

// ---------------------------------------------------------------------------
// HandleDownloadBackup
// ---------------------------------------------------------------------------

func TestHandleDownloadBackup_NotFound(t *testing.T) {
	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-dl-notfound")

	req := httptest.NewRequest(http.MethodGet, "/api/admin/backups/nonexistent/download", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// HandleRestore
// ---------------------------------------------------------------------------

func TestHandleRestore_MissingConfirm(t *testing.T) {
	useMatchingClient(t)

	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-restore-noconfirm")

	body, _ := json.Marshal(map[string]any{"confirm": false})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/backups/backup-123/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, "restore_confirm_required")
}

func TestHandleRestore_NoMatchingClient(t *testing.T) {
	useNoMatchingClient(t)

	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-restore-nopsql")

	body, _ := json.Marshal(map[string]any{"confirm": true})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/backups/backup-123/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assertNoClientRefusal(t, rec, false)
}

// The setup-zone restore endpoints refuse without a client too, after their
// no-users gate and without naming the server version or client directories.
func TestSetupRestore_NoMatchingClient(t *testing.T) {
	useNoMatchingClient(t)
	truncateAllTables(t)
	svc := backup.NewService(testDB, "", t.TempDir(), "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)

	diskBody, _ := json.Marshal(map[string]string{"filename": "anything.tar.gz"})
	diskReq := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore/disk", bytes.NewReader(diskBody))
	diskReq.Header.Set("Content-Type", "application/json")
	for name, req := range map[string]*http.Request{"disk": diskReq, "upload": setupUploadRequest(t)} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assertNoClientRefusal(t, rec, true)
		})
	}
}

// ---------------------------------------------------------------------------
// HandleRestoreUpload
// ---------------------------------------------------------------------------

func TestHandleRestoreUpload_MissingFile(t *testing.T) {
	useMatchingClient(t)

	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-upload-nofile")

	req := httptest.NewRequest(http.MethodPost, "/api/admin/backups/restore/upload", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, "restore_file_required")
}

// ---------------------------------------------------------------------------
// HandleCreateBackup
// ---------------------------------------------------------------------------

func TestHandleCreateBackup_NoMatchingClient(t *testing.T) {
	useNoMatchingClient(t)

	truncateAllTables(t)
	backupDir := t.TempDir()
	storageDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, storageDir, "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-create-nopgdump")

	req := httptest.NewRequest(http.MethodPost, "/api/admin/backups", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assertNoClientRefusal(t, rec, false)
}

// ---------------------------------------------------------------------------
// HandleSetupRestoreFromDisk
// ---------------------------------------------------------------------------

func TestHandleSetupRestoreFromDisk_FilenameValidation(t *testing.T) {
	useMatchingClient(t)

	truncateAllTables(t)

	// Set up a backup dir with one valid-looking filename present (used by the
	// symlink case — points to a target we create alongside it) and one absent
	// (for the 404 case).
	backupDir := t.TempDir()
	realFile := filepath.Join(backupDir, "real.tar.gz")
	if err := os.WriteFile(realFile, []byte("not-a-real-archive"), 0o644); err != nil {
		t.Fatalf("write real.tar.gz: %v", err)
	}
	symlinkName := "linked.tar.gz"
	if err := os.Symlink(realFile, filepath.Join(backupDir, symlinkName)); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	svc := backup.NewService(testDB, "", backupDir, "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)

	cases := []struct {
		name     string
		filename string
		wantCode int
		wantErr  string // the answer's error code
	}{
		{"empty", "", http.StatusBadRequest, "restore_filename_required"},
		{"forward-slash", "../etc/passwd", http.StatusBadRequest, "invalid_restore_filename"},
		{"subdir", "sub/file.tar.gz", http.StatusBadRequest, "invalid_restore_filename"},
		{"backslash", `bad\name.tar.gz`, http.StatusBadRequest, "invalid_restore_filename"},
		{"dotdot-bare", "..", http.StatusBadRequest, "invalid_restore_filename"},
		{"not-in-dir", "nope.tar.gz", http.StatusNotFound, "not_found"},
		{"symlink", symlinkName, http.StatusBadRequest, "invalid_restore_filename"},
		{"nul-byte", "real\x00.tar.gz", http.StatusBadRequest, "invalid_restore_filename"},
		{"trailing-whitespace", "real.tar.gz ", http.StatusBadRequest, "invalid_restore_filename"},
		{"leading-whitespace", " real.tar.gz", http.StatusBadRequest, "invalid_restore_filename"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]string{"filename": tc.filename})
			req := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore/disk", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantCode, rec.Body.String())
			}
			assertCode(t, rec, tc.wantErr)
		})
	}
}

// TestHandleSetupListBackups_RejectsWhenUsersExist asserts the list endpoint's
// shared requireNoUsers gate. Always runs — no psql dependency.
func TestHandleSetupListBackups_RejectsWhenUsersExist(t *testing.T) {
	truncateAllTables(t)

	backupDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)

	// Create one admin so the gate is closed.
	_, _ = setupAdminUser(t, testDB, e, "setup-gate-list")

	req := httptest.NewRequest(http.MethodGet, "/api/auth/setup/backups", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("GET /backups: status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	assertOnlyRefusal(t, rec, "setup_restore_not_pending", "no users exist")
}

// TestHandleSetupRestoreFromDisk_RejectsWhenUsersExist asserts the disk-restore
// endpoint's shared requireNoUsers gate.
func TestHandleSetupRestoreFromDisk_RejectsWhenUsersExist(t *testing.T) {
	useMatchingClient(t)

	truncateAllTables(t)

	backupDir := t.TempDir()
	svc := backup.NewService(testDB, "", backupDir, "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)

	// Create one admin so the gate is closed.
	_, _ = setupAdminUser(t, testDB, e, "setup-gate-disk")

	body, _ := json.Marshal(map[string]string{"filename": "anything.tar.gz"})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore/disk", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST /restore/disk: status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	assertOnlyRefusal(t, rec, "setup_restore_not_pending", "no users exist")
}

// TestHandleSetupRestore_RejectsWhenUsersExist asserts the upload-restore
// endpoint's requireNoUsers gate stops the handler: an unauthenticated caller
// must not reach the restore once a user exists.
func TestHandleSetupRestore_RejectsWhenUsersExist(t *testing.T) {
	useMatchingClient(t)

	truncateAllTables(t)

	svc := backup.NewService(testDB, "", t.TempDir(), "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, _ = setupAdminUser(t, testDB, e, "setup-gate-upload")

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, setupUploadRequest(t))
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST /restore: status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	assertOnlyRefusal(t, rec, "setup_restore_not_pending", "no users exist")
}

// TestSetupRestoreGate_FailsClosedWhenUserCountFails asserts that when the
// users count cannot be read, every setup-zone restore endpoint refuses
// instead of treating the instance as not yet set up. The table is empty, so
// only the failed query (cancelled request context) can cause the refusal.
func TestSetupRestoreGate_FailsClosedWhenUserCountFails(t *testing.T) {
	truncateAllTables(t)

	svc := backup.NewService(testDB, "", t.TempDir(), "", "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)

	diskBody, _ := json.Marshal(map[string]string{"filename": "anything.tar.gz"})
	diskReq := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore/disk", bytes.NewReader(diskBody))
	diskReq.Header.Set("Content-Type", "application/json")

	cases := []struct {
		name string
		req  *http.Request
	}{
		{"list", httptest.NewRequest(http.MethodGet, "/api/auth/setup/backups", nil)},
		{"disk", diskReq},
		{"upload", setupUploadRequest(t)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, tc.req.WithContext(ctx))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want 503: %s", rec.Code, rec.Body.String())
			}
			assertOnlyRefusal(t, rec, "setup_restore_check_failed", "could not verify")
		})
	}
}

// setupUploadRequest builds a multipart POST to the setup-zone upload-restore
// endpoint carrying a small non-archive file.
func setupUploadRequest(t *testing.T) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "backup.tar.gz")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write([]byte("not an archive")); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

// assertCode asserts the response body's "code" is want.
func assertCode(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	var got struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if got.Code != want {
		t.Errorf("code = %q, want %q: %s", got.Code, want, rec.Body.String())
	}
}

// assertOnlyRefusal asserts the response body is exactly one JSON object whose
// "code" is wantCode and whose "error" contains want. A second JSON value
// means the handler kept running after the gate wrote its refusal — the
// status code alone cannot show that, because the first WriteHeader wins.
func assertOnlyRefusal(t *testing.T, rec *httptest.ResponseRecorder, wantCode, want string) {
	t.Helper()
	dec := json.NewDecoder(rec.Body)
	var got map[string]string
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("decode refusal body: %v", err)
	}
	if got["code"] != wantCode {
		t.Errorf("code = %q, want %q", got["code"], wantCode)
	}
	if !strings.Contains(got["error"], want) {
		t.Errorf("error = %q, want it to contain %q", got["error"], want)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		t.Errorf("handler continued after the refusal; extra body: %s (err=%v)", extra, err)
	}
}

// Deleting a backup and changing the backup schedule are refused while the
// service lock is held, as it is for the whole of a restore (#1341).
func TestBackupChangesRefusedWhileLocked(t *testing.T) {
	truncateAllTables(t)
	svc := backup.NewService(testDB, "", t.TempDir(), t.TempDir(), "0.1.0")
	e := newTestEchoBackup(t, testDB, svc)
	_, tok := setupAdminUser(t, testDB, e, "backup-locked")

	requests := map[string]func() *http.Request{
		"delete": func() *http.Request {
			return httptest.NewRequest(http.MethodDelete, "/api/admin/backups/nexorious-backup-x", nil)
		},
		"schedule": func() *http.Request {
			body := `{"schedule":"daily","schedule_time":"03:00","retention_mode":"count","retention_value":3}`
			r := httptest.NewRequest(http.MethodPut, "/api/admin/backups/config", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			return r
		},
	}
	for name, newReq := range requests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := svc.Exclusive(func() error {
				req := newReq()
				req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
				e.ServeHTTP(rec, req)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusConflict {
				t.Errorf("status = %d, want 409: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A damaged archive the caller uploaded or named is the caller's fault (400);
// a stored backup that no longer verifies is the server's (500). Either way
// the restore was refused before it started, so the server does not restart.
func TestRestore_DamagedArchiveStatus(t *testing.T) {
	useMatchingClient(t)
	const storedID = "nexorious-backup-20260101-000000-abcdef"
	junk := []byte("not an archive")

	uploadTo := func(path string) *http.Request {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, err := mw.CreateFormFile("file", "backup.tar.gz")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(junk); err != nil {
			t.Fatal(err)
		}
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return req
	}
	jsonTo := func(path string, body any) *http.Request {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		return req
	}

	cases := []struct {
		name       string
		admin      bool
		req        func() *http.Request
		wantStatus int
		wantError  string
	}{
		{"admin upload", true, func() *http.Request { return uploadTo("/api/admin/backups/restore/upload") },
			http.StatusBadRequest, "the backup archive is damaged: read manifest"},
		{"setup upload", false, func() *http.Request { return uploadTo("/api/auth/setup/restore") },
			http.StatusBadRequest, "the backup archive is damaged or incomplete"},
		{"setup disk", false, func() *http.Request {
			return jsonTo("/api/auth/setup/restore/disk", map[string]string{"filename": storedID + ".tar.gz"})
		}, http.StatusBadRequest, "the backup archive is damaged or incomplete"},
		{"stored backup", true, func() *http.Request {
			return jsonTo("/api/admin/backups/"+storedID+"/restore", map[string]any{"confirm": true})
		}, http.StatusInternalServerError, "the backup archive is damaged"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			backupDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(backupDir, storedID+".tar.gz"), junk, 0o600); err != nil {
				t.Fatal(err)
			}
			svc := backup.NewService(testDB, "", backupDir, t.TempDir(), "0.1.0")
			e := newTestEchoBackup(t, testDB, svc)
			req := tc.req()
			if tc.admin {
				_, tok := setupAdminUser(t, testDB, e, "damaged-"+strings.ReplaceAll(tc.name, " ", "-"))
				req.AddCookie(&http.Cookie{Name: "session_id", Value: tok})
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var body struct {
				Error      string `json:"error"`
				Restarting bool   `json:"restarting"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(body.Error, tc.wantError) {
				t.Errorf("error = %q, want it to contain %q", body.Error, tc.wantError)
			}
			if !tc.admin && strings.Contains(body.Error, "gzip") {
				t.Errorf("setup-zone error leaks detail: %q", body.Error)
			}
			if body.Restarting {
				t.Error("restarting = true after a refusal")
			}
		})
	}
}
