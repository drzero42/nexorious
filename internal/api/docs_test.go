package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetDoc_AuthedUserGetsUserGuide(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-ug", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/docs/user-guide", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Errorf("Content-Type = %q, want text/markdown", ct)
	}
	if rec.Body.Len() == 0 {
		t.Error("expected non-empty markdown body")
	}
}

func TestGetDoc_AnonymousIsUnauthorized(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())

	req := httptest.NewRequest(http.MethodGet, "/api/docs/user-guide", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", rec.Code, rec.Body)
	}
}

func TestGetDoc_AdminGuideForbiddenForRegularUser(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-ag-reg", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/docs/admin-guide", tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body)
	}
}

func TestGetDoc_AdminGuideAllowedForAdmin(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-ag-adm", true)

	rec := sessionRequest(t, e, http.MethodGet, "/api/docs/admin-guide", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
	}
}

func TestGetDoc_UnknownSlugIs404(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-404", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/docs/does-not-exist", tok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body)
	}
}

// Only the user and admin guides are embedded (docs/embed.go). The reference
// docs remain in the repo for GitHub viewing but must not be served in-app.
func TestGetDoc_ReferenceDocsNotServed(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-ref", false)

	for _, slug := range []string{"sync", "maintenance", "import-export-format", "darkadia-import"} {
		rec := sessionRequest(t, e, http.MethodGet, "/api/docs/"+slug, tok)
		if rec.Code != http.StatusNotFound {
			t.Errorf("/api/docs/%s = %d, want 404; body=%s", slug, rec.Code, rec.Body)
		}
	}
}

func TestGetDoc_InvalidSlugRejected(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "doc-bad", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/docs/..%2f..%2fgo.mod", tok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal slug returned %d, want 404; body=%s", rec.Code, rec.Body)
	}
}
