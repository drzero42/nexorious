package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/config"
	maint "github.com/drzero42/nexorious/internal/middleware"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/updatecheck"
)

func TestAppStateMiddleware_RedirectsToMigrate(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/some/page", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/migrate" {
		t.Errorf("expected redirect to /migrate, got %q", loc)
	}
}

func TestAppStateMiddleware_ApiReturnsJSON503(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user-games", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for /api path, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("expected no redirect for /api path, got Location %q", loc)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["app_state"] != "needs_migration" {
		t.Errorf("expected app_state=needs_migration, got %q", body["app_state"])
	}
}

func TestDBUnavailable_ApiReturnsJSON503(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateDBUnavailable)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user-games", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for /api path, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("expected no redirect for /api path, got Location %q", loc)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["app_state"] != "db_unavailable" {
		t.Errorf("expected app_state=db_unavailable, got %q", body["app_state"])
	}
}

func TestSetupGate_ApiReturnsJSON503(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	m.SetNeedsSetup(true)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/user-games", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for /api path, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("expected no redirect for /api path, got Location %q", loc)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["app_state"] != "needs_setup" {
		t.Errorf("expected app_state=needs_setup, got %q", body["app_state"])
	}
}

func TestAppStateMiddleware_BypassMigrationPaths(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/migrate/status", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code == http.StatusFound {
		t.Errorf("expected non-302 for bypass path, got 302")
	}
}

func TestAppStateMiddleware_ReadyStatePassesThrough(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code == http.StatusFound {
		t.Errorf("expected non-302 for ready state, got 302")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestDBUnavailable_RedirectsToErrorPage(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateDBUnavailable)
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/some/page", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/db-error") {
		t.Errorf("expected redirect to /db-error, got %q", loc)
	}
}

func TestDBUnavailable_EncodesFromParam(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateDBUnavailable)
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/user-games?page=2&sort=title", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "from=") {
		t.Errorf("expected encoded from param in Location, got %q", loc)
	}
}

func TestSetupGate_RedirectsArbitraryRoutes(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	migrator.SetNeedsSetup(true)
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/some/page", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/setup" {
		t.Errorf("expected redirect to /setup, got %q", loc)
	}
}

func TestSetupGate_BypassesHealthEndpoint(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	migrator.SetNeedsSetup(true)
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestSetupGate_BypassesMigrateRoutes(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	migrator.SetNeedsSetup(true)
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/api/migrate/status", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	// Should not redirect to /setup (migrate routes are bypassed).
	if loc := rec.Header().Get("Location"); loc == "/setup" {
		t.Errorf("migrate route should not redirect to /setup")
	}
}

// brandIconPaths are referenced from the static migrate and setup HTML pages
// (and auto-requested by browsers, the web app manifest among them); they must
// pass through both Gate 2 (AppStateNeedsMigration) and Gate 3 (NeedsSetup)
// and answer 200, not a redirect.
var brandIconPaths = []string{
	"/logo.svg",
	"/favicon.svg",
	"/favicon.ico",
	"/apple-touch-icon.png",
	"/manifest.webmanifest",
	"/icon-192.png",
	"/icon-512.png",
	"/icon-maskable-512.png",
}

func TestMigrationGate_BypassesBrandIconAssets(t *testing.T) {
	for _, path := range brandIconPaths {
		t.Run(path, func(t *testing.T) {
			m := migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
			e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("brand asset %s while migrating: status %d (Location %q), want 200",
					path, rec.Code, rec.Header().Get("Location"))
			}
		})
	}
}

func TestSetupGate_BypassesBrandIconAssets(t *testing.T) {
	for _, path := range brandIconPaths {
		t.Run(path, func(t *testing.T) {
			migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
			migrator.SetNeedsSetup(true)
			e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("brand asset %s while setup is needed: status %d (Location %q), want 200",
					path, rec.Code, rec.Header().Get("Location"))
			}
		})
	}
}

