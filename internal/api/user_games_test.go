package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

// ─── Helpers ─────────────────────────────────────────────────────────────────

func insertTestUserGame(t *testing.T, db *bun.DB, id, userID string, gameID int) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO user_games (id, user_id, game_id) VALUES (?, ?, ?)`,
		id, userID, gameID,
	)
	if err != nil {
		t.Fatalf("insertTestUserGame: %v", err)
	}
}

func insertTestUserGamePlatform(t *testing.T, db *bun.DB, id, userGameID string, platform, storefront *string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront) VALUES (?, ?, ?, ?)`,
		id, userGameID, platform, storefront,
	)
	if err != nil {
		t.Fatalf("insertTestUserGamePlatform: %v", err)
	}
}

func TestCreateUserGame(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	_, token := loginNewUser(t, e, "create", false)

	t.Run("success with valid status", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Create")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":     gameID,
			"play_status": "not_started",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["game_id"] == nil {
			t.Fatal("expected game_id in response")
		}
		// game relation must be present so the frontend can navigate to the new entry.
		if resp["game"] == nil {
			t.Fatal("expected game relation in response")
		}
	})

	t.Run("success without play_status", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game No Status")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("duplicate game", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Dup")
		sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{"game_id": gameID})
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{"game_id": gameID})
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 for duplicate, got %d: %s", rec.Code, rec.Body.String())
		}
		// usergame's coded error is answered as it is.
		assertErrorBody(t, rec, "game_in_collection", "game already in collection", nil)
	})

	t.Run("invalid game_id", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": 999999,
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid play_status", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Invalid Status")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":     gameID,
			"play_status": "invalid_status",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	// #1696: an empty play_status used to bypass validation and be stored as ''.
	t.Run("empty play_status is rejected and stores nothing", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Empty Status")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":     gameID,
			"play_status": "",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		var n int
		if err := testDB.QueryRowContext(context.Background(),
			"SELECT count(*) FROM user_games WHERE game_id = ?", gameID).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		if n != 0 {
			t.Fatalf("expected no user_games row, got %d", n)
		}
	})

	t.Run("null play_status defaults to not_started", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Null Status")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":     gameID,
			"play_status": nil,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["play_status"] != "not_started" {
			t.Fatalf("expected play_status=not_started, got %v", resp["play_status"])
		}
	})

	t.Run("invalid platform slug returns 422", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Bad Platform")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
			"platforms": []map[string]any{
				{"platform": "PS5", "storefront": "steam"},
			},
		})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
		}
		// The message names the bad slug, without the internal sentinel.
		assertErrorBody(t, rec, "unknown_platform", `invalid platform "PS5": not a known platform slug`,
			map[string]any{"platform": `"PS5"`})
	})

	t.Run("platforms are persisted on create", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game With Platforms")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
			"platforms": []map[string]any{
				{"platform": "pc-windows", "storefront": "steam"},
				{"platform": "pc-windows", "storefront": "epic-games-store"},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		platforms, ok := resp["platforms"].([]any)
		if !ok {
			t.Fatalf("expected platforms array in response, got: %T", resp["platforms"])
		}
		if len(platforms) != 2 {
			t.Fatalf("expected 2 platform associations, got %d", len(platforms))
		}
	})

	t.Run("platform ownership/acquired/hours are persisted on create", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Platform Details")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
			"platforms": []map[string]any{
				{
					"platform":         "pc-windows",
					"storefront":       "steam",
					"ownership_status": "borrowed",
					"acquired_date":    "2026-05-01",
					"hours_played":     12.5,
				},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		platforms, ok := resp["platforms"].([]any)
		if !ok || len(platforms) != 1 {
			t.Fatalf("expected 1 platform association, got: %v", resp["platforms"])
		}
		p, ok := platforms[0].(map[string]any)
		if !ok {
			t.Fatalf("expected platform object, got %T", platforms[0])
		}
		if p["ownership_status"] != "borrowed" {
			t.Fatalf("expected ownership_status=borrowed, got %v", p["ownership_status"])
		}
		if p["hours_played"] != 12.5 {
			t.Fatalf("expected hours_played=12.5, got %v", p["hours_played"])
		}
		acquired, _ := p["acquired_date"].(string)
		if acquired == "" {
			t.Fatalf("expected acquired_date to be persisted, got %v", p["acquired_date"])
		}
		if got := acquired[:10]; got != "2026-05-01" {
			t.Fatalf("expected acquired_date 2026-05-01, got %q", got)
		}
	})

	t.Run("invalid acquired_date is rejected", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Bad Acquired")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
			"platforms": []map[string]any{
				{"platform": "pc-windows", "storefront": "steam", "acquired_date": "not-a-date"},
			},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid acquired_date, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid ownership_status is rejected", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Test Game Bad Ownership")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": gameID,
			"platforms": []map[string]any{
				{"platform": "pc-windows", "storefront": "steam", "ownership_status": "bogus"},
			},
		})
		assertInvalidOwnershipStatus(t, rec, "bogus")
	})
}

// assertInvalidOwnershipStatus checks the 400 every user-game handler returns
// for an ownership_status outside enum.OwnershipStatus, in its one shape.
func assertInvalidOwnershipStatus(t *testing.T, rec *httptest.ResponseRecorder, status string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for ownership_status %q, got %d: %s", status, rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if want := "invalid ownership_status: " + status; body["message"] != want {
		t.Fatalf("want message %q, got body %s", want, rec.Body.String())
	}
}

func TestGetUserGame(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "get", false)
	gameID := insertTestGame(t, testDB, "Test Game Get")
	insertTestUserGame(t, testDB, "ug-get-1", userID, int(gameID))

	t.Run("success", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-get-1", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["id"] != "ug-get-1" {
			t.Fatalf("expected id=ug-get-1, got %v", resp["id"])
		}
		if resp["game"] == nil {
			t.Fatal("expected game relation to be loaded")
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/nonexistent", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong owner", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "get-other", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-get-1", token2)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for wrong owner, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestUpdateUserGame(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "update", false)
	gameID := insertTestGame(t, testDB, "Test Game Update")
	insertTestUserGame(t, testDB, "ug-upd-1", userID, int(gameID))

	t.Run("success partial update", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{
			"play_status": "completed",
			"is_loved":    true,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["play_status"] != "completed" {
			t.Fatalf("expected play_status=completed, got %v", resp["play_status"])
		}
		if resp["is_loved"] != true {
			t.Fatalf("expected is_loved=true, got %v", resp["is_loved"])
		}
	})

	t.Run("play_status null is rejected and leaves the status", func(t *testing.T) {
		sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"play_status": "shelved"})
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"play_status": nil})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "play_status cannot be cleared") {
			t.Fatalf("expected clear message, got %s", rec.Body.String())
		}
		var ps string
		if err := testDB.QueryRowContext(context.Background(),
			"SELECT play_status FROM user_games WHERE id = 'ug-upd-1'").Scan(&ps); err != nil {
			t.Fatalf("read play_status: %v", err)
		}
		if ps != "shelved" {
			t.Fatalf("expected play_status=shelved, got %q", ps)
		}
	})

	t.Run("set field to null", func(t *testing.T) {
		sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_rating": 4})
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_rating": nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["personal_rating"] != nil {
			t.Fatalf("expected personal_rating=nil, got %v", resp["personal_rating"])
		}
	})

	t.Run("personal_notes string value", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_notes": "my notes"})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var notes *string
		_ = testDB.QueryRowContext(context.Background(),
			"SELECT personal_notes FROM user_games WHERE id = 'ug-upd-1'").Scan(&notes)
		if notes == nil || *notes != "my notes" {
			t.Fatalf("expected personal_notes='my notes', got %v", notes)
		}
	})

	t.Run("personal_notes null clears to NULL", func(t *testing.T) {
		// Ensure a non-null value exists first.
		sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_notes": "to be cleared"})
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_notes": nil})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var notes *string
		_ = testDB.QueryRowContext(context.Background(),
			"SELECT personal_notes FROM user_games WHERE id = 'ug-upd-1'").Scan(&notes)
		if notes != nil {
			t.Fatalf("expected personal_notes=NULL in DB, got %q", *notes)
		}
	})

	t.Run("personal_notes omitted leaves unchanged", func(t *testing.T) {
		// Set a known value.
		sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_notes": "keep me"})
		// Update something else without mentioning personal_notes.
		sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"is_loved": false})
		var notes *string
		_ = testDB.QueryRowContext(context.Background(),
			"SELECT personal_notes FROM user_games WHERE id = 'ug-upd-1'").Scan(&notes)
		if notes == nil || *notes != "keep me" {
			t.Fatalf("expected personal_notes unchanged='keep me', got %v", notes)
		}
	})

	t.Run("invalid play_status", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"play_status": "invalid"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("rating out of range", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"personal_rating": 6})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for rating > 5, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("reject game_id in update", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token, map[string]any{"game_id": 999})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/nonexistent", token, map[string]any{"is_loved": true})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong owner", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "update-other", false)
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-upd-1", token2, map[string]any{"is_loved": true})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestDeleteUserGame(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "delete", false)
	gameID := insertTestGame(t, testDB, "Test Game Delete")
	insertTestUserGame(t, testDB, "ug-del-1", userID, int(gameID))

	t.Run("success", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games/ug-del-1", token)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games/nonexistent", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong owner", func(t *testing.T) {
		gameID2 := insertTestGame(t, testDB, "Test Game Del Other")
		insertTestUserGame(t, testDB, "ug-del-other", userID, int(gameID2))
		_, token2 := loginNewUser(t, e, "delete-other", false)
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games/ug-del-other", token2)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleGetUserGame_StoreURL(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "store-url", false)
	gameID := insertTestGame(t, testDB, "Store URL Game")
	insertTestUserGame(t, testDB, "ug-surl-1", userID, int(gameID))

	// Insert an external_game with store_link so buildStoreURL can produce a URL.
	egID := "eg-surl-steam-440"
	storeLink := "440"
	egtest.Insert(t, testDB, egtest.Game{ID: egID, UserID: userID, Storefront: "steam", ExternalID: "440", Title: "Half-Life 2", StoreLink: &storeLink})

	// Insert a user_game_platform linked to that external_game.
	pcWindows := "pc-windows"
	steam := "steam"
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, external_game_id)
		 VALUES (?, 'ug-surl-1', ?, ?, ?)`,
		"ugp-surl-1", pcWindows, steam, egID,
	)
	if err != nil {
		t.Fatalf("insert user_game_platform with external_game_id: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-surl-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	platforms, ok := resp["platforms"].([]any)
	if !ok || len(platforms) != 1 {
		t.Fatalf("expected 1 platform, got: %v", resp["platforms"])
	}

	platform := platforms[0].(map[string]any)
	storeURL, exists := platform["store_url"]
	if !exists || storeURL == nil {
		t.Fatalf("expected store_url to be set, got nil (platforms[0]=%v)", platform)
	}

	const wantURL = "https://store.steampowered.com/app/440/"
	if storeURL != wantURL {
		t.Fatalf("expected store_url=%q, got %q", wantURL, storeURL)
	}
}

// An Epic platform row whose external game has no store link gets a Store
// search link on that game's own title, not the IGDB title (#2009).
func TestHandleGetUserGame_StoreSearchURL(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "store-search-url", false)
	gameID := insertTestGame(t, testDB, "Vampire Survivors (IGDB)")
	insertTestUserGame(t, testDB, "ug-ssurl-1", userID, int(gameID))

	egID := "eg-ssurl-epic"
	egtest.Insert(t, testDB, egtest.Game{ID: egID, UserID: userID, Storefront: "epic-games-store", ExternalID: "vs", Title: "Vampire Survivors"})
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, external_game_id)
		 VALUES ('ugp-ssurl-1', 'ug-ssurl-1', 'pc-windows', 'epic-games-store', ?)`, egID)
	if err != nil {
		t.Fatalf("insert user_game_platform: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-ssurl-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	platforms, ok := resp["platforms"].([]any)
	if !ok || len(platforms) != 1 {
		t.Fatalf("expected 1 platform, got: %v", resp["platforms"])
	}
	platform := platforms[0].(map[string]any)
	if got, ok := platform["store_url"]; ok {
		t.Errorf("store_url = %v, want none", got)
	}
	const want = "https://store.epicgames.com/en-US/browse?q=Vampire%20Survivors"
	if got := platform["store_search_url"]; got != want {
		t.Errorf("store_search_url = %v, want %q", got, want)
	}
}

// TestHandleGetUserGame_TagsFlattened pins the API contract that GET
// /api/user-games/:id serializes "tags" as a flat array of tag DTOs
// ({id,name,color}), not as raw user_game_tags join rows. The detail page and
// edit form read tag fields off each element directly, so a regression to the
// join-row shape (where the element id is the join-row id and name/color are
// absent) would silently break both. See #1064.
func TestHandleGetUserGame_TagsFlattened(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "tags-flat", false)
	gameID := insertTestGame(t, testDB, "Tagged Game")
	insertTestUserGame(t, testDB, "ug-tags-1", userID, int(gameID))

	color := "#FF8800"
	insertTag(t, testDB, "tag-flat-1", userID, "RPG", &color)
	// The join-row id is deliberately different from the tag id so a regression
	// to the join-row shape would surface as a wrong "id".
	insertUserGameTag(t, testDB, "ugt-flat-1", "ug-tags-1", "tag-flat-1")

	rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-tags-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	tags, ok := resp["tags"].([]any)
	if !ok || len(tags) != 1 {
		t.Fatalf("expected 1 tag, got: %v", resp["tags"])
	}
	tag := tags[0].(map[string]any)
	if tag["id"] != "tag-flat-1" {
		t.Fatalf("expected tag id %q (the tag, not the join row), got %q", "tag-flat-1", tag["id"])
	}
	if tag["name"] != "RPG" {
		t.Fatalf("expected tag name %q, got %v", "RPG", tag["name"])
	}
	if tag["color"] != color {
		t.Fatalf("expected tag color %q, got %v", color, tag["color"])
	}
	// The join-row internals must not leak.
	if _, leaked := tag["tag_id"]; leaked {
		t.Fatalf("join-row field tag_id leaked into the tags DTO: %v", tag)
	}
}

