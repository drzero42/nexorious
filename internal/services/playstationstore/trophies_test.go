package playstationstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeTrophyList is one trophy list as Sony's title → trophy-title mapping
// returns it: earned and defined per grade.
type fakeTrophyList struct {
	commID          string
	earned, defined [4]int // bronze, silver, gold, platinum
}

func (l fakeTrophyList) json() map[string]any {
	grades := func(c [4]int) map[string]int {
		return map[string]int{"bronze": c[0], "silver": c[1], "gold": c[2], "platinum": c[3]}
	}
	return map[string]any{
		"npServiceName":     "trophy2",
		"npCommunicationId": l.commID,
		"earnedTrophies":    grades(l.earned),
		"definedTrophies":   grades(l.defined),
	}
}

// fakeSony serves the purchased-titles query, an empty play history and the
// trophy mapping the way Sony does: more than 5 title ids is a 400, and an
// unknown title id fails the whole request with a 404. A title in lists
// with no entry answers with no trophy lists. failTrophies answers every
// trophy request after the first passTrophies with that status and a body
// that is not Sony's (an endpoint that has gone, a proxy's error page).
type fakeSony struct {
	owned        []string                    // title ids, all PS5
	unknown      map[string]bool             // title ids Sony does not know
	lists        map[string][]fakeTrophyList // title id → its trophy lists
	failTrophies int
	passTrophies int

	mu          sync.Mutex
	trophyCalls [][]string
}

