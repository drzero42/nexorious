package igdb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// newStoreIDTestClient returns a configured client whose IGDB answers every
// query with body and records the path and query of each request.
func newStoreIDTestClient(t *testing.T, body string) (*Client, *[]string, *[]string) {
	t.Helper()
	var paths, queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		paths = append(paths, r.URL.Path)
		queries = append(queries, string(b))
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return &Client{
		httpClient: srv.Client(),
		auth: &AuthManager{
			accessToken: "test-token", expiresAt: time.Now().Add(time.Hour),
			clientID: "test", clientSecret: "test", httpClient: srv.Client(), tokenURL: srv.URL,
		},
		limiter:    rate.NewLimiter(rate.Inf, 1),
		apiURL:     srv.URL,
		configured: true,
	}, &paths, &queries
}

func TestClient_LookupStoreIDs(t *testing.T) {
	// 220: one game, recorded twice (two platforms). 400: two distinct games.
	// 500: a record without a game. 70: absent, so it names no game.
	client, paths, queries := newStoreIDTestClient(t, `[
		{"uid":"220","game":{"id":233,"name":"Half-Life 2","first_release_date":1100563200}},
		{"uid":"220","game":{"id":233,"name":"Half-Life 2","first_release_date":1100563200}},
		{"uid":"400","game":{"id":71,"name":"Portal"}},
		{"uid":"400","game":{"id":9000,"name":"Portal: Still Alive"}},
		{"uid":"500"}]`)

	got, err := client.LookupStoreIDs(context.Background(), 1, []string{"220", "400", "500", "70"})
	if err != nil {
		t.Fatalf("LookupStoreIDs: %v", err)
	}
	if len(*queries) != 1 {
		t.Fatalf("requests = %d, want one for the whole batch", len(*queries))
	}
	if (*paths)[0] != "/external_games" {
		t.Errorf("path = %q, want /external_games", (*paths)[0])
	}
	q := (*queries)[0]
	for _, want := range []string{"external_game_source = 1", `uid = ("220","400","500","70")`, "game.name", "game.first_release_date", "game.parent_game.first_release_date"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q does not contain %q", q, want)
		}
	}

	if g := got["220"]; len(g) != 1 || g[0] != (StoreGame{IGDBID: 233, Title: "Half-Life 2", ReleaseYear: 2004}) {
		t.Errorf("220 = %+v, want Half-Life 2 (2004) once", g)
	}
	if g := got["400"]; len(g) != 2 || g[0].ReleaseYear != 0 {
		t.Errorf("400 = %+v, want two games, with no year where IGDB has no date", g)
	}
	if g, ok := got["500"]; ok && len(g) > 0 {
		t.Errorf("500 = %+v, want no game", g)
	}
	if g, ok := got["70"]; ok && len(g) > 0 {
		t.Errorf("70 = %+v, want no game", g)
	}
}

func TestClient_LookupStoreIDs_EscapesIDs(t *testing.T) {
	client, _, queries := newStoreIDTestClient(t, `[]`)
	if _, err := client.LookupStoreIDs(context.Background(), 11, []string{`a"b`}); err != nil {
		t.Fatalf("LookupStoreIDs: %v", err)
	}
	if q := (*queries)[0]; !strings.Contains(q, `uid = ("a\"b")`) {
		t.Errorf("query %q does not escape the quote", q)
	}
}

func TestClient_LookupStoreIDs_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	client := testIGDBClient(t, srv)
	if _, err := client.LookupStoreIDs(context.Background(), 1, []string{"220"}); err == nil {
		t.Fatal("LookupStoreIDs: want an error for a failed request")
	}
}

func TestClient_LookupStoreIDs_NotConfigured(t *testing.T) {
	var c *Client
	if _, err := c.LookupStoreIDs(context.Background(), 1, []string{"220"}); err == nil {
		t.Fatal("want an error from an unconfigured client")
	}
}

// A full page of records is followed by the next one, so an ID's records
// past the first page are not dropped.
func TestClient_LookupStoreIDs_PagesPastAFullPage(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		queries = append(queries, string(b))
		if strings.Contains(string(b), "offset 0;") {
			recs := make([]string, maxStoreRecords)
			for i := range recs {
				recs[i] = `{"uid":"1","game":{"id":10,"name":"A"}}`
			}
			_, _ = io.WriteString(w, "["+strings.Join(recs, ",")+"]")
			return
		}
		_, _ = io.WriteString(w, `[{"uid":"1","game":{"id":11,"name":"B"}}]`)
	}))
	t.Cleanup(srv.Close)
	got, err := testIGDBClient(t, srv).LookupStoreIDs(context.Background(), 1, []string{"1"})
	if err != nil {
		t.Fatalf("LookupStoreIDs: %v", err)
	}
	if len(queries) != 2 || !strings.Contains(queries[1], "offset 500;") {
		t.Fatalf("queries = %q, want a second page at offset 500", queries)
	}
	if len(got["1"]) != 2 {
		t.Errorf("1 = %+v, want both games, the second from page two", got["1"])
	}
}