func TestDeleteUserGame_Cascades(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "del-cascade", false)
	gameID := insertTestGame(t, testDB, "Test Game Cascade Del")
	insertTestUserGame(t, testDB, "ug-cas-del-1", userID, int(gameID))

	pcWindows := "pc-windows"
	steam := "steam"
	insertTestUserGamePlatform(t, testDB, "ugp-cas-1", "ug-cas-del-1", &pcWindows, &steam)
	insertTag(t, testDB, "tag-cas-del-1", userID, "CascadeTag", nil)
	insertUserGameTag(t, testDB, "ugt-cas-del-1", "ug-cas-del-1", "tag-cas-del-1")

	rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games/ug-cas-del-1", token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	var count int
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_game_platforms WHERE id = 'ugp-cas-1'").Scan(&count)
	if count != 0 {
		t.Fatal("expected user_game_platforms to be cascade-deleted")
	}
	_ = testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM user_game_tags WHERE id = 'ugt-cas-del-1'").Scan(&count)
	if count != 0 {
		t.Fatal("expected user_game_tags to be cascade-deleted")
	}
}

func TestListUserGames(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "list", false)
	g1 := insertTestGame(t, testDB, "Alpha Game")
	g2 := insertTestGame(t, testDB, "Beta Game")
	g3 := insertTestGame(t, testDB, "Gamma Game")
	insertTestUserGame(t, testDB, "ug-list-1", userID, int(g1))
	insertTestUserGame(t, testDB, "ug-list-2", userID, int(g2))
	insertTestUserGame(t, testDB, "ug-list-3", userID, int(g3))

	t.Run("basic list", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		total := int(resp["total"].(float64))
		if total != 3 {
			t.Fatalf("expected total=3, got %d", total)
		}
		games := resp["user_games"].([]any)
		if len(games) != 3 {
			t.Fatalf("expected 3 user_games, got %d", len(games))
		}
		first := games[0].(map[string]any)
		if first["game"] == nil {
			t.Fatal("expected game relation to be loaded")
		}
	})

	t.Run("pagination", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?page=1&per_page=2", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		total := int(resp["total"].(float64))
		if total != 3 {
			t.Fatalf("expected total=3, got %d", total)
		}
		games := resp["user_games"].([]any)
		if len(games) != 2 {
			t.Fatalf("expected 2 items on page 1, got %d", len(games))
		}
		pages := int(resp["pages"].(float64))
		if pages != 2 {
			t.Fatalf("expected 2 pages, got %d", pages)
		}
	})

	t.Run("sort by title", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?sort_by=title&sort_order=asc", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		games := resp["user_games"].([]any)
		first := games[0].(map[string]any)
		game := first["game"].(map[string]any)
		if game["title"] != "Alpha Game" {
			t.Fatalf("expected Alpha Game first, got %v", game["title"])
		}
	})

	t.Run("search by title", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?q=Beta", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		total := int(resp["total"].(float64))
		if total != 1 {
			t.Fatalf("expected total=1 for 'Beta', got %d", total)
		}
	})

	t.Run("multi-value play_status filters OR-within-facet", func(t *testing.T) {
		if _, err := testDB.ExecContext(context.Background(),
			`UPDATE user_games SET play_status = 'not_started' WHERE id = 'ug-list-1';
			 UPDATE user_games SET play_status = 'shelved'     WHERE id = 'ug-list-2';
			 UPDATE user_games SET play_status = 'completed'   WHERE id = 'ug-list-3'`); err != nil {
			t.Fatalf("set statuses: %v", err)
		}

		// Two statuses → a game matches if it is in the selected set.
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?play_status=not_started&play_status=shelved", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if total := int(resp["total"].(float64)); total != 2 {
			t.Fatalf("expected total=2 for two statuses, got %d", total)
		}

		// A single value still works (back-compat with single-select URLs).
		rec = sessionRequest(t, e, http.MethodGet, "/api/user-games?play_status=completed", token)
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if total := int(resp["total"].(float64)); total != 1 {
			t.Fatalf("expected total=1 for single status, got %d", total)
		}

		// Unknown values are dropped, not 400; here it leaves no constraint.
		rec = sessionRequest(t, e, http.MethodGet, "/api/user-games?play_status=bogus", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for unknown status, got %d", rec.Code)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if total := int(resp["total"].(float64)); total != 3 {
			t.Fatalf("expected total=3 (unknown status dropped), got %d", total)
		}
	})

	t.Run("user scoped", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "list-other", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games", token2)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		total := int(resp["total"].(float64))
		if total != 0 {
			t.Fatalf("expected total=0 for other user, got %d", total)
		}
	})

	t.Run("invalid sort field", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?sort_by=hacked", token)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestUpdateProgress(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "progress", false)
	gameID := insertTestGame(t, testDB, "Test Game Progress")
	insertTestUserGame(t, testDB, "ug-prog-1", userID, int(gameID))

	t.Run("success play_status", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-prog-1/progress", token, map[string]any{
			"play_status": "in_progress",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty body", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-prog-1/progress", token, map[string]any{})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid play_status", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-prog-1/progress", token, map[string]any{
			"play_status": "nope",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/nonexistent/progress", token, map[string]any{
			"play_status": "completed",
		})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestBulkUpdate(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "bulk-upd", false)
	g1 := insertTestGame(t, testDB, "Bulk Upd 1")
	g2 := insertTestGame(t, testDB, "Bulk Upd 2")
	insertTestUserGame(t, testDB, "ug-bu-1", userID, int(g1))
	insertTestUserGame(t, testDB, "ug-bu-2", userID, int(g2))

	t.Run("success", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/bulk-update", token, map[string]any{
			"ids":     []string{"ug-bu-1", "ug-bu-2"},
			"updates": map[string]any{"play_status": "completed"},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		updated := int(resp["updated"].(float64))
		if updated != 2 {
			t.Fatalf("expected updated=2, got %d", updated)
		}
	})

	t.Run("empty ids", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/bulk-update", token, map[string]any{
			"ids":     []string{},
			"updates": map[string]any{"play_status": "completed"},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty updates", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/bulk-update", token, map[string]any{
			"ids":     []string{"ug-bu-1"},
			"updates": map[string]any{},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("skips non-owned ids", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "bulk-upd-other", false)
		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/bulk-update", token2, map[string]any{
			"ids":     []string{"ug-bu-1", "ug-bu-2"},
			"updates": map[string]any{"play_status": "in_progress"},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		updated := int(resp["updated"].(float64))
		if updated != 0 {
			t.Fatalf("expected updated=0, got %d", updated)
		}
	})
}

func TestBulkDelete(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "bulk-del", false)
	g1 := insertTestGame(t, testDB, "Bulk Del 1")
	g2 := insertTestGame(t, testDB, "Bulk Del 2")
	insertTestUserGame(t, testDB, "ug-bd-1", userID, int(g1))
	insertTestUserGame(t, testDB, "ug-bd-2", userID, int(g2))

	t.Run("success", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"ids": []string{"ug-bd-1", "ug-bd-2"},
		})
		req := httptest.NewRequest(http.MethodDelete, "/api/user-games/bulk-delete", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		deleted := int(resp["deleted"].(float64))
		if deleted != 2 {
			t.Fatalf("expected deleted=2, got %d", deleted)
		}
	})
}