func TestHealth_Status(t *testing.T) {
	tests := []struct {
		name       string
		state      migrate.AppState
		needsSetup bool
		wantStatus string
	}{
		{name: "ready", state: migrate.AppStateReady, wantStatus: "ok"},
		{name: "setup pending", state: migrate.AppStateReady, needsSetup: true, wantStatus: "ok"},
		{name: "db unavailable", state: migrate.AppStateDBUnavailable, wantStatus: "db_unavailable"},
		{name: "needs migration", state: migrate.AppStateNeedsMigration, wantStatus: "needs_migration"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			migrator := migrate.NewMigratorForTest(tt.state)
			if tt.needsSetup {
				migrator.SetNeedsSetup(true)
			}
			e := api.New(testEncrypter, testCfg(), migrator, nil, "", nil, nil, "dev", "unknown", nil)
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", rec.Code)
			}
			var body map[string]any
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["status"] != tt.wantStatus {
				t.Errorf("expected status=%q, got %q", tt.wantStatus, body["status"])
			}
		})
	}
}

func TestHealth_ReportsIGDBStatusOk(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	cfg := testCfg()
	cfg.IGDBClientID = "test-id"
	cfg.IGDBClientSecret = "test-secret"
	igdbClient := igdb.NewClient(cfg, ratelimit.NewLocal(100, 100))
	e := api.New(testEncrypter, cfg, migrator, nil, "", igdbClient, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["igdb_status"] != igdb.StatusOK {
		t.Errorf("igdb_status = %v; want %q", body["igdb_status"], igdb.StatusOK)
	}
}

func TestHealth_ReportsIGDBStatusNotConfigured(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	igdbClient := igdb.NewClient(&config.Config{}, ratelimit.NewLocal(100, 100))
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", igdbClient, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["igdb_status"] != igdb.StatusNotConfigured {
		t.Errorf("igdb_status = %v; want %q", body["igdb_status"], igdb.StatusNotConfigured)
	}
}

func TestHealth_ReportsIGDBStatusInvalidCredentials(t *testing.T) {
	migrator := migrate.NewMigratorForTest(migrate.AppStateReady)
	igdbClient := igdb.NewInvalidCredentialsClient(ratelimit.NewLocal(100, 100))
	e := api.New(testEncrypter, testCfg(), migrator, nil, "", igdbClient, nil, "dev", "unknown", nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["igdb_status"] != igdb.StatusInvalidCredentials {
		t.Errorf("igdb_status = %v; want %q", body["igdb_status"], igdb.StatusInvalidCredentials)
	}
}

// newVersionTestEcho builds a ready, DB-backed Echo wired with the given
// version/commit/update state, seeds a user, logs in, and returns the handler
// plus the session token. The /api/version endpoint requires authentication
// (issue #1108), so version tests must present a session.
func newVersionTestEcho(t *testing.T, cfg *config.Config, version, commit string, st *updatecheck.State) (http.Handler, string) {
	t.Helper()
	truncateAllTables(t)
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, cfg, m, testDB, "", nil, nil, version, commit, st)
	insertAuthTestUser(t, testDB, "u-version-1", "versionuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "versionuser", "pass123")
	return e, token
}

func TestVersionEndpoint_RequiresAuth(t *testing.T) {
	truncateAllTables(t)
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, testCfg(), m, testDB, "", nil, nil, "1.2.3", "abc1234", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/version = %d, want 401", rec.Code)
	}
}

func TestVersionEndpoint_APIKeyBearer(t *testing.T) {
	truncateAllTables(t)
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, testCfg(), m, testDB, "", nil, nil, "1.2.3", "abc1234", nil)
	insertAuthTestUser(t, testDB, "user-version-key", "versionkeyuser", "pw", true, false)
	sessionID := insertAuthTestSession(t, testDB, "user-version-key")

	createRec := sessionRequest(t, e, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]any{"name": "version-test"})
	var createResp map[string]any
	_ = json.NewDecoder(createRec.Body).Decode(&createResp)
	rawKey, _ := createResp["key"].(string)

	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("API key auth on /api/version: status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["version"] != "1.2.3" {
		t.Errorf("version = %q, want %q", body["version"], "1.2.3")
	}
}

