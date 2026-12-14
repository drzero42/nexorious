package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPoolCreateWithFilter(t *testing.T) {
	var gotFilter any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		gotFilter = b["filter"]
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "p-1", "name": "RPGs"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "pool", "create", "RPGs", "--filter", `{"filters":[{"genre":["RPG"]}]}`)
	if err != nil {
		t.Fatalf("pool create: %v\n%s", err, out)
	}
	if gotFilter == nil {
		t.Fatal("filter not forwarded")
	}
}

func TestPoolCreateInvalidFilterJSON(t *testing.T) {
	_, err := runNexctl(t, "http://unused", "", "pool", "create", "X", "--filter", "{not json")
	if err == nil {
		t.Fatal("expected invalid --filter JSON error before any network call")
	}
}
