package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

type searchResult struct {
	Games []struct {
		ID           string           `json:"id"`
		Title        string           `json:"title"`
		PlayStatus   *enum.PlayStatus `json:"play_status"`
		IsWishlisted bool             `json:"is_wishlisted"`
		IgdbGameType *int16           `json:"igdb_game_type"`
		Platforms    []struct {
			Name        string `json:"name"`
			DisplayName string `json:"display_name"`
		} `json:"platforms"`
	} `json:"games"`
	MoreGames bool `json:"more_games"`
	Pools     []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"pools"`
}

func (r searchResult) titles() []string {
	out := []string{}
	for _, g := range r.Games {
		out = append(out, g.Title)
	}
	return out
}

func (r searchResult) poolNames() []string {
	out := []string{}
	for _, p := range r.Pools {
		out = append(out, p.Name)
	}
	return out
}

// commandMenuSearch searches as the Command menu does.
func commandMenuSearch(t *testing.T, e http.Handler, token, q string) searchResult {
	t.Helper()
	rec := sessionRequest(t, e, http.MethodGet, "/api/search?q="+url.QueryEscape(q), token)
	if rec.Code != http.StatusOK {
		t.Fatalf("q=%q: expected 200, got %d: %s", q, rec.Code, rec.Body.String())
	}
	var resp searchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

// librarySearch searches as the Library does and returns the titles found.
func librarySearch(t *testing.T, e http.Handler, token, params string) []string {
	t.Helper()
	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?sort_by=title&sort_order=asc&"+params, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: expected 200, got %d: %s", params, rec.Code, rec.Body.String())
	}
	var resp struct {
		UserGames []struct {
			Game struct {
				Title string `json:"title"`
			} `json:"game"`
		} `json:"user_games"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out := []string{}
	for _, g := range resp.UserGames {
		out = append(out, g.Game.Title)
	}
	return out
}

// addTitles gives the user a library game per title and returns their ids.
func addTitles(t *testing.T, userID string, titles ...string) []string {
	t.Helper()
	ids := make([]string, len(titles))
	for i, title := range titles {
		ids[i] = fmt.Sprintf("ug-search-%s-%d", userID, i)
		insertTestUserGame(t, testDB, ids[i], userID, int(insertTestGame(t, testDB, title)))
	}
	return ids
}