func TestPlatformCRUD(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "plat-crud", false)
	gameID := insertTestGame(t, testDB, "Plat CRUD Game")
	insertTestUserGame(t, testDB, "ug-plat-1", userID, int(gameID))

	t.Run("list empty", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-plat-1/platforms", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var platforms []any
		_ = json.Unmarshal(rec.Body.Bytes(), &platforms)
		if len(platforms) != 0 {
			t.Fatalf("expected 0 platforms, got %d", len(platforms))
		}
	})

	var platformID string

	t.Run("create", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-plat-1/platforms", token, map[string]any{
			"platform":         "pc-windows",
			"storefront":       "steam",
			"ownership_status": "owned",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		platformID = resp["id"].(string)
		if platformID == "" {
			t.Fatal("expected non-empty id")
		}
	})

	t.Run("create duplicate", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-plat-1/platforms", token, map[string]any{
			"platform":   "pc-windows",
			"storefront": "steam",
		})
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if msg, _ := errResp["message"].(string); msg != "platform already exists" {
			t.Fatalf("want message %q, got %q", "platform already exists", msg)
		}
	})

	t.Run("create invalid ownership_status", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-plat-1/platforms", token, map[string]any{
			"platform":         "pc-windows",
			"storefront":       "gog",
			"ownership_status": "stolen",
		})
		assertInvalidOwnershipStatus(t, rec, "stolen")
	})

	t.Run("list after create", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-plat-1/platforms", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var platforms []any
		_ = json.Unmarshal(rec.Body.Bytes(), &platforms)
		if len(platforms) != 1 {
			t.Fatalf("expected 1 platform, got %d", len(platforms))
		}
	})

	t.Run("update", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-plat-1/platforms/%s", platformID), token, map[string]any{
			"ownership_status": "subscription",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("delete", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodDelete, fmt.Sprintf("/api/user-games/ug-plat-1/platforms/%s", platformID), token)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong owner", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "plat-crud-other", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-plat-1/platforms", token2)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

// ── TestCreatePlatformDefaultsIsAvailable ───────────────────────────────

// TestCreatePlatformDefaultsIsAvailable verifies that POST
// /api/user-games/:id/platforms defaults is_available to true when the field
// is omitted (consistent with create and move-to-library), and still honors an
// explicit value. Regression test for #880.
func TestCreatePlatformDefaultsIsAvailable(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "plat-avail", false)
	gameID := insertTestGame(t, testDB, "Avail Default Game")
	insertTestUserGame(t, testDB, "ug-avail-1", userID, int(gameID))

	isAvailable := func(rec *httptest.ResponseRecorder) any {
		t.Helper()
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v (body %s)", err, rec.Body.String())
		}
		return resp["is_available"]
	}

	t.Run("omitted defaults to true", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-avail-1/platforms", token, map[string]any{
			"platform":   "pc-windows",
			"storefront": "steam",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := isAvailable(rec); got != true {
			t.Fatalf("expected is_available true when omitted, got %v", got)
		}
	})

	t.Run("explicit false is honored", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-avail-1/platforms", token, map[string]any{
			"platform":     "pc-windows",
			"storefront":   "gog",
			"is_available": false,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := isAvailable(rec); got != false {
			t.Fatalf("expected is_available false when explicitly set, got %v", got)
		}
	})
}

// ── TestPlatformAcquiredDate ────────────────────────────────────────────

// TestPlatformAcquiredDate verifies the acquired date is persisted on create
// and update, can be cleared with an empty string, is left untouched when the
// field is omitted, and rejects a malformed value. Regression test for #849.
func TestPlatformAcquiredDate(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "plat-acq", false)
	gameID := insertTestGame(t, testDB, "Acquired Date Game")
	insertTestUserGame(t, testDB, "ug-acq-1", userID, int(gameID))

	acquiredDate := func(rec *httptest.ResponseRecorder) any {
		t.Helper()
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v (body %s)", err, rec.Body.String())
		}
		return resp["acquired_date"]
	}
	reloadAcquiredDate := func(platformID string) any {
		t.Helper()
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-acq-1/platforms", token)
		var platforms []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &platforms); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		for _, p := range platforms {
			if p["id"] == platformID {
				return p["acquired_date"]
			}
		}
		t.Fatalf("platform %s not found in list", platformID)
		return nil
	}

	var platformID string

	t.Run("create with acquired_date persists it", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-acq-1/platforms", token, map[string]any{
			"platform":      "pc-windows",
			"storefront":    "steam",
			"acquired_date": "2024-06-01",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		platformID = resp["id"].(string)

		got, _ := acquiredDate(rec).(string)
		if got == "" || got[:10] != "2024-06-01" {
			t.Fatalf("response acquired_date = %v, want 2024-06-01", resp["acquired_date"])
		}
		if reloaded, _ := reloadAcquiredDate(platformID).(string); reloaded == "" || reloaded[:10] != "2024-06-01" {
			t.Fatalf("reloaded acquired_date = %v, want 2024-06-01", reloaded)
		}
	})

	t.Run("update changes acquired_date", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-acq-1/platforms/%s", platformID), token, map[string]any{"acquired_date": "2025-01-15"})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if reloaded, _ := reloadAcquiredDate(platformID).(string); reloaded == "" || reloaded[:10] != "2025-01-15" {
			t.Fatalf("reloaded acquired_date = %v, want 2025-01-15", reloaded)
		}
	})

	t.Run("update with omitted field leaves acquired_date unchanged", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-acq-1/platforms/%s", platformID), token, map[string]any{"hours_played": 5})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if reloaded, _ := reloadAcquiredDate(platformID).(string); reloaded == "" || reloaded[:10] != "2025-01-15" {
			t.Fatalf("reloaded acquired_date = %v, want unchanged 2025-01-15", reloaded)
		}
	})

	t.Run("update with empty string clears acquired_date", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-acq-1/platforms/%s", platformID), token, map[string]any{"acquired_date": ""})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if reloaded := reloadAcquiredDate(platformID); reloaded != nil {
			t.Fatalf("reloaded acquired_date = %v, want nil after clear", reloaded)
		}
	})

	t.Run("create with malformed acquired_date is rejected", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-acq-1/platforms", token, map[string]any{
			"platform":      "pc-windows",
			"storefront":    "gog",
			"acquired_date": "not-a-date",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

// ── TestUpdatePlatform ──────────────────────────────────────────────────

func TestUpdatePlatform_InvalidOwnershipStatus(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "upd-plat-bad-own", false)
	gameID := insertTestGame(t, testDB, "Update Plat Game")
	insertTestUserGame(t, testDB, "ug-upd-plat", userID, int(gameID))

	// First create a platform entry.
	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-upd-plat/platforms", token, map[string]any{
		"platform":   "pc-windows",
		"storefront": "steam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var createResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &createResp)
	platformID := createResp["id"].(string)

	// Update with invalid ownership_status.
	rec = sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-upd-plat/platforms/%s", platformID), token, map[string]any{"ownership_status": "stolen"})
	assertInvalidOwnershipStatus(t, rec, "stolen")
}

// TestUpdatePlatform_EmptyOwnershipStatusLeavesItUnchanged guards #1493: an
// empty ownership_status on update is "not provided", never stored as an empty string.
func TestUpdatePlatform_EmptyOwnershipStatusLeavesItUnchanged(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "upd-plat-empty-own", false)
	gameID := insertTestGame(t, testDB, "Update Plat Empty Ownership")
	insertTestUserGame(t, testDB, "ug-upd-plat-empty", userID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-upd-plat-empty/platforms", token, map[string]any{
		"platform":         "pc-windows",
		"storefront":       "steam",
		"ownership_status": "borrowed",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	platformID := decodeID(t, rec)

	rec = sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-upd-plat-empty/platforms/%s", platformID), token, map[string]any{"ownership_status": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("update expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var stored *string
	if err := testDB.NewSelect().TableExpr("user_game_platforms").Column("ownership_status").
		Where("id = ?", platformID).Scan(context.Background(), &stored); err != nil {
		t.Fatalf("reload ownership_status: %v", err)
	}
	if stored == nil {
		t.Fatal("ownership_status = NULL, want borrowed (unchanged)")
	}
	if *stored != "borrowed" {
		t.Fatalf("ownership_status = %q, want borrowed (unchanged)", *stored)
	}
}

// TestUpdatePlatform_EmptyPlatformAndStorefront guards #1501: an empty
// platform leaves it unchanged and an empty storefront clears it to NULL,
// instead of writing an empty string and failing the foreign keys with a 500.
func TestUpdatePlatform_EmptyPlatformAndStorefront(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "upd-plat-empty-slugs", false)
	gameID := insertTestGame(t, testDB, "Update Plat Empty Slugs")
	insertTestUserGame(t, testDB, "ug-upd-plat-empty-slugs", userID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-upd-plat-empty-slugs/platforms", token, map[string]any{
		"platform":   "pc-windows",
		"storefront": "steam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	platformID := decodeID(t, rec)

	rec = sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-upd-plat-empty-slugs/platforms/%s", platformID), token, map[string]any{"platform": "", "storefront": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("update expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var row struct {
		Platform   string  `bun:"platform"`
		Storefront *string `bun:"storefront"`
	}
	if err := testDB.NewSelect().TableExpr("user_game_platforms").Column("platform", "storefront").
		Where("id = ?", platformID).Scan(context.Background(), &row); err != nil {
		t.Fatalf("reload platform row: %v", err)
	}
	if row.Platform != "pc-windows" {
		t.Errorf("platform = %q, want pc-windows (unchanged)", row.Platform)
	}
	if row.Storefront != nil {
		t.Errorf("storefront = %q, want NULL", *row.Storefront)
	}
}

