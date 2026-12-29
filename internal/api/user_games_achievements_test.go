package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// setAchievements adds a Copy from storefront to a user game with the given
// counts.
func setAchievements(t *testing.T, userGameID, storefront string, unlocked, total int) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, achievements_unlocked, achievements_total)
		 VALUES (gen_random_uuid()::text, ?, 'pc-windows', ?, ?, ?)`,
		userGameID, storefront, unlocked, total); err != nil {
		t.Fatalf("set achievements of %s: %v", userGameID, err)
	}
}

type achievementListed struct {
	ID                  string          `json:"id"`
	AchievementProgress json.RawMessage `json:"achievement_progress"`
}

func listAchievements(t *testing.T, h http.Handler, token, query string) []achievementListed {
	t.Helper()
	rec := sessionRequest(t, h, http.MethodGet, "/api/user-games?"+query, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %q: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp struct {
		UserGames []achievementListed `json:"user_games"`
	}
	mustUnmarshal(t, rec, &resp)
	return resp.UserGames
}

// A version-grouped game is listed by the Version whose Achievement progress
// matches, as with every other filter.
func TestListUserGamesAchievementFilterChoosesTheMatchingVersion(t *testing.T) {
	e, token, _ := versionsFixture(t)
	setAchievements(t, "ug-batman", "steam", 3, 10)
	setAchievements(t, "ug-batman-goty", "epic-games-store", 10, 10)

	ids := func(games []achievementListed) []string {
		out := make([]string, len(games))
		for i, g := range games {
			out[i] = g.ID
		}
		slices.Sort(out)
		return out
	}
	if got := ids(listAchievements(t, e, token, "one_per_game=true&achievements_missing_max=0")); !slices.Equal(got, []string{"ug-batman-goty"}) {
		t.Errorf("100%%: list = %v, want [ug-batman-goty]", got)
	}
	if got := ids(listAchievements(t, e, token, "one_per_game=true&achievements_missing_min=1")); !slices.Equal(got, []string{"ug-batman"}) {
		t.Errorf("not 100%%: list = %v, want [ug-batman]", got)
	}
}

func TestUserGameResponsesCarryAchievementProgress(t *testing.T) {
	e, token, _ := versionsFixture(t)
	setAchievements(t, "ug-batman", "steam", 25, 50)
	setAchievements(t, "ug-batman", "epic-games-store", 5, 10)

	want := map[string]string{"ug-batman": `{"unlocked":5,"total":10}`, "ug-celeste": `null`}
	for _, g := range listAchievements(t, e, token, "per_page=100") {
		if w, ok := want[g.ID]; ok && string(g.AchievementProgress) != w {
			t.Errorf("list: %s achievement_progress = %s, want %s", g.ID, g.AchievementProgress, w)
		}
	}
	for id, w := range want {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/"+id, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("show %s: %d %s", id, rec.Code, rec.Body.String())
		}
		var got achievementListed
		mustUnmarshal(t, rec, &got)
		if string(got.AchievementProgress) != w {
			t.Errorf("show: %s achievement_progress = %s, want %s", id, got.AchievementProgress, w)
		}
	}
}

func TestListUserGamesSortsByAchievementProgress(t *testing.T) {
	e, token, _ := versionsFixture(t)
	setAchievements(t, "ug-batman", "steam", 9, 10)    // 90%, 1 missing
	setAchievements(t, "ug-ff7", "gog", 40, 50)        // 80%, 10 missing
	setAchievements(t, "ug-celeste", "steam", 10, 100) // 10%, 90 missing

	first := func(query string) []string {
		var out []string
		for _, g := range listAchievements(t, e, token, "per_page=100&"+query)[:4] {
			out = append(out, g.ID)
		}
		return out
	}
	if got, want := first("sort_by=achievement_pct&sort_order=desc"), []string{"ug-batman", "ug-ff7", "ug-celeste"}; !slices.Equal(got[:3], want) || got[3] == "" {
		t.Errorf("by pct desc: %v, want %v then games without progress", got, want)
	}
	if got, want := first("sort_by=achievements_missing&sort_order=desc"), []string{"ug-celeste", "ug-ff7", "ug-batman"}; !slices.Equal(got[:3], want) {
		t.Errorf("by missing desc: %v, want %v first", got, want)
	}
}

func TestInvalidAchievementFiltersAreRefused(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "achievements-invalid", false)

	for _, query := range []string{
		"has_achievements=false",
		"achievements_missing_min=-1",
		"achievements_missing_max=two",
		"achievements_missing_min=5&achievements_missing_max=1",
		"achievement_pct_max=101",
		"achievement_pct_min=50&achievement_pct_max=10",
	} {
		for _, path := range []string{"/api/user-games?", "/api/user-games/ids?"} {
			rec := sessionRequest(t, e, http.MethodGet, path+query, token)
			assertRefused(t, rec, "invalid_achievement_filter")
		}
	}

	rec := sessionRequest(t, e, http.MethodPost, "/api/pools", token, map[string]any{
		"name":   "Nearly done",
		"filter": map[string]any{"filters": []map[string]any{{"achievements_missing_min": 6, "achievements_missing_max": 5}}},
	})
	assertRefused(t, rec, "invalid_achievement_filter")
}

func assertRefused(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, code)
}
