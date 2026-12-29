package mcptools

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/drzero42/nexorious/internal/cliclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPGameEditStatus(t *testing.T) {
	var gotStatus string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":   "11111111-1111-1111-1111-111111111111",
				"game": map[string]any{"id": 1, "title": "Halo"}})
		case strings.HasSuffix(r.URL.Path, "/progress"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotStatus, _ = body["play_status"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "11111111-1111-1111-1111-111111111111"})
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "game_edit",
		Arguments: map[string]any{
			"refs":        []string{"11111111-1111-1111-1111-111111111111"},
			"play_status": "completed",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("edit: err=%v res=%+v", err, res)
	}
	if gotStatus != "completed" {
		t.Fatalf("play_status sent = %q", gotStatus)
	}
}

// TestMCPGameEditReportsPostEditState guards #1285: game_edit must report the
// game as it is after the edit, not the snapshot loaded during ref resolution.
func TestMCPGameEditReportsPostEditState(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	var mu sync.Mutex
	status := "not_started"
	tags := []string{"old"}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/progress"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			status, _ = body["play_status"].(string)
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/tags"):
			var body struct {
				Tags []string `json:"tags"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			tags = body.Tags
		}
		tagObjs := make([]map[string]any, len(tags))
		for i, name := range tags {
			tagObjs[i] = map[string]any{"id": "t" + name, "name": name}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": id, "play_status": status, "tags": tagObjs,
			"game": map[string]any{"id": 1, "title": "Halo"}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "game_edit",
		Arguments: map[string]any{
			"refs":        []string{id},
			"play_status": "completed",
			"add_tags":    []string{"new"},
			"rm_tags":     []string{"old"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("edit: err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out gameWriteOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if len(out.Updated) != 1 {
		t.Fatalf("expected 1 updated game, got %s", b)
	}
	got := out.Updated[0]
	if got.PlayStatus != "completed" {
		t.Errorf("play_status = %q, want completed (post-edit)", got.PlayStatus)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "new" {
		t.Errorf("tags = %v, want [new] (post-edit)", got.Tags)
	}
}

func TestMCPGameAddAmbiguous(t *testing.T) {
	var importCalled atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/games/search/igdb", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"games": []map[string]any{
				{"igdb_id": 1, "title": "Halo", "release_date": "2001"},
				{"igdb_id": 2, "title": "Halo 2", "release_date": "2004"},
			},
			"total": 2,
		})
	})
	mux.HandleFunc("/api/games/igdb-import", func(w http.ResponseWriter, _ *http.Request) {
		importCalled.Store(true)
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_add",
		Arguments: map[string]any{"title": "Halo"},
	})
	if err != nil || res.IsError {
		t.Fatalf("game_add: err=%v res=%+v", err, res)
	}
	if importCalled.Load() {
		t.Fatal("import should NOT have been called for ambiguous result")
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out gameAddOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if len(out.Matches) != 2 {
		t.Fatalf("expected 2 matches, got %d: %s", len(out.Matches), b)
	}
	if out.Matches[0].IgdbID != 1 || out.Matches[0].ReleaseDate != "2001" {
		t.Fatalf("match[0] = %+v; want igdb_id=1 release_date=2001", out.Matches[0])
	}
}

func TestMCPGameAddIgdbIDNotFound(t *testing.T) {
	mux := http.NewServeMux()
	// The igdb_id field is routed through the unified search endpoint as
	// "igdb:999"; the backend's ID inference returns no games.
	mux.HandleFunc("/api/games/search/igdb", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"games": []map[string]any{}, "total": 0})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_add",
		Arguments: map[string]any{"igdb_id": 999},
	})
	if err != nil {
		t.Fatalf("game_add: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error, got %+v", res)
	}
	b, _ := json.Marshal(res.Content)
	if !bytes.Contains(b, []byte("no IGDB game with id 999")) {
		t.Fatalf("error should name the igdb id, got: %s", b)
	}
}

func TestMCPGameAcquire(t *testing.T) {
	const id = "33333333-3333-3333-3333-333333333333"
	var moved atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "pc-windows", "display_name": "PC (Windows)"}})
	})
	mux.HandleFunc("/api/user-games/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": id, "is_wishlisted": true,
				"game": map[string]any{"id": 3, "title": "Hollow Knight"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/move-to-library"):
			moved.Store(true)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, ok := body["platforms"]; !ok {
				t.Errorf("move-to-library body missing platforms: %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": id, "game": map[string]any{"id": 3, "title": "Hollow Knight"}})
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_acquire",
		Arguments: map[string]any{"ref": id, "platform": "pc-windows/steam"},
	})
	if err != nil || res.IsError {
		t.Fatalf("game_acquire: err=%v res=%+v", err, res)
	}
	if !moved.Load() {
		t.Fatal("expected move-to-library to be called")
	}
}

func TestMCPGameAcquireAmbiguous(t *testing.T) {
	var moved atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "pc-windows", "display_name": "PC (Windows)"}})
	})
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{
				{"id": "11111111-1111-1111-1111-111111111111", "game": map[string]any{"id": 1, "title": "Halo"}},
				{"id": "22222222-2222-2222-2222-222222222222", "game": map[string]any{"id": 2, "title": "Halo 2"}},
			},
			"total": 2,
		})
	})
	mux.HandleFunc("/api/user-games/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/move-to-library") {
			moved.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_acquire",
		Arguments: map[string]any{"ref": "halo", "platform": "pc-windows"},
	})
	if err != nil || res.IsError {
		t.Fatalf("game_acquire: err=%v res=%+v", err, res)
	}
	if moved.Load() {
		t.Fatal("move-to-library must NOT be called for an ambiguous ref")
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out gameWriteOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if len(out.Matches) != 2 {
		t.Fatalf("expected 2 matches, got %d: %s", len(out.Matches), b)
	}
}

func TestMCPGameRm(t *testing.T) {
	var deletedID string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":   "22222222-2222-2222-2222-222222222222",
				"game": map[string]any{"id": 2, "title": "Doom"}})
		case http.MethodDelete:
			deletedID = strings.TrimPrefix(r.URL.Path, "/api/user-games/")
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_rm",
		Arguments: map[string]any{"refs": []string{"22222222-2222-2222-2222-222222222222"}},
	})
	if err != nil || res.IsError {
		t.Fatalf("game_rm: err=%v res=%+v", err, res)
	}
	if deletedID != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("expected delete for id 22222222-..., got %q", deletedID)
	}
}

func TestMCPGameAddInvalidPlatform(t *testing.T) {
	var created atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "playstation-5", "display_name": "PlayStation 5"},
			{"name": "pc-windows", "display_name": "PC (Windows)"},
		})
	})
	mux.HandleFunc("/api/games/search/igdb", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"games": []map[string]any{{"igdb_id": 2933, "title": "Kingdom Hearts III"}}, "total": 1})
	})
	mux.HandleFunc("/api/games/igdb-import", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, _ *http.Request) {
		created.Store(true)
		w.WriteHeader(http.StatusCreated)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_add",
		Arguments: map[string]any{"igdb_id": 2933, "platform": "PS5"},
	})
	if err != nil {
		t.Fatalf("transport err: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected tool error for invalid platform 'PS5'")
	}
	b, _ := json.Marshal(res.Content)
	if !bytes.Contains(b, []byte("playstation-5")) {
		t.Fatalf("error should list valid platform slugs: %s", b)
	}
	if created.Load() {
		t.Fatal("create must NOT be called when the platform is invalid")
	}
}

func TestMCPGameFiltersIncludesPlatforms(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/filter-options", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"genres": []string{"RPG"}})
	})
	mux.HandleFunc("/api/platforms/storefronts/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "steam", "display_name": "Steam"}})
	})
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "playstation-5", "display_name": "PlayStation 5"}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "game_filters"})
	if err != nil || res.IsError {
		t.Fatalf("game_filters: err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("playstation-5")) {
		t.Fatalf("game_filters output should include platform slugs: %s", b)
	}
}

// mcpSession spins up a write-scoped NewServer pointed at restURL (fixed key
// "test-key") and returns a connected in-memory client session.
func mcpSession(t *testing.T, restURL string) *mcp.ClientSession {
	t.Helper()
	return mcpSessionScoped(t, restURL, ScopeWrite)
}

// mcpSessionScoped is mcpSession for a server built for scope.
func mcpSessionScoped(t *testing.T, restURL string, scope Scope) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	srv := NewServer(cliclient.New(restURL), func(context.Context) string { return "test-key" }, "test", scope)
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestMCPGameList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("play_status") != "completed" {
			t.Errorf("play_status = %q", r.URL.Query().Get("play_status"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{
				{"id": "11111111-1111-1111-1111-111111111111", "play_status": "completed",
					"game": map[string]any{"id": 1, "title": "Halo"}},
			},
			"total": 1, "page": 1, "per_page": 25, "pages": 1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_list",
		Arguments: map[string]any{"play_status": "completed"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("Halo")) {
		t.Fatalf("missing game: %s", b)
	}
}

func TestMCPGameListPoolFacet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "pool-42", "name": "Backlog"}})
	})
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("in_pool") != "pool-42" || q.Get("no_pool") != "true" {
			t.Errorf("query = %s, want in_pool=pool-42 and no_pool=true", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"user_games": []map[string]any{}, "total": 0})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_list",
		Arguments: map[string]any{"in_pool": []string{"Backlog"}, "no_pool": true},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}

// game_list passes the achievement filters on, and each game carries its
// Achievement progress, null for a game without one.
func TestMCPGameListAchievements(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, r *http.Request) {
		want := "achievement_pct_min=99.5&achievements_missing_max=0&has_achievements=true&sort_by=achievement_pct"
		if r.URL.RawQuery != want {
			t.Errorf("query = %s, want %s", r.URL.RawQuery, want)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{
				{"id": "11111111-1111-1111-1111-111111111111", "game": map[string]any{"title": "Celeste"},
					"achievement_progress": map[string]any{"unlocked": 32, "total": 32}},
				{"id": "22222222-2222-2222-2222-222222222222", "game": map[string]any{"title": "Tetris"}},
			},
			"total": 2,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	res, err := mcpSession(t, srv.URL).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "game_list",
		Arguments: map[string]any{"has_achievements": true, "achievements_missing_max": 0,
			"achievement_pct_min": 99.5, "sort_by": "achievement_pct"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out struct {
		Games []struct {
			Title               string                         `json:"title"`
			AchievementProgress *cliclient.AchievementProgress `json:"achievement_progress"`
		} `json:"games"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if len(out.Games) != 2 || out.Games[0].AchievementProgress == nil ||
		*out.Games[0].AchievementProgress != (cliclient.AchievementProgress{Unlocked: 32, Total: 32}) ||
		out.Games[1].AchievementProgress != nil || !bytes.Contains(b, []byte(`"achievement_progress":null`)) {
		t.Errorf("games = %s", b)
	}
}

func TestMCPGameShowAmbiguous(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_games": []map[string]any{
				{"id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "game": map[string]any{"id": 1, "title": "Metroid Prime"}},
				{"id": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", "game": map[string]any{"id": 2, "title": "Metroid Prime 2"}},
			},
			"total": 2, "page": 1, "per_page": 25, "pages": 1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "game_show",
		Arguments: map[string]any{"ref": "Metroid"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out gameShowOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if out.Game != nil {
		t.Fatalf("expected no Game (ambiguous), got: %+v", out.Game)
	}
	if len(out.Matches) != 2 {
		t.Fatalf("expected 2 matches, got %d: %s", len(out.Matches), b)
	}
}

func TestMCPGameFilters(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user-games/filter-options", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"genres":              []string{"RPG"},
			"game_modes":          []string{"Single Player"},
			"themes":              []string{"Fantasy"},
			"player_perspectives": []string{"First Person"},
		})
	})
	mux.HandleFunc("/api/platforms/storefronts/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "steam", "display_name": "Steam"},
		})
	})
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "pc-windows", "display_name": "PC (Windows)"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "game_filters",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("completed")) {
		t.Fatalf("missing play status 'completed': %s", b)
	}
	if !bytes.Contains(b, []byte("steam")) {
		t.Fatalf("missing storefront 'steam': %s", b)
	}
}

