package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const coverGameID = "123e4567-e89b-12d3-a456-426614174000"

func coverStub(t *testing.T, cover http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/user-games/"+coverGameID, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": coverGameID, "cover_source": "none", "game": map[string]any{"title": "Shizuku"}})
	})
	mux.HandleFunc("/api/user-games/"+coverGameID+"/cover", cover)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGameCoverSet(t *testing.T) {
	file := writeTempFile(t, "cover.png", "image bytes")
	srv := coverStub(t, func(w http.ResponseWriter, r *http.Request) {
		if data := readMultipartFile(t, r); r.Method != http.MethodPut || string(data) != "image bytes" {
			t.Errorf("got %s %q", r.Method, data)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": coverGameID, "cover_source": "custom", "game": map[string]any{"title": "Shizuku"}})
	})
	out, err := runNexctl(t, srv.URL, "", "game", "cover", "set", coverGameID, file)
	if err != nil || !strings.Contains(out, "Shizuku") {
		t.Fatalf("set: %v\n%s", err, out)
	}
	out, err = runNexctl(t, srv.URL, "", "game", "cover", "set", coverGameID, file, "--json")
	if err != nil || !strings.Contains(out, `"cover_source": "custom"`) {
		t.Fatalf("set --json: %v\n%s", err, out)
	}
	if out, err = runNexctl(t, srv.URL, "", "game", "show", coverGameID); err != nil || !strings.Contains(out, "cover:   none") {
		t.Fatalf("show: %v\n%s", err, out)
	}
}

func TestGameCoverSetShowsTheRefusal(t *testing.T) {
	file := writeTempFile(t, "cover.txt", "text")
	srv := coverStub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "a cover must be a JPEG, PNG or WebP image"})
	})
	if _, err := runNexctl(t, srv.URL, "", "game", "cover", "set", coverGameID, file); err == nil || !strings.Contains(err.Error(), "must be a JPEG") {
		t.Fatalf("err = %v", err)
	}
	if _, err := runNexctl(t, srv.URL, "", "game", "cover", "set", coverGameID, file+".missing"); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func TestGameCoverRm(t *testing.T) {
	srv := coverStub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": coverGameID, "cover_source": "igdb", "game": map[string]any{"title": "Shizuku"}})
	})
	if out, err := runNexctl(t, srv.URL, "", "game", "cover", "rm", coverGameID); err != nil || !strings.Contains(out, "Shizuku") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
}
