package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func statsServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/stats", func(w http.ResponseWriter, _ *http.Request) {
		avg := 7.5
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_games":        342,
			"completion_stats":   map[string]int{"not_started": 100, "completed": 50},
			"ownership_stats":    map[string]int{"owned": 340, "borrowed": 2},
			"platform_stats":     map[string]int{"PC (Windows)": 200},
			"genre_stats":        map[string]int{"RPG": 120},
			"pile_of_shame":      100,
			"completion_rate":    41.2,
			"average_rating":     avg,
			"total_hours_played": 1280.5,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGameStatsTable(t *testing.T) {
	srv := statsServer(t)
	out, err := runNexctl(t, srv.URL, "", "game", "stats")
	if err != nil {
		t.Fatalf("stats: %v\n%s", err, out)
	}
	for _, want := range []string{"342", "1280.5", "41.2", "7.5", "not_started", "100", "owned", "340", "PC (Windows)", "200", "RPG", "120"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stats table missing %q:\n%s", want, out)
		}
	}
}

func TestGameStatsJSON(t *testing.T) {
	srv := statsServer(t)
	out, err := runNexctl(t, srv.URL, "", "game", "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json: %v\n%s", err, out)
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if s["total_games"].(float64) != 342 || s["completion_rate"].(float64) != 41.2 {
		t.Fatalf("json = %+v", s)
	}
}

func TestGameStatsQuiet(t *testing.T) {
	srv := statsServer(t)
	out, err := runNexctl(t, srv.URL, "", "game", "stats", "-q")
	if err != nil {
		t.Fatalf("stats -q: %v\n%s", err, out)
	}
	if got := bytes.TrimSpace([]byte(out)); string(got) != "342" {
		t.Fatalf("quiet = %q, want 342", got)
	}
}