// TestAddPlatform_EmptySlugs guards #1501 on the add endpoint: an empty
// storefront adds the platform with no storefront and an empty platform is a
// 422, where both used to fail the foreign keys with a 500.
func TestAddPlatform_EmptySlugs(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "add-plat-empty-slugs", false)
	gameID := insertTestGame(t, testDB, "Add Plat Empty Slugs")
	insertTestUserGame(t, testDB, "ug-add-plat-empty-slugs", userID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-add-plat-empty-slugs/platforms", token, map[string]any{
		"platform": "", "storefront": "steam",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty platform expected 422, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-add-plat-empty-slugs/platforms", token, map[string]any{
		"platform": "pc-windows", "storefront": "",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("empty storefront expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var withStorefront int
	if err := testDB.NewRaw(
		`SELECT count(*) FROM user_game_platforms WHERE user_game_id = ? AND storefront IS NOT NULL`, "ug-add-plat-empty-slugs",
	).Scan(context.Background(), &withStorefront); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if withStorefront != 0 {
		t.Fatalf("rows with a storefront = %d, want 0", withStorefront)
	}
}

// TestUpdatePlatform_ClearStorefrontConflict: clearing a storefront when the
// game already has a no-storefront row for the same platform hits the unique
// index (NULLS NOT DISTINCT) and must be a 409, not a 500.
func TestUpdatePlatform_ClearStorefrontConflict(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "upd-plat-clear-conflict", false)
	gameID := insertTestGame(t, testDB, "Update Plat Clear Conflict")
	insertTestUserGame(t, testDB, "ug-upd-plat-clear-conflict", userID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-upd-plat-clear-conflict/platforms", token, map[string]any{
		"platform": "pc-windows",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create no-storefront row expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-upd-plat-clear-conflict/platforms", token, map[string]any{
		"platform":   "pc-windows",
		"storefront": "steam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create steam row expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	steamID := decodeID(t, rec)

	rec = sessionRequest(t, e, http.MethodPut, fmt.Sprintf("/api/user-games/ug-upd-plat-clear-conflict/platforms/%s", steamID), token, map[string]any{"storefront": ""})
	if rec.Code != http.StatusConflict {
		t.Fatalf("clear storefront expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestCopyUnknownNames: creating or updating a Copy with a Platform or
// Storefront that does not exist answers usergame's coded 422 (#1823), not a
// plain 404.
func TestCopyUnknownNames(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "plat-unknown-names", false)
	gameID := insertTestGame(t, testDB, "Unknown Names Game")
	insertTestUserGame(t, testDB, "ug-unknown-names", userID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-unknown-names/platforms", token, map[string]any{
		"platform": "pc-windows", "storefront": "steam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	platformURL := "/api/user-games/ug-unknown-names/platforms/" + decodeID(t, rec)

	unknownPlatform := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		assertErrorBody(t, rec, "unknown_platform", `invalid platform "no-such-platform": not a known platform slug`,
			map[string]any{"platform": `"no-such-platform"`})
	}
	unknownStorefront := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		assertErrorBody(t, rec, "unknown_storefront", `invalid storefront "no-such-store": not a known storefront slug`,
			map[string]any{"storefront": `"no-such-store"`})
	}
	tests := []struct {
		name   string
		send   func() *httptest.ResponseRecorder
		assert func(*httptest.ResponseRecorder)
	}{
		{"create: unknown platform", func() *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-unknown-names/platforms", token, map[string]any{"platform": "no-such-platform"})
		}, unknownPlatform},
		{"create: unknown storefront", func() *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-unknown-names/platforms", token, map[string]any{"platform": "pc-linux", "storefront": "no-such-store"})
		}, unknownStorefront},
		{"update: unknown platform", func() *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPut, platformURL, token, map[string]any{"platform": "no-such-platform"})
		}, unknownPlatform},
		{"update: unknown storefront", func() *httptest.ResponseRecorder {
			return sessionRequest(t, e, http.MethodPut, platformURL, token, map[string]any{"storefront": "no-such-store"})
		}, unknownStorefront},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := tt.send()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
			}
			tt.assert(rec)
		})
	}
}

// TestUpdateCopy_OtherUsersGame: updating a Copy of another user's game answers
// 404 and leaves the Copy alone, now that the ownership check is usergame's
// alone (#1823).
func TestUpdateCopy_OtherUsersGame(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	ownerID, ownerToken := loginNewUser(t, e, "plat-owner", false)
	_, otherToken := loginNewUser(t, e, "plat-other", false)
	gameID := insertTestGame(t, testDB, "Someone Else's Game")
	insertTestUserGame(t, testDB, "ug-plat-owner", ownerID, int(gameID))

	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-plat-owner/platforms", ownerToken, map[string]any{
		"platform": "pc-windows", "storefront": "steam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	platformID := decodeID(t, rec)

	rec = sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-plat-owner/platforms/"+platformID, otherToken, map[string]any{"hours_played": 99})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var hours *float64
	if err := testDB.NewRaw(`SELECT hours_played FROM user_game_platforms WHERE id = ?`, platformID).
		Scan(context.Background(), &hours); err != nil {
		t.Fatalf("load row: %v", err)
	}
	if hours != nil {
		t.Errorf("hours_played = %v, want unchanged NULL", *hours)
	}
}

// ── Utility endpoint test helpers ───────────────────────────────────────

func insertTestGameWithGenre(t *testing.T, db *bun.DB, title, genre string) int32 {
	t.Helper()
	gameID := insertTestGame(t, db, title)
	_, err := db.ExecContext(context.Background(),
		`UPDATE games SET genre = ? WHERE id = ?`, genre, gameID)
	if err != nil {
		t.Fatalf("insertTestGameWithGenre: %v", err)
	}
	return gameID
}

func insertTestGameWithMetadata(t *testing.T, db *bun.DB, title, genre, gameModes, themes, playerPerspectives string) int32 {
	t.Helper()
	gameID := insertTestGame(t, db, title)
	_, err := db.ExecContext(context.Background(),
		`UPDATE games SET genre = ?, game_modes = ?, themes = ?, player_perspectives = ? WHERE id = ?`,
		genre, gameModes, themes, playerPerspectives, gameID)
	if err != nil {
		t.Fatalf("insertTestGameWithMetadata: %v", err)
	}
	return gameID
}

// ── TestListUserGameIDs ─────────────────────────────────────────────────

func TestListUserGameIDs(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "ids", false)

	g1 := insertTestGame(t, testDB, "IDs Game 1")
	g2 := insertTestGame(t, testDB, "IDs Game 2")
	g3 := insertTestGame(t, testDB, "IDs Game 3")
	insertTestUserGame(t, testDB, "ug-ids-1", userID, int(g1))
	insertTestUserGame(t, testDB, "ug-ids-2", userID, int(g2))
	insertTestUserGame(t, testDB, "ug-ids-3", userID, int(g3))

	// Set play_status on one for filter test
	_, err := testDB.ExecContext(context.Background(),
		`UPDATE user_games SET play_status = 'completed' WHERE id = 'ug-ids-1'`)
	if err != nil {
		t.Fatalf("update play_status: %v", err)
	}

	t.Run("basic", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ids", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		ids := resp["ids"].([]any)
		if len(ids) != 3 {
			t.Fatalf("expected 3 ids, got %d", len(ids))
		}
	})

	t.Run("with filter", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ids?play_status=completed", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		ids := resp["ids"].([]any)
		if len(ids) != 1 {
			t.Fatalf("expected 1 id, got %d", len(ids))
		}
	})

	t.Run("user scoped", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "ids-other", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ids", token2)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		ids := resp["ids"].([]any)
		if len(ids) != 0 {
			t.Fatalf("expected 0 ids, got %d", len(ids))
		}
	})

	t.Run("empty collection", func(t *testing.T) {
		_, token3 := loginNewUser(t, e, "ids-empty", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ids", token3)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		// Verify we get an array, not null
		body := rec.Body.String()
		if !bytes.Contains([]byte(body), []byte(`"ids":[]`)) {
			t.Fatalf("expected empty array, got %s", body)
		}
	})
}

// ── TestListGenres ──────────────────────────────────────────────────────

// ── TestFilterOptions ───────────────────────────────────────────────────

