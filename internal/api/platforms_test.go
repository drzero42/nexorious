package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
)

// ─── Platform list tests ──────────────────────────────────────────────────────

func TestListPlatforms(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	insertAuthTestUser(t, testDB, "u-plat-list-1", "platlistuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "platlistuser", "pass123")

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	platforms, ok := resp["platforms"].([]any)
	if !ok || len(platforms) == 0 {
		t.Fatal("expected platforms, got empty list")
	}

	// Find pc-windows and check it has storefronts
	var pcWindows map[string]any
	for _, p := range platforms {
		pm := p.(map[string]any)
		if pm["name"] == "pc-windows" {
			pcWindows = pm
			break
		}
	}
	if pcWindows == nil {
		t.Fatal("expected pc-windows platform in list")
	}
	storefronts, ok := pcWindows["storefronts"].([]any)
	if !ok || len(storefronts) == 0 {
		t.Fatalf("expected pc-windows to have storefronts, got %v", pcWindows["storefronts"])
	}

	// icon_url is constructed from the bare icon filename.
	iconURL, ok := pcWindows["icon_url"].(string)
	if !ok {
		t.Fatalf("expected icon_url string, got %T: %v", pcWindows["icon_url"], pcWindows["icon_url"])
	}
	if want := "/logos/platforms/pc-windows/pc-windows-icon-light.svg"; iconURL != want {
		t.Fatalf("expected icon_url=%q, got %q", want, iconURL)
	}

	// Storefronts embedded in platform response also need icon_url.
	for _, sfAny := range storefronts {
		sf, ok := sfAny.(map[string]any)
		if !ok {
			continue
		}
		if sf["icon"] != nil {
			if _, ok := sf["icon_url"].(string); !ok {
				t.Fatalf("storefront %v has icon but missing icon_url", sf["name"])
			}
		}
	}
}

// TestListPlatforms_CaseInsensitiveOrder guards the fix for case-sensitive
// display_name ordering: "iOS" (the only seeded platform whose display name
// starts with a lowercase letter) must sort among the I's, not last, and each
// platform's nested storefronts must come back alphabetically rather than in
// insertion order.
func TestListPlatforms_CaseInsensitiveOrder(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "testuserplatforms", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Platforms []struct {
			DisplayName string `json:"display_name"`
			Storefronts []struct {
				DisplayName string `json:"display_name"`
			} `json:"storefronts"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Platforms) == 0 {
		t.Fatal("expected platforms")
	}

	names := make([]string, len(resp.Platforms))
	for i, p := range resp.Platforms {
		names[i] = p.DisplayName
	}
	if !sort.SliceIsSorted(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	}) {
		t.Fatalf("platforms not in case-insensitive order: %v", names)
	}
	if names[len(names)-1] == "iOS" {
		t.Fatalf("iOS sorted to the end (case-sensitive ordering): %v", names)
	}

	// Nested storefronts of each platform must also be case-insensitively sorted.
	for _, p := range resp.Platforms {
		sfNames := make([]string, len(p.Storefronts))
		for i, sf := range p.Storefronts {
			sfNames[i] = sf.DisplayName
		}
		if !sort.SliceIsSorted(sfNames, func(i, j int) bool {
			return strings.ToLower(sfNames[i]) < strings.ToLower(sfNames[j])
		}) {
			t.Fatalf("storefronts for %q not in case-insensitive order: %v", p.DisplayName, sfNames)
		}
	}
}

func TestListPlatforms_Unauthorized(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	req := httptest.NewRequest(http.MethodGet, "/api/platforms", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestPlatformSimpleList(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/simple-list", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var items []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected items")
	}
	// Each item should have name and display_name only (no storefronts)
	for _, item := range items {
		if _, ok := item["name"]; !ok {
			t.Fatal("expected name field")
		}
		if _, ok := item["display_name"]; !ok {
			t.Fatal("expected display_name field")
		}
		if _, ok := item["storefronts"]; ok {
			t.Fatal("unexpected storefronts field in simple-list")
		}
	}
}

// ─── Single platform tests ────────────────────────────────────────────────────

func TestGetPlatform(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	t.Run("found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/pc-windows", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var platform map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &platform); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if platform["name"] != "pc-windows" {
			t.Fatalf("expected pc-windows, got %v", platform["name"])
		}
		storefronts, ok := platform["storefronts"].([]any)
		if !ok || len(storefronts) == 0 {
			t.Fatalf("expected storefronts, got %v", platform["storefronts"])
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/nonexistent-platform", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestPlatformStorefronts(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	t.Run("found with storefronts", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/pc-windows/storefronts", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var storefronts []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &storefronts); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(storefronts) == 0 {
			t.Fatal("expected storefronts for pc-windows")
		}
		// Check steam is in there
		found := false
		for _, s := range storefronts {
			if s["name"] == "steam" {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("expected steam in pc-windows storefronts")
		}
	})

	t.Run("platform not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/nonexistent-platform/storefronts", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

// ─── Storefront tests ─────────────────────────────────────────────────────────

func TestListStorefronts(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/storefronts", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	storefronts, ok := resp["storefronts"].([]any)
	if !ok || len(storefronts) == 0 {
		t.Fatal("expected storefronts")
	}
}

func TestStorefrontSimpleList(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/storefronts/simple-list", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var items []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected items")
	}
	for _, item := range items {
		if _, ok := item["name"]; !ok {
			t.Fatal("expected name field")
		}
		if _, ok := item["display_name"]; !ok {
			t.Fatal("expected display_name field")
		}
		if _, ok := item["icon"]; ok {
			t.Fatal("unexpected icon field in simple-list")
		}
	}
}

func TestGetStorefront(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	_, token := loginNewUser(t, e, "testuserplatforms", false)

	t.Run("found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/storefronts/steam", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var sf map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &sf); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if sf["name"] != "steam" {
			t.Fatalf("expected name=steam, got %v", sf["name"])
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/storefronts/nonexistent-sf", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

// ─── Test helper utilities ────────────────────────────────────────────────────

// loginAndGetToken logs in and returns the session ID cookie value.
func loginAndGetToken(t *testing.T, handler http.Handler, username, password string) string {
	t.Helper()
	rec := postJSON(t, handler, "/api/auth/login", map[string]string{
		"username": username,
		"password": password,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session_id" && c.Value != "" {
			return c.Value
		}
	}
	t.Fatalf("no session_id cookie in login response")
	return ""
}

func TestListStorefronts_HasIconURL(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	_, token := loginNewUser(t, e, "testuserplatforms", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/platforms/storefronts", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var sfResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &sfResp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	storefronts, _ := sfResp["storefronts"].([]any)

	var steam map[string]any
	for _, s := range storefronts {
		sm := s.(map[string]any)
		if sm["name"] == "steam" {
			steam = sm
			break
		}
	}
	if steam == nil {
		t.Fatal("expected steam storefront in list")
	}

	iconURL, ok := steam["icon_url"].(string)
	if !ok {
		t.Fatalf("expected icon_url string, got %T: %v", steam["icon_url"], steam["icon_url"])
	}
	want := "/logos/storefronts/steam/steam-icon-light.svg"
	if iconURL != want {
		t.Fatalf("expected icon_url=%q, got %q", want, iconURL)
	}
}

// TestPlatforms_IGDBIDs covers the IDs the SPA matches a game's platforms on:
// all a Platform covers, from the list and from the single read, with the main
// one still in igdb_platform_id.
func TestPlatforms_IGDBIDs(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "igdbidsuser", false)

	type platform struct {
		Name              string  `json:"name"`
		IgdbPlatformID    *int32  `json:"igdb_platform_id"`
		IgdbPlatformIDs   []int32 `json:"igdb_platform_ids"`
		DefaultStorefront *string `json:"default_storefront"`
		Storefronts       []struct {
			Name string `json:"name"`
		} `json:"storefronts"`
	}
	get := func(path string, into any) {
		t.Helper()
		rec := sessionRequest(t, e, http.MethodGet, path, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d: %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
	}

	var list struct {
		Platforms []platform `json:"platforms"`
	}
	get("/api/platforms", &list)
	listed := map[string]platform{}
	for _, p := range list.Platforms {
		listed[p.Name] = p
	}

	want := map[string][]int32{
		"playstation-4":             {48, 165},
		"playstation-5":             {167, 390},
		"pc-windows":                {6, 161, 162, 163, 385},
		"nintendo-nes":              {18, 51, 99},
		"nintendo-snes":             {19, 58, 306},
		"nintendo-64":               {4, 416},
		"nintendo-game-boy-advance": {24, 510},
		"nintendo-ds":               {20, 159},
		"nintendo-3ds":              {37, 137},
		"android":                   {34, 164, 388},
		"meta-quest":                {384, 386, 471},
		"mac":                       {14},
		"playstation":               {7, 441},
		"sega-dreamcast":            {23, 440},

		"dos": {13}, "commodore-64": {15}, "commodore-16": {93, 94}, "commodore-vic-20": {71},
		"commodore-pet": {90}, "amiga": {16, 114, 158}, "zx-spectrum": {26}, "zx81": {373},
		"amstrad-cpc": {25, 506}, "amstrad-pcw": {154}, "atari-st": {63}, "atari-8-bit": {65},
		"apple-ii": {75}, "apple-iigs": {115}, "msx": {27, 53}, "bbc-micro": {69}, "acorn-electron": {134},
		"acorn-archimedes": {116}, "pc-60": {157}, "pc-88": {125}, "pc-98": {149}, "sharp-x1": {77},
		"sharp-x68000": {121}, "fm-7": {152}, "fm-towns": {118}, "ti-99": {129}, "trs-80": {126},
		"trs-80-color-computer": {151}, "dragon-32-64": {153},
		"sega-saturn": {32}, "sega-master-system": {64}, "sega-game-gear": {35}, "sega-cd": {78, 482},
		"sega-32x": {30}, "sega-sg-1000": {84}, "sega-pico": {339},
		"atari-2600": {59}, "atari-5200": {66}, "atari-7800": {60}, "atari-lynx": {61}, "atari-jaguar": {62, 410},
		"nintendo-virtual-boy": {87}, "nintendo-game-and-watch": {307}, "nintendo-pokemon-mini": {166},
		"arcade": {52}, "turbografx-16": {86, 128, 150}, "neo-geo": {79, 80, 136}, "3do": {50}, "cd-i": {117},
		"colecovision": {68}, "intellivision": {67}, "vectrex": {70}, "odyssey": {88}, "odyssey-2": {133},
		"channel-f": {127}, "bally-astrocade": {91}, "pc-fx": {274}, "apple-pippin": {476}, "nuon": {122},
		"zeebo": {240}, "ouya": {72}, "google-stadia": {170},
		"playdate": {381}, "evercade": {309}, "n-gage": {42}, "wonderswan": {57, 123},
		"neo-geo-pocket": {119, 120}, "game-com": {379}, "gizmondo": {474}, "zodiac": {44},
		"supervision": {415}, "gamate": {378}, "mega-duck": {408}, "arduboy": {438},
		"windows-phone": {74}, "windows-mobile": {405}, "blackberry-os": {73}, "palm-os": {417},
		"oculus-go": {387}, "visionos": {472},
	}
	for name, ids := range want {
		if got := listed[name].IgdbPlatformIDs; !slices.Equal(got, ids) {
			t.Errorf("%s: listed igdb_platform_ids = %v, want %v", name, got, ids)
		}
	}

	var ps4 platform
	get("/api/platforms/playstation-4", &ps4)
	if !slices.Equal(ps4.IgdbPlatformIDs, want["playstation-4"]) {
		t.Errorf("single read: igdb_platform_ids = %v, want %v", ps4.IgdbPlatformIDs, want["playstation-4"])
	}
	if ps4.IgdbPlatformID == nil || *ps4.IgdbPlatformID != 48 {
		t.Errorf("igdb_platform_id = %v, want the main ID 48", ps4.IgdbPlatformID)
	}

	// The main ID is not always the lowest.
	for name, id := range map[string]int32{"neo-geo": 80, "turbografx-16": 86, "amiga": 16, "commodore-16": 93} {
		if got := listed[name].IgdbPlatformID; got == nil || *got != id {
			t.Errorf("%s: igdb_platform_id = %v, want the main ID %d", name, got, id)
		}
	}

	// The default storefront first, then the others by name.
	storefronts := map[string][]string{
		"meta-quest":    {"meta-horizon-store", "itch-io"},
		"visionos":      {"apple-app-store"},
		"oculus-go":     {"meta-horizon-store"},
		"windows-phone": {"microsoft-store"},
		"playdate":      {"playdate-catalog", "itch-io"},
		"arduboy":       {"itch-io", "physical"},
		"google-stadia": {"stadia-store"},
		"ouya":          {"ouya-store"},
		"blackberry-os": {"blackberry-world"},
		"zeebo":         {"zeebo"},
	}
	for _, names := range platformsOffByDefault {
		for _, name := range names {
			if _, ok := storefronts[name]; !ok {
				storefronts[name] = []string{"physical"}
			}
		}
	}
	for name, want := range storefronts {
		p := listed[name]
		if p.DefaultStorefront == nil {
			t.Errorf("%s has no default storefront, want %s", name, want[0])
			continue
		}
		got := []string{*p.DefaultStorefront}
		for _, sf := range p.Storefronts {
			if sf.Name != *p.DefaultStorefront {
				got = append(got, sf.Name)
			}
		}
		if !slices.Equal(got, want) || len(p.Storefronts) != len(want) {
			t.Errorf("%s: default and other storefronts = %v of %d linked, want %v", name, got, len(p.Storefronts), want)
		}
	}
}

// A Copy's platform details are read without the IGDB IDs, so they must leave
// the field out: an empty list would say the Platform covers none.
func TestPlatforms_IGDBIDsLeftOutOfACopy(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	insertAuthTestUser(t, testDB, "u-copy-ids", "copyidsuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "copyidsuser", "pass123")
	gameID := insertTestGame(t, testDB, "Copy Game")
	insertTestUserGame(t, testDB, "ug-copy-ids", "u-copy-ids", int(gameID))
	platform, storefront := "playstation-4", "playstation-store"
	insertTestUserGamePlatform(t, testDB, "ugp-copy-ids", "ug-copy-ids", &platform, &storefront)

	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-copy-ids", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Platforms []struct {
			PlatformDetails map[string]any `json:"platform_details"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Platforms) != 1 || resp.Platforms[0].PlatformDetails["name"] != platform {
		t.Fatalf("expected one Copy on %s, got %s", platform, rec.Body.String())
	}
	if ids, ok := resp.Platforms[0].PlatformDetails["igdb_platform_ids"]; ok {
		t.Errorf("igdb_platform_ids = %v, want it left out", ids)
	}
}