func TestMCPPoolList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "cccccccc-cccc-cccc-cccc-cccccccccccc", "name": "Backlog", "position": 1,
				"has_filter": false, "queue_count": 10, "candidate_count": 5},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "pool_list",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("Backlog")) {
		t.Fatalf("missing pool name: %s", b)
	}
}

func TestMCPTagList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "dddddddd-dddd-dddd-dddd-dddddddddddd", "name": "Favourites", "game_count": 7},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "tag_list",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("Favourites")) {
		t.Fatalf("missing tag name: %s", b)
	}
}

func TestMCPPoolQueue(t *testing.T) {
	const (
		poolID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		game1ID = "11111111-1111-1111-1111-111111111111"
		game2ID = "22222222-2222-2222-2222-222222222222"
	)
	var bulkCalled, queueCalled atomic.Bool
	mux := http.NewServeMux()
	// pool list for resolution
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": poolID, "name": "Backlog", "position": 1, "has_filter": false, "queue_count": 0, "candidate_count": 0},
		})
	})
	// game fetch by UUID
	mux.HandleFunc("/api/user-games/"+game1ID, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": game1ID, "game": map[string]any{"id": 1, "title": "Halo"},
		})
	})
	mux.HandleFunc("/api/user-games/"+game2ID, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": game2ID, "game": map[string]any{"id": 2, "title": "Doom"},
		})
	})
	// bulk add
	mux.HandleFunc("/api/pools/"+poolID+"/games/bulk", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("bulk-add method = %s", r.Method)
		}
		bulkCalled.Store(true)
		_ = json.NewEncoder(w).Encode(map[string]any{"added": 2})
	})
	// set queue
	mux.HandleFunc("/api/pools/"+poolID+"/queue", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("set-queue method = %s", r.Method)
		}
		if !bulkCalled.Load() {
			t.Error("SetQueue called before BulkAddPoolGames")
		}
		queueCalled.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "pool_queue",
		Arguments: map[string]any{
			"pool":  poolID,
			"games": []string{game1ID, game2ID},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("pool_queue: err=%v res=%+v", err, res)
	}
	if !bulkCalled.Load() {
		t.Fatal("BulkAddPoolGames was not called")
	}
	if !queueCalled.Load() {
		t.Fatal("SetQueue was not called")
	}
}

