package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGameShow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/123e4567-e89b-12d3-a456-426614174000", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "123e4567-e89b-12d3-a456-426614174000", "play_status": "completed",
			"game": map[string]any{"id": 1, "title": "Hollow Knight"},
			"platforms": []map[string]any{
				{"id": "p1", "platform": "pc_windows", "hours_played": 30.0, "achievements_unlocked": 40, "achievements_total": 63},
				{"id": "p2", "platform": "switch"},
			},
			"achievement_progress": map[string]any{"unlocked": 40, "total": 63},
			"tags":                 []map[string]any{{"id": "t1", "name": "Metroidvania"}},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "game", "show", "123e4567-e89b-12d3-a456-426614174000")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	for _, want := range []string{"Hollow Knight", "completed", "pc_windows", "Metroidvania", "achievements: 40/63", "40/63 achievements"} {
		if !strings.Contains(out, want) {
			t.Fatalf("show missing %q: %s", want, out)
		}
	}
}
