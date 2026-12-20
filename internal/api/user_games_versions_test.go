package api_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"testing"
)

// versionsGame is one games row of the versions fixture and the user's entry
// for it.
type versionsGame struct {
	userGameID string
	title      string
	status     string
	release    string
	gameType   int
	// original names the fixture game this one is a version of, "" for
	// itself; external is an original that is not in the games table.
	original string
	external int32
	steps    int
	remakeOf string
}

// versionsFixture is a library with several versions of some games:
//
//   - Batman: Arkham Asylum (Completed) and its GOTY Edition (Not Started),
//     one step from it, and a remaster of it (Not Started).
//   - Final Fantasy VII (Completed), a port of it 4 steps away (Playing), and
//     its remake (Not Started).
//   - Two Jotun Valhalla Editions (Not Started), both one step from a Jotun
//     nobody added; the 2015 one is the earlier.
//   - Celeste (Not Started), never fetched since versions were recorded.
//
// Another user owns Batman too. It returns the handler, the user's session
// token and each fixture game's id by user game id.
func versionsFixture(t *testing.T) (http.Handler, string, map[string]int32) {
	t.Helper()
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "versions", false)
	otherID, _ := loginNewUser(t, e, "versions-other", false)
	jotun := insertTestGame(t, testDB, "Jotun")
	if _, err := testDB.ExecContext(context.Background(), `DELETE FROM games WHERE id = ?`, jotun); err != nil {
		t.Fatal(err)
	}

	fixture := []versionsGame{
		{userGameID: "ug-batman", title: "Batman: Arkham Asylum", status: "completed", release: "2009-08-25"},
		{userGameID: "ug-batman-goty", title: "Batman: Arkham Asylum GOTY", status: "not_started", release: "2010-03-26", gameType: 3, original: "ug-batman", steps: 1},
		{userGameID: "ug-return", title: "Return to Arkham", status: "not_started", release: "2016-10-18", gameType: 9, remakeOf: "ug-batman"},
		{userGameID: "ug-ff7", title: "Final Fantasy VII", status: "completed", release: "1997-01-31"},
		{userGameID: "ug-ff7-ps4", title: "Final Fantasy VII (PS4)", status: "in_progress", release: "2015-12-05", gameType: 11, original: "ug-ff7", steps: 4},
		{userGameID: "ug-ff7-remake", title: "Final Fantasy VII Remake", status: "not_started", release: "2020-04-10", gameType: 8, remakeOf: "ug-ff7"},
		{userGameID: "ug-jotun-2016", title: "Jotun: Valhalla Edition", status: "not_started", release: "2016-09-20", gameType: 14, external: jotun, steps: 1},
		{userGameID: "ug-jotun-2015", title: "Jotun: Valhalla Edition (2015)", status: "not_started", release: "2015-09-29", gameType: 14, external: jotun, steps: 1},
		{userGameID: "ug-celeste", title: "Celeste", status: "not_started", release: "2018-01-25", steps: -1},
	}
	ids := map[string]int32{}
	ctx := context.Background()
	for _, g := range fixture {
		ids[g.userGameID] = insertTestGame(t, testDB, g.title)
	}
	for _, g := range fixture {
		id := ids[g.userGameID]
		original, steps := any(id), any(g.steps)
		switch {
		case g.original != "":
			original = ids[g.original]
		case g.external != 0:
			original = g.external
		case g.steps < 0:
			original, steps = nil, nil
		}
		var remakeOf any
		if g.remakeOf != "" {
			remakeOf = ids[g.remakeOf]
		}
		if _, err := testDB.ExecContext(ctx,
			`UPDATE games SET igdb_game_type = ?, release_date = ?, igdb_original_game_id = ?,
			        igdb_version_steps = ?, igdb_remake_of_game_id = ? WHERE id = ?`,
			g.gameType, g.release, original, steps, remakeOf, id); err != nil {
			t.Fatalf("set versions of %s: %v", g.title, err)
		}
		insertTestUserGame(t, testDB, g.userGameID, userID, int(id))
		if _, err := testDB.ExecContext(ctx, `UPDATE user_games SET play_status = ? WHERE id = ?`, g.status, g.userGameID); err != nil {
			t.Fatal(err)
		}
	}
	insertTestUserGame(t, testDB, "ug-other-batman", otherID, int(ids["ug-batman"]))
	return e, token, ids
}