// #2153: one title-matching rule for the Library, a Pool's filter and the
// Command menu, whose Pool names match the same way.
func TestSearch_TitleMatching(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "titlematch", false)
	names := []string{
		"Pokémon Red", "Marvel's Spider-Man 2", "Baldur's Gate", "Brütal Legend", "Øresund Æon",
		"Łódź Straße", "ØRE ÆTHER", "Alien³", "ゼルダの伝説", "Ведьмак", "100% Orange_Juice", `Back\slash`, "Half-Life 2",
		"Civilization V", "Civilization VII", "Fallout III", "I Have No Mouth", "Portal 3 Vivid",
	}
	addTitles(t, userID, names...)
	for i, name := range names {
		insertPool(t, testDB, fmt.Sprintf("pool-search-%d", i), userID, name, i)
	}
	insertPool(t, testDB, "pool-filter", userID, "zz filter", len(names))

	cases := []struct {
		q    string
		want []string
	}{
		{"pokemon", []string{"Pokémon Red"}},
		{"POKÉMON", []string{"Pokémon Red"}},
		{"poke\u0301mon", []string{"Pokémon Red"}},
		{"spider man", []string{"Marvel's Spider-Man 2"}},
		{"spiderman", []string{"Marvel's Spider-Man 2"}},
		{"spider-man", []string{"Marvel's Spider-Man 2"}},
		{"man 2 marvels", []string{"Marvel's Spider-Man 2"}},
		{"baldurs gate", []string{"Baldur's Gate"}},
		{"baldur’s gate", []string{"Baldur's Gate"}},
		{"gate - baldurs", []string{"Baldur's Gate"}},
		{"brutal", []string{"Brütal Legend"}},
		{"oresund aeon", []string{"Øresund Æon"}},
		{"øresund æon", []string{"Øresund Æon"}},
		{"ore aether", []string{"ØRE ÆTHER"}},
		{"lodz strasse", []string{"Łódź Straße"}},
		{"alien3", []string{"Alien³"}},
		{"ゼルダ", []string{"ゼルダの伝説"}},
		{"ведьмак", []string{"Ведьмак"}},
		{"halflife", []string{"Half-Life 2"}},
		{"orange juice", []string{"100% Orange_Juice"}},
		{"baldurs life", []string{}},
		// A number finds its Roman numeral and the reverse, as a whole word.
		{"fallout 3", []string{"Fallout III"}},
		{"(3) fallout", []string{"Fallout III"}},
		{"portal iii", []string{"Portal 3 Vivid"}},
		{"3", []string{"Alien³", "Fallout III", "Portal 3 Vivid"}},
		{"5", []string{"Civilization V"}},
		{"civilization 7", []string{"Civilization VII"}},
		// "I" is a word more often than a numeral.
		{"1 mouth", []string{}},
		// Never wildcards, and a query with no letter or digit finds no title.
		{"b%gate", []string{}},
		{"p_kemon", []string{}},
		{"%", []string{}},
		{"_", []string{}},
		{`\`, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.q, func(t *testing.T) {
			if got := librarySearch(t, e, token, "q="+url.QueryEscape(tc.q)); !slices.Equal(got, tc.want) {
				t.Errorf("Library = %q, want %q", got, tc.want)
			}
			filter, err := json.Marshal(map[string]any{"filters": []any{map[string]any{"q": tc.q}}})
			if err != nil {
				t.Fatal(err)
			}
			rec := sessionRequest(t, e, http.MethodPut, "/api/pools/pool-filter", token, map[string]any{"filter": json.RawMessage(filter)})
			if rec.Code != http.StatusOK {
				t.Fatalf("set pool filter: %d: %s", rec.Code, rec.Body.String())
			}
			if got := librarySearch(t, e, token, "pool=pool-filter"); !slices.Equal(got, tc.want) {
				t.Errorf("Pool filter = %q, want %q", got, tc.want)
			}
			menu := commandMenuSearch(t, e, token, tc.q)
			if got := menu.titles(); !slices.Equal(got, tc.want) {
				t.Errorf("Command menu games = %q, want %q", got, tc.want)
			}
			if got := menu.poolNames(); !slices.Equal(got, tc.want) {
				t.Errorf("Command menu pools = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSearch_OnlyOwnGamesAndPools(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	mine, token := loginNewUser(t, e, "searchmine", false)
	theirs, _ := loginNewUser(t, e, "searchtheirs", false)
	ids := addTitles(t, mine, "Hades")
	addTitles(t, theirs, "Hades II")
	insertPool(t, testDB, "pool-mine", mine, "Hades runs", 0)
	insertPool(t, testDB, "pool-theirs", theirs, "Hades runs too", 0)

	got := commandMenuSearch(t, e, token, "hades")
	if len(got.Games) != 1 || got.Games[0].ID != ids[0] {
		t.Errorf("games = %+v, want only %s", got.Games, ids[0])
	}
	if len(got.Pools) != 1 || got.Pools[0].ID != "pool-mine" {
		t.Errorf("pools = %+v, want only pool-mine", got.Pools)
	}
	if rec := sessionRequest(t, e, http.MethodGet, "/api/search?q=hades", "no-session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: got %d, want 401", rec.Code)
	}
}

func TestSearch_NotesOnlyFromTheLibrary(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "searchnotes", false)
	ids := addTitles(t, userID, "Celeste")
	execSearchT(t, `UPDATE user_games SET personal_notes = '<p>beat the b-side</p>' WHERE id = ?`, ids[0])

	if got := librarySearch(t, e, token, "q="+url.QueryEscape("the b-side")); !slices.Equal(got, []string{"Celeste"}) {
		t.Errorf("Library = %q, want Celeste", got)
	}
	// Notes match as one phrase, unlike titles.
	if got := librarySearch(t, e, token, "q="+url.QueryEscape("b-side beat")); len(got) != 0 {
		t.Errorf("Library, words out of order = %q, want none", got)
	}
	if got := commandMenuSearch(t, e, token, "the b-side"); len(got.Games) != 0 {
		t.Errorf("Command menu = %q, want none", got.titles())
	}
}

func TestSearch_TitlesStartingWithTheQueryFirstAndAtMost20(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "searchorder", false)
	addTitles(t, userID, "A Dark Souls Story", "Dark Souls III", "Dark Souls", "A Dark Souls 3 Story")
	insertPool(t, testDB, "pool-a", userID, "My dark souls", 0)
	insertPool(t, testDB, "pool-b", userID, "Dark souls runs", 1)

	got := commandMenuSearch(t, e, token, "dark souls")
	if want := []string{"Dark Souls", "Dark Souls III", "A Dark Souls 3 Story", "A Dark Souls Story"}; !slices.Equal(got.titles(), want) {
		t.Errorf("games = %q, want %q", got.titles(), want)
	}
	if want := []string{"Dark souls runs", "My dark souls"}; !slices.Equal(got.poolNames(), want) {
		t.Errorf("pools = %q, want %q", got.poolNames(), want)
	}
	if got.MoreGames {
		t.Error("more_games with 4 games")
	}
	got = commandMenuSearch(t, e, token, "dark souls 3")
	if want := []string{"Dark Souls III", "A Dark Souls 3 Story"}; !slices.Equal(got.titles(), want) {
		t.Errorf("numeral: games = %q, want %q", got.titles(), want)
	}

	other, otherToken := loginNewUser(t, e, "searchmany", false)
	titles := make([]string, 20)
	for i := range titles {
		titles[i] = fmt.Sprintf("Mega Man %02d", i)
	}
	addTitles(t, other, titles...)
	if got := commandMenuSearch(t, e, otherToken, "mega man"); len(got.Games) != 20 || got.MoreGames {
		t.Errorf("20 games: got %d, more_games = %v; want 20, false", len(got.Games), got.MoreGames)
	}
	insertTestUserGame(t, testDB, "ug-search-21st", other, int(insertTestGame(t, testDB, "Mega Man 20")))
	if got := commandMenuSearch(t, e, otherToken, "mega man"); len(got.Games) != 20 || !got.MoreGames {
		t.Errorf("21 games: got %d, more_games = %v; want 20, true", len(got.Games), got.MoreGames)
	}
}

// The whole Collection is searched: the Wishlist, DLC, and games the Library
// hides by default. A Platform with several Copies is listed once.
func TestSearch_WhatAGameShows(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "searchshows", false)
	ids := addTitles(t, userID, "Portal", "Portal 2", "Portal DLC", "Portal Stories")
	execSearchT(t, `UPDATE user_games SET is_wishlisted = true WHERE id = ?`, ids[1])
	execSearchT(t, `UPDATE games SET igdb_game_type = 1 WHERE title = 'Portal DLC'`)
	execSearchT(t, `UPDATE user_games SET play_status = 'not_interested' WHERE id = ?`, ids[3])
	pc, steam, gog := "pc-windows", "steam", "gog"
	insertTestUserGamePlatform(t, testDB, "ugp-1", ids[0], &pc, &steam)
	insertTestUserGamePlatform(t, testDB, "ugp-2", ids[0], &pc, &gog)

	got := commandMenuSearch(t, e, token, "portal")
	if want := []string{"Portal", "Portal 2", "Portal DLC", "Portal Stories"}; !slices.Equal(got.titles(), want) {
		t.Fatalf("games = %q, want %q", got.titles(), want)
	}
	if p := got.Games[0].Platforms; len(p) != 1 || p[0].Name != pc || p[0].DisplayName == "" {
		t.Errorf("platforms = %+v, want pc-windows once with its name", p)
	}
	if !got.Games[1].IsWishlisted {
		t.Error("Portal 2 is not marked as wishlisted")
	}
	if gt := got.Games[2].IgdbGameType; gt == nil || *gt != 1 {
		t.Errorf("Portal DLC: igdb_game_type = %v, want 1", gt)
	}
	if s := got.Games[3].PlayStatus; s == nil || *s != "not_interested" {
		t.Errorf("Portal Stories: play_status = %v, want not_interested", s)
	}
	if empty := commandMenuSearch(t, e, token, " "); len(empty.Games)+len(empty.Pools) != 0 {
		t.Errorf("blank query found %+v", empty)
	}
}

func execSearchT(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