// A record's game carries its game type and, for one with a parent (an
// Episode), the parent game: a loose storefront's lookup counts an Episode as
// its season (#2122).
func TestClient_LookupStoreIDs_GameTypeAndParent(t *testing.T) {
	client, _, queries := newStoreIDTestClient(t, `[
		{"uid":"10000","game":{"id":7001,"name":"Life Is Strange - Episode 1","game_type":6,"parent_game":{"id":7000,"name":"Life Is Strange"}}},
		{"uid":"20000","game":{"id":8000,"name":"Mafia: Trilogy","game_type":3}}]`)

	got, err := client.LookupStoreIDs(context.Background(), SourcePlayStationStoreUS, []string{"10000", "20000"})
	if err != nil {
		t.Fatalf("LookupStoreIDs: %v", err)
	}
	q := (*queries)[0]
	for _, want := range []string{"external_game_source = 36", "game.game_type", "game.parent_game.name"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q does not contain %q", q, want)
		}
	}
	want := StoreGame{IGDBID: 7001, Title: "Life Is Strange - Episode 1", GameType: 6, ParentID: 7000, ParentTitle: "Life Is Strange"}
	if g := got["10000"]; len(g) != 1 || g[0] != want {
		t.Errorf("10000 = %+v, want %+v", g, want)
	}
	if g := got["20000"]; len(g) != 1 || g[0] != (StoreGame{IGDBID: 8000, Title: "Mafia: Trilogy", GameType: 3}) {
		t.Errorf("20000 = %+v, want Mafia: Trilogy, a bundle without a parent", g)
	}
}

// A record's game carries the game IGDB lists it as a version of: a loose
// storefront's lookup tells an edition from an original by it (#2131).
func TestClient_LookupStoreIDs_VersionParent(t *testing.T) {
	client, _, queries := newStoreIDTestClient(t, `[
		{"uid":"30000","game":{"id":134588,"name":"Farming Simulator 19: Premium Edition","game_type":0,"version_parent":76882}},
		{"uid":"40000","game":{"id":76882,"name":"Farming Simulator 19","game_type":0}}]`)

	got, err := client.LookupStoreIDs(context.Background(), SourcePlayStationStoreUS, []string{"30000", "40000"})
	if err != nil {
		t.Fatalf("LookupStoreIDs: %v", err)
	}
	if q := (*queries)[0]; !strings.Contains(q, "game.version_parent") {
		t.Errorf("query %q does not ask for game.version_parent", q)
	}
	if g := got["30000"]; len(g) != 1 || g[0].VersionParentID != 76882 {
		t.Errorf("30000 = %+v, want version parent 76882", g)
	}
	if g := got["40000"]; len(g) != 1 || g[0].VersionParentID != 0 {
		t.Errorf("40000 = %+v, want no version parent", g)
	}
}

func TestClient_GameStoreIDs(t *testing.T) {
	// GOG's 5 is listed twice (two platforms) and one record has no ID.
	client, paths, queries := newStoreIDTestClient(t, `[
		{"uid":"1145350","external_game_source":1},
		{"uid":"379850","external_game_source":1},
		{"uid":"5","external_game_source":5},
		{"uid":"5","external_game_source":5},
		{"external_game_source":5}]`)

	got, err := client.GameStoreIDs(context.Background(), 113112, []int{SourceSteam, SourceGOG})
	if err != nil {
		t.Fatalf("GameStoreIDs: %v", err)
	}
	if len(*queries) != 1 || (*paths)[0] != "/external_games" {
		t.Fatalf("requests = %v %v, want one to /external_games", *paths, *queries)
	}
	for _, want := range []string{"game = 113112", "external_game_source = (1,5)"} {
		if q := (*queries)[0]; !strings.Contains(q, want) {
			t.Errorf("query %q does not contain %q", q, want)
		}
	}
	want := map[int][]string{SourceSteam: {"1145350", "379850"}, SourceGOG: {"5"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GameStoreIDs = %v, want %v", got, want)
	}
}