func (f *fakeSony) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
		_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
	case strings.HasPrefix(r.URL.Path, "/api/graphql"):
		games := make([]map[string]any, 0, len(f.owned))
		for _, id := range f.owned {
			games = append(games, map[string]any{"titleId": id, "name": "Game " + id, "platform": "PS5", "subscriptionService": "NONE"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"purchasedTitlesRetrieve": map[string]any{"games": games}}})
	case r.URL.Path == "/api/trophy/v1/users/me/titles/trophyTitles":
		ids := strings.Split(r.URL.Query().Get("npTitleIds"), ",")
		f.mu.Lock()
		f.trophyCalls = append(f.trophyCalls, ids)
		call := len(f.trophyCalls)
		f.mu.Unlock()
		if f.failTrophies != 0 && call > f.passTrophies {
			w.WriteHeader(f.failTrophies)
			_, _ = w.Write([]byte(`<html>not here</html>`))
			return
		}
		if len(ids) > 5 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":2240513,"message":"Bad Request (query: npTitleId)"}}`))
			return
		}
		titles := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			if f.unknown[id] {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"code":2240525,"message":"Resource not found (npTitleId='` + id + `')"}}`))
				return
			}
			lists := make([]map[string]any, 0, len(f.lists[id]))
			for _, l := range f.lists[id] {
				lists = append(lists, l.json())
			}
			titles = append(titles, map[string]any{"npTitleId": id, "trophyTitles": lists})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"titles": titles})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// syncLibrary runs GetLibrary against f and returns the entries by title id.
func syncLibrary(t *testing.T, f *fakeSony) map[string]storefrontadapter.ExternalGameEntry {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "tok", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	got := map[string]storefrontadapter.ExternalGameEntry{}
	err := c.GetLibrary(context.Background(), "npsso", 100, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e
		}
		return nil
	})
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(got) != len(f.owned) {
		t.Fatalf("got %d games, want every owned game (%d)", len(got), len(f.owned))
	}
	return got
}

func assertTrophies(t *testing.T, e storefrontadapter.ExternalGameEntry, unlocked, total int) {
	t.Helper()
	if e.AchievementsUnlocked == nil || e.AchievementsTotal == nil {
		t.Errorf("%s: counts nil, want %d of %d", e.ExternalID, unlocked, total)
		return
	}
	if *e.AchievementsUnlocked != unlocked || *e.AchievementsTotal != total {
		t.Errorf("%s: got %d of %d, want %d of %d", e.ExternalID, *e.AchievementsUnlocked, *e.AchievementsTotal, unlocked, total)
	}
}

func assertNoTrophies(t *testing.T, e storefrontadapter.ExternalGameEntry) {
	t.Helper()
	if e.AchievementsUnlocked != nil || e.AchievementsTotal != nil {
		t.Errorf("%s: want nil counts, got %v of %v", e.ExternalID, e.AchievementsUnlocked, e.AchievementsTotal)
	}
}

func TestGetLibrary_TrophyCounts(t *testing.T) {
	shared := fakeTrophyList{commID: "NPWR22859_00", earned: [4]int{10, 3, 1, 0}, defined: [4]int{40, 10, 4, 1}}
	f := &fakeSony{
		owned: []string{"SINGLE", "COLLECTION", "SHARED_A", "SHARED_B", "NO_LIST", "NOT_STARTED"},
		lists: map[string][]fakeTrophyList{
			// Every grade counts, platinum included.
			"SINGLE": {{commID: "NPWR00001_00", earned: [4]int{18, 5, 7, 1}, defined: [4]int{18, 5, 7, 1}}},
			// A title with two trophy lists counts both.
			"COLLECTION": {
				{commID: "NPWR07862_00", earned: [4]int{30, 10, 5, 0}, defined: [4]int{50, 15, 10, 1}},
				{commID: "NPWR07892_00", earned: [4]int{20, 4, 0, 0}, defined: [4]int{45, 12, 6, 1}},
			},
			// A list two titles share counts once for each.
			"SHARED_A":    {shared},
			"SHARED_B":    {shared},
			"NOT_STARTED": {{commID: "NPWR00002_00", defined: [4]int{30, 8, 3, 1}}},
		},
	}

	got := syncLibrary(t, f)

	assertTrophies(t, got["SINGLE"], 31, 31)
	assertTrophies(t, got["COLLECTION"], 69, 140)
	assertTrophies(t, got["SHARED_A"], 14, 55)
	assertTrophies(t, got["SHARED_B"], 14, 55)
	assertNoTrophies(t, got["NO_LIST"])
	assertNoTrophies(t, got["NOT_STARTED"])
}

// Sony fails a whole request with a 404 when one of its title ids is unknown
// to it; only that title goes without counts.
func TestGetLibrary_UnknownTitleCostsOnlyItsOwnCounts(t *testing.T) {
	started := []fakeTrophyList{{commID: "NPWR00001_00", earned: [4]int{2, 0, 0, 0}, defined: [4]int{10, 2, 1, 1}}}
	f := &fakeSony{
		owned:   []string{"A", "B", "DELISTED", "C"},
		unknown: map[string]bool{"DELISTED": true},
		lists:   map[string][]fakeTrophyList{"A": started, "B": started, "C": started},
	}

	got := syncLibrary(t, f)

	assertTrophies(t, got["A"], 2, 14)
	assertTrophies(t, got["B"], 2, 14)
	assertTrophies(t, got["C"], 2, 14)
	assertNoTrophies(t, got["DELISTED"])
}

// A failed or rate-limited trophy request never fails the sync or drops a
// game: its games are sent with nil counts, which keeps the stored ones.
func TestGetLibrary_TrophyFailureKeepsEveryGame(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusUnauthorized} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			started := []fakeTrophyList{{commID: "NPWR00001_00", earned: [4]int{1, 0, 0, 0}, defined: [4]int{1, 0, 0, 0}}}
			f := &fakeSony{
				owned:        []string{"A", "B", "C", "D", "E", "F", "G"},
				lists:        map[string][]fakeTrophyList{"A": started, "G": started},
				failTrophies: status,
			}

			got := syncLibrary(t, f)

			for _, e := range got {
				assertNoTrophies(t, e)
			}
		})
	}
}

// The trophy requests stop at an answer that will not change within the
// sync (rate-limited, signed out) and after 3 failed requests in a row, so
// an endpoint that has gone costs a few requests, not one per 5 titles. A
// 404 that is not Sony's unknown-title answer is such a failure, not a cue
// to ask title by title. Either way a warning is logged.
func TestGetLibrary_TrophyRequestsStop(t *testing.T) {
	owned := make([]string, 30) // 6 requests' worth
	for i := range owned {
		owned[i] = fmt.Sprintf("T%02d", i)
	}
	for _, tc := range []struct {
		status    int
		wantCalls int
	}{
		{http.StatusTooManyRequests, 1},
		{http.StatusUnauthorized, 1},
		{http.StatusForbidden, 1},
		{http.StatusInternalServerError, 3},
		{http.StatusNotFound, 3},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			logs := captureLogs(t)
			f := &fakeSony{owned: owned, failTrophies: tc.status}

			syncLibrary(t, f)

			if len(f.trophyCalls) != tc.wantCalls {
				t.Errorf("got %d trophy requests, want %d", len(f.trophyCalls), tc.wantCalls)
			}
			if !strings.Contains(logs.String(), `"level":"WARN"`) || !strings.Contains(logs.String(), "trophy") {
				t.Errorf("want a trophy warning logged, got logs:\n%s", logs)
			}
		})
	}
}

// A request that fails after others succeeded costs only its own titles:
// the counts already read are sent. Games reach the trophy requests in no
// set order, so the test counts them: the first request's 5 have counts.
func TestGetLibrary_TrophyFailureKeepsCountsAlreadyRead(t *testing.T) {
	started := []fakeTrophyList{{commID: "NPWR00001_00", earned: [4]int{3, 0, 0, 0}, defined: [4]int{9, 0, 0, 1}}}
	f := &fakeSony{
		owned:        []string{"A", "B", "C", "D", "E", "F", "G"},
		lists:        map[string][]fakeTrophyList{},
		failTrophies: http.StatusInternalServerError,
		passTrophies: 1,
	}
	for _, id := range f.owned {
		f.lists[id] = started
	}

	got := syncLibrary(t, f)

	withCounts := 0
	for _, e := range got {
		if e.AchievementsUnlocked != nil {
			withCounts++
			assertTrophies(t, e, 3, 10)
		}
	}
	if withCounts != 5 {
		t.Errorf("got %d games with counts, want the first request's 5", withCounts)
	}
}

// captureLogs sends the default logger's records to a buffer as JSON for the
// rest of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}
