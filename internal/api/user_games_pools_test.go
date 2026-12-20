package api_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

type gamePoolItem struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Color *string `json:"color"`
	Place *int    `json:"queue_position"`
}

type poolListedGame struct {
	ID    string          `json:"id"`
	Pools *[]gamePoolItem `json:"pools"`
}

func listGames(t *testing.T, h http.Handler, token, query string) []poolListedGame {
	t.Helper()
	rec := sessionRequest(t, h, http.MethodGet, "/api/user-games?per_page=100"+query, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %q: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp struct {
		UserGames []poolListedGame `json:"user_games"`
	}
	mustUnmarshal(t, rec, &resp)
	return resp.UserGames
}

func listedIDs(games []poolListedGame) []string {
	ids := make([]string, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}
	slices.Sort(ids)
	return ids
}

func selectAllIDs(t *testing.T, h http.Handler, token, query string) []string {
	t.Helper()
	rec := sessionRequest(t, h, http.MethodGet, "/api/user-games/ids?"+query, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("ids %q: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp struct {
		IDs []string `json:"ids"`
	}
	mustUnmarshal(t, rec, &resp)
	slices.Sort(resp.IDs)
	return resp.IDs
}

// poolFixture: two pools for the user, in position order "Second" (1) after
// "First" (0). First's Queue has a gap, as removing a game leaves one: ug-b at
// position 3, then ug-a at 5. ug-a and ug-d are Candidates in Second; ug-c and
// the finished ug-done are in no pool. Another user owns a pool too.
func poolFixture(t *testing.T) (h http.Handler, token, otherToken string) {
	t.Helper()
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "poolfacet", false)
	otherID, otherToken := loginNewUser(t, e, "poolfacet-other", false)

	for _, id := range []string{"ug-a", "ug-b", "ug-c", "ug-d", "ug-done"} {
		insertTestUserGame(t, testDB, id, userID, int(insertTestGame(t, testDB, "Game "+id)))
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE user_games SET play_status = 'completed' WHERE id = 'ug-done'`); err != nil {
		t.Fatalf("set completed: %v", err)
	}
	insertPool(t, testDB, "pool-second", userID, "Second", 1)
	insertPool(t, testDB, "pool-first", userID, "First", 0)
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE pools SET color = '#ff0000' WHERE id = 'pool-first'`); err != nil {
		t.Fatalf("set color: %v", err)
	}
	three, five := 3, 5
	insertPoolGame(t, testDB, "pool-first", "ug-a", &five)
	insertPoolGame(t, testDB, "pool-first", "ug-b", &three)
	insertPoolGame(t, testDB, "pool-second", "ug-a", nil)
	insertPoolGame(t, testDB, "pool-second", "ug-d", nil)

	insertPool(t, testDB, "pool-other", otherID, "Other", 0)
	insertTestUserGame(t, testDB, "ug-other", otherID, int(insertTestGame(t, testDB, "Other game")))
	insertPoolGame(t, testDB, "pool-other", "ug-other", nil)
	return e, token, otherToken
}

func TestListUserGamesIncludesPoolMemberships(t *testing.T) {
	e, token, _ := poolFixture(t)

	byID := map[string]poolListedGame{}
	for _, g := range listGames(t, e, token, "") {
		byID[g.ID] = g
	}

	a := byID["ug-a"]
	if a.Pools == nil || len(*a.Pools) != 2 {
		t.Fatalf("ug-a pools = %+v, want two", a.Pools)
	}
	first, second := (*a.Pools)[0], (*a.Pools)[1]
	if first.ID != "pool-first" || first.Name != "First" || first.Place == nil || *first.Place != 2 ||
		first.Color == nil || *first.Color != "#ff0000" {
		t.Errorf("first membership = %+v, want pool-first, second in its Queue, with its colour", first)
	}
	if second.ID != "pool-second" || second.Place != nil {
		t.Errorf("second membership = %+v, want pool-second as a Candidate", second)
	}

	b := byID["ug-b"]
	if b.Pools == nil || len(*b.Pools) != 1 || (*b.Pools)[0].Place == nil || *(*b.Pools)[0].Place != 1 {
		t.Errorf("ug-b pools = %+v, want first in First's Queue (Play Next)", b.Pools)
	}

	c := byID["ug-c"]
	if c.Pools == nil || len(*c.Pools) != 0 {
		t.Errorf("ug-c pools = %+v, want an empty list", c.Pools)
	}
}

func TestListUserGamesPoolFacet(t *testing.T) {
	e, token, otherToken := poolFixture(t)

	cases := []struct {
		name, query string
		want        []string
	}{
		{"one pool", "in_pool=pool-first", []string{"ug-a", "ug-b"}},
		{"two pools match either", "in_pool=pool-first&in_pool=pool-second", []string{"ug-a", "ug-b", "ug-d"}},
		{"not in any pool includes finished games", "no_pool=true", []string{"ug-c", "ug-done"}},
		{"not in any pool or a pool", "no_pool=true&in_pool=pool-second", []string{"ug-a", "ug-c", "ug-d", "ug-done"}},
		{"another user's pool matches nothing", "in_pool=pool-other", []string{}},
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

	t.Run("the other user's pools are not theirs to filter by", func(t *testing.T) {
		if got := listedIDs(listGames(t, e, otherToken, "&in_pool=pool-first")); len(got) != 0 {
			t.Errorf("other user filtering by pool-first = %v, want none", got)
		}
	})
}
