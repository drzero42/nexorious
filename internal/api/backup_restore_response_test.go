package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/backup"
)

// An unexpected restore failure answers a fixed message in every zone: the
// cause can name paths on disk or carry psql output, so it is only logged
// (#1553).
func TestWriteRestoreResponse_UnexpectedFailureDoesNotLeakCause(t *testing.T) {
	cause := errors.New("psql: could not open /var/lib/nexorious/backups/x.sql")

	for _, source := range []restoreSource{restoreStored, restoreUpload, restoreSetupUpload, restoreSetupDisk} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)

		if err := writeRestoreResponse(c, backup.RestoreResult{BackupID: "b-1"}, cause, source); err != nil {
			t.Fatalf("source %d: write response: %v", source, err)
		}

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("source %d: status = %d, want 500", source, rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("source %d: decode body %q: %v", source, rec.Body.String(), err)
		}
		if body["error"] != "restore failed" {
			t.Errorf("source %d: error = %v, want %q", source, body["error"], "restore failed")
		}
		if strings.Contains(rec.Body.String(), "/var/lib") {
			t.Errorf("source %d: body leaks the cause: %s", source, rec.Body.String())
		}
	}
}

// A refusal the admin can act on answers with its code and params, and keeps
// the fields every restore answer carries, so a client still learns whether
// the server restarts.
func TestWriteRestoreResponse_CodedRefusalKeepsRestoreFields(t *testing.T) {
	refusal := &backup.IncompatibleBackupError{Reason: apierror.New(apierror.BackupTooOld,
		apierror.P("migration", "20260601000001"), apierror.P("min", "20260612000001"))}
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)

	if err := writeRestoreResponse(c, backup.RestoreResult{BackupID: "b-1"}, refusal, restoreUpload); err != nil {
		t.Fatalf("write response: %v", err)
	}

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body["code"] != "backup_too_old" || body["error"] != refusal.Error() {
		t.Errorf("body = %s, want code backup_too_old and error %q", rec.Body.String(), refusal.Error())
	}
	params, _ := body["params"].(map[string]any)
	if params["migration"] != "20260601000001" || params["min"] != "20260612000001" {
		t.Errorf("params = %v, want the backup's and the minimum migration", body["params"])
	}
	for _, field := range []string{"restarting", "instance_id", "backup_id"} {
		if _, ok := body[field]; !ok {
			t.Errorf("body has no %q: %s", field, rec.Body.String())
		}
	}
}

// An admin's damaged upload answers with the error's text as the English
// message, unchanged, and passes the archive's description of the damage,
// without the sentence the catalogs already say, as the detail param.
func TestWriteRestoreResponse_DamagedUploadIsCodedForAdmin(t *testing.T) {
	damaged := fmt.Errorf("restore: %w: checksum verification failed", backup.ErrDamagedArchive)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)

	if err := writeRestoreResponse(c, backup.RestoreResult{}, damaged, restoreUpload); err != nil {
		t.Fatalf("write response: %v", err)
	}

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	params, _ := body["params"].(map[string]any)
	if body["code"] != "backup_damaged_detail" || body["error"] != damaged.Error() || params["error"] != damaged.Error() || params["detail"] != "checksum verification failed" {
		t.Errorf("body = %s, want code backup_damaged_detail, %q as error and param, and detail %q", rec.Body.String(), damaged.Error(), "checksum verification failed")
	}
}

// An incompatible-backup error without its coded reason is a bug in the
// module: it answers the unexpected failure rather than an empty refusal.
func TestWriteRestoreResponse_IncompatibleWithoutReasonIsUnexpected(t *testing.T) {
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)

	if err := writeRestoreResponse(c, backup.RestoreResult{}, &backup.IncompatibleBackupError{}, restoreUpload); err != nil {
		t.Fatalf("write response: %v", err)
	}

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"error":"restore failed"`) {
		t.Errorf("status %d body %s, want 500 restore failed", rec.Code, rec.Body.String())
	}
}

// A load that failed because the backup came from a newer pg_dump than the
// server is explained with both versions, in the setup zone too, and keeps
// the restore fields.
func TestWriteRestoreResponse_NewerDump(t *testing.T) {
	cause := fmt.Errorf("restore failed: %w (rolled back to pre-restore backup p-1)",
		&backup.NewerDumpError{Dump: backup.ClientVersion{Major: 18, Minor: 7}, Server: 160013, Err: errors.New("psql: unrecognized configuration parameter")})
	for _, source := range []restoreSource{restoreStored, restoreSetupUpload} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)
		res := backup.RestoreResult{BackupID: "b-1", Restarting: true, RolledBack: source == restoreStored}
		if err := writeRestoreResponse(c, res, cause, source); err != nil {
			t.Fatalf("write response: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
		if body["code"] != "backup_from_newer_postgres" || body["restarting"] != true {
			t.Errorf("source %d: body = %v, want code backup_from_newer_postgres and restarting", source, body)
		}
		if msg, _ := body["error"].(string); !strings.Contains(msg, "18.7") || !strings.Contains(msg, "16.13") {
			t.Errorf("source %d: error = %q, want both versions", source, msg)
		}
		if strings.Contains(rec.Body.String(), "unrecognized") {
			t.Errorf("source %d: body leaks psql output: %s", source, rec.Body.String())
		}
	}
}

// The restore's own refusals of the request answer with their codes and keep
// the message nexctl and MCP show.
func TestWriteRestoreResponse_RequestRefusalsAreCoded(t *testing.T) {
	cases := []struct {
		err        error
		source     restoreSource
		wantStatus int
		wantCode   string
	}{
		{fmt.Errorf("restore: %w", apierror.New(apierror.InvalidBackupID).Wrap(backup.ErrInvalidBackupID)), restoreStored, http.StatusBadRequest, "invalid_backup_id"},
		{apierror.New(apierror.SetupRestoreNotPending).Wrap(backup.ErrSetupNotPending), restoreSetupUpload, http.StatusForbidden, "setup_restore_not_pending"},
		{apierror.New(apierror.SetupRestoreCheckFailed).Wrap(backup.ErrSetupCheckFailed), restoreSetupDisk, http.StatusServiceUnavailable, "setup_restore_check_failed"},
	}
	for _, tc := range cases {
		t.Run(tc.wantCode, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)
			if err := writeRestoreResponse(c, backup.RestoreResult{}, tc.err, tc.source); err != nil {
				t.Fatalf("write response: %v", err)
			}
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body %q: %v", rec.Body.String(), err)
			}
			if body["code"] != tc.wantCode {
				t.Errorf("code = %v, want %q", body["code"], tc.wantCode)
			}
			if msg, _ := body["error"].(string); msg == "" || msg == "restore failed" {
				t.Errorf("error = %q, want the refusal's message", msg)
			}
		})
	}
}
