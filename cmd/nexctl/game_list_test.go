package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGameListTable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("play_status") != "completed" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{{
				"id": "ug-1", "play_status": "completed",
				"game": map[string]any{"id": 1, "title": "Hollow Knight"},
			}},
			"total": 1, "page": 1, "per_page": 25, "pages": 1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "game", "list", "--status", "completed")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Hollow Knight") || !strings.Contains(out, "ug-1") {
		t.Fatalf("table = %s", out)
	}
}

func TestGameListPoolName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "pool-42", "name": "Backlog"},
			{"id": "pool-99", "name": "Finished"},
		})
	})
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pool") != "pool-42" {
			t.Errorf("pool query = %q, want pool-42", r.URL.Query().Get("pool"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{{"id": "ug-1", "game": map[string]any{"title": "X"}}},
			"total":      1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "game", "list", "--pool", "Backlog")
	if err != nil {
		t.Fatalf("list --pool: %v\n%s", err, out)
	}
}

func TestGameListQuiet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{{"id": "ug-1", "game": map[string]any{"title": "X"}}},
			"total":      1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "-q", "game", "list")
	if err != nil {
		t.Fatalf("list -q: %v", err)
	}
	if strings.TrimSpace(out) != "ug-1" {
		t.Fatalf("quiet = %q", out)
	}
}

// --tag takes a tag id as well as a name, and filters by the tag's id.
func TestGameListTagIDOrName(t *testing.T) {
	const tagID = "dddddddd-dddd-dddd-dddd-dddddddddddd"
	for _, ref := range []string{tagID, "favourites"} {
		t.Run(ref, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{"id": "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee", "name": "Backlog"},
					{"id": tagID, "name": "Favourites"},
				})
			})
			mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("tag"); got != tagID {
					t.Errorf("tag query = %q, want %s", got, tagID)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"user_games": []map[string]any{}, "total": 0})
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			if out, err := runNexctl(t, srv.URL, "", "game", "list", "--tag", ref); err != nil {
				t.Fatalf("list --tag: %v\n%s", err, out)
			}
		})
	}
}

// --in-pool (repeatable) and --no-pool filter by pool membership; --pool
// still lists a pool's Suggestions.
func TestGameListInPoolAndNoPool(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "pool-42", "name": "Backlog"},
			{"id": "pool-99", "name": "Short"},
		})
	})
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := strings.Join(q["in_pool"], ","); got != "pool-42,pool-99" {
			t.Errorf("in_pool = %q, want pool-42,pool-99", got)
		}
		if q.Get("no_pool") != "true" || q.Get("pool") != "" {
			t.Errorf("query = %s, want no_pool=true and no pool", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"user_games": []map[string]any{}, "total": 0})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	if out, err := runNexctl(t, srv.URL, "", "game", "list", "--in-pool", "backlog", "--in-pool", "Short", "--no-pool"); err != nil {
		t.Fatalf("list --in-pool: %v\n%s", err, out)
	}
}

// The achievement flags become the list's achievement params, and the table
// shows each game's Achievement progress.
func TestGameListAchievements(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		want := "achievement_pct_max=10&achievement_pct_min=0.5&achievements_missing_max=5&achievements_missing_min=1&has_achievements=true&sort_by=achievements_missing"
		if r.URL.RawQuery != want {
			t.Errorf("query = %s, want %s", r.URL.RawQuery, want)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{
				{"id": "ug-1", "game": map[string]any{"title": "Hades"}, "achievement_progress": map[string]any{"unlocked": 3, "total": 49}},
				{"id": "ug-2", "game": map[string]any{"title": "Tetris"}, "achievement_progress": nil},
			},
			"total": 2,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "game", "list", "--has-achievements",
		"--achievements-missing-min", "1", "--achievements-missing-max", "5",
		"--achievement-pct-min", "0.5", "--achievement-pct-max", "10", "--sort", "achievements_missing")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ACHIEVEMENTS") || !strings.Contains(out, "3/49") {
		t.Errorf("table = %s, want an ACHIEVEMENTS column with 3/49", out)
	}
}