func TestMCPTagCreate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "dddddddd-dddd-dddd-dddd-dddddddddddd", "name": "Favourites", "game_count": 0,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "tag_create", Arguments: map[string]any{"name": "Favourites"},
	})
	if err != nil || res.IsError {
		t.Fatalf("tag_create: err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out tagWriteOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if out.Tag == nil || out.Tag.Name != "Favourites" {
		t.Fatalf("expected tag name 'Favourites', got: %s", b)
	}
}

func TestMCPSyncRun(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configs": []map[string]any{{"storefront": "steam"}},
			"total":   1,
		})
	})
	mux.HandleFunc("/api/sync/steam", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "job-1", "storefront": "steam", "status": "queued"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "sync_run", Arguments: map[string]any{"storefront": "steam"}})
	if err != nil || res.IsError {
		t.Fatalf("run: err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("job-1")) {
		t.Fatalf("missing job_id in output: %s", b)
	}
}

func TestMCPWriteToolReadKey403(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configs": []map[string]any{{"storefront": "steam"}},
			"total":   1,
		})
	})
	mux.HandleFunc("/api/sync/steam", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "sync_run", Arguments: map[string]any{"storefront": "steam"}})
	if err != nil {
		t.Fatalf("transport err: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error for 403")
	}
	// the message must mention read-only / write-scoped key
	b, _ := json.Marshal(res.Content)
	if !bytes.Contains(bytes.ToLower(b), []byte("read-only")) {
		t.Fatalf("403 message not actionable: %s", b)
	}
}

