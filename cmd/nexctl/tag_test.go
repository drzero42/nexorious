package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTagListAndCreate(t *testing.T) {
	var created bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			created = true
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "t-2", "name": "Co-op"})
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "t-1", "name": "RPG", "game_count": 7}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	seedProfile(t, srv.URL)

	out, err := runNexctl(t, "", "", "tag", "list")
	if err != nil {
		t.Fatalf("tag list: %v\n%s", err, out)
	}
	if !strings.Contains(out, "RPG") || !strings.Contains(out, "7") {
		t.Fatalf("list = %s", out)
	}

	_, err = runNexctl(t, "", "", "tag", "create", "Co-op")
	if err != nil {
		t.Fatalf("tag create: %v", err)
	}
	if !created {
		t.Fatal("create not called")
	}
}