func TestVersionEndpoint(t *testing.T) {
	e, token := newVersionTestEcho(t, testCfg(), "1.2.3", "abc1234", nil)

	rec := sessionRequest(t, e, http.MethodGet, "/api/version", token)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	cc := rec.Header().Get("Cache-Control")
	if cc != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", cc, "no-store")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["version"] != "1.2.3" {
		t.Errorf("version = %q, want %q", body["version"], "1.2.3")
	}
	if body["commit"] != "abc1234" {
		t.Errorf("commit = %q, want %q", body["commit"], "abc1234")
	}
}

func getVersion(t *testing.T, e http.Handler, token string) map[string]any {
	t.Helper()
	rec := sessionRequest(t, e, http.MethodGet, "/api/version", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/version = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func TestVersionEndpoint_UpdateAvailable(t *testing.T) {
	cfg := testCfg()
	cfg.UpdateCheckEnabled = true
	st := updatecheck.NewState()
	st.Set("9.9.9", "https://github.com/drzero42/nexorious/releases/tag/v9.9.9")
	e, token := newVersionTestEcho(t, cfg, "0.1.0", "abc1234", st)

	body := getVersion(t, e, token)
	if body["update_available"] != true {
		t.Errorf("update_available = %v, want true", body["update_available"])
	}
	if body["latest_version"] != "9.9.9" {
		t.Errorf("latest_version = %v, want 9.9.9", body["latest_version"])
	}
	if body["release_url"] != "https://github.com/drzero42/nexorious/releases/tag/v9.9.9" {
		t.Errorf("release_url = %v", body["release_url"])
	}
	if body["update_check_enabled"] != true {
		t.Errorf("update_check_enabled = %v, want true", body["update_check_enabled"])
	}
	if body["version"] != "0.1.0" || body["commit"] != "abc1234" {
		t.Errorf("version/commit = %v/%v", body["version"], body["commit"])
	}
}

func TestVersionEndpoint_DevBuildNeverClaimsUpdate(t *testing.T) {
	cfg := testCfg()
	cfg.UpdateCheckEnabled = true
	st := updatecheck.NewState()
	st.Set("9.9.9", "https://github.com/drzero42/nexorious/releases/tag/v9.9.9")
	e, token := newVersionTestEcho(t, cfg, "dev", "unknown", st)

	body := getVersion(t, e, token)
	if body["update_available"] != false {
		t.Errorf("update_available = %v, want false for dev build", body["update_available"])
	}
	if body["latest_version"] != "" || body["release_url"] != "" {
		t.Errorf("latest_version/release_url = %v/%v, want empty", body["latest_version"], body["release_url"])
	}
}

func TestVersionEndpoint_CheckDisabled(t *testing.T) {
	cfg := testCfg()
	cfg.UpdateCheckEnabled = false
	st := updatecheck.NewState()
	st.Set("9.9.9", "https://github.com/drzero42/nexorious/releases/tag/v9.9.9")
	e, token := newVersionTestEcho(t, cfg, "0.1.0", "abc1234", st)

	body := getVersion(t, e, token)
	if body["update_check_enabled"] != false {
		t.Errorf("update_check_enabled = %v, want false", body["update_check_enabled"])
	}
	if body["update_available"] != false {
		t.Errorf("update_available = %v, want false when disabled", body["update_available"])
	}
	if body["latest_version"] != "" || body["release_url"] != "" {
		t.Errorf("latest_version/release_url = %v/%v, want empty", body["latest_version"], body["release_url"])
	}
}

func TestVersionEndpoint_NilStateIsSafe(t *testing.T) {
	cfg := testCfg()
	cfg.UpdateCheckEnabled = true
	e, token := newVersionTestEcho(t, cfg, "0.1.0", "abc1234", nil)

	body := getVersion(t, e, token)
	if body["update_available"] != false {
		t.Errorf("update_available = %v, want false with nil state", body["update_available"])
	}
}

func TestVersionEndpoint_EmptyStateNoUpdate(t *testing.T) {
	cfg := testCfg()
	cfg.UpdateCheckEnabled = true
	e, token := newVersionTestEcho(t, cfg, "0.1.0", "abc1234", updatecheck.NewState())

	body := getVersion(t, e, token)
	if body["update_available"] != false {
		t.Errorf("update_available = %v, want false with empty state", body["update_available"])
	}
	if body["latest_version"] != "" || body["release_url"] != "" {
		t.Errorf("latest_version/release_url = %v/%v, want empty", body["latest_version"], body["release_url"])
	}
}

func TestMetricsEndpoint_ServedAndBypassesGates(t *testing.T) {
	// Init the observability package so MetricsHandler() is non-nil. This sets the
	// process-global meter provider; t.Cleanup restores it via Shutdown so it does
	// not leak into other tests in this package.
	prov, err := observability.Init(&config.Config{OTELServiceName: "nexorious-test", OTELMetricsEnabled: true}, "test")
	if err != nil {
		t.Fatalf("observability.Init: %v", err)
	}
	t.Cleanup(func() { _ = prov.Shutdown(context.Background()) })

	tests := []struct {
		name     string
		migrator func() *migrate.Migrator
	}{
		{
			name: "db_unavailable gate",
			migrator: func() *migrate.Migrator {
				return migrate.NewMigratorForTest(migrate.AppStateDBUnavailable)
			},
		},
		{
			name: "needs_migration gate",
			migrator: func() *migrate.Migrator {
				return migrate.NewMigratorForTest(migrate.AppStateNeedsMigration)
			},
		},
		{
			name: "setup_required gate",
			migrator: func() *migrate.Migrator {
				m := migrate.NewMigratorForTest(migrate.AppStateReady)
				m.SetNeedsSetup(true)
				return m
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := api.New(testEncrypter, testCfg(), tt.migrator(), nil, "", nil, nil, "dev", "unknown", nil)

			req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("expected 200 for /metrics, got %d (gate should be bypassed)", rec.Code)
			}
			ct := rec.Header().Get("Content-Type")
			if !strings.HasPrefix(ct, "text/plain") {
				t.Errorf("expected Content-Type starting with text/plain, got %q", ct)
			}
		})
	}

	// Gate 4: /metrics must also bypass maintenance mode, so a Prometheus scrape
	// does not flap the target to DOWN during a restore window.
	t.Run("maintenance_mode", func(t *testing.T) {
		maint.SetMaintenanceMode(true)
		t.Cleanup(func() { maint.SetMaintenanceMode(false) })

		e := api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateReady), nil, "", nil, nil, "dev", "unknown", nil)
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected 200 for /metrics during maintenance, got %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("expected Content-Type starting with text/plain, got %q", ct)
		}
	})
}