func TestFilterOptions(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "filteropts", false)

	t.Run("basic", func(t *testing.T) {
		g1 := insertTestGameWithMetadata(t, testDB, "Filter Game 1", "Action, RPG", "Single player", "Fantasy", "Third person")
		g2 := insertTestGameWithMetadata(t, testDB, "Filter Game 2", "RPG, Strategy", "Multiplayer", "Sci-fi", "First person")
		insertTestUserGame(t, testDB, "ug-fo-1", userID, int(g1))
		insertTestUserGame(t, testDB, "ug-fo-2", userID, int(g2))

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/filter-options", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)

		genres := resp["genres"].([]any)
		if len(genres) != 3 {
			t.Fatalf("expected 3 genres, got %d: %v", len(genres), genres)
		}
		gameModes := resp["game_modes"].([]any)
		if len(gameModes) != 2 {
			t.Fatalf("expected 2 game_modes, got %d", len(gameModes))
		}
		themes := resp["themes"].([]any)
		if len(themes) != 2 {
			t.Fatalf("expected 2 themes, got %d", len(themes))
		}
		perspectives := resp["player_perspectives"].([]any)
		if len(perspectives) != 2 {
			t.Fatalf("expected 2 player_perspectives, got %d", len(perspectives))
		}
	})

	t.Run("empty", func(t *testing.T) {
		_, token2 := loginNewUser(t, e, "filteropts-empty", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/filter-options", token2)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if len(resp["genres"].([]any)) != 0 {
			t.Fatal("expected empty genres")
		}
	})

	t.Run("deduplication", func(t *testing.T) {
		// RPG appears in both games from "basic" subtest but should appear once.
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/filter-options", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var resp struct {
			Genres []string `json:"genres"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		count := 0
		for _, g := range resp.Genres {
			if g == "RPG" {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("expected RPG to appear once, appeared %d times in %v", count, resp.Genres)
		}
	})
}

// ── TestCollectionStats ─────────────────────────────────────────────────

func TestCollectionStats(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	t.Run("empty collection", func(t *testing.T) {
		_, token := loginNewUser(t, e, "stats-empty", false)
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if int(resp["total_games"].(float64)) != 0 {
			t.Fatal("expected total_games=0")
		}
		if resp["completion_rate"].(float64) != 0 {
			t.Fatal("expected completion_rate=0")
		}
		if resp["average_rating"] != nil {
			t.Fatal("expected average_rating=null")
		}
		if resp["total_hours_played"].(float64) != 0 {
			t.Fatal("expected total_hours_played=0")
		}
	})

	t.Run("basic", func(t *testing.T) {
		userID, token := loginNewUser(t, e, "stats-basic", false)

		g1 := insertTestGameWithGenre(t, testDB, "Stats Game 1", "RPG")
		g2 := insertTestGameWithGenre(t, testDB, "Stats Game 2", "RPG, Action")
		g3 := insertTestGameWithGenre(t, testDB, "Stats Game 3", "Action")
		insertTestUserGame(t, testDB, "ug-stats-1", userID, int(g1))
		insertTestUserGame(t, testDB, "ug-stats-2", userID, int(g2))
		insertTestUserGame(t, testDB, "ug-stats-3", userID, int(g3))

		// Set statuses and ratings
		_, _ = testDB.ExecContext(context.Background(),
			`UPDATE user_games SET play_status = 'completed', personal_rating = 4 WHERE id = 'ug-stats-1'`)
		_, _ = testDB.ExecContext(context.Background(),
			`UPDATE user_games SET play_status = 'not_started', personal_rating = 3 WHERE id = 'ug-stats-2'`)
		_, _ = testDB.ExecContext(context.Background(),
			`UPDATE user_games SET play_status = 'in_progress' WHERE id = 'ug-stats-3'`)

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)

		if int(resp["total_games"].(float64)) != 3 {
			t.Fatalf("expected total_games=3, got %v", resp["total_games"])
		}

		completionStats := resp["completion_stats"].(map[string]any)
		if int(completionStats["completed"].(float64)) != 1 {
			t.Fatalf("expected completed=1, got %v", completionStats["completed"])
		}

		if int(resp["pile_of_shame"].(float64)) != 1 {
			t.Fatalf("expected pile_of_shame=1, got %v", resp["pile_of_shame"])
		}

		cr := resp["completion_rate"].(float64)
		if cr < 33.3 || cr > 33.34 {
			t.Fatalf("expected completion_rate≈33.33, got %v", cr)
		}

		avg := resp["average_rating"].(float64)
		if avg != 3.5 {
			t.Fatalf("expected average_rating=3.5, got %v", avg)
		}

		genreStats := resp["genre_stats"].(map[string]any)
		if int(genreStats["RPG"].(float64)) != 2 {
			t.Fatalf("expected RPG=2, got %v", genreStats["RPG"])
		}
		if int(genreStats["Action"].(float64)) != 2 {
			t.Fatalf("expected Action=2, got %v", genreStats["Action"])
		}
	})

	// Not Interested games count in the total but are left out of the Pile of
	// Shame and of the completion rate's numerator and denominator (#2020).
	t.Run("not interested", func(t *testing.T) {
		userID, token := loginNewUser(t, e, "stats-not-interested", false)
		for i, status := range []string{"completed", "completed", "not_started", "not_interested"} {
			id := fmt.Sprintf("ug-stats-ni-%d", i)
			g := insertTestGame(t, testDB, "Not Interested Stats "+id)
			insertTestUserGame(t, testDB, id, userID, int(g))
			if _, err := testDB.ExecContext(context.Background(),
				`UPDATE user_games SET play_status = ? WHERE id = ?`, status, id); err != nil {
				t.Fatal(err)
			}
		}

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			TotalGames      int            `json:"total_games"`
			PileOfShame     int            `json:"pile_of_shame"`
			CompletionRate  float64        `json:"completion_rate"`
			CompletionStats map[string]int `json:"completion_stats"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.TotalGames != 4 || resp.PileOfShame != 1 || resp.CompletionRate != 66.67 || resp.CompletionStats["not_interested"] != 1 {
			t.Fatalf("total=%d pile=%d rate=%v not_interested=%d, want 4, 1, 66.67, 1",
				resp.TotalGames, resp.PileOfShame, resp.CompletionRate, resp.CompletionStats["not_interested"])
		}
	})

	t.Run("hours from platforms", func(t *testing.T) {
		userID, token := loginNewUser(t, e, "stats-hours", false)

		g1 := insertTestGame(t, testDB, "Hours Game 1")
		g2 := insertTestGame(t, testDB, "Hours Game 2")
		insertTestUserGame(t, testDB, "ug-hours-1", userID, int(g1))
		insertTestUserGame(t, testDB, "ug-hours-2", userID, int(g2))

		// Game 1: platform hours = 50.5
		_, _ = testDB.ExecContext(context.Background(),
			`INSERT INTO platforms (name, display_name, platform_group) VALUES ('pc', 'PC', 'pc_mobile') ON CONFLICT DO NOTHING`)
		pc := "pc"
		steam := "steam"
		insertTestUserGamePlatform(t, testDB, "ugp-hours-1", "ug-hours-1", &pc, &steam)
		_, _ = testDB.ExecContext(context.Background(),
			`UPDATE user_game_platforms SET hours_played = 50.5 WHERE id = 'ugp-hours-1'`)

		// Game 2: platform hours = 10.0
		insertTestUserGamePlatform(t, testDB, "ugp-hours-2", "ug-hours-2", &pc, &steam)
		_, _ = testDB.ExecContext(context.Background(),
			`UPDATE user_game_platforms SET hours_played = 10.0 WHERE id = 'ugp-hours-2'`)

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)

		hours := resp["total_hours_played"].(float64)
		if hours != 60.5 {
			t.Fatalf("expected total_hours_played=60.5, got %v", hours)
		}
	})

	// A game is counted once per platform, however many storefronts it is
	// owned through there (ADR 0007, #1442).
	t.Run("platform counts games, not storefront rows", func(t *testing.T) {
		userID, token := loginNewUser(t, e, "stats-platforms", false)

		gA := insertTestGame(t, testDB, "Platform Game A")
		gB := insertTestGame(t, testDB, "Platform Game B")
		insertTestUserGame(t, testDB, "ug-plat-a", userID, int(gA))
		insertTestUserGame(t, testDB, "ug-plat-b", userID, int(gB))

		pcWindows, ps5 := "pc-windows", "playstation-5"
		steam, gog, psStore := "steam", "gog", "playstation-store"
		insertTestUserGamePlatform(t, testDB, "ugp-plat-a-steam", "ug-plat-a", &pcWindows, &steam)
		insertTestUserGamePlatform(t, testDB, "ugp-plat-a-gog", "ug-plat-a", &pcWindows, &gog)
		insertTestUserGamePlatform(t, testDB, "ugp-plat-a-ps5", "ug-plat-a", &ps5, &psStore)
		insertTestUserGamePlatform(t, testDB, "ugp-plat-b-steam", "ug-plat-b", &pcWindows, &steam)

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			TotalGames    int            `json:"total_games"`
			PlatformStats map[string]int `json:"platform_stats"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode stats: %v", err)
		}

		if resp.TotalGames != 2 {
			t.Fatalf("expected total_games=2, got %d", resp.TotalGames)
		}
		want := map[string]int{"PC (Windows)": 2, "PlayStation 5": 1}
		if !maps.Equal(resp.PlatformStats, want) {
			t.Fatalf("expected platform_stats=%v, got %v", want, resp.PlatformStats)
		}
	})

	// A platform with no ownership status is left out of ownership_stats,
	// as the ownership_status filter leaves it out (#1492).
	t.Run("ownership leaves out platforms with no ownership status", func(t *testing.T) {
		userID, token := loginNewUser(t, e, "stats-ownership", false)

		pcWindows, steam, gog := "pc-windows", "steam", "gog"
		platforms := []struct {
			id, userGame, storefront string
			ownership                *enum.OwnershipStatus
		}{
			{"ugp-own-a", "ug-own-a", steam, new(enum.OwnershipOwned)},
			{"ugp-own-b", "ug-own-b", steam, nil},
			{"ugp-own-c-steam", "ug-own-c", steam, new(enum.OwnershipOwned)},
			{"ugp-own-c-gog", "ug-own-c", gog, nil},
			{"ugp-own-d", "ug-own-d", steam, nil},
			{"ugp-own-e", "ug-own-e", steam, new(enum.OwnershipBorrowed)},
		}
		for i, ug := range []string{"ug-own-a", "ug-own-b", "ug-own-c", "ug-own-d", "ug-own-e"} {
			g := insertTestGame(t, testDB, fmt.Sprintf("Ownership Game %d", i))
			insertTestUserGame(t, testDB, ug, userID, int(g))
		}
		for _, p := range platforms {
			insertTestUserGamePlatform(t, testDB, p.id, p.userGame, &pcWindows, &p.storefront)
			if _, err := testDB.ExecContext(context.Background(),
				`UPDATE user_game_platforms SET ownership_status = ? WHERE id = ?`, p.ownership, p.id); err != nil {
				t.Fatalf("set ownership_status: %v", err)
			}
		}

		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/stats", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			OwnershipStats map[string]int `json:"ownership_stats"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode stats: %v", err)
		}

		want := map[string]int{}
		for _, s := range enum.AllOwnershipStatuses() {
			want[s] = 0
		}
		want[string(enum.OwnershipOwned)] = 2
		want[string(enum.OwnershipBorrowed)] = 1
		if !maps.Equal(resp.OwnershipStats, want) {
			t.Fatalf("expected ownership_stats=%v, got %v", want, resp.OwnershipStats)
		}
	})
}

func TestListUserGames_EverySortKeyBothDirections(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "all-sorts", false)
	for i, title := range []string{"Alpha", "Beta"} {
		n := i + 1
		gameID := insertTestGame(t, testDB, title)
		id := fmt.Sprintf("ug-sort-%d", n)
		insertTestUserGame(t, testDB, id, userID, int(gameID))
		day := fmt.Sprintf("2026-01-0%d", n)
		status := []string{"completed", "not_started"}[i]
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{"UPDATE games SET release_date = ?::timestamptz, howlongtobeat_main = ?, rating_average = ? WHERE id = ?", []any{day, n * 10, n * 20, gameID}},
			{"UPDATE user_games SET created_at = ?::timestamptz, updated_at = ?::timestamptz, play_status = ?, personal_rating = ?, is_loved = ? WHERE id = ?", []any{day, day, status, n, n == 2, id}},
			{"INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, hours_played) VALUES (?, ?, 'pc-windows', 'steam', ?)", []any{"p-" + id, id, n * 10}},
		} {
			if _, err := testDB.ExecContext(context.Background(), statement.query, statement.args...); err != nil {
				t.Fatalf("set fixture for %s: %v", id, err)
			}
		}
	}

	for _, key := range []string{"title", "created_at", "updated_at", "play_status", "personal_rating", "is_loved", "release_date", "hours_played", "howlongtobeat_main", "rating_average"} {
		for _, order := range []string{"asc", "desc"} {
			t.Run(key+"/"+order, func(t *testing.T) {
				want := "ug-sort-1,ug-sort-2"
				if order == "desc" {
					want = "ug-sort-2,ug-sort-1"
				}
				ids := listIDs(t, e, "/api/user-games?sort_by="+key+"&sort_order="+order, token, "user_games")
				if got := strings.Join(ids, ","); got != want {
					t.Errorf("sorted IDs = %s, want %s", got, want)
				}
			})
		}
	}
}