type versionsListed struct {
	ID            string `json:"id"`
	VersionsOwned *int   `json:"versions_owned"`
	Game          struct {
		Title string `json:"title"`
	} `json:"game"`
}

type versionsListResponse struct {
	UserGames []versionsListed `json:"user_games"`
	Total     int              `json:"total"`
	Pages     int              `json:"pages"`
}

func listVersions(t *testing.T, h http.Handler, token, query string) versionsListResponse {
	t.Helper()
	rec := sessionRequest(t, h, http.MethodGet, "/api/user-games?"+query, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %q: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp versionsListResponse
	mustUnmarshal(t, rec, &resp)
	return resp
}

// versionsCounts is each listed entry's versions count by id.
func versionsCounts(resp versionsListResponse) map[string]int {
	out := map[string]int{}
	for _, g := range resp.UserGames {
		if g.VersionsOwned != nil {
			out[g.ID] = *g.VersionsOwned
		}
	}
	return out
}

func sortedIDs(resp versionsListResponse) []string {
	ids := make([]string, len(resp.UserGames))
	for i, g := range resp.UserGames {
		ids[i] = g.ID
	}
	slices.Sort(ids)
	return ids
}

// With one entry per game, a game the user owns in several versions is listed
// once, by the version nearest the original, with how many versions they own.
// Remakes and remasters are games of their own (#2018).
func TestListUserGamesOnePerGame(t *testing.T) {
	e, token, _ := versionsFixture(t)

	all := []string{"ug-batman", "ug-batman-goty", "ug-celeste", "ug-ff7", "ug-ff7-ps4", "ug-ff7-remake", "ug-jotun-2015", "ug-jotun-2016", "ug-return"}
	off := listVersions(t, e, token, "per_page=100")
	if got := sortedIDs(off); !slices.Equal(got, all) || off.Total != len(all) {
		t.Errorf("option off: list = %v (total %d), want every version %v", got, off.Total, all)
	}

	on := listVersions(t, e, token, "per_page=100&one_per_game=true")
	want := []string{"ug-batman", "ug-celeste", "ug-ff7", "ug-ff7-remake", "ug-jotun-2015", "ug-return"}
	if got := sortedIDs(on); !slices.Equal(got, want) || on.Total != len(want) {
		t.Errorf("option on: list = %v (total %d), want %v", got, on.Total, want)
	}
	wantCounts := map[string]int{"ug-batman": 2, "ug-celeste": 1, "ug-ff7": 2, "ug-ff7-remake": 1, "ug-jotun-2015": 2, "ug-return": 1}
	if got := versionsCounts(on); !maps.Equal(got, wantCounts) {
		t.Errorf("versions owned = %v, want %v", got, wantCounts)
	}

	// The filter applies first: the versions that match it are the ones a
	// game is listed by, and the count still counts every version.
	notStarted := listVersions(t, e, token, "per_page=100&one_per_game=true&play_status=not_started")
	want = []string{"ug-batman-goty", "ug-celeste", "ug-ff7-remake", "ug-jotun-2015", "ug-return"}
	if got := sortedIDs(notStarted); !slices.Equal(got, want) {
		t.Errorf("not started: list = %v, want %v", got, want)
	}
	if got := versionsCounts(notStarted)["ug-batman-goty"]; got != 2 {
		t.Errorf("not started: GOTY versions owned = %d, want 2", got)
	}
}

func TestListUserGamesOnePerGame_PagesAndSort(t *testing.T) {
	e, token, _ := versionsFixture(t)

	page := listVersions(t, e, token, "per_page=4&page=2&one_per_game=true&sort_by=title&sort_order=asc")
	if page.Total != 6 || page.Pages != 2 {
		t.Errorf("total = %d in %d pages, want 6 in 2", page.Total, page.Pages)
	}
	// Listed entries sort by their own titles: the GOTY Edition, listed when
	// filtering on Not Started, sorts by its own.
	sorted := listVersions(t, e, token, "per_page=100&one_per_game=true&play_status=not_started&sort_by=title&sort_order=desc")
	var titles []string
	for _, g := range sorted.UserGames {
		titles = append(titles, g.Game.Title)
	}
	want := []string{"Return to Arkham", "Jotun: Valhalla Edition (2015)", "Final Fantasy VII Remake", "Celeste", "Batman: Arkham Asylum GOTY"}
	if !slices.Equal(titles, want) {
		t.Errorf("titles = %v, want %v", titles, want)
	}
	if got := page.UserGames; len(got) != 2 || got[0].Game.Title != "Jotun: Valhalla Edition (2015)" {
		t.Errorf("page 2 = %+v, want Jotun: Valhalla Edition (2015) first of 2", got)
	}
}

// Select-all returns the entries the list shows, so a bulk action never
// reaches a version that isn't listed.
func TestListUserGameIDsOnePerGame(t *testing.T) {
	e, token, _ := versionsFixture(t)

	want := []string{"ug-batman", "ug-celeste", "ug-ff7", "ug-ff7-remake", "ug-jotun-2015", "ug-return"}
	if got := selectAllIDs(t, e, token, "one_per_game=true"); !slices.Equal(got, want) {
		t.Errorf("select all = %v, want %v", got, want)
	}
	want = []string{"ug-batman-goty", "ug-celeste", "ug-ff7-remake", "ug-jotun-2015", "ug-return"}
	if got := selectAllIDs(t, e, token, "one_per_game=true&play_status=not_started"); !slices.Equal(got, want) {
		t.Errorf("select all not started = %v, want %v", got, want)
	}
}

type versionEntry struct {
	UserGameID string `json:"user_game_id"`
	Title      string `json:"title"`
	PlayStatus string `json:"play_status"`
	Platforms  []struct {
		Platform   string  `json:"platform"`
		Storefront *string `json:"storefront"`
	} `json:"platforms"`
}

type versionsPage struct {
	OtherVersions []versionEntry `json:"other_versions"`
	Remakes       []versionEntry `json:"remakes"`
	RemakeOf      *struct {
		GameType int            `json:"game_type"`
		Versions []versionEntry `json:"versions"`
		Title    *string        `json:"title"`
		IgdbSlug *string        `json:"igdb_slug"`
	} `json:"remake_of"`
}

func getVersions(t *testing.T, h http.Handler, token, userGameID string) versionsPage {
	t.Helper()
	rec := sessionRequest(t, h, http.MethodGet, "/api/user-games/"+userGameID+"/versions", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("versions of %s: %d %s", userGameID, rec.Code, rec.Body.String())
	}
	var got versionsPage
	mustUnmarshal(t, rec, &got)
	return got
}

func entryIDs(entries []versionEntry) []string {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.UserGameID
	}
	return ids
}

