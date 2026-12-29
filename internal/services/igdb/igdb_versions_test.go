package igdb

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// newGamesTestClient returns a configured client whose IGDB answers a /games
// query for one id with games[id] (an empty list when it has none, a 500 when
// the body is "fail"), and every other endpoint with an empty list.
func newGamesTestClient(t *testing.T, games map[int]string) *Client {
	t.Helper()
	whereID := regexp.MustCompile(`where id = (\d+);`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/games" {
			_, _ = io.WriteString(w, `[]`)
			return
		}
		m := whereID.FindSubmatch(b)
		if m == nil {
			t.Errorf("unexpected /games query %q", b)
			_, _ = io.WriteString(w, `[]`)
			return
		}
		id, _ := strconv.Atoi(string(m[1]))
		body, ok := games[id]
		switch {
		case body == "fail":
			w.WriteHeader(http.StatusInternalServerError)
		case !ok:
			_, _ = io.WriteString(w, `[]`)
		default:
			_, _ = fmt.Fprintf(w, `[%s]`, body)
		}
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
	}
}

func intPtrValue(p *int) string {
	if p == nil {
		return "nil"
	}
	return strconv.Itoa(*p)
}

func TestFetchFullMetadata_ResolvesOriginal(t *testing.T) {
	// FF VII as IGDB has it: the 2015 port is 4 steps from the original,
	// through a port and an expanded game nobody added.
	games := map[int]string{
		500:   `{"id":500,"name":"Batman: Arkham Asylum","game_type":0}`,
		27862: `{"id":27862,"name":"Batman: Arkham Asylum - Game of the Year Edition","game_type":3,"version_parent":500}`,
		7:     `{"id":7,"name":"Final Fantasy VII --7","game_type":11,"parent_game":{"id":6,"name":"Final Fantasy VII --6"}}`,
		6:     `{"id":6,"name":"Final Fantasy VII --6","game_type":11,"parent_game":{"id":11,"name":"Final Fantasy VII --11"}}`,
		11:    `{"id":11,"name":"Final Fantasy VII --11","game_type":10,"parent_game":{"id":5,"name":"Final Fantasy VII --5"}}`,
		5:     `{"id":5,"name":"Final Fantasy VII --5","game_type":10,"parent_game":{"id":12,"name":"Final Fantasy VII"}}`,
		12:    `{"id":12,"name":"Final Fantasy VII","game_type":0}`,
		18149: `{"id":18149,"name":"Jotun: Valhalla Edition","game_type":14,"parent_game":{"id":14147,"name":"Jotun"}}`,
		14147: `{"id":14147,"name":"Jotun","game_type":0}`,
	}
	client := newGamesTestClient(t, games)

	tests := []struct {
		name         string
		id           int
		wantOriginal int
		wantSteps    int
	}{
		{"an original is its own original", 500, 500, 0},
		{"a bundle follows version_parent", 27862, 500, 1},
		{"a port follows parent_game through games in between", 7, 12, 4},
		{"an update follows parent_game", 18149, 14147, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			md, err := client.FetchFullMetadata(context.Background(), tt.id)
			if err != nil {
				t.Fatalf("FetchFullMetadata: %v", err)
			}
			if md.OriginalGameID == nil || *md.OriginalGameID != tt.wantOriginal {
				t.Errorf("OriginalGameID = %s, want %d", intPtrValue(md.OriginalGameID), tt.wantOriginal)
			}
			if md.VersionSteps == nil || *md.VersionSteps != tt.wantSteps {
				t.Errorf("VersionSteps = %s, want %d", intPtrValue(md.VersionSteps), tt.wantSteps)
			}
			if md.RemakeOfGameID != nil {
				t.Errorf("RemakeOfGameID = %d, want none", *md.RemakeOfGameID)
			}
		})
	}
}