func TestMCPSyncReview(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configs": []map[string]any{{"storefront": "steam"}},
			"total":   1,
		})
	})
	mux.HandleFunc("/api/sync/steam/external-games", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"id": "aaa", "title": "Half-Life 3", "external_id": "ext-1",
				"sync_status": "unmatched", "platforms": []string{"pc-windows"},
				"igdb_title": "Half-Life 3", "resolved_igdb_id": nil,
			},
			{
				"id": "bbb", "title": "Portal 3", "external_id": "ext-2",
				"sync_status": "matched", "platforms": []string{"pc-windows"},
				"igdb_title": "Portal 3", "resolved_igdb_id": 9999,
			},
			{
				"id": "ccc", "title": "Ricochet 2", "external_id": "ext-3",
				"sync_status": "failed", "platforms": []string{"pc-windows"},
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)

	// Only the Unmatched entry appears, with its sync_status (#2101).
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "sync_review", Arguments: map[string]any{"storefront": "steam"}})
	if err != nil || res.IsError {
		t.Fatalf("sync_review: err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out syncReviewOutput
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b)
	}
	if out.Total != 1 || len(out.PendingReview) != 1 {
		t.Fatalf("expected 1 pending_review item, got %d: %s", out.Total, b)
	}
	if out.PendingReview[0].SyncStatus != "unmatched" {
		t.Fatalf("sync_status missing or wrong: %+v", out.PendingReview[0])
	}
	if out.PendingReview[0].Title != "Half-Life 3" {
		t.Fatalf("wrong title: %+v", out.PendingReview[0])
	}
	if out.PendingReview[0].IgdbTitle == nil || *out.PendingReview[0].IgdbTitle != "Half-Life 3" {
		t.Fatalf("igdb_title missing or wrong: %+v", out.PendingReview[0])
	}
	// Portal 3 (matched) and Ricochet 2 (failed) must not appear.
	if bytes.Contains(b, []byte("Portal")) || bytes.Contains(b, []byte("Ricochet")) {
		t.Fatalf("a game that is not Unmatched appears in pending_review: %s", b)
	}
}

func TestMCPSyncReviewStorefrontNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configs": []map[string]any{{"storefront": "steam"}},
			"total":   1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "sync_review", Arguments: map[string]any{"storefront": "nonexistent"}})
	if err != nil {
		t.Fatalf("transport err: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error for unknown storefront")
	}
}

func TestMCPSyncStatus(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configs": []map[string]any{
				{"id": "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee", "storefront": "steam",
					"frequency": "daily", "connected": true,
					"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"},
			},
			"total": 1,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cs := mcpSession(t, srv.URL)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "sync_status",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !bytes.Contains(b, []byte("steam")) {
		t.Fatalf("missing storefront slug: %s", b)
	}
}
