package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPoolListAndShow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "p-1", "name": "Backlog", "position": 0, "has_filter": true, "queue_count": 1, "candidate_count": 2},
		})
	})
	mux.HandleFunc("/api/pools/p-1", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "p-1", "name": "Backlog", "position": 0,
			"queue":      []map[string]any{{"id": "ug-1", "play_status": "in_progress", "game": map[string]any{"title": "Celeste"}}},
			"candidates": []map[string]any{{"id": "ug-2", "game": map[string]any{"title": "Hades"}}},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	seedProfile(t, srv.URL)

	// list
	out, err := runNexctl(t, "", "", "pool", "list")
	if err != nil {
		t.Fatalf("pool list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Backlog") {
		t.Fatalf("list = %s", out)
	}

	// show by name → resolves via list, then GET detail
	out, err = runNexctl(t, "", "", "pool", "show", "Backlog")
	if err != nil {
		t.Fatalf("pool show: %v\n%s", err, out)
	}
	for _, want := range []string{"Celeste", "Hades", "QUEUE", "CANDIDATES"} {
		if !strings.Contains(out, want) {
			t.Fatalf("show missing %q: %s", want, out)
		}
	}
}
