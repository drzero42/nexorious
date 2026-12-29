package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/migrate"
)

// wantSecurityHeaders are set on every response, with no setting (#1753).
var wantSecurityHeaders = map[string]string{
	"X-Content-Type-Options": "nosniff",
	"Referrer-Policy":        "same-origin",
	"X-Frame-Options":        "DENY",
	"Content-Security-Policy": "script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' blob: https://images.igdb.com; object-src 'none'; base-uri 'self'; " +
		"frame-ancestors 'none'",
}

// Every response carries the security headers, whatever answers it: the SPA,
// an API error, a state gate's redirect or JSON, and the standalone pages.
func TestSecurityHeaders_OnEveryResponse(t *testing.T) {
	needsSetup := func() *migrate.Migrator {
		m := migrate.NewMigratorForTest(migrate.AppStateReady)
		m.SetNeedsSetup(true)
		return m
	}
	cases := []struct {
		name     string
		migrator func() *migrate.Migrator
		path     string
	}{
		{"SPA", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateReady) }, "/"},
		{"unknown API route", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateReady) }, "/api/no-such-route"},
		{"health", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateReady) }, "/health"},
		{"db-error page", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateDBUnavailable) }, "/db-error"},
		{"db-error gate redirect", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateDBUnavailable) }, "/games"},
		{"migrate page", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateNeedsMigration) }, "/migrate"},
		{"migrate gate JSON", func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateNeedsMigration) }, "/api/user-games"},
		{"setup page", needsSetup, "/setup"},
		{"setup gate redirect", needsSetup, "/games"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := api.New(testEncrypter, testCfg(), tc.migrator(), nil, "", nil, nil, "dev", "unknown", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			for name, want := range wantSecurityHeaders {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("GET %s (%d): %s = %q, want %q", tc.path, rec.Code, name, got, want)
				}
			}
		})
	}
}

// Each standalone page loads its script from a file, so the file must get
// through the gate that holds every other route while the page is shown.
func TestStandalonePageScripts_ServedInTheirState(t *testing.T) {
	needsSetup := migrate.NewMigratorForTest(migrate.AppStateReady)
	needsSetup.SetNeedsSetup(true)
	cases := []struct {
		path     string
		migrator *migrate.Migrator
	}{
		{"/static/db-error.js", migrate.NewMigratorForTest(migrate.AppStateDBUnavailable)},
		{"/static/db-error.js", migrate.NewMigratorForTest(migrate.AppStateRestoreFailed)},
		{"/static/migrate.js", migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)},
		{"/static/setup.js", needsSetup},
	}
	for _, tc := range cases {
		t.Run(tc.path+" in "+tc.migrator.State().String(), func(t *testing.T) {
			e := api.New(testEncrypter, testCfg(), tc.migrator, nil, "", nil, nil, "dev", "unknown", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, Location %q", tc.path, rec.Code, rec.Header().Get("Location"))
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
				t.Errorf("GET %s: Content-Type = %q, want text/javascript", tc.path, ct)
			}
			if rec.Body.Len() == 0 {
				t.Errorf("GET %s: empty body", tc.path)
			}
		})
	}
}
