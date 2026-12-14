package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGameRmByID(t *testing.T) {
	const id = "123e4567-e89b-12d3-a456-426614174000"
	var deleted bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/"+id, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "game": map[string]any{"title": "Doomed"}})
		case http.MethodDelete:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "-y", "game", "rm", id)
	if err != nil {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if !deleted {
		t.Fatal("delete not called")
	}
}

// TestGameRmFilterCapWarns verifies a --filter selection whose Total exceeds the
// returned page emits a truncation warning to stderr.
func TestGameRmFilterCapWarns(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{{"id": "ug-1", "game": map[string]any{"title": "A"}}},
			"total":      500,
		})
	})
	mux.HandleFunc("/api/user-games/ug-1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "-y", "game", "rm", "--filter", "--filter-wishlist")
	if err != nil {
		t.Fatalf("rm --filter: %v\n%s", err, out)
	}
	if !strings.Contains(out, "only the first") {
		t.Fatalf("expected truncation warning, got: %s", out)
	}
}