func TestListUserGamesSortByHours(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "sorthours", false)

	_, _ = testDB.ExecContext(context.Background(),
		`INSERT INTO platforms (name, display_name, platform_group) VALUES ('pc','PC','pc_mobile') ON CONFLICT DO NOTHING`)
	pc := "pc"

	gLow := insertTestGame(t, testDB, "Low Hours")
	gHigh := insertTestGame(t, testDB, "High Hours")
	gZero := insertTestGame(t, testDB, "Zero Hours")
	insertTestUserGame(t, testDB, "ug-sh-low", userID, int(gLow))
	insertTestUserGame(t, testDB, "ug-sh-high", userID, int(gHigh))
	insertTestUserGame(t, testDB, "ug-sh-zero", userID, int(gZero)) // no platforms → 0

	insertTestUserGamePlatform(t, testDB, "ugp-sh-low", "ug-sh-low", &pc, nil)
	insertTestUserGamePlatform(t, testDB, "ugp-sh-high", "ug-sh-high", &pc, nil)
	_, _ = testDB.ExecContext(context.Background(),
		`UPDATE user_game_platforms SET hours_played = 5 WHERE id = 'ugp-sh-low'`)
	_, _ = testDB.ExecContext(context.Background(),
		`UPDATE user_game_platforms SET hours_played = 100 WHERE id = 'ugp-sh-high'`)

	idsInOrder := func(t *testing.T, order string) []string {
		t.Helper()
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?sort_by=hours_played&sort_order="+order, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		games := resp["user_games"].([]any)
		ids := make([]string, len(games))
		for i, g := range games {
			ids[i] = g.(map[string]any)["id"].(string)
		}
		return ids
	}

	t.Run("desc orders highest hours first, zero last", func(t *testing.T) {
		ids := idsInOrder(t, "desc")
		want := []string{"ug-sh-high", "ug-sh-low", "ug-sh-zero"}
		for i := range want {
			if ids[i] != want[i] {
				t.Fatalf("desc order mismatch: got %v, want %v", ids, want)
			}
		}
	})

	t.Run("asc orders zero first, highest last", func(t *testing.T) {
		ids := idsInOrder(t, "asc")
		want := []string{"ug-sh-zero", "ug-sh-low", "ug-sh-high"}
		for i := range want {
			if ids[i] != want[i] {
				t.Fatalf("asc order mismatch: got %v, want %v", ids, want)
			}
		}
	})
}

// TestListUserGamesSortByGameNumerics is the regression guard for issue #639:
// sort_by=howlongtobeat_main and sort_by=rating_average must return 200 (not
// the prior 400) and order results correctly with NULLs sinking to the bottom
// in both directions.
func TestListUserGamesSortByGameNumerics(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "sortnumerics", false)

	gLow := insertTestGame(t, testDB, "Low Values")
	gHigh := insertTestGame(t, testDB, "High Values")
	gNull := insertTestGame(t, testDB, "Null Values")

	insertTestUserGame(t, testDB, "ug-low", userID, int(gLow))
	insertTestUserGame(t, testDB, "ug-high", userID, int(gHigh))
	insertTestUserGame(t, testDB, "ug-null", userID, int(gNull))

	// Set both columns with parallel low/high mapping on the same fixture so
	// rating_average and howlongtobeat_main produce the same expected ordering.
	// ug-null is left with both columns NULL (the default).
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET rating_average = 50, howlongtobeat_main = 10 WHERE id = ?`, gLow); err != nil {
		t.Fatalf("update gLow: %v", err)
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET rating_average = 90, howlongtobeat_main = 100 WHERE id = ?`, gHigh); err != nil {
		t.Fatalf("update gHigh: %v", err)
	}

	idsInOrder := func(t *testing.T, field, order string) []string {
		t.Helper()
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?sort_by="+field+"&sort_order="+order, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		games := resp["user_games"].([]any)
		ids := make([]string, len(games))
		for i, g := range games {
			ids[i] = g.(map[string]any)["id"].(string)
		}
		return ids
	}

	for _, field := range []string{"rating_average", "howlongtobeat_main"} {
		t.Run(field+" desc orders high, low, null", func(t *testing.T) {
			ids := idsInOrder(t, field, "desc")
			want := []string{"ug-high", "ug-low", "ug-null"}
			if len(ids) != len(want) {
				t.Fatalf("got %d ids, want %d: %v", len(ids), len(want), ids)
			}
			for i := range want {
				if ids[i] != want[i] {
					t.Fatalf("desc order mismatch: got %v, want %v", ids, want)
				}
			}
		})
		t.Run(field+" asc orders low, high, null", func(t *testing.T) {
			ids := idsInOrder(t, field, "asc")
			want := []string{"ug-low", "ug-high", "ug-null"}
			if len(ids) != len(want) {
				t.Fatalf("got %d ids, want %d: %v", len(ids), len(want), ids)
			}
			for i := range want {
				if ids[i] != want[i] {
					t.Fatalf("asc order mismatch: got %v, want %v", ids, want)
				}
			}
		})
	}
}

func TestUserGameCalculatedHours(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "calchours", false)

	// Two platforms on one game: 10 + 25.5 = 35.5
	_, _ = testDB.ExecContext(context.Background(),
		`INSERT INTO platforms (name, display_name, platform_group) VALUES ('pc','PC','pc_mobile'),('ps5','PS5','playstation') ON CONFLICT DO NOTHING`)
	g1 := insertTestGame(t, testDB, "Calc Hours Game")
	insertTestUserGame(t, testDB, "ug-calc-1", userID, int(g1))
	pc, ps5 := "pc", "ps5"
	insertTestUserGamePlatform(t, testDB, "ugp-calc-1", "ug-calc-1", &pc, nil)
	insertTestUserGamePlatform(t, testDB, "ugp-calc-2", "ug-calc-1", &ps5, nil)
	_, _ = testDB.ExecContext(context.Background(),
		`UPDATE user_game_platforms SET hours_played = 10 WHERE id = 'ugp-calc-1'`)
	_, _ = testDB.ExecContext(context.Background(),
		`UPDATE user_game_platforms SET hours_played = 25.5 WHERE id = 'ugp-calc-2'`)

	// A second game with no platform hours → 0
	g2 := insertTestGame(t, testDB, "No Hours Game")
	insertTestUserGame(t, testDB, "ug-calc-2", userID, int(g2))

	t.Run("single GET returns summed hours", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-calc-1", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["hours_played"].(float64) != 35.5 {
			t.Fatalf("expected hours_played=35.5, got %v", resp["hours_played"])
		}
	})

	t.Run("single GET returns 0 when no platform hours", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-calc-2", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["hours_played"].(float64) != 0 {
			t.Fatalf("expected hours_played=0, got %v", resp["hours_played"])
		}
	})

	t.Run("list returns summed hours", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		games := resp["user_games"].([]any)
		var calc1 map[string]any
		for _, g := range games {
			gm := g.(map[string]any)
			if gm["id"] == "ug-calc-1" {
				calc1 = gm
			}
		}
		if calc1 == nil {
			t.Fatal("ug-calc-1 not found in list response")
		}
		if calc1["hours_played"].(float64) != 35.5 {
			t.Fatalf("expected list hours_played=35.5, got %v", calc1["hours_played"])
		}
	})
}

func TestUserGamesNoStoredHoursColumn(t *testing.T) {
	truncateAllTables(t)
	var count int
	err := testDB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM information_schema.columns
		 WHERE table_schema = 'public' AND table_name = 'user_games' AND column_name = 'hours_played'`).Scan(&count)
	if err != nil {
		t.Fatalf("information_schema query: %v", err)
	}
	if count != 0 {
		t.Fatalf("user_games.hours_played must not be a stored column; found %d", count)
	}
}

func TestHandleClearLibrary(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "clear", false)

	// Seed 3 games + user games.
	g1 := insertTestGame(t, testDB, "Clear Game 1")
	g2 := insertTestGame(t, testDB, "Clear Game 2")
	g3 := insertTestGame(t, testDB, "Clear Game 3")
	insertTestUserGame(t, testDB, "ug-cl-1", userID, int(g1))
	insertTestUserGame(t, testDB, "ug-cl-2", userID, int(g2))
	insertTestUserGame(t, testDB, "ug-cl-3", userID, int(g3))

	// Seed a job + job item + active river job.
	insertJob(t, testDB, "job-cl-1", userID, "sync", "steam", "processing")
	insertJobItem(t, testDB, "ji-cl-1", "job-cl-1", userID, "key-1", "Game 1", "pending")
	riverID := insertRiverJob(t, testDB, "igdb_match", "available", "ji-cl-1")

	// Seed a sync config.
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_sync_configs (id, user_id, storefront) VALUES (?, ?, 'steam')`,
		"sc-cl-1", userID,
	)
	if err != nil {
		t.Fatalf("seed sync_config: %v", err)
	}

	t.Run("deletes library and returns count", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
		}

		var resp map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp["deleted"] != float64(3) {
			t.Errorf("deleted = %v, want 3", resp["deleted"])
		}
	})

	t.Run("clears user_games", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_games WHERE user_id = ?`, userID).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("user_games count = %d, want 0", count)
		}
	})

	t.Run("clears jobs", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ?`, userID).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("jobs count = %d, want 0", count)
		}
	})

	t.Run("preserves sync configs", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_sync_configs WHERE user_id = ?`, userID).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 1 {
			t.Errorf("sync_configs count = %d, want 1 (sync configs must survive library clear)", count)
		}
	})

	t.Run("cancels active river jobs", func(t *testing.T) {
		var state string
		if err := testDB.NewRaw(`SELECT state FROM river_job WHERE id = ?`, riverID).
			Scan(context.Background(), &state); err != nil {
			t.Fatalf("river state: %v", err)
		}
		if state != "cancelled" {
			t.Errorf("river state = %q, want cancelled", state)
		}
	})

	t.Run("idempotent on empty library", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
		}
		var resp map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp["deleted"] != float64(0) {
			t.Errorf("deleted = %v, want 0", resp["deleted"])
		}
	})

	t.Run("does not touch other users", func(t *testing.T) {
		otherID, _ := loginNewUser(t, e, "clear-other", false)
		otherGame := insertTestGame(t, testDB, "Other User Game")
		insertTestUserGame(t, testDB, "ug-cl-other", otherID, int(otherGame))

		// Clear the original user again (already empty).
		rec := sessionRequest(t, e, http.MethodDelete, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}

		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_games WHERE user_id = ?`, otherID).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count other: %v", err)
		}
		if count != 1 {
			t.Errorf("other user_games count = %d, want 1", count)
		}
	})
}

func TestManualPlatformHoursReflectedInSum(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "manualhours", false)

	_, _ = testDB.ExecContext(context.Background(),
		`INSERT INTO platforms (name, display_name, platform_group) VALUES ('pc','PC','pc_mobile') ON CONFLICT DO NOTHING`)
	g := insertTestGame(t, testDB, "Manual Hours Game")
	insertTestUserGame(t, testDB, "ug-mh-1", userID, int(g))
	pc := "pc"
	insertTestUserGamePlatform(t, testDB, "ugp-mh-1", "ug-mh-1", &pc, nil)

	// Manually set hours via the platform-update endpoint.
	rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-mh-1/platforms/ugp-mh-1", token, map[string]any{
		"hours_played": 42.5,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from platform update, got %d: %s", rec.Code, rec.Body.String())
	}

	// The calculated game-level value reflects the manual entry — proving it is derived,
	// not stored.
	rec = sessionRequest(t, e, http.MethodGet, "/api/user-games/ug-mh-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["hours_played"].(float64) != 42.5 {
		t.Fatalf("expected calculated hours_played=42.5, got %v", resp["hours_played"])
	}
}

