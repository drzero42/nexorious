package igdb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// newRawTestClient returns a configured client whose IGDB answers every
// /games query with body, and records each query it was sent.
func newRawTestClient(t *testing.T, body string) (*Client, *[]string) {
	t.Helper()
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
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
	}, &queries
}

func TestClient_GetGameByID_GameTypeAndParent(t *testing.T) {
	client, queries := newRawTestClient(t,
		`[{"id":235574,"name":"Not For Broadcast: Live & Spooky","game_type":1,
		  "parent_game":{"id":122133,"name":"Not for Broadcast"}}]`)

	md, err := client.GetGameByID(context.Background(), 235574)
	if err != nil {
		t.Fatalf("GetGameByID: %v", err)
	}
	if md.GameType == nil || *md.GameType != 1 {
		t.Errorf("GameType = %v, want 1", md.GameType)
	}
	if md.ParentGameID == nil || *md.ParentGameID != 122133 {
		t.Errorf("ParentGameID = %v, want 122133", md.ParentGameID)
	}
	if md.ParentGameTitle == nil || *md.ParentGameTitle != "Not for Broadcast" {
		t.Errorf("ParentGameTitle = %v, want Not for Broadcast", md.ParentGameTitle)
	}
	if q := (*queries)[0]; !strings.Contains(q, "game_type") || !strings.Contains(q, "parent_game.name") {
		t.Errorf("query %q does not ask for game_type and the parent's name", q)
	}
}

func TestClient_GetGameByID_MainGameHasNoParent(t *testing.T) {
	client, _ := newRawTestClient(t, `[{"id":122133,"name":"Not for Broadcast","game_type":0}]`)

	md, err := client.GetGameByID(context.Background(), 122133)
	if err != nil {
		t.Fatalf("GetGameByID: %v", err)
	}
	if md.GameType == nil || *md.GameType != 0 {
		t.Errorf("GameType = %v, want 0", md.GameType)
	}
	if md.ParentGameID != nil || md.ParentGameTitle != nil {
		t.Errorf("parent = %v %v, want none", md.ParentGameID, md.ParentGameTitle)
	}
}

func TestClient_ListDLC(t *testing.T) {
	client, queries := newRawTestClient(t, `[
		{"id":240678,"name":"Not For Broadcast: Bits of Your Life","game_type":1,"parent_game":{"id":122133,"name":"Not for Broadcast"}},
		{"id":235574,"name":"Not For Broadcast: Live & Spooky","game_type":1,"parent_game":{"id":122133,"name":"Not for Broadcast"}}]`)

	got, err := client.ListDLC(context.Background(), 122133, []int16{1, 2})
	if err != nil {
		t.Fatalf("ListDLC: %v", err)
	}
	if len(got) != 2 || got[0].IgdbID != 240678 || got[1].Title != "Not For Broadcast: Live & Spooky" {
		t.Fatalf("ListDLC = %+v, want the two DLC", got)
	}
	if q := (*queries)[0]; !strings.Contains(q, "where parent_game = 122133 & game_type = (1,2);") {
		t.Errorf("query %q does not filter on the parent and the DLC types", q)
	}
}

func TestClient_ListDLC_NotConfigured(t *testing.T) {
	c := &Client{}
	if _, err := c.ListDLC(context.Background(), 1, []int16{1}); err != ErrIGDBNotConfigured {
		t.Fatalf("err = %v, want ErrIGDBNotConfigured", err)
	}
}

// A game record lists its DLC and expansions by id; a game with either has
// DLC, which decides whether the SPA offers Add DLC on its page (#2017).
func TestClient_GetGameByID_HasDLC(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"dlcs", `[{"id":122133,"name":"Not for Broadcast","game_type":0,"dlcs":[235574,240678]}]`, true},
		{"expansions only", `[{"id":119270,"name":"Tales of Arise","game_type":0,"expansions":[217590]}]`, true},
		{"neither", `[{"id":1942,"name":"The Witcher 3","game_type":0}]`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, queries := newRawTestClient(t, tc.body)
			md, err := client.GetGameByID(context.Background(), 1)
			if err != nil {
				t.Fatalf("GetGameByID: %v", err)
			}
			if md.HasDLC != tc.want {
				t.Errorf("HasDLC = %v, want %v", md.HasDLC, tc.want)
			}
			if q := (*queries)[0]; !strings.Contains(q, ",dlcs,expansions") {
				t.Errorf("query %q does not ask for dlcs and expansions", q)
			}
		})
	}
}
