package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

var gameIDCounter int32

func insertTestGame(t *testing.T, db *bun.DB, title string) int32 {
	t.Helper()
	now := time.Now()
	id := atomic.AddInt32(&gameIDCounter, 1)
	game := &models.Game{
		ID:          id,
		Title:       title,
		LastUpdated: now,
		CreatedAt:   now,
	}
	_, err := db.NewInsert().Model(game).Exec(context.Background())
	if err != nil {
		t.Fatalf("insertTestGame: %v", err)
	}
	return game.ID
}

// insertTestGameWithID inserts a game with an explicit id so tests can match it
// against IGDB candidate ids returned by a mock IGDB server.
func insertTestGameWithID(t *testing.T, db *bun.DB, id int32, title string) {
	t.Helper()
	now := time.Now()
	game := &models.Game{
		ID:          id,
		Title:       title,
		LastUpdated: now,
		CreatedAt:   now,
	}
	if _, err := db.NewInsert().Model(game).Exec(context.Background()); err != nil {
		t.Fatalf("insertTestGameWithID: %v", err)
	}
}

// newTestEchoWithIGDB returns an Echo instance wired with an unconfigured IGDB
// client (credentials absent → configured=false). Use this for tests that
// exercise the IGDB-not-configured → 503 path.
func newTestEchoWithIGDB(t *testing.T, db *bun.DB) http.Handler {
	t.Helper()
	cfg := testCfg() // no IGDB credentials
	igdbClient := igdb.NewClient(cfg, ratelimit.NewLocal(100, 100))
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	return api.New(testEncrypter, cfg, m, db, "", igdbClient, nil, "dev", "unknown", nil)
}

