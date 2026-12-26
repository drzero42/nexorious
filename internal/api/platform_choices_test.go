package api_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

type listedPlatform struct {
	Name    string `json:"name"`
	IgdbID  *int   `json:"igdb_platform_id"`
	Group   string `json:"group"`
	Enabled bool   `json:"enabled"`
	Locked  bool   `json:"locked"`
}

// decodePlatforms returns the seeded Platforms by name. Other tests add
// Platforms of their own, without an IGDB ID, which stay in the database.
func decodePlatforms(t *testing.T, rec *httptest.ResponseRecorder) map[string]listedPlatform {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Platforms []listedPlatform `json:"platforms"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	byName := map[string]listedPlatform{}
	for _, p := range resp.Platforms {
		if p.IgdbID != nil {
			byName[p.Name] = p
		}
	}
	return byName
}

func listPlatforms(t *testing.T, h http.Handler, token string) map[string]listedPlatform {
	t.Helper()
	return decodePlatforms(t, sessionRequest(t, h, http.MethodGet, "/api/platforms", token))
}

func choosePlatforms(t *testing.T, h http.Handler, token string, choices map[string]bool) map[string]listedPlatform {
	t.Helper()
	return decodePlatforms(t, sessionRequest(t, h, http.MethodPatch, "/api/platforms/choices", token,
		map[string]any{"platforms": choices}))
}

func TestPlatformsAreInTheirGroups(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "groups", false)

	got := map[string][]string{}
	for name, p := range listPlatforms(t, e, token) {
		got[p.Group] = append(got[p.Group], name)
	}
	want := map[string][]string{
		"pc_mobile":   {"android", "ios", "mac", "pc-linux", "pc-windows", "web-browser"},
		"playstation": {"playstation", "playstation-2", "playstation-3", "playstation-4", "playstation-5", "playstation-psp", "playstation-vita"},
		"xbox":        {"xbox", "xbox-360", "xbox-one", "xbox-series"},
		"nintendo": {
			"nintendo-3ds", "nintendo-64", "nintendo-ds", "nintendo-game-boy", "nintendo-game-boy-advance",
			"nintendo-game-boy-color", "nintendo-gamecube", "nintendo-nes", "nintendo-snes", "nintendo-switch",
			"nintendo-switch-2", "nintendo-wii", "nintendo-wii-u",
		},
		"sega": {"sega-dreamcast", "sega-genesis"},
		"vr":   {"meta-quest"},
	}
	for _, names := range got {
		slices.Sort(names)
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("groups = %v\nwant %v", got, want)
	}
}

func TestPlatformChoices(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "chooser", false)
	_, otherToken := loginNewUser(t, e, "other", false)

	for name, p := range listPlatforms(t, e, token) {
		if !p.Enabled || p.Locked {
			t.Errorf("%s before any choice: enabled=%v locked=%v, want on and unlocked", name, p.Enabled, p.Locked)
		}
	}

	got := choosePlatforms(t, e, token, map[string]bool{"nintendo-64": false, "xbox": false})
	if got["nintendo-64"].Enabled || got["xbox"].Enabled || !got["nintendo-wii"].Enabled {
		t.Errorf("after turning two off: n64=%v xbox=%v wii=%v", got["nintendo-64"], got["xbox"], got["nintendo-wii"])
	}
	got = choosePlatforms(t, e, token, map[string]bool{"xbox": true})
	if got["nintendo-64"].Enabled || !got["xbox"].Enabled {
		t.Errorf("a change must leave the other choices alone: n64=%v xbox=%v", got["nintendo-64"], got["xbox"])
	}
	if !listPlatforms(t, e, otherToken)["nintendo-64"].Enabled {
		t.Error("one user's choice changed another's")
	}
}

// A Platform the user never touched follows its default, also when the default
// is off or changes in a later release.
func TestPlatformChoiceFollowsTheDefault(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "defaults", false)

	if _, err := testDB.ExecContext(t.Context(), `UPDATE platforms SET on_by_default = false WHERE name IN ('sega-genesis', 'sega-dreamcast')`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := testDB.Exec(`UPDATE platforms SET on_by_default = true`); err != nil {
			t.Error(err)
		}
	})
	got := choosePlatforms(t, e, token, map[string]bool{"sega-dreamcast": true})
	if got["sega-genesis"].Enabled || !got["sega-dreamcast"].Enabled {
		t.Errorf("genesis=%v dreamcast=%v, want off by default and on by choice", got["sega-genesis"], got["sega-dreamcast"])
	}
}

func TestPlatformWithACopyIsLockedOn(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "owner", false)
	_, otherToken := loginNewUser(t, e, "other", false)
	choosePlatforms(t, e, token, map[string]bool{"nintendo-64": false})

	insertTestUserGame(t, testDB, "ug-1", userID, int(insertTestGame(t, testDB, "Celeste")))
	n64, wii := "nintendo-64", "nintendo-wii"
	insertTestUserGamePlatform(t, testDB, "ugp-1", "ug-1", &n64, nil)
	insertTestUserGamePlatform(t, testDB, "ugp-2", "ug-1", &wii, nil)

	if p := listPlatforms(t, e, token)["nintendo-64"]; !p.Enabled || !p.Locked {
		t.Errorf("with a Copy: %+v, want on and locked", p)
	}
	if p := listPlatforms(t, e, otherToken)["nintendo-64"]; p.Locked {
		t.Error("locked by another user's Copy")
	}

	// A change to a locked Platform is not a choice: neither is kept.
	got := choosePlatforms(t, e, token, map[string]bool{"nintendo-64": true, "nintendo-wii": false, "xbox": false})
	if !got["nintendo-wii"].Enabled || got["xbox"].Enabled {
		t.Errorf("wii=%+v xbox=%+v, want the locked one on and the other off", got["nintendo-wii"], got["xbox"])
	}

	for _, id := range []string{"ugp-1", "ugp-2"} {
		if rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games/ug-1/platforms/"+id, token); rec.Code >= 300 {
			t.Fatalf("delete %s: %d %s", id, rec.Code, rec.Body.String())
		}
	}
	got = listPlatforms(t, e, token)
	if p := got["nintendo-64"]; p.Enabled || p.Locked {
		t.Errorf("last Copy gone: %+v, want the user's earlier choice, off", p)
	}
	if p := got["nintendo-wii"]; !p.Enabled || p.Locked {
		t.Errorf("last Copy gone: %+v, want the default, on", p)
	}
}

func TestPlatformChoicesRefusesAnUnknownPlatform(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "unknown", false)

	rec := sessionRequest(t, e, http.MethodPatch, "/api/platforms/choices", token,
		map[string]any{"platforms": map[string]bool{"xbox": false, "no-such-platform": false}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d: %s", rec.Code, rec.Body.String())
	}
	if !listPlatforms(t, e, token)["xbox"].Enabled {
		t.Error("a refused change was saved in part")
	}
}