// readPlayStatus returns the play_status for a user game directly from the DB.
func readPlayStatus(t *testing.T, userGameID string) string {
	t.Helper()
	var status string
	err := testDB.NewRaw(
		`SELECT play_status FROM user_games WHERE id = ?`, userGameID,
	).Scan(context.Background(), &status)
	if err != nil {
		t.Fatalf("readPlayStatus: %v", err)
	}
	return status
}

// TestAutoPromotePlayStatus covers the not_started → in_progress auto-promotion
// triggered from the manual edit paths (issue #713).
func TestAutoPromotePlayStatus(t *testing.T) {
	cfg := testCfg()

	t.Run("update platform hours promotes not_started", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEcho(t, testDB, cfg)
		userID, token := loginNewUser(t, e, "promote-upd", false)
		g := insertTestGame(t, testDB, "Promote Update Game")
		insertTestUserGame(t, testDB, "ug-pr-1", userID, int(g))
		pc := "pc-windows"
		insertTestUserGamePlatform(t, testDB, "ugp-pr-1", "ug-pr-1", &pc, nil)

		if got := readPlayStatus(t, "ug-pr-1"); got != "not_started" {
			t.Fatalf("precondition: expected not_started, got %q", got)
		}

		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-pr-1/platforms/ugp-pr-1", token, map[string]any{
			"hours_played": 3.0,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := readPlayStatus(t, "ug-pr-1"); got != "in_progress" {
			t.Fatalf("expected in_progress after adding hours, got %q", got)
		}
	})

	t.Run("create platform with hours promotes not_started", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEcho(t, testDB, cfg)
		userID, token := loginNewUser(t, e, "promote-create-plat", false)
		g := insertTestGame(t, testDB, "Promote Create Plat Game")
		insertTestUserGame(t, testDB, "ug-pr-2", userID, int(g))

		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games/ug-pr-2/platforms", token, map[string]any{
			"platform":     "pc-windows",
			"storefront":   "steam",
			"hours_played": 1.5,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := readPlayStatus(t, "ug-pr-2"); got != "in_progress" {
			t.Fatalf("expected in_progress, got %q", got)
		}
	})

	t.Run("create user game with played platform promotes", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEcho(t, testDB, cfg)
		_, token := loginNewUser(t, e, "promote-create-ug", false)
		g := insertTestGame(t, testDB, "Promote Create UG Game")

		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id": g,
			"platforms": []map[string]any{
				{"platform": "pc-windows", "storefront": "steam", "hours_played": 5.0},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		ugID := resp["id"].(string)
		if got := readPlayStatus(t, ugID); got != "in_progress" {
			t.Fatalf("expected in_progress, got %q", got)
		}
	})

	t.Run("does not clobber a chosen status", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEcho(t, testDB, cfg)
		userID, token := loginNewUser(t, e, "promote-guard", false)
		g := insertTestGame(t, testDB, "Promote Guard Game")
		insertTestUserGame(t, testDB, "ug-pr-3", userID, int(g))
		if _, err := testDB.ExecContext(context.Background(),
			`UPDATE user_games SET play_status = 'completed' WHERE id = 'ug-pr-3'`); err != nil {
			t.Fatalf("set completed: %v", err)
		}
		pc := "pc-windows"
		insertTestUserGamePlatform(t, testDB, "ugp-pr-3", "ug-pr-3", &pc, nil)

		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-pr-3/platforms/ugp-pr-3", token, map[string]any{
			"hours_played": 10.0,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := readPlayStatus(t, "ug-pr-3"); got != "completed" {
			t.Fatalf("expected completed to be preserved, got %q", got)
		}
	})

	t.Run("no promotion when hours stay zero", func(t *testing.T) {
		truncateAllTables(t)
		e := newTestEcho(t, testDB, cfg)
		userID, token := loginNewUser(t, e, "promote-zero", false)
		g := insertTestGame(t, testDB, "Promote Zero Game")
		insertTestUserGame(t, testDB, "ug-pr-4", userID, int(g))
		pc := "pc-windows"
		insertTestUserGamePlatform(t, testDB, "ugp-pr-4", "ug-pr-4", &pc, nil)

		rec := sessionRequest(t, e, http.MethodPut, "/api/user-games/ug-pr-4/platforms/ugp-pr-4", token, map[string]any{
			"ownership_status": "owned",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := readPlayStatus(t, "ug-pr-4"); got != "not_started" {
			t.Fatalf("expected not_started to be preserved, got %q", got)
		}
	})
}

func TestCreateUserGame_Wishlist(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	_, token := loginNewUser(t, e, "wl-create", false)

	t.Run("wishlist create with no platforms succeeds and sets the flag", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Hades Wishlist")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["is_wishlisted"] != true {
			t.Fatalf("want is_wishlisted=true, got %v", resp["is_wishlisted"])
		}
		plats, _ := resp["platforms"].([]any)
		if len(plats) != 0 {
			t.Fatalf("want 0 platforms, got %d", len(plats))
		}
	})

	t.Run("wishlist create with platforms is rejected with 422", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Celeste Wishlist")
		rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
			"platforms": []map[string]any{
				{"platform": "pc-windows"},
			},
		})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("want 422 for wishlist+platforms, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("unmarshal error body: %v", err)
		}
		if msg, _ := errResp["message"].(string); msg != "a wishlisted game cannot have platforms" {
			t.Fatalf("want specific error message, got %q", msg)
		}
	})
}

func TestListUserGames_WishlistExclusion(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	_, token := loginNewUser(t, e, "wl-list", false)

	// One library entry (with a platform).
	libGameID := insertTestGame(t, testDB, "Library Game")
	rec := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
		"game_id": libGameID,
		"platforms": []map[string]any{
			{"platform": "pc-windows"},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create library game: want 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// One wishlist entry (no platforms).
	wishGameID := insertTestGame(t, testDB, "Wishlist Game")
	rec = sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
		"game_id":       wishGameID,
		"is_wishlisted": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create wishlist game: want 201, got %d: %s", rec.Code, rec.Body.String())
	}

	t.Run("default list excludes wishlisted", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		total := int(resp["total"].(float64))
		if total != 1 {
			t.Fatalf("default list want total=1 (library only), got %d", total)
		}
		games := resp["user_games"].([]any)
		if len(games) != 1 {
			t.Fatalf("default list want 1 user_game, got %d", len(games))
		}
		first := games[0].(map[string]any)
		if first["is_wishlisted"] != false {
			t.Fatalf("default list entry should not be wishlisted, got %v", first["is_wishlisted"])
		}
	})

	t.Run("wishlist=true returns only wishlisted", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?wishlist=true", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		total := int(resp["total"].(float64))
		if total != 1 {
			t.Fatalf("wishlist list want total=1, got %d", total)
		}
		games := resp["user_games"].([]any)
		if len(games) != 1 {
			t.Fatalf("wishlist list want 1 user_game, got %d", len(games))
		}
		first := games[0].(map[string]any)
		if first["is_wishlisted"] != true {
			t.Fatalf("wishlist list entry should be wishlisted, got %v", first["is_wishlisted"])
		}
	})
}

// decodeID unmarshals a recorder body and returns the "id" string field.
func decodeID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decodeID unmarshal: %v (body=%s)", err, rec.Body.String())
	}
	id, ok := resp["id"].(string)
	if !ok || id == "" {
		t.Fatalf("decodeID: expected non-empty string id, got %v", resp["id"])
	}
	return id
}