// TestMetricsEndpoint_404WhenDisabled guards against the route falling through to
// the SPA catch-all when metrics are off: a scrape must get a clean 404, not
// index.html with 200. Init with metrics disabled deterministically sets
// MetricsHandler() nil regardless of test order.
func TestMetricsEndpoint_404WhenDisabled(t *testing.T) {
	prov, err := observability.Init(&config.Config{OTELServiceName: "nexorious-test", OTELMetricsEnabled: false}, "test")
	if err != nil {
		t.Fatalf("observability.Init: %v", err)
	}
	t.Cleanup(func() { _ = prov.Shutdown(context.Background()) })

	e := api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateReady), nil, "", nil, nil, "dev", "unknown", nil)
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for /metrics when metrics disabled, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "html") {
		t.Errorf("/metrics returned HTML (SPA fall-through), content-type %q", ct)
	}
}

// Echo v5.3 groups auto-register catch-all 404 routes that run the group's
// middleware; the empty-prefix admin group then 401'd the SPA root "/".
func TestUnauthenticatedUnmatchedRoutes_NotAuthGated(t *testing.T) {
	truncateAllTables(t)
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	e := api.New(testEncrypter, testCfg(), m, testDB, "", nil, nil, "dev", "unknown", nil)

	for path, want := range map[string]int{"/": 0, "/api/sync/no-such-route": http.StatusNotFound} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code == http.StatusUnauthorized || (want != 0 && rec.Code != want) {
			t.Errorf("GET %s: got %d, want %d (not 401)", path, rec.Code, want)
		}
	}
}

