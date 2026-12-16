package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

// Go's MIME table has no .webmanifest; without an explicit type the file
// server sniffs it as text/plain, which manifest validators flag.
func TestSPAHandler_ServesWebManifestAsManifestJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"Nexorious"}`)},
	}
	e := echo.New()
	e.GET("/*", spaHandler(fsys))

	req := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/manifest+json" {
		t.Errorf("Content-Type %q, want application/manifest+json", got)
	}
	if got := rec.Body.String(); got != `{"name":"Nexorious"}` {
		t.Errorf("body %q, want the manifest", got)
	}
}