// A game's page lists the user's other versions of it and its remakes and
// remasters; a remake's page names the game it remakes (#2018).
func TestGetUserGameVersions(t *testing.T) {
	e, token, _ := versionsFixture(t)
	steam, ps3, pc, ps3Platform := "steam", "playstation-store", "pc-windows", "playstation-3"
	insertTestUserGamePlatform(t, testDB, "ugp-goty", "ug-batman-goty", &ps3Platform, &ps3)
	insertTestUserGamePlatform(t, testDB, "ugp-batman", "ug-batman", &pc, &steam)

	batman := getVersions(t, e, token, "ug-batman")
	if got := entryIDs(batman.OtherVersions); !slices.Equal(got, []string{"ug-batman-goty"}) {
		t.Errorf("Batman's other versions = %v, want the GOTY Edition", got)
	} else if v := batman.OtherVersions[0]; v.PlayStatus != "not_started" || len(v.Platforms) != 1 || v.Platforms[0].Platform != "playstation-3" {
		t.Errorf("GOTY Edition = %+v, want Not Started on PS3", v)
	}
	if got := entryIDs(batman.Remakes); !slices.Equal(got, []string{"ug-return"}) {
		t.Errorf("Batman's remakes = %v, want Return to Arkham", got)
	}
	if batman.RemakeOf != nil {
		t.Errorf("Batman remake of = %+v, want none", batman.RemakeOf)
	}

	// The GOTY Edition is a version of the same game: it lists Batman, and
	// Batman's remaster too.
	goty := getVersions(t, e, token, "ug-batman-goty")
	if got := entryIDs(goty.OtherVersions); !slices.Equal(got, []string{"ug-batman"}) {
		t.Errorf("GOTY's other versions = %v, want Batman", got)
	}
	if got := entryIDs(goty.Remakes); !slices.Equal(got, []string{"ug-return"}) {
		t.Errorf("GOTY's remakes = %v, want Return to Arkham", got)
	}

	ret := getVersions(t, e, token, "ug-return")
	if len(ret.OtherVersions) != 0 || len(ret.Remakes) != 0 {
		t.Errorf("Return to Arkham: other versions %v, remakes %v, want none", entryIDs(ret.OtherVersions), entryIDs(ret.Remakes))
	}
	if ret.RemakeOf == nil || ret.RemakeOf.GameType != 9 {
		t.Fatalf("Return to Arkham remake of = %+v, want a remaster", ret.RemakeOf)
	}
	if got := entryIDs(ret.RemakeOf.Versions); !slices.Equal(got, []string{"ug-batman", "ug-batman-goty"}) {
		t.Errorf("Return to Arkham remasters %v, want Batman and its GOTY Edition", got)
	}
}

