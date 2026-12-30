package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
)

func TestSettings_GetDefaultAndPatch(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-testuser1"
	insertAuthTestUser(t, testDB, userID, "settings-testuser1", "pass123", true, false)

	// Use the full Echo test harness via newTestEcho + session cookie
	// (same pattern as auth_test.go and games_test.go).
	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	doGetSettings := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	doPatchSettings := func(t *testing.T, bodyJSON string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	decodeResp := func(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("unmarshal settings response: %v", err)
		}
		return m
	}

	// GET with no row returns the default deal_region "us".
	rec := doGetSettings(t)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	got := decodeResp(t, rec)
	if got["deal_region"] != "us" {
		t.Fatalf("default deal_region want us, got %v", got["deal_region"])
	}

	// GET with no row returns the default theme "system".
	if got["theme"] != "system" {
		t.Fatalf("default theme want system, got %v", got["theme"])
	}

	// PATCH to a valid region round-trips.
	rec = doPatchSettings(t, `{"deal_region":"gb"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	got = decodeResp(t, rec)
	if got["deal_region"] != "gb" {
		t.Fatalf("PATCH response want deal_region=gb, got %v", got["deal_region"])
	}

	// GET again returns the persisted region.
	rec = doGetSettings(t)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET after PATCH want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	got = decodeResp(t, rec)
	if got["deal_region"] != "gb" {
		t.Fatalf("GET after PATCH want deal_region=gb, got %v", got["deal_region"])
	}

	// PATCH with an empty body must preserve the existing value (partial PATCH).
	// This guards the pre-SELECT that loads the current row before the upsert:
	// omitting deal_region must NOT reset it to the "us" default.
	rec = doPatchSettings(t, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty PATCH want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	got = decodeResp(t, rec)
	if got["deal_region"] != "gb" {
		t.Fatalf("empty PATCH want deal_region preserved as gb, got %v", got["deal_region"])
	}

	// PATCH with invalid region is rejected with 422.
	rec = doPatchSettings(t, `{"deal_region":"zz"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422 for invalid region, got %d: %s", rec.Code, rec.Body.String())
	}

	// date_format defaults to "auto" on a fresh GET.
	rec = doGetSettings(t)
	got = decodeResp(t, rec)
	if got["date_format"] != "auto" {
		t.Fatalf("default date_format want auto, got %v", got["date_format"])
	}

	// PATCH date_format round-trips and does not disturb deal_region.
	rec = doPatchSettings(t, `{"date_format":"dmy"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH date_format want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	got = decodeResp(t, rec)
	if got["date_format"] != "dmy" {
		t.Fatalf("PATCH response want date_format=dmy, got %v", got["date_format"])
	}
	if got["deal_region"] != "gb" {
		t.Fatalf("PATCH date_format must preserve deal_region=gb, got %v", got["deal_region"])
	}

	// GET reflects the persisted date_format.
	rec = doGetSettings(t)
	got = decodeResp(t, rec)
	if got["date_format"] != "dmy" {
		t.Fatalf("GET after PATCH want date_format=dmy, got %v", got["date_format"])
	}

	// Invalid date_format is rejected with 422.
	rec = doPatchSettings(t, `{"date_format":"bogus"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422 for invalid date_format, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSettings_PatchTheme(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-theme-user"
	insertAuthTestUser(t, testDB, userID, "settings-theme-user", "pass123", true, false)

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	doPatchSettings := func(t *testing.T, bodyJSON string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	// Valid theme persists.
	rec := doPatchSettings(t, `{"theme":"dark"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH theme: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"theme":"dark"`) {
		t.Fatalf("PATCH theme: body missing theme=dark: %s", rec.Body.String())
	}

	// Invalid theme → 422.
	rec = doPatchSettings(t, `{"theme":"hotpink"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PATCH invalid theme: got %d, want 422; body=%s", rec.Code, rec.Body.String())
	}

	// PATCH of deal_region preserves the previously-set theme.
	rec = doPatchSettings(t, `{"deal_region":"gb"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH deal_region: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"theme":"dark"`) {
		t.Fatalf("PATCH deal_region clobbered theme: %s", rec.Body.String())
	}
}

func TestSettings_Language(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-lang-user"
	insertAuthTestUser(t, testDB, userID, "settings-lang-user", "pass123", true, false)

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	do := func(t *testing.T, method, bodyJSON string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	language := func(t *testing.T, rec *httptest.ResponseRecorder) any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("unmarshal settings response: %v", err)
		}
		return m["language"]
	}

	// No settings row: language is auto.
	rec := do(t, http.MethodGet, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := language(t, rec); got != "auto" {
		t.Fatalf("default language want auto, got %v", got)
	}

	// A row created by saving another setting: language is auto.
	rec = do(t, http.MethodPatch, `{"deal_region":"gb"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH deal_region want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := language(t, do(t, http.MethodGet, "")); got != "auto" {
		t.Fatalf("language after saving deal_region want auto, got %v", got)
	}

	// Accepted shapes round-trip, including ones with no catalog: the server
	// checks the shape, not a list of languages.
	for _, lang := range []string{"en", "es", "es-MX", "fil", "xx", "auto"} {
		rec = do(t, http.MethodPatch, `{"language":"`+lang+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH language %q want 200, got %d: %s", lang, rec.Code, rec.Body.String())
		}
		if got := language(t, do(t, http.MethodGet, "")); got != lang {
			t.Fatalf("GET after PATCH language %q, got %v", lang, got)
		}
	}

	// Saving another setting preserves the language.
	if rec = do(t, http.MethodPatch, `{"language":"es"}`); rec.Code != http.StatusOK {
		t.Fatalf("PATCH language es want 200, got %d", rec.Code)
	}
	if rec = do(t, http.MethodPatch, `{"theme":"dark"}`); rec.Code != http.StatusOK {
		t.Fatalf("PATCH theme want 200, got %d", rec.Code)
	}
	if got := language(t, rec); got != "es" {
		t.Fatalf("PATCH theme clobbered language: got %v", got)
	}

	// Anything outside the shape is a 422 and leaves the saved value alone.
	for _, bad := range []string{"", "ES", "e", "english", "es-mx", "es_MX", "zh-Hans", "es-419", "es-MX-x", " es", "Auto"} {
		rec = do(t, http.MethodPatch, `{"language":"`+bad+`"}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("PATCH language %q want 422, got %d: %s", bad, rec.Code, rec.Body.String())
		}
	}
	if got := language(t, do(t, http.MethodGet, "")); got != "es" {
		t.Fatalf("rejected PATCH changed language: got %v", got)
	}
}

// TestSettings_BrowserLanguage covers the language the SPA reports while the
// language setting is "auto": it is stored next to the setting, never as it.
func TestSettings_BrowserLanguage(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-browser-lang"
	insertAuthTestUser(t, testDB, userID, "settings-browser-lang", "pass123", true, false)

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	do := func(t *testing.T, method, bodyJSON string, wantCode int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != wantCode {
			t.Fatalf("%s %s want %d, got %d: %s", method, bodyJSON, wantCode, rec.Code, rec.Body.String())
		}
		return rec
	}
	wantSaved := func(t *testing.T, language, browserLanguage string) {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(do(t, http.MethodGet, "", http.StatusOK).Body.Bytes(), &m); err != nil {
			t.Fatalf("unmarshal settings response: %v", err)
		}
		if m["language"] != language || m["browser_language"] != browserLanguage {
			t.Fatalf("language, browser_language = %v, %v; want %q, %q", m["language"], m["browser_language"], language, browserLanguage)
		}
	}

	// Empty until a browser reports one, without a settings row and with one.
	wantSaved(t, "auto", "")
	do(t, http.MethodPatch, `{"theme":"dark"}`, http.StatusOK)
	wantSaved(t, "auto", "")

	do(t, http.MethodPatch, `{"browser_language":"es"}`, http.StatusOK)
	wantSaved(t, "auto", "es")

	// Saving another setting, the language included, leaves it alone.
	do(t, http.MethodPatch, `{"theme":"light"}`, http.StatusOK)
	do(t, http.MethodPatch, `{"language":"en"}`, http.StatusOK)
	wantSaved(t, "en", "es")

	// A browser's language is always a real one, so "auto" is rejected too.
	for _, bad := range []string{"auto", "", "ES", "english", "es_MX"} {
		do(t, http.MethodPatch, `{"browser_language":"`+bad+`"}`, http.StatusUnprocessableEntity)
	}
	wantSaved(t, "en", "es")
}

// TestSettings_LanguageDefaultForChangelogRow covers a settings row created by
// the changelog's last-seen marker rather than by saving a setting.
func TestSettings_LanguageDefaultForChangelogRow(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-lang-changelog"
	insertAuthTestUser(t, testDB, userID, "settings-lang-changelog", "pass123", true, false)

	h := api.NewChangelogHandler(testDB, "0.90.0")
	h.Source = availableSource
	c, _ := newChangelogCtx(http.MethodGet, "/api/changelog", userID)
	if err := h.HandleGet(c); err != nil {
		t.Fatalf("changelog HandleGet: %v", err)
	}
	if queryLastSeen(t, userID) == nil {
		t.Fatal("changelog GET did not create the settings row")
	}

	var stored string
	if err := testDB.NewRaw("SELECT language FROM user_settings WHERE user_id = ?", userID).Scan(context.Background(), &stored); err != nil {
		t.Fatalf("read stored language: %v", err)
	}
	if stored != "auto" {
		t.Fatalf("stored language for changelog-created row want auto, got %q", stored)
	}

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"language":"auto"`) {
		t.Fatalf("GET settings want language auto, got %s", rec.Body.String())
	}
}

func TestSettings_DashboardSections(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-dash-user"
	insertAuthTestUser(t, testDB, userID, "settings-dash-user", "pass123", true, false)

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	do := func(t *testing.T, method, bodyJSON string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	// wantSaved checks the list a GET returns, as raw JSON so that null and []
	// differ.
	wantSaved := func(t *testing.T, want string) {
		t.Helper()
		rec := do(t, http.MethodGet, "")
		var m map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("unmarshal settings response: %v", err)
		}
		if got := string(m["dashboard_sections"]); got != want {
			t.Fatalf("dashboard_sections want %s, got %s", want, got)
		}
	}
	patch := func(t *testing.T, bodyJSON string, wantCode int) {
		t.Helper()
		if rec := do(t, http.MethodPatch, bodyJSON); rec.Code != wantCode {
			t.Fatalf("PATCH %s want %d, got %d: %s", bodyJSON, wantCode, rec.Code, rec.Body.String())
		}
	}

	// No settings row, then a row created by saving another setting.
	wantSaved(t, `[]`)
	patch(t, `{"theme":"dark"}`, http.StatusOK)
	wantSaved(t, `[]`)

	// Every section, in an order of the user's own; hidden defaults to false.
	patch(t, `{"dashboard_sections":[{"section":"loved","hidden":true},{"section":"figures"},{"section":"currently_playing"},{"section":"status_breakdown"},{"section":"almost_there"},{"section":"achievements_complete"},{"section":"top_genres"},{"section":"personal_stats"}]}`, http.StatusOK)
	wantSaved(t, `[{"section":"loved","hidden":true},{"section":"figures","hidden":false},{"section":"currently_playing","hidden":false},{"section":"status_breakdown","hidden":false},{"section":"almost_there","hidden":false},{"section":"achievements_complete","hidden":false},{"section":"top_genres","hidden":false},{"section":"personal_stats","hidden":false}]`)

	// A PATCH replaces the list, which need not name every section.
	const saved = `[{"section":"loved","hidden":false},{"section":"figures","hidden":true}]`
	patch(t, `{"dashboard_sections":`+saved+`}`, http.StatusOK)
	wantSaved(t, saved)

	// Saving another setting, or null, leaves the list alone.
	patch(t, `{"deal_region":"gb"}`, http.StatusOK)
	patch(t, `{"dashboard_sections":null}`, http.StatusOK)
	wantSaved(t, saved)

	// One unknown or repeated section refuses the whole list.
	patch(t, `{"dashboard_sections":[{"section":"loved"},{"section":"bogus"}]}`, http.StatusUnprocessableEntity)
	patch(t, `{"dashboard_sections":[{"section":"loved"},{"section":"loved","hidden":true}]}`, http.StatusUnprocessableEntity)
	wantSaved(t, saved)

	patch(t, `{"dashboard_sections":[]}`, http.StatusOK)
	wantSaved(t, `[]`)
}

func TestSettings_KeyboardShortcuts(t *testing.T) {
	truncateAllTables(t)
	userID := "u-settings-keys-user"
	insertAuthTestUser(t, testDB, userID, "settings-keys-user", "pass123", true, false)

	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)

	// want checks the setting in the answer to a request.
	want := func(t *testing.T, method, bodyJSON string, want bool) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/settings", bytes.NewBufferString(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		var got struct {
			KeyboardShortcuts *bool `json:"keyboard_shortcuts"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal settings response: %v", err)
		}
		if rec.Code != http.StatusOK || got.KeyboardShortcuts == nil || *got.KeyboardShortcuts != want {
			t.Fatalf("%s %s: want 200 with keyboard_shortcuts %t, got %d: %s", method, bodyJSON, want, rec.Code, rec.Body.String())
		}
	}

	// On without a settings row, and in a row created by saving another setting.
	want(t, http.MethodGet, "", true)
	want(t, http.MethodPatch, `{"theme":"dark"}`, true)

	// Turned off, it stays off when another setting is saved.
	want(t, http.MethodPatch, `{"keyboard_shortcuts":false}`, false)
	want(t, http.MethodPatch, `{"deal_region":"gb"}`, false)
	want(t, http.MethodGet, "", false)

	want(t, http.MethodPatch, `{"keyboard_shortcuts":true}`, true)
	want(t, http.MethodGet, "", true)

	// A row from before the setting existed.
	if _, err := testDB.ExecContext(context.Background(), "DELETE FROM user_settings"); err != nil {
		t.Fatalf("clear settings: %v", err)
	}
	insertUserSettings(t, userID, "0.17.1")
	want(t, http.MethodGet, "", true)
}

// A changed deal region clears the tracked prices and checks them again at
// once, quietly; saving the same region leaves them alone.
func TestSettings_DealRegionChecksPricesAgain(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	const userID = "u-settings-region"
	insertAuthTestUser(t, testDB, userID, "settings-region", "pass123", true, false)
	e := newTestEcho(t, testDB, testCfg())
	sessionID := insertAuthTestSession(t, testDB, userID)
	for _, q := range []string{
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (1, 'Hades', now(), now())`,
		`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at) VALUES ('ug', '` + userID + `', 1, true, now(), now())`,
		`INSERT INTO price_targets (user_game_id, min_discount) VALUES ('ug', 50)`,
		`INSERT INTO price_listings (id, user_game_id, seller, product_id, title, url, state, price, regular_price, currency, checked_at)
			VALUES ('l', 'ug', 'steam', '1', 'Hades', '', 'priced', 1000, 2000, 'USD', now())`,
	} {
		if _, err := testDB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	cancelled := 0
	for _, step := range []struct {
		body        string
		wantPrices  int
		wantChecked int
	}{
		{`{"deal_region":"us"}`, 1, 0}, // the default the user already has
		{`{"theme":"dark"}`, 1, 0},
		{`{"deal_region":"dk"}`, 0, 1},
		{`{"deal_region":"se"}`, 0, 1}, // corrected before the first check is done
	} {
		req := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(step.body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sessionID})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH %s: %d %s", step.body, rec.Code, rec.Body.String())
		}
		var prices, checks int
		if err := testDB.NewRaw(`SELECT (SELECT count(*) FROM price_listings WHERE price IS NOT NULL),
			(SELECT count(*) FROM jobs WHERE job_type = 'price_check' AND source = 'manual' AND status <> 'cancelled' AND user_id = ?)`, userID).Scan(ctx, &prices, &checks); err != nil {
			t.Fatal(err)
		}
		if prices != step.wantPrices || checks != step.wantChecked {
			t.Errorf("after %s: %d prices and %d checks, want %d and %d", step.body, prices, checks, step.wantPrices, step.wantChecked)
		}
	}
	// The check of the region that was left is replaced, not joined.
	if err := testDB.NewRaw(`SELECT count(*) FROM jobs WHERE job_type = 'price_check' AND status = 'cancelled'`).Scan(ctx, &cancelled); err != nil {
		t.Fatal(err)
	}
	if cancelled != 1 {
		t.Errorf("%d cancelled checks, want the one of the first region", cancelled)
	}
}