// TestIGDB_NotConfigured verifies every IGDB-backed endpoint returns 503 when
// the IGDB client is not configured.
func TestIGDB_NotConfigured(t *testing.T) {
	tests := []struct {
		name   string
		userID string
		user   string
		do     func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder
	}{
		{
			name:   "search",
			userID: "u-igdb-1",
			user:   "igdbuser",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "Zelda", "limit": 10}`))
			},
		},
		{
			name:   "get game",
			userID: "u-igdb-2",
			user:   "igdbuser2",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodGet, "/api/games/igdb/12345", token)
			},
		},
		{
			name:   "list DLC",
			userID: "u-igdb-2b",
			user:   "igdbuser2b",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodGet, "/api/games/igdb/12345/dlc", token)
			},
		},
		{
			name:   "import",
			userID: "u-igdb-3",
			user:   "igdbuser3",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(`{"igdb_id": 12345}`))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEchoWithIGDB(t, testDB)
			insertAuthTestUser(t, testDB, tt.userID, tt.user, "pass123", true, false)
			token := loginAndGetToken(t, e, tt.user, "pass123")

			rec := tt.do(t, e, token)
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("expected 503, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// TestIGDB_NilClient verifies every IGDB-backed endpoint returns a clean 503
// (rather than panicking into a recovered 500) when the handler's IGDB client
// pointer is nil — the wiring used when no IGDB client is constructed at all
// (issue #1051).
func TestIGDB_NilClient(t *testing.T) {
	tests := []struct {
		name   string
		userID string
		user   string
		do     func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder
	}{
		{
			name:   "search",
			userID: "u-igdbnil-1",
			user:   "igdbniluser",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "Zelda", "limit": 10}`))
			},
		},
		{
			name:   "get game",
			userID: "u-igdbnil-2",
			user:   "igdbniluser2",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodGet, "/api/games/igdb/12345", token)
			},
		},
		{
			name:   "list DLC",
			userID: "u-igdbnil-2b",
			user:   "igdbniluser2b",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodGet, "/api/games/igdb/12345/dlc", token)
			},
		},
		{
			name:   "import",
			userID: "u-igdbnil-3",
			user:   "igdbniluser3",
			do: func(t *testing.T, e http.Handler, token string) *httptest.ResponseRecorder {
				return sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(`{"igdb_id": 12345}`))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEcho(t, testDB, testCfg()) // nil IGDB client
			insertAuthTestUser(t, testDB, tt.userID, tt.user, "pass123", true, false)
			token := loginAndGetToken(t, e, tt.user, "pass123")

			rec := tt.do(t, e, token)
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("expected 503, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// ─── IGDB input validation tests ───────────────────────────────────────────

func TestSearchIGDB_EmptyQuery(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoWithIGDB(t, testDB)

	insertAuthTestUser(t, testDB, "u-igdb-4", "igdbuser4", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbuser4", "pass123")

	body := `{"query": "", "limit": 10}`
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(body))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for empty query, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetIGDBGame_InvalidID(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoWithIGDB(t, testDB)

	insertAuthTestUser(t, testDB, "u-igdb-5", "igdbuser5", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbuser5", "pass123")

	for _, path := range []string{"/api/games/igdb/not-a-number", "/api/games/igdb/not-a-number/dlc"} {
		rec := sessionRequest(t, e, http.MethodGet, path, token)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400 for invalid IGDB ID, got %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestImportFromIGDB_MissingIGDBID(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoWithIGDB(t, testDB)

	insertAuthTestUser(t, testDB, "u-igdb-6", "igdbuser6", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbuser6", "pass123")

	// Missing igdb_id (0 value) should return bad request.
	body := `{"igdb_id": 0}`
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(body))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing igdb_id, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestImportFromIGDB_IgnoresCustomOverrides verifies a client can no longer
// rewrite the shared games row through custom_overrides (issue #1708): the row
// keeps IGDB's values, and the request still succeeds.
func TestImportFromIGDB_IgnoresCustomOverrides(t *testing.T) {
	truncateAllTables(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/games":
			_, _ = w.Write([]byte(`[{"id":12345,"name":"IGDB Title","summary":"IGDB summary"}]`))
		case "/game_time_to_beats":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	insertAuthTestUser(t, testDB, "u-igdb-ovr", "igdbovruser", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbovruser", "pass123")

	body := `{"igdb_id": 12345, "custom_overrides": {"title": "Hijacked", "description": "Hijacked", "genre": "Hijacked", "developer": "Hijacked", "publisher": "Hijacked"}}`
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var game models.Game
	if err := testDB.NewSelect().Model(&game).Where("id = ?", 12345).Scan(context.Background()); err != nil {
		t.Fatalf("load game: %v", err)
	}
	if game.Title != "IGDB Title" {
		t.Errorf("title = %q, want IGDB's %q", game.Title, "IGDB Title")
	}
	if game.Description == nil || *game.Description != "IGDB summary" {
		t.Errorf("description = %v, want IGDB's %q", game.Description, "IGDB summary")
	}
	// IGDB returned none of these, so each must stay unset.
	for name, v := range map[string]*string{"genre": game.Genre, "developer": game.Developer, "publisher": game.Publisher} {
		if v != nil {
			t.Errorf("%s = %q, want unset (IGDB returned none)", name, *v)
		}
	}
}

// TestImportFromIGDB_LeavesExistingRowAlone verifies adding by hand a game
// whose row exists returns that row unchanged instead of overwriting the
// shared row with a fresh IGDB fetch (#1678).
func TestImportFromIGDB_LeavesExistingRowAlone(t *testing.T) {
	truncateAllTables(t)

	igdbCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		igdbCalled = true
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/games":
			_, _ = w.Write([]byte(`[{"id":12345,"name":"IGDB Title","summary":"IGDB summary"}]`))
		case "/game_time_to_beats":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	if _, err := testDB.NewRaw(
		`INSERT INTO games (id, title, description, last_updated, created_at) VALUES (12345, 'Stored Title', 'Stored summary', now(), now())`,
	).Exec(context.Background()); err != nil {
		t.Fatalf("seed game: %v", err)
	}
	insertAuthTestUser(t, testDB, "u-igdb-exist", "igdbexistuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbexistuser", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(`{"igdb_id": 12345}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got models.Game
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Title != "Stored Title" {
		t.Errorf("response title = %q, want the stored row's", got.Title)
	}

	var game models.Game
	if err := testDB.NewSelect().Model(&game).Where("id = ?", 12345).Scan(context.Background()); err != nil {
		t.Fatalf("load game: %v", err)
	}
	if game.Title != "Stored Title" || game.Description == nil || *game.Description != "Stored summary" {
		t.Errorf("row = %q/%v, want it untouched", game.Title, game.Description)
	}
	if igdbCalled {
		t.Error("IGDB was called for a game whose row exists")
	}
}

// TestImportFromIGDB_AcceptsLegacyCoverFlag verifies a client that still
// sends download_cover_art keeps working; the field is ignored (#1678).
func TestImportFromIGDB_AcceptsLegacyCoverFlag(t *testing.T) {
	truncateAllTables(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/games":
			_, _ = w.Write([]byte(`[{"id":12345,"name":"IGDB Title","summary":"IGDB summary"}]`))
		case "/game_time_to_beats":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	insertAuthTestUser(t, testDB, "u-igdb-legacy", "igdblegacyuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdblegacyuser", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(`{"igdb_id": 12345, "download_cover_art": false}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var game models.Game
	if err := testDB.NewSelect().Model(&game).Where("id = ?", 12345).Scan(context.Background()); err != nil {
		t.Fatalf("load game: %v", err)
	}
	if game.Title != "IGDB Title" {
		t.Errorf("title = %q, want IGDB's", game.Title)
	}
}

// TestImportFromIGDB_FillsInStub verifies adding by hand a game whose row is
// a title-only stub (from an Import or a sync) fills the row in from IGDB.
func TestImportFromIGDB_FillsInStub(t *testing.T) {
	truncateAllTables(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/games":
			_, _ = w.Write([]byte(`[{"id":12345,"name":"IGDB Title","summary":"IGDB summary","slug":"igdb-title"}]`))
		case "/game_time_to_beats":
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	if _, err := testDB.NewRaw(
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (12345, 'Storefront Title', now(), now())`,
	).Exec(context.Background()); err != nil {
		t.Fatalf("seed stub: %v", err)
	}
	insertAuthTestUser(t, testDB, "u-igdb-stub", "igdbstubuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "igdbstubuser", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/igdb-import", token, json.RawMessage(`{"igdb_id": 12345}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var game models.Game
	if err := testDB.NewSelect().Model(&game).Where("id = ?", 12345).Scan(context.Background()); err != nil {
		t.Fatalf("load game: %v", err)
	}
	if game.Title != "IGDB Title" || game.Description == nil || *game.Description != "IGDB summary" {
		t.Errorf("row = %q/%v, want it filled in from IGDB", game.Title, game.Description)
	}
	var got models.Game
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Title != "IGDB Title" {
		t.Errorf("response title = %q, want the filled-in row's", got.Title)
	}
}

// TestSearchIGDB_AnnotatesLibraryMembership verifies the search response stamps
// user_game_id and user_game_is_wishlisted onto candidates that are already in
// the requesting user's library (issue #856), while leaving other users' library
// entries out.
func TestSearchIGDB_AnnotatesLibraryMembership(t *testing.T) {
	truncateAllTables(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 90101, "name": "Owned Game", "slug": "owned-game"},
			{"id": 90202, "name": "Unowned Game", "slug": "unowned-game"},
			{"id": 90303, "name": "Wishlisted Game", "slug": "wishlisted-game"},
		})
	}))
	defer srv.Close()

	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	insertAuthTestUser(t, testDB, "u-lib-1", "libuser", "pass123", true, false)
	token := loginAndGetToken(t, e, "libuser", "pass123")

	// A different user owns 90202 — it must NOT leak into the caller's results.
	insertAuthTestUser(t, testDB, "u-lib-other", "libother", "pass123", true, false)

	// All games must exist in the games table (user_games.game_id FK).
	insertTestGameWithID(t, testDB, 90101, "Owned Game")
	insertTestGameWithID(t, testDB, 90202, "Unowned Game")
	insertTestGameWithID(t, testDB, 90303, "Wishlisted Game")

	insertTestUserGame(t, testDB, "ug-caller-90101", "u-lib-1", 90101)
	insertTestUserGame(t, testDB, "ug-other-90202", "u-lib-other", 90202)
	// Seed a wishlisted entry for the caller.
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_games (id, user_id, game_id, is_wishlisted) VALUES (?, ?, ?, ?)`,
		"ug-caller-90303", "u-lib-1", 90303, true,
	)
	if err != nil {
		t.Fatalf("insert wishlisted user_game: %v", err)
	}

	body := `{"query": "game", "limit": 10}`
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Games []struct {
			IgdbID               int     `json:"igdb_id"`
			UserGameID           *string `json:"user_game_id"`
			UserGameIsWishlisted *bool   `json:"user_game_is_wishlisted"`
		} `json:"games"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	type candidate struct {
		userGameID           *string
		userGameIsWishlisted *bool
	}
	byID := make(map[int]candidate, len(resp.Games))
	for _, g := range resp.Games {
		byID[g.IgdbID] = candidate{userGameID: g.UserGameID, userGameIsWishlisted: g.UserGameIsWishlisted}
	}

	// Regular library entry: user_game_id set, is_wishlisted false.
	lib, ok := byID[90101]
	if !ok || lib.userGameID == nil || *lib.userGameID != "ug-caller-90101" {
		t.Fatalf("expected igdb 90101 to carry caller's user_game_id %q, got %v (present=%v)", "ug-caller-90101", lib.userGameID, ok)
	}
	if lib.userGameIsWishlisted == nil || *lib.userGameIsWishlisted != false {
		t.Fatalf("expected igdb 90101 user_game_is_wishlisted=false, got %v", lib.userGameIsWishlisted)
	}

	// Cross-user isolation: other user's entry must not appear for the caller.
	if other, ok := byID[90202]; !ok || other.userGameID != nil {
		t.Fatalf("expected igdb 90202 to have nil user_game_id (owned by another user), got %v", other.userGameID)
	}

	// Wishlisted entry: user_game_id set, is_wishlisted true.
	wish, ok := byID[90303]
	if !ok || wish.userGameID == nil || *wish.userGameID != "ug-caller-90303" {
		t.Fatalf("expected igdb 90303 to carry caller's user_game_id %q, got %v (present=%v)", "ug-caller-90303", wish.userGameID, ok)
	}
	if wish.userGameIsWishlisted == nil || *wish.userGameIsWishlisted != true {
		t.Fatalf("expected igdb 90303 user_game_is_wishlisted=true, got %v", wish.userGameIsWishlisted)
	}
}

// igdbInferenceStub serves the IGDB /games endpoint, returning idGame for any
// "where id =" lookup (GetGameByID) and nameGames for any other (name-search)
// query. It records whether each kind of query was received so tests can assert
// the inference fired (or didn't). Bodies for unrelated endpoints return empty.
type igdbInferenceStub struct {
	mu          sync.Mutex
	idQueried   bool
	nameQueried bool
	idBodies    []string
	nameBodies  []string
}

func newIGDBInferenceServer(t *testing.T, idGame map[string]any, nameGames []map[string]any) (*httptest.Server, *igdbInferenceStub) {
	t.Helper()
	stub := &igdbInferenceStub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/games") {
			_ = json.NewEncoder(w).Encode([]map[string]any{})
			return
		}
		body, _ := io.ReadAll(r.Body)
		stub.mu.Lock()
		if strings.Contains(string(body), "where id =") {
			stub.idQueried = true
			stub.idBodies = append(stub.idBodies, string(body))
			stub.mu.Unlock()
			if idGame == nil {
				_ = json.NewEncoder(w).Encode([]map[string]any{})
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{idGame})
			return
		}
		stub.nameQueried = true
		stub.nameBodies = append(stub.nameBodies, string(body))
		stub.mu.Unlock()
		_ = json.NewEncoder(w).Encode(nameGames)
	}))
	t.Cleanup(srv.Close)
	return srv, stub
}

// TestSearchIGDB_ExplicitIDForm verifies "igdb:NNNN" performs a pure ID lookup
// with no name search (issue #1153).
func TestSearchIGDB_ExplicitIDForm(t *testing.T) {
	truncateAllTables(t)
	srv, stub := newIGDBInferenceServer(t,
		map[string]any{"id": 1020, "name": "Grand Theft Auto V", "slug": "gta-v"},
		[]map[string]any{{"id": 7777, "name": "should not be returned", "slug": "nope"}},
	)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-inf-1", "infuser1", "pass123", true, false)
	token := loginAndGetToken(t, e, "infuser1", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "igdb:1020", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 1 || resp.Games[0].IgdbID != 1020 {
		t.Fatalf("expected single igdb 1020 result, got %+v", resp.Games)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if !stub.idQueried {
		t.Errorf("expected an ID lookup to be performed")
	}
	if stub.nameQueried {
		t.Errorf("explicit igdb: form must not run a name search")
	}
}

// TestSearchIGDB_ExplicitIDForm_CaseInsensitive verifies the prefix match is
// case-insensitive.
func TestSearchIGDB_ExplicitIDForm_CaseInsensitive(t *testing.T) {
	truncateAllTables(t)
	srv, _ := newIGDBInferenceServer(t,
		map[string]any{"id": 1020, "name": "Grand Theft Auto V", "slug": "gta-v"}, nil)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-inf-2", "infuser2", "pass123", true, false)
	token := loginAndGetToken(t, e, "infuser2", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "IGDB:1020", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 1 || resp.Games[0].IgdbID != 1020 {
		t.Fatalf("expected single igdb 1020 result, got %+v", resp.Games)
	}
}

// TestSearchIGDB_ExplicitIDForm_NotFound verifies a non-existent explicit ID
// yields an empty 200 (search semantics), not a 404.
func TestSearchIGDB_ExplicitIDForm_NotFound(t *testing.T) {
	truncateAllTables(t)
	srv, _ := newIGDBInferenceServer(t, nil, nil)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-inf-3", "infuser3", "pass123", true, false)
	token := loginAndGetToken(t, e, "infuser3", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "igdb:99999999", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 0 {
		t.Fatalf("expected empty result for missing id, got %+v", resp.Games)
	}
}

// TestSearchIGDB_BareNumber_MergesIDAndName verifies a bare numeric query fires
// both an ID lookup and a name search, with the ID match pinned first and
// de-duped against the name results — keeping purely-numeric titles discoverable.
func TestSearchIGDB_BareNumber_MergesIDAndName(t *testing.T) {
	truncateAllTables(t)
	// ID 2048 is an unrelated game; the name search also surfaces a game titled
	// "2048" (different id) plus the very same id-2048 game (dedup target).
	srv, stub := newIGDBInferenceServer(t,
		map[string]any{"id": 2048, "name": "Some Game At ID 2048", "slug": "id-2048"},
		[]map[string]any{
			{"id": 50001, "name": "2048", "slug": "the-2048-puzzle"},
			{"id": 2048, "name": "Some Game At ID 2048", "slug": "id-2048"},
		},
	)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-inf-4", "infuser4", "pass123", true, false)
	token := loginAndGetToken(t, e, "infuser4", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "2048", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	stub.mu.Lock()
	idQ, nameQ := stub.idQueried, stub.nameQueried
	stub.mu.Unlock()
	if !idQ || !nameQ {
		t.Fatalf("expected both id (%v) and name (%v) queries for a bare number", idQ, nameQ)
	}
	if len(resp.Games) != 2 {
		t.Fatalf("expected 2 deduped results, got %d: %+v", len(resp.Games), resp.Games)
	}
	if resp.Games[0].IgdbID != 2048 {
		t.Errorf("expected id-2048 match pinned first, got %d", resp.Games[0].IgdbID)
	}
	if resp.Games[1].IgdbID != 50001 {
		t.Errorf("expected the name-only '2048' title second, got %d", resp.Games[1].IgdbID)
	}
}

// TestSearchIGDB_BareNumber_IDNotFound_NameOnly verifies that when no game
// exists at the bare-number id, the name results still come through.
func TestSearchIGDB_BareNumber_IDNotFound_NameOnly(t *testing.T) {
	truncateAllTables(t)
	srv, _ := newIGDBInferenceServer(t, nil,
		[]map[string]any{{"id": 50001, "name": "2048", "slug": "the-2048-puzzle"}},
	)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-inf-5", "infuser5", "pass123", true, false)
	token := loginAndGetToken(t, e, "infuser5", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "2048", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 1 || resp.Games[0].IgdbID != 50001 {
		t.Fatalf("expected the name-only '2048' result, got %+v", resp.Games)
	}
}

// TestSearchIGDB_AlternativeName verifies a typed search finds a game by an
// alternative name its title is nothing like (#2161).
func TestSearchIGDB_AlternativeName(t *testing.T) {
	truncateAllTables(t)
	srv, _ := newIGDBInferenceServer(t, nil, []map[string]any{{
		"id": 52189, "name": "Grand Theft Auto VI", "slug": "grand-theft-auto-vi",
		"alternative_names": []map[string]any{{"id": 1, "name": "GTA 6"}},
	}})
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-alt-1", "altuser1", "pass123", true, false)
	token := loginAndGetToken(t, e, "altuser1", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "gta 6", "limit": 10}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 1 || resp.Games[0].Title != "Grand Theft Auto VI" {
		t.Fatalf("expected Grand Theft Auto VI, got %+v", resp.Games)
	}
}

// The game-type clauses the IGDB client adds for show=games and show=dlc.
const (
	gamesTypeClause = "(game_type = null | game_type != (1,2,5,13,14))"
	dlcTypeClause   = "game_type = (1,2)"
)

// TestSearchIGDB_Show verifies the show choice reaches every IGDB name query:
// absent and "all" add no game-type filter, "games" and "dlc" add theirs (#2097).
func TestSearchIGDB_Show(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		clause string
	}{
		{"absent", `{"query": "Halo", "limit": 10}`, ""},
		{"all", `{"query": "Halo", "limit": 10, "show": "all"}`, ""},
		{"games", `{"query": "Halo", "limit": 10, "show": "games"}`, gamesTypeClause},
		{"dlc", `{"query": "Halo", "limit": 10, "show": "dlc"}`, dlcTypeClause},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			srv, stub := newIGDBInferenceServer(t, nil, []map[string]any{{"id": 740, "name": "Halo", "slug": "halo"}})
			e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
			insertAuthTestUser(t, testDB, "u-show-1", "showuser1", "pass123", true, false)
			token := loginAndGetToken(t, e, "showuser1", "pass123")

			rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(tt.body))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			stub.mu.Lock()
			defer stub.mu.Unlock()
			if len(stub.nameBodies) == 0 {
				t.Fatal("expected a name search")
			}
			for _, b := range stub.nameBodies {
				if tt.clause == "" {
					if strings.Contains(b, "game_type =") || strings.Contains(b, "game_type !=") {
						t.Errorf("expected no game-type filter, got %q", b)
					}
				} else if !strings.Contains(b, tt.clause) {
					t.Errorf("expected %q in %q", tt.clause, b)
				}
			}
		})
	}
}

// TestSearchIGDB_Show_Unknown verifies an unknown show value is rejected with
// its error code and never reaches IGDB.
func TestSearchIGDB_Show_Unknown(t *testing.T) {
	truncateAllTables(t)
	srv, stub := newIGDBInferenceServer(t, nil, nil)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-show-2", "showuser2", "pass123", true, false)
	token := loginAndGetToken(t, e, "showuser2", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "Halo", "show": "mods"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["code"] != "invalid_search_show" {
		t.Errorf("expected code invalid_search_show, got %+v", resp)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.nameQueried || stub.idQueried {
		t.Error("a rejected request must not query IGDB")
	}
}

// TestSearchIGDB_Show_ExplicitIDIgnoresShow verifies "igdb:NNNN" returns the
// entry whatever show is: it asks for that exact entry.
func TestSearchIGDB_Show_ExplicitIDIgnoresShow(t *testing.T) {
	truncateAllTables(t)
	srv, stub := newIGDBInferenceServer(t,
		map[string]any{"id": 1020, "name": "Grand Theft Auto V", "slug": "gta-v", "game_type": 0}, nil)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-show-3", "showuser3", "pass123", true, false)
	token := loginAndGetToken(t, e, "showuser3", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "igdb:1020", "show": "dlc"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 1 || resp.Games[0].IgdbID != 1020 {
		t.Fatalf("expected igdb 1020 whatever show is, got %+v", resp.Games)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	for _, b := range stub.idBodies {
		if strings.Contains(b, "game_type =") || strings.Contains(b, "game_type !=") {
			t.Errorf("the ID lookup must not filter by game type, got %q", b)
		}
	}
}

// TestSearchIGDB_Show_BareNumberFiltersNameResultsOnly verifies a bare number
// applies show to its name search only: the ID match is still looked up
// unfiltered and pinned first.
func TestSearchIGDB_Show_BareNumberFiltersNameResultsOnly(t *testing.T) {
	truncateAllTables(t)
	srv, stub := newIGDBInferenceServer(t,
		map[string]any{"id": 2048, "name": "Some Game At ID 2048", "slug": "id-2048"},
		[]map[string]any{{"id": 50001, "name": "2048", "slug": "the-2048-puzzle"}},
	)
	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-show-4", "showuser4", "pass123", true, false)
	token := loginAndGetToken(t, e, "showuser4", "pass123")

	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(`{"query": "2048", "show": "games"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp api.IGDBSearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Games) != 2 || resp.Games[0].IgdbID != 2048 {
		t.Fatalf("expected the ID match pinned first, then the name result, got %+v", resp.Games)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.idBodies) == 0 || len(stub.nameBodies) == 0 {
		t.Fatalf("expected both an ID lookup and a name search")
	}
	for _, b := range stub.idBodies {
		if strings.Contains(b, "game_type =") || strings.Contains(b, "game_type !=") {
			t.Errorf("the ID lookup must not filter by game type, got %q", b)
		}
	}
	for _, b := range stub.nameBodies {
		if !strings.Contains(b, gamesTypeClause) {
			t.Errorf("the name search must filter by game type, got %q", b)
		}
	}
}

// ─── newTestEchoWithLiveIGDB / EG helpers ────────────────────────────────────

// newTestEchoWithLiveIGDB builds a test Echo instance with a configured IGDB
// client pointing at srvURL (both token endpoint and API endpoint). Use this
// when tests need to intercept outbound IGDB calls.
func newTestEchoWithLiveIGDB(t *testing.T, db *bun.DB, srvURL string) http.Handler {
	t.Helper()
	cfg := &config.Config{
		DBEncryptionKey:   "test-db-encryption-key-32-bytes!!",
		SessionExpireDays: 30,
		Port:              8000,
		IGDBClientID:      "test-client-id",
		IGDBClientSecret:  "test-client-secret",
		IGDBAccessToken:   "test-access-token",
	}
	igdbClient := igdb.NewClientWithTokenURL(cfg, srvURL+"/oauth2/token", ratelimit.NewLocal(100, 100))
	igdbClient.SetAPIURLForTest(srvURL)
	m := migrate.NewMigratorForTest(migrate.AppStateReady)
	return api.New(testEncrypter, cfg, m, db, "", igdbClient, nil, "dev", "unknown", nil)
}

// ─── ExternalGameID ownership / filter tests ─────────────────────────────────

// TestSearchIGDB_ExternalGameID_Returns403 verifies that an external_game_id
// the caller does not own — whether owned by another user or non-existent —
// yields 403 before IGDB is ever consulted.
func TestSearchIGDB_ExternalGameID_Returns403(t *testing.T) {
	tests := []struct {
		name      string
		caller    string
		callerUID string
		// egID resolves the external_game_id to send, given the test DB; it may
		// seed another user's row and return its ID, or return a ghost ID.
		egID func(t *testing.T) string
	}{
		{
			name:      "cross-user owned id",
			caller:    "caller",
			callerUID: "u-caller",
			egID: func(t *testing.T) string {
				insertAuthTestUser(t, testDB, "u-owner", "owner", "pass123", true, false)
				return egtest.Insert(t, testDB, egtest.Game{UserID: "u-owner", Storefront: "steam", Title: "Owner's Game"})
			},
		},
		{
			name:      "non-existent id",
			caller:    "caller2",
			callerUID: "u-caller-2",
			egID: func(_ *testing.T) string {
				return "ghost-id-does-not-exist"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEchoWithIGDB(t, testDB) // unconfigured IGDB client; 403 fires before IGDB is called

			extGameID := tt.egID(t)

			insertAuthTestUser(t, testDB, tt.callerUID, tt.caller, "pass123", true, false)
			token := loginAndGetToken(t, e, tt.caller, "pass123")

			body := fmt.Sprintf(`{"query": "x", "limit": 10, "external_game_id": %q}`, extGameID)
			rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(body))
			if rec.Code != http.StatusForbidden {
				t.Errorf("expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestSearchIGDB_ExternalGameID_OwnedPassesPlatformIDs(t *testing.T) {
	truncateAllTables(t)

	var (
		capturedBodies []string
		mu             sync.Mutex
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		capturedBodies = append(capturedBodies, string(body))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode([]map[string]any{}) // empty result; we only assert on the request body
	}))
	defer srv.Close()

	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)

	insertAuthTestUser(t, testDB, "u-caller-3", "caller3", "pass123", true, false)
	token := loginAndGetToken(t, e, "caller3", "pass123")
	egID := egtest.Insert(t, testDB, egtest.Game{UserID: "u-caller-3", Storefront: "steam", Title: "Owned Title"})
	egtest.InsertPlatform(t, testDB, egID, "playstation-4", 0)

	body := fmt.Sprintf(`{"query": "x", "limit": 10, "external_game_id": %q}`, egID)
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	// At least one captured IGDB request body must contain the platform clause for PlayStation 4 and PlayStation VR.
	mu.Lock()
	defer mu.Unlock()
	found := false
	for _, b := range capturedBodies {
		if strings.Contains(b, "platforms = (48,165)") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected at least one IGDB request body to contain 'platforms = (48,165)'; got %v", capturedBodies)
	}
}

func TestSearchIGDB_NoExternalGameID_UnfilteredCall(t *testing.T) {
	truncateAllTables(t)
	var (
		capturedBodies []string
		mu             sync.Mutex
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		capturedBodies = append(capturedBodies, string(body))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	}))
	defer srv.Close()

	e := newTestEchoWithLiveIGDB(t, testDB, srv.URL)
	insertAuthTestUser(t, testDB, "u-caller-4", "caller4", "pass123", true, false)
	token := loginAndGetToken(t, e, "caller4", "pass123")

	body := `{"query": "x", "limit": 10}`
	rec := sessionRequest(t, e, http.MethodPost, "/api/games/search/igdb", token, json.RawMessage(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	for _, b := range capturedBodies {
		if strings.Contains(b, "platforms = (") {
			t.Fatalf("body without external_game_id must produce unfiltered IGDB calls; got %q", b)
		}
	}
}

func TestHandleStartStoreLinkRefreshJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	t.Run("non-admin gets 403", func(t *testing.T) {
		_, regTok := loginNewUser(t, e, "slr-nonadmin", false)
		rec := sessionRequest(t, e, http.MethodPost, "/api/games/store-links/refresh-job", regTok, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body)
		}
	})

	t.Run("admin gets 200 with a real job_id, a pending row, and a dispatch", func(t *testing.T) {
		_, adminTok := loginNewUser(t, e, "slr-admin", true)
		rec := sessionRequest(t, e, http.MethodPost, "/api/games/store-links/refresh-job", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
		}
		var body struct {
			JobID string `json:"job_id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if body.JobID == "" {
			t.Fatalf("expected non-empty job_id")
		}
		var status string
		if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, body.JobID).Scan(context.Background(), &status); err != nil {
			t.Fatalf("job row not found: %v", err)
		}
		if status != "pending" {
			t.Errorf("status: want pending, got %s", status)
		}
		var n int
		if err := testDB.NewRaw(
			`SELECT count(*) FROM river_job WHERE kind = 'store_link_refresh_dispatch'`,
		).Scan(context.Background(), &n); err != nil {
			t.Fatalf("count river_job: %v", err)
		}
		if n < 1 {
			t.Fatalf("expected at least 1 store_link_refresh_dispatch river job, got %d", n)
		}
	})
}

func TestHandleStartMetadataRefreshJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	t.Run("non-admin gets 403", func(t *testing.T) {
		_, regTok := loginNewUser(t, e, "mr-nonadmin", false)
		rec := sessionRequest(t, e, http.MethodPost, "/api/games/metadata/refresh-job", regTok, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body)
		}
	})

	t.Run("admin gets 200 with a real job_id and a pending row", func(t *testing.T) {
		_, adminTok := loginNewUser(t, e, "mr-admin", true)
		rec := sessionRequest(t, e, http.MethodPost, "/api/games/metadata/refresh-job", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
		}
		var body struct {
			Success bool   `json:"success"`
			JobID   string `json:"job_id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if body.JobID == "" {
			t.Fatalf("expected non-empty job_id")
		}
		var status string
		if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, body.JobID).Scan(context.Background(), &status); err != nil {
			t.Fatalf("job row not found for returned id: %v", err)
		}
		if status != "pending" {
			t.Errorf("status: want pending, got %s", status)
		}
	})

	t.Run("second start while active returns the same id and no duplicate", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEchoPool(t, testDB, testCfg())
		_, adminTok := loginNewUser(t, e, "mr-admin2", true)

		first := sessionRequest(t, e, http.MethodPost, "/api/games/metadata/refresh-job", adminTok, nil)
		second := sessionRequest(t, e, http.MethodPost, "/api/games/metadata/refresh-job", adminTok, nil)
		if second.Code != http.StatusOK {
			t.Fatalf("expected 200 on second call, got %d: %s", second.Code, second.Body)
		}
		idOf := func(rec *httptest.ResponseRecorder) string {
			var b struct {
				JobID string `json:"job_id"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &b)
			return b.JobID
		}
		if idOf(first) == "" || idOf(first) != idOf(second) {
			t.Fatalf("expected identical non-empty ids, got %q and %q", idOf(first), idOf(second))
		}
		var count int
		_ = testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE job_type = 'metadata_refresh'`).Scan(context.Background(), &count)
		if count != 1 {
			t.Errorf("expected exactly 1 job row, got %d", count)
		}
	})

	t.Run("concurrent starts create exactly one job (no TOCTOU duplicates)", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEchoPool(t, testDB, testCfg())
		_, adminTok := loginNewUser(t, e, "mr-admin-race", true)

		const n = 16
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(n)
		for range n {
			go func() {
				defer wg.Done()
				<-start // release all goroutines at once to maximise the race window
				rec := sessionRequest(t, e, http.MethodPost, "/api/games/metadata/refresh-job", adminTok, nil)
				if rec.Code != http.StatusOK {
					t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body)
				}
			}()
		}
		close(start)
		wg.Wait()

		var count int
		if err := testDB.NewRaw(
			`SELECT COUNT(*) FROM jobs WHERE job_type = 'metadata_refresh' AND status IN ('pending','processing')`,
		).Scan(context.Background(), &count); err != nil {
			t.Fatalf("count jobs: %v", err)
		}
		if count != 1 {
			t.Fatalf("expected exactly 1 active metadata_refresh job after %d concurrent starts, got %d", n, count)
		}
	})
}