// doMoveToLibrary posts to POST /api/user-games/:id/move-to-library.
func doMoveToLibrary(t *testing.T, handler http.Handler, token, userGameID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/user-games/"+userGameID+"/move-to-library", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session_id", Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestMoveToLibrary(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	_, token := loginNewUser(t, e, "mtl", false)

	t.Run("happy path: platform attached, flag cleared, notes preserved", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Hades MTL")
		created := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":        gameID,
			"is_wishlisted":  true,
			"personal_notes": "want this",
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create wishlist: want 201, got %d: %s", created.Code, created.Body.String())
		}
		ugID := decodeID(t, created)

		rec := doMoveToLibrary(t, e, token, ugID, `{"platforms":[{"platform":"pc-windows","ownership_status":"owned"}]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("move-to-library: want 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["is_wishlisted"] != false {
			t.Fatalf("want is_wishlisted=false after move, got %v", resp["is_wishlisted"])
		}
		if resp["personal_notes"] != "want this" {
			t.Fatalf("personal_notes should carry over, got %v", resp["personal_notes"])
		}
		plats, _ := resp["platforms"].([]any)
		if len(plats) != 1 {
			t.Fatalf("want 1 platform, got %d", len(plats))
		}
	})

	t.Run("moving a library entry again returns 422", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Hades MTL Already Library")
		created := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create wishlist: want 201, got %d: %s", created.Code, created.Body.String())
		}
		ugID := decodeID(t, created)

		// First move succeeds.
		rec := doMoveToLibrary(t, e, token, ugID, `{"platforms":[{"platform":"pc-windows","ownership_status":"owned"}]}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("first move: want 200, got %d: %s", rec.Code, rec.Body.String())
		}

		// Second move on a now-library entry is rejected.
		rec = doMoveToLibrary(t, e, token, ugID, `{"platforms":[{"platform":"ps5"}]}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("want 422 moving non-wishlisted, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid ownership_status is rejected", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Bad Ownership MTL")
		created := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create wishlist: want 201, got %d: %s", created.Code, created.Body.String())
		}
		ugID := decodeID(t, created)

		rec := doMoveToLibrary(t, e, token, ugID, `{"platforms":[{"platform":"pc-windows","ownership_status":"stolen"}]}`)
		assertInvalidOwnershipStatus(t, rec, "stolen")
	})

	t.Run("empty platforms returns 422", func(t *testing.T) {
		gameID := insertTestGame(t, testDB, "Celeste MTL")
		created := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create wishlist: want 201, got %d: %s", created.Code, created.Body.String())
		}
		ugID := decodeID(t, created)

		rec := doMoveToLibrary(t, e, token, ugID, `{"platforms":[]}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("want 422 for empty platforms, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("another user cannot move-to-library an entry they do not own", func(t *testing.T) {
		// Create a wishlist entry owned by user A (the existing "mtl" user).
		gameID := insertTestGame(t, testDB, "Hollow Knight MTL Cross")
		created := sessionRequest(t, e, http.MethodPost, "/api/user-games", token, map[string]any{
			"game_id":       gameID,
			"is_wishlisted": true,
		})
		if created.Code != http.StatusCreated {
			t.Fatalf("create wishlist: want 201, got %d: %s", created.Code, created.Body.String())
		}
		ugID := decodeID(t, created)

		// User B tries to move user A's entry.
		_, tokenB := loginNewUser(t, e, "mtl-other", false)
		rec := doMoveToLibrary(t, e, tokenB, ugID, `{"platforms":[{"platform":"pc-windows","ownership_status":"owned"}]}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("want 404 when moving another user's wishlist entry, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func floatPtr(f float64) *float64 { return &f }

func insertTestGameWithHLTB(t *testing.T, db *bun.DB, title string, hltbMain *float64) int32 {
	t.Helper()
	id := insertTestGame(t, db, title)
	_, err := db.ExecContext(context.Background(),
		`UPDATE games SET howlongtobeat_main = ? WHERE id = ?`, hltbMain, id)
	if err != nil {
		t.Fatalf("insertTestGameWithHLTB: %v", err)
	}
	return id
}

func TestListUserGamesTimeToBeatFilter(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)
	userID, token := loginNewUser(t, e, "ttb", false)

	// Three games with distinct howlongtobeat_main, plus one with NULL.
	shortID := insertTestGameWithHLTB(t, testDB, "Short Game", floatPtr(5))
	midID := insertTestGameWithHLTB(t, testDB, "Mid Game", floatPtr(20))
	longID := insertTestGameWithHLTB(t, testDB, "Long Game", floatPtr(80))
	nullID := insertTestGameWithHLTB(t, testDB, "Unknown Game", nil)

	insertTestUserGame(t, testDB, "ug-ttb-short", userID, int(shortID))
	insertTestUserGame(t, testDB, "ug-ttb-mid", userID, int(midID))
	insertTestUserGame(t, testDB, "ug-ttb-long", userID, int(longID))
	insertTestUserGame(t, testDB, "ug-ttb-null", userID, int(nullID))

	titlesFor := func(query string) map[string]bool {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?"+query, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			UserGames []struct {
				Game struct {
					Title string `json:"title"`
				} `json:"game"`
			} `json:"user_games"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got := map[string]bool{}
		for _, ug := range resp.UserGames {
			got[ug.Game.Title] = true
		}
		return got
	}

	t.Run("max only excludes longer and NULL", func(t *testing.T) {
		got := titlesFor("time_to_beat_max=25")
		if !got["Short Game"] || !got["Mid Game"] {
			t.Fatalf("expected Short+Mid, got %v", got)
		}
		if got["Long Game"] || got["Unknown Game"] {
			t.Fatalf("did not expect Long/Unknown, got %v", got)
		}
	})

	t.Run("min only excludes shorter and NULL", func(t *testing.T) {
		got := titlesFor("time_to_beat_min=10")
		if !got["Mid Game"] || !got["Long Game"] {
			t.Fatalf("expected Mid+Long, got %v", got)
		}
		if got["Short Game"] || got["Unknown Game"] {
			t.Fatalf("did not expect Short/Unknown, got %v", got)
		}
	})

	t.Run("range", func(t *testing.T) {
		got := titlesFor("time_to_beat_min=10&time_to_beat_max=25")
		if !got["Mid Game"] || len(got) != 1 {
			t.Fatalf("expected only Mid Game, got %v", got)
		}
	})

	// Regression for #969: the /ids endpoint ("select all matching filter")
	// must honour the same time-to-beat constraint as the list endpoint, or a
	// bulk selection would grab more games than the filtered list shows.
	t.Run("ids endpoint matches list under filter", func(t *testing.T) {
		query := "time_to_beat_min=10&time_to_beat_max=25"

		// Expected set of ids from the list endpoint.
		listRec := sessionRequest(t, e, http.MethodGet, "/api/user-games?"+query, token)
		if listRec.Code != http.StatusOK {
			t.Fatalf("list: expected 200, got %d: %s", listRec.Code, listRec.Body.String())
		}
		var listResp struct {
			UserGames []struct {
				ID string `json:"id"`
			} `json:"user_games"`
		}
		if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		wantIDs := map[string]bool{}
		for _, ug := range listResp.UserGames {
			wantIDs[ug.ID] = true
		}

		idsRec := sessionRequest(t, e, http.MethodGet, "/api/user-games/ids?"+query, token)
		if idsRec.Code != http.StatusOK {
			t.Fatalf("ids: expected 200, got %d: %s", idsRec.Code, idsRec.Body.String())
		}
		var idsResp struct {
			IDs []string `json:"ids"`
		}
		if err := json.Unmarshal(idsRec.Body.Bytes(), &idsResp); err != nil {
			t.Fatalf("unmarshal ids: %v", err)
		}
		gotIDs := map[string]bool{}
		for _, id := range idsResp.IDs {
			gotIDs[id] = true
		}

		if len(gotIDs) != 1 {
			t.Fatalf("expected exactly 1 id under filter, got %d: %v", len(gotIDs), idsResp.IDs)
		}
		if len(gotIDs) != len(wantIDs) {
			t.Fatalf("ids set size %d does not match list set size %d", len(gotIDs), len(wantIDs))
		}
		for id := range wantIDs {
			if !gotIDs[id] {
				t.Fatalf("ids set %v is missing %s present in list set %v", gotIDs, id, wantIDs)
			}
		}
	})
}

// ─── Tie order (#1311) ───────────────────────────────────────────────────────

// tiedTitles titles user games 1..4. Sorted by title ascending they fall into
// two tie groups ("A": 2 and 4, "B": 1 and 3), so the title order disagrees
// with id order across a page boundary and the id tiebreak decides within
// each group.
var tiedTitles = []string{"B", "A", "B", "A"}

// insertTiedUserGames inserts four user games for userID, ids prefix-1..4, in
// tiedInsertOrder, all with one identical created_at. Game n is titled
// tiedTitles[n-1]. It returns the ids in descending order, the order the list
// must use when no sort is chosen.
func insertTiedUserGames(t *testing.T, userID, prefix string) []string {
	t.Helper()
	for _, n := range tiedInsertOrder {
		g := insertTestGame(t, testDB, tiedTitles[n-1])
		insertTestUserGame(t, testDB, fmt.Sprintf("%s-%d", prefix, n), userID, int(g))
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE user_games SET created_at = '2026-01-01T00:00:00Z' WHERE user_id = ?`, userID,
	); err != nil {
		t.Fatalf("tie created_at: %v", err)
	}
	return []string{prefix + "-4", prefix + "-3", prefix + "-2", prefix + "-1"}
}

func TestListUserGames_TiedCreatedAt_PagesByIDDesc(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "tie-pages", false)
	want := insertTiedUserGames(t, userID, "ug-tie")

	got := pagedIDs(t, e, "/api/user-games", token, "user_games", len(want))
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("one-per-page ids = %v, want %v (each once, id descending)", got, want)
	}
}

func TestListUserGames_TiedCreatedAtAndSort_PagesByIDDesc(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "tie-sort", false)
	insertTiedUserGames(t, userID, "ug-tsort")
	// Title ascending, then id descending within each title.
	want := []string{"ug-tsort-4", "ug-tsort-2", "ug-tsort-3", "ug-tsort-1"}

	got := pagedIDs(t, e, "/api/user-games?sort_by=title&sort_order=asc", token, "user_games", len(want))
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("one-per-page ids sorted by title = %v, want %v (each once, title then id descending)", got, want)
	}
}

// Every tied row on one page: catches the full-record query reordering rows
// the id query already put in order, which one-per-page reads cannot see.
func TestListUserGames_TiedCreatedAt_OnePageInIDOrder(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "tie-onepage", false)
	byID := insertTiedUserGames(t, userID, "ug-tone")
	byTitle := []string{"ug-tone-4", "ug-tone-2", "ug-tone-3", "ug-tone-1"}

	for q, want := range map[string][]string{"": byID, "?sort_by=title&sort_order=asc": byTitle} {
		got := listIDs(t, e, "/api/user-games"+q, token, "user_games")
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("one page%s: ids = %v, want %v", q, got, want)
		}
	}
}

func TestListUserGames_AcceptsAndClampsPageSize(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "page-size", false)
	ctx := context.Background()
	if _, err := testDB.ExecContext(ctx,
		"INSERT INTO games (id, title) SELECT n, 'Game ' || n FROM generate_series(10001, 10501) n"); err != nil {
		t.Fatalf("insert games: %v", err)
	}
	if _, err := testDB.ExecContext(ctx,
		"INSERT INTO user_games (id, game_id, user_id) SELECT 'ug-' || id, id, ? FROM games WHERE id BETWEEN 10001 AND 10501", userID); err != nil {
		t.Fatalf("insert library: %v", err)
	}

	for _, tc := range []struct {
		query string
		size  int
	}{{"", 25}, {"0", 25}, {"oops", 25}, {"200", 200}, {"500", 500}, {"501", 500}, {"10000", 500}, {"18446744073709551616", 500}} {
		t.Run(tc.query, func(t *testing.T) {
			rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?per_page="+tc.query, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			var resp struct {
				UserGames []json.RawMessage `json:"user_games"`
				PerPage   int               `json:"per_page"`
				Total     int               `json:"total"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if len(resp.UserGames) != tc.size || resp.PerPage != tc.size || resp.Total != 501 {
				t.Errorf("rows = %d, per_page = %d, total = %d; want %d, %d, 501", len(resp.UserGames), resp.PerPage, resp.Total, tc.size, tc.size)
			}
		})
	}
}

// #1762: notes are stored as HTML, so `&`, `<` and `>` in their text are stored
// escaped (quotes are not, as the editor writes them). A search finds them by
// the text the user sees, and still finds a note stored as plain text before
// notes were cleaned.
func TestListUserGames_SearchFindsNoteTextStoredAsHTML(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "notesearch", false)
	notes := map[string]string{
		"ug-ns-html": `<p>Tom &amp; Jerry &lt;3 it's</p>`,
		"ug-ns-raw":  `Tom & Jerry <3 it's`,
		"ug-ns-none": `<p>nothing here</p>`,
	}
	for id, note := range notes {
		insertTestUserGame(t, testDB, id, userID, int(insertTestGame(t, testDB, "Game "+id)))
		if _, err := testDB.ExecContext(context.Background(),
			`UPDATE user_games SET personal_notes = ? WHERE id = ?`, note, id); err != nil {
			t.Fatalf("set notes: %v", err)
		}
	}
	for _, q := range []string{"Tom & Jerry", "Jerry <3", "it's", "Tom & Jerry <3 it's"} {
		rec := sessionRequest(t, e, http.MethodGet, "/api/user-games?q="+url.QueryEscape(q), token)
		if rec.Code != http.StatusOK {
			t.Fatalf("q=%q: expected 200, got %d: %s", q, rec.Code, rec.Body.String())
		}
		var resp struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 2 {
			t.Errorf("q=%q: total = %d, want 2 (the HTML note and the old raw one)", q, resp.Total)
		}
	}
}