// /health identifies the process and reports a restore in progress, so a
// client that triggered a restore can wait for the restarted server (#1341):
// the id stays the same within one process, and the flag follows maintenance
// mode, which only a restore switches on.
func TestHealth_InstanceIDAndRestoreInProgress(t *testing.T) {
	e := api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateReady), nil, "", nil, nil, "dev", "unknown", nil)
	health := func() map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/health: got %d", rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	first := health()
	id, _ := first["instance_id"].(string)
	if id == "" {
		t.Fatalf("instance_id missing or empty: %v", first["instance_id"])
	}
	if first["restore_in_progress"] != false {
		t.Errorf("restore_in_progress = %v outside a restore, want false", first["restore_in_progress"])
	}

	maint.SetMaintenanceMode(true)
	t.Cleanup(func() { maint.SetMaintenanceMode(false) })
	during := health()
	if during["restore_in_progress"] != true {
		t.Errorf("restore_in_progress = %v during a restore, want true", during["restore_in_progress"])
	}
	if during["instance_id"] != id {
		t.Errorf("instance_id changed within one process: %v -> %v", id, during["instance_id"])
	}
}

// A restore that did not finish is held in the first gate (#1341): only the
// error page, its stylesheet, /health and /metrics are reachable. The
// migration routes are refused too, unlike in the migration states.
func TestRestoreFailed_Gate(t *testing.T) {
	e := api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateRestoreFailed), nil, "", nil, nil, "dev", "unknown", nil)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	for _, path := range []string{"/api/user-games", "/api/migrate/status"} {
		rec := get(path)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusServiceUnavailable || body["app_state"] != "restore_failed" {
			t.Errorf("%s: got %d %v, want 503 app_state=restore_failed", path, rec.Code, body)
		}
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/migrate/run", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/migrate/run: got %d, want 503", rec.Code)
	}
	for _, path := range []string{"/migrate", "/", "/setup"} {
		rec := get(path)
		if loc := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasPrefix(loc, "/db-error") {
			t.Errorf("%s: got %d to %q, want a redirect to /db-error", path, rec.Code, loc)
		}
	}

	page := get("/db-error")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Restore Did Not Finish") {
		t.Errorf("/db-error: got %d, want the restore-failed page", page.Code)
	}
	if strings.Contains(page.Body.String(), "location.reload") {
		t.Error("/db-error reloads itself in restore_failed; only a restart can leave the state")
	}

	health := get("/health")
	var body map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if health.Code != http.StatusOK || body["status"] != "restore_failed" {
		t.Errorf("/health: got %d status=%v, want 200 restore_failed", health.Code, body["status"])
	}
}

// A database server older than PostgreSQL 15 is held in the first gate like a
// restore that did not finish (#1625). The page names the server's version and
// does not reload itself, and /health reports the version for nexctl.
func TestDBVersionUnsupported_Gate(t *testing.T) {
	m := migrate.NewMigratorForTest(migrate.AppStateDBVersionUnsupported)
	m.SetServerVersionForTest(140025)
	e := api.New(testEncrypter, testCfg(), m, nil, "", nil, nil, "dev", "unknown", nil)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	for _, path := range []string{"/api/user-games", "/api/migrate/status"} {
		rec := get(path)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusServiceUnavailable || body["app_state"] != "db_version_unsupported" {
			t.Errorf("%s: got %d %v, want 503 app_state=db_version_unsupported", path, rec.Code, body)
		}
	}
	for _, path := range []string{"/migrate", "/", "/setup"} {
		rec := get(path)
		if loc := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasPrefix(loc, "/db-error") {
			t.Errorf("%s: got %d to %q, want a redirect to /db-error", path, rec.Code, loc)
		}
	}

	page := get("/db-error")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "PostgreSQL 14.25") ||
		!strings.Contains(page.Body.String(), "PostgreSQL 14 or older") {
		t.Errorf("/db-error: got %d, want the page naming PostgreSQL 14.25:\n%s", page.Code, page.Body.String())
	}
	if strings.Contains(page.Body.String(), "location.reload") {
		t.Error("/db-error reloads itself in db_version_unsupported")
	}

	health := get("/health")
	var body map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if health.Code != http.StatusOK || body["status"] != "db_version_unsupported" || body["postgres_version"] != "14.25" {
		t.Errorf("/health: got %d %v, want 200 db_version_unsupported with postgres_version 14.25", health.Code, body)
	}
}