func TestFetchFullMetadata_RemakeIsItsOwnGame(t *testing.T) {
	games := map[int]string{
		// A remaster of the GOTY edition: it remasters the game whose
		// original is 500, and is not a version of it.
		900:   `{"id":900,"name":"Return to Arkham - Arkham Asylum","game_type":9,"version_parent":27862,"parent_game":{"id":27862,"name":"Batman: Arkham Asylum - GOTY","slug":"batman-arkham-asylum-goty"}}`,
		27862: `{"id":27862,"name":"Batman: Arkham Asylum - Game of the Year Edition","game_type":3,"version_parent":500}`,
		500:   `{"id":500,"name":"Batman: Arkham Asylum","game_type":0}`,
		// An edition of a remake is a version of the remake.
		901: `{"id":901,"name":"Return to Arkham - Deluxe","game_type":3,"version_parent":900}`,
	}
	client := newGamesTestClient(t, games)

	md, err := client.FetchFullMetadata(context.Background(), 900)
	if err != nil {
		t.Fatalf("FetchFullMetadata: %v", err)
	}
	if md.OriginalGameID == nil || *md.OriginalGameID != 900 || md.VersionSteps == nil || *md.VersionSteps != 0 {
		t.Errorf("original = %s in %s steps, want the remaster itself in 0", intPtrValue(md.OriginalGameID), intPtrValue(md.VersionSteps))
	}
	if md.RemakeOfGameID == nil || *md.RemakeOfGameID != 500 {
		t.Errorf("RemakeOfGameID = %s, want 500", intPtrValue(md.RemakeOfGameID))
	}
	if md.ParentGameSlug == nil || *md.ParentGameSlug != "batman-arkham-asylum-goty" {
		t.Errorf("ParentGameSlug = %v, want batman-arkham-asylum-goty", md.ParentGameSlug)
	}

	edition, err := client.FetchFullMetadata(context.Background(), 901)
	if err != nil {
		t.Fatalf("FetchFullMetadata: %v", err)
	}
	if edition.OriginalGameID == nil || *edition.OriginalGameID != 900 {
		t.Errorf("edition's OriginalGameID = %s, want the remake 900", intPtrValue(edition.OriginalGameID))
	}
	if edition.RemakeOfGameID != nil {
		t.Errorf("edition's RemakeOfGameID = %d, want none", *edition.RemakeOfGameID)
	}
}

func TestFetchFullMetadata_UnresolvedChain(t *testing.T) {
	t.Run("a failed step leaves the original unknown", func(t *testing.T) {
		client := newGamesTestClient(t, map[int]string{
			27862: `{"id":27862,"name":"GOTY","game_type":3,"version_parent":500}`,
			500:   "fail",
		})
		md, err := client.FetchFullMetadata(context.Background(), 27862)
		if err != nil {
			t.Fatalf("FetchFullMetadata: %v, want the game without its original", err)
		}
		if md.OriginalGameID != nil || md.VersionSteps != nil {
			t.Errorf("original = %s in %s steps, want unknown", intPtrValue(md.OriginalGameID), intPtrValue(md.VersionSteps))
		}
	})

	t.Run("a parent IGDB no longer has is the original", func(t *testing.T) {
		client := newGamesTestClient(t, map[int]string{
			27862: `{"id":27862,"name":"GOTY","game_type":3,"version_parent":500}`,
		})
		md, err := client.FetchFullMetadata(context.Background(), 27862)
		if err != nil {
			t.Fatalf("FetchFullMetadata: %v", err)
		}
		if md.OriginalGameID == nil || *md.OriginalGameID != 500 {
			t.Errorf("OriginalGameID = %s, want 500", intPtrValue(md.OriginalGameID))
		}
	})

	t.Run("a cycle stops", func(t *testing.T) {
		client := newGamesTestClient(t, map[int]string{
			1: `{"id":1,"name":"A","game_type":11,"parent_game":{"id":2,"name":"B"}}`,
			2: `{"id":2,"name":"B","game_type":11,"parent_game":{"id":1,"name":"A"}}`,
		})
		md, err := client.FetchFullMetadata(context.Background(), 1)
		if err != nil {
			t.Fatalf("FetchFullMetadata: %v", err)
		}
		if md.OriginalGameID == nil {
			t.Fatalf("OriginalGameID = nil, want a game of the cycle")
		}
	})
}

func TestOriginalOf(t *testing.T) {
	client := newGamesTestClient(t, map[int]string{
		7:   `{"id":7,"game_type":11,"parent_game":{"id":6}}`,
		6:   `{"id":6,"game_type":10,"parent_game":{"id":12}}`,
		12:  `{"id":12,"game_type":0}`,
		900: `{"id":900,"game_type":9,"parent_game":{"id":12}}`,
		50:  "fail",
	})
	tests := []struct {
		name string
		id   int
		want int
	}{
		{"a version several steps from its original", 7, 12},
		{"an original", 12, 12},
		{"a remaster is no version", 900, 900},
		{"a game IGDB does not have", 404, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := client.OriginalOf(context.Background(), tt.id)
			if err != nil || got != tt.want {
				t.Errorf("OriginalOf(%d) = %d, %v; want %d", tt.id, got, err, tt.want)
			}
		})
	}
	if _, err := client.OriginalOf(context.Background(), 50); err == nil {
		t.Error("OriginalOf of a game IGDB fails on returned no error")
	}
}
