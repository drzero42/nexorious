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
		`[{"id":235574,"name":"Not For Broadcast: Live & Spooky","game_type":1,"parent_game":122133}]`)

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
	if q := (*queries)[0]; !strings.Contains(q, "game_type") || !strings.Contains(q, "parent_game") {
		t.Errorf("query %q does not ask for game_type and parent_game", q)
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
	if md.ParentGameID != nil {
		t.Errorf("ParentGameID = %v, want nil", *md.ParentGameID)
	}
}

func TestClient_ListDLC(t *testing.T) {
	client, queries := newRawTestClient(t, `[
		{"id":240678,"name":"Not For Broadcast: Bits of Your Life","game_type":1,"parent_game":122133},
		{"id":235574,"name":"Not For Broadcast: Live & Spooky","game_type":1,"parent_game":122133}]`)

	got, err := client.ListDLC(context.Background(), 122133, []int16{1, 2, 6})
	if err != nil {
		t.Fatalf("ListDLC: %v", err)
	}
	if len(got) != 2 || got[0].IgdbID != 240678 || got[1].Title != "Not For Broadcast: Live & Spooky" {
		t.Fatalf("ListDLC = %+v, want the two DLC", got)
	}
	if q := (*queries)[0]; !strings.Contains(q, "where parent_game = 122133 & game_type = (1,2,6);") {
		t.Errorf("query %q does not filter on the parent and the DLC types", q)
	}
}

func TestClient_ListDLC_NotConfigured(t *testing.T) {
	c := &Client{}
	if _, err := c.ListDLC(context.Background(), 1, []int16{1}); err != ErrIGDBNotConfigured {
		t.Fatalf("err = %v, want ErrIGDBNotConfigured", err)
	}
}