// A remake whose original the user owns in no version names the game IGDB
// says it remakes, and its slug for a link to IGDB.
func TestGetUserGameVersions_RemakeOfAGameNotOwned(t *testing.T) {
	e, token, ids := versionsFixture(t)
	if _, err := testDB.ExecContext(context.Background(), `DELETE FROM user_games WHERE id IN ('ug-ff7', 'ug-ff7-ps4')`); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET igdb_parent_game_id = ?, igdb_parent_game_title = 'Final Fantasy VII', igdb_parent_game_slug = 'final-fantasy-vii--12'
		 WHERE id = ?`, ids["ug-ff7"], ids["ug-ff7-remake"]); err != nil {
		t.Fatal(err)
	}

	got := getVersions(t, e, token, "ug-ff7-remake")
	if got.RemakeOf == nil || got.RemakeOf.GameType != 8 || len(got.RemakeOf.Versions) != 0 {
		t.Fatalf("remake of = %+v, want a remake of a game not owned", got.RemakeOf)
	}
	if got.RemakeOf.Title == nil || *got.RemakeOf.Title != "Final Fantasy VII" || got.RemakeOf.IgdbSlug == nil || *got.RemakeOf.IgdbSlug != "final-fantasy-vii--12" {
		t.Errorf("remake of = %v %v, want Final Fantasy VII at final-fantasy-vii--12", got.RemakeOf.Title, got.RemakeOf.IgdbSlug)
	}

	if rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/missing/versions", token); rec.Code != http.StatusNotFound {
		t.Errorf("missing user game: status = %d, want 404", rec.Code)
	}
}

// A remake whose original could not be followed yet still finds the user's
// copy of the game IGDB says it remakes, even when that game is a version.
func TestGetUserGameVersions_RemakeOfAVersionNotFollowed(t *testing.T) {
	e, token, ids := versionsFixture(t)
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET igdb_remake_of_game_id = NULL, igdb_parent_game_id = ? WHERE id = ?`,
		ids["ug-batman-goty"], ids["ug-return"]); err != nil {
		t.Fatal(err)
	}

	got := getVersions(t, e, token, "ug-return")
	if got.RemakeOf == nil {
		t.Fatal("remake of = nil, want the GOTY Edition")
	}
	if ids := entryIDs(got.RemakeOf.Versions); !slices.Contains(ids, "ug-batman-goty") {
		t.Errorf("remake of = %v, want it to include the GOTY Edition", ids)
	}
}
