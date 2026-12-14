package mcptools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// matchesStub serves two games titled Halo, two pools named Backlog (one with
// no colour) and two IGDB results for Halo.
func matchesStub(t *testing.T) string {
	t.Helper()
	write := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/user-games", func(w http.ResponseWriter, r *http.Request) {
		games := []map[string]any{}
		if strings.EqualFold(r.URL.Query().Get("q"), "halo") {
			games = []map[string]any{
				{"id": stubGame1, "game": map[string]any{"id": 1, "title": "Halo"}},
				{"id": stubGame2, "game": map[string]any{"id": 2, "title": "Halo 2"}},
			}
		}
		write(w, map[string]any{"user_games": games, "total": len(games)})
	})
	mux.HandleFunc("GET /api/pools", func(w http.ResponseWriter, _ *http.Request) {
		write(w, []map[string]any{
			{"id": stubPoolA, "name": "Backlog", "position": 1},
			{"id": stubPoolB, "name": "backlog", "color": "#123456", "position": 2},
			{"id": "cccccccc-cccc-cccc-cccc-cccccccccccc", "name": "Done", "position": 3},
		})
	})
	mux.HandleFunc("/api/games/search/igdb", func(w http.ResponseWriter, _ *http.Request) {
		write(w, map[string]any{"games": []map[string]any{
			{"igdb_id": 1, "title": "Halo"}, {"igdb_id": 2, "title": "Halo 2"},
		}, "total": 2})
	})
	mux.HandleFunc("/api/platforms/simple-list", func(w http.ResponseWriter, _ *http.Request) {
		write(w, []map[string]any{{"name": "pc-windows"}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

// callRaw calls a tool and returns its structured output as JSON, failing on a
// tool error.
func callRaw(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || res.IsError {
		b, _ := json.Marshal(res)
		t.Fatalf("%s: err=%v res=%s", name, err, b)
	}
	b, _ := json.Marshal(res.StructuredContent)
	return string(b)
}

// An ambiguous ref lists what it matched under "matches" (a game ref in a
// pool tool under "game_matches"), never "candidates".
func TestMCPAmbiguousRefsListMatches(t *testing.T) {
	cs := mcpSession(t, matchesStub(t))
	tests := []struct {
		tool string
		args map[string]any
		key  string
	}{
		{"game_show", map[string]any{"ref": "halo"}, `"matches":[`},
		{"game_edit", map[string]any{"refs": []string{"halo"}, "loved": true}, `"matches":[`},
		{"game_rm", map[string]any{"refs": []string{"halo"}}, `"matches":[`},
		{"game_acquire", map[string]any{"ref": "halo", "platform": "pc-windows"}, `"matches":[`},
		{"game_add", map[string]any{"title": "Halo"}, `"matches":[`},
		{"pool_show", map[string]any{"ref": "backlog"}, `"matches":[`},
		{"pool_edit", map[string]any{"ref": "backlog", "name": "X"}, `"matches":[`},
		{"pool_add", map[string]any{"pool": "backlog", "games": []string{"halo"}}, `"matches":[`},
		{"pool_add", map[string]any{"pool": "Done", "games": []string{"halo"}}, `"game_matches":[`},
		{"pool_queue", map[string]any{"pool": "Done", "games": []string{"halo"}}, `"game_matches":[`},
		{"library_smells_ignore", map[string]any{"check_id": "x", "refs": []string{"halo"}}, `"matches":[`},
	}
	for _, tt := range tests {
		t.Run(tt.tool+"/"+tt.key, func(t *testing.T) {
			got := callRaw(t, cs, tt.tool, tt.args)
			if !strings.Contains(got, tt.key) || strings.Contains(got, "candidates") {
				t.Errorf("%s = %s; want %s and no candidates", tt.tool, got, tt.key)
			}
		})
	}
}

// A pool with no colour reports "color": null, as tag_list does for a tag.
func TestMCPPoolBriefColorNull(t *testing.T) {
	got := callRaw(t, mcpSession(t, matchesStub(t)), "pool_list", nil)
	if !strings.Contains(got, `"color":null`) || !strings.Contains(got, `"color":"#123456"`) {
		t.Errorf("pool_list = %s; want a null and a set color", got)
	}
}

// game_show and game_acquire answer a ref that matches no game with a tool
// error, not a message.
func TestMCPSingleGameRefNoMatchIsError(t *testing.T) {
	cs := mcpSession(t, matchesStub(t))
	for _, call := range []mcp.CallToolParams{
		{Name: "game_show", Arguments: map[string]any{"ref": "nope"}},
		{Name: "game_acquire", Arguments: map[string]any{"ref": "nope", "platform": "pc-windows"}},
	} {
		res, err := cs.CallTool(context.Background(), &call)
		if err != nil {
			t.Fatalf("%s: %v", call.Name, err)
		}
		b, _ := json.Marshal(res.Content)
		if !res.IsError || !strings.Contains(string(b), `no game matching \"nope\" in your library`) {
			t.Errorf("%s: IsError=%v content=%s; want a no-match tool error", call.Name, res.IsError, b)
		}
	}
}

// No tool description promises an ambiguous ref's results in `candidates`.
func TestMCPToolDescriptionsSayMatches(t *testing.T) {
	res, err := mcpSession(t, matchesStub(t)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	for _, tool := range res.Tools {
		if strings.Contains(tool.Description, "`candidates`") {
			t.Errorf("%s description mentions `candidates`: %s", tool.Name, tool.Description)
		}
	}
}
