package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// The library's kind facet: DLC shows by default, kind=game hides it (a game
// with no IGDB type yet counts as a game, and so does an episode), kind=dlc
// shows only DLC (#2017).
func TestListUserGamesKindFacet(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "kindfacet", false)

	types := map[string]any{"ug-main": 0, "ug-untyped": nil, "ug-dlc": 1, "ug-expansion": 2, "ug-episode": 6, "ug-pack": 13, "ug-port": 11}
	for id, gameType := range types {
		gameID := insertTestGame(t, testDB, "Game "+id)
		insertTestUserGame(t, testDB, id, userID, int(gameID))
		if _, err := testDB.ExecContext(context.Background(),
			`UPDATE games SET igdb_game_type = ? WHERE id = ?`, gameType, gameID); err != nil {
			t.Fatalf("set game type: %v", err)
		}
	}

	cases := []struct {
		name, query string
		want        []string
	}{
		{"default shows DLC", "", []string{"ug-dlc", "ug-episode", "ug-expansion", "ug-main", "ug-pack", "ug-port", "ug-untyped"}},
		{"games only", "kind=game", []string{"ug-episode", "ug-main", "ug-pack", "ug-port", "ug-untyped"}},
		{"DLC only", "kind=dlc", []string{"ug-dlc", "ug-expansion"}},
		{"an unknown kind is ignored", "kind=bogus", []string{"ug-dlc", "ug-episode", "ug-expansion", "ug-main", "ug-pack", "ug-port", "ug-untyped"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := listedIDs(listGames(t, e, token, "&"+tc.query)); !slices.Equal(got, tc.want) {
				t.Errorf("list = %v, want %v", got, tc.want)
			}
			if got := selectAllIDs(t, e, token, tc.query); !slices.Equal(got, tc.want) {
				t.Errorf("select all = %v, want %v", got, tc.want)
			}
		})
	}
}

// A game's page reads its DLC from the database alone: with no IGDB client it
// lists the DLC the user added and says IGDB is not configured, so the SPA
// hides Add DLC (#2017).
func TestGetUserGameDLC_WithoutIGDB(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg()) // nil IGDB client
	userID, token := loginNewUser(t, e, "dlcpage", false)
	parentID := insertTestGame(t, testDB, "Not for Broadcast")
	dlcID := insertTestGame(t, testDB, "Live & Spooky")
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET igdb_game_type = 1, igdb_parent_game_id = ? WHERE id = ?`, parentID, dlcID); err != nil {
		t.Fatalf("link DLC: %v", err)
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET igdb_has_dlc = true WHERE id = ?`, parentID); err != nil {
		t.Fatalf("mark DLC: %v", err)
	}
	insertTestUserGame(t, testDB, "ug-parent", userID, int(parentID))
	insertTestUserGame(t, testDB, "ug-dlc", userID, int(dlcID))

	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-parent/dlc", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		DLC []struct {
			Title   string `json:"title"`
			Library struct {
				UserGameID string `json:"user_game_id"`
			} `json:"library"`
		} `json:"dlc"`
		IGDBConfigured *bool `json:"igdb_configured"`
		HasDLC         *bool `json:"has_dlc"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.DLC) != 1 || got.DLC[0].Title != "Live & Spooky" || got.DLC[0].Library.UserGameID != "ug-dlc" {
		t.Errorf("dlc = %+v, want Live & Spooky", got.DLC)
	}
	if got.IGDBConfigured == nil || *got.IGDBConfigured {
		t.Errorf("igdb_configured = %v, want false", got.IGDBConfigured)
	}
	if got.HasDLC == nil || !*got.HasDLC {
		t.Errorf("has_dlc = %v, want true", got.HasDLC)
	}

	if rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/missing/dlc", token); rec.Code != http.StatusNotFound {
		t.Errorf("missing user game: status = %d, want 404", rec.Code)
	}
}