// The endpoints left over from the Python port that no client called were
// removed (#1823). A request to one of them could still answer 404 from a
// live /:id route, so check the route table rather than the response.
func TestRemovedEndpointsAreNotRegistered(t *testing.T) {
	e := api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateReady), testDB, "", nil, nil, "dev", "unknown", nil)

	removed := map[string]bool{
		http.MethodGet + " /api/games":                                  true,
		http.MethodGet + " /api/games/:id":                              true,
		http.MethodGet + " /api/user-games/genres":                      true,
		http.MethodGet + " /api/platforms/:platform/default-storefront": true,
		http.MethodGet + " /api/jobs/summary":                           true,
		http.MethodPost + " /api/user-games/bulk-add-platforms":         true,
		http.MethodDelete + " /api/user-games/bulk-remove-platforms":    true,
	}
	routes := e.Router().Routes()
	if len(routes) == 0 {
		t.Fatal("router has no routes")
	}
	for _, r := range routes {
		if removed[r.Method+" "+r.Path] {
			t.Errorf("%s %s is still registered", r.Method, r.Path)
		}
	}
}

// The help an install serves is there without a session in every state, so
// the migration, setup and database-error pages can link to it (ADR 0016).
// Whether or not docs/dist holds a build, the help handler answers (a page or
// its 404), never a gate: its policy is the help's own.
func TestHelp_BypassesEveryGate(t *testing.T) {
	states := []struct {
		name     string
		migrator func() *migrate.Migrator
		restore  bool
	}{
		{name: "ready", migrator: func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateReady) }},
		{name: "db_unavailable", migrator: func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateDBUnavailable) }},
		{name: "restore_failed", migrator: func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateRestoreFailed) }},
		{name: "db_version_unsupported", migrator: func() *migrate.Migrator {
			return migrate.NewMigratorForTest(migrate.AppStateDBVersionUnsupported)
		}},
		{name: "needs_migration", migrator: func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateNeedsMigration) }},
		{name: "needs_setup", migrator: func() *migrate.Migrator {
			m := migrate.NewMigratorForTest(migrate.AppStateReady)
			m.SetNeedsSetup(true)
			return m
		}},
		{name: "restore_in_progress", restore: true, migrator: func() *migrate.Migrator { return migrate.NewMigratorForTest(migrate.AppStateReady) }},
	}
	paths := []string{"/help", "/help/", "/help/user/", "/help/admin/monitoring/", "/help/user-guide/", "/help/privacy/browser-helper/", "/help/user"}

	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			if st.restore {
				maint.SetMaintenanceMode(true)
				t.Cleanup(func() { maint.SetMaintenanceMode(false) })
			}
			e := api.New(testEncrypter, testCfg(), st.migrator(), nil, "", nil, nil, "dev", "unknown", nil)
			for _, path := range paths {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				if rec.Code == http.StatusFound || rec.Code == http.StatusServiceUnavailable || rec.Code == http.StatusUnauthorized {
					t.Errorf("GET %s: status %d (Location %q), want the help", path, rec.Code, rec.Header().Get("Location"))
					continue
				}
				if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "'wasm-unsafe-eval'") {
					t.Errorf("GET %s: status %d with policy %q, want the help's", path, rec.Code, csp)
				}
			}
		})
	}
}
