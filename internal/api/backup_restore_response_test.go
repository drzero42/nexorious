package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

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
