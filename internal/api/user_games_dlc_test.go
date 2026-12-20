package api_test

import (
	"context"
	"slices"
	"testing"
)

// The library's kind facet: DLC shows by default, kind=game hides it (a game
// with no IGDB type yet counts as a game), kind=dlc shows only DLC (#2017).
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
		{"games only", "kind=game", []string{"ug-main", "ug-pack", "ug-port", "ug-untyped"}},
		{"DLC only", "kind=dlc", []string{"ug-dlc", "ug-episode", "ug-expansion"}},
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
