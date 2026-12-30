package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAdminStatistics_CountsEveryUsersLibraryWithoutWishlists(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	adminID, adminTok := loginNewUser(t, e, "stats-admin", true)
	insertAuthTestUser(t, testDB, "stats-other", "stats-other", "pw123456", true, false)

	totalGames := func() int {
		t.Helper()
		rec := sessionRequest(t, e, http.MethodGet, "/api/admin/statistics", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
		}
		var resp struct {
			TotalGames *int `json:"total_games"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.TotalGames == nil {
			t.Fatalf("total_games missing; body=%s", rec.Body)
		}
		return *resp.TotalGames
	}

	if got := totalGames(); got != 0 {
		t.Errorf("total_games with no games = %d, want 0", got)
	}

	insertTestGameWithID(t, testDB, 1, "Shared")
	insertTestGameWithID(t, testDB, 2, "Wished")
	insertTestGameWithID(t, testDB, 3, "Solo")
	for _, ug := range []struct {
		id, userID string
		gameID     int
		wishlisted bool
	}{
		{"ug-1", adminID, 1, false},
		{"ug-2", adminID, 2, true},
		{"ug-3", "stats-other", 1, false},
		{"ug-4", "stats-other", 3, false},
	} {
		if _, err := testDB.ExecContext(context.Background(),
			`INSERT INTO user_games (id, user_id, game_id, is_wishlisted) VALUES (?, ?, ?, ?)`,
			ug.id, ug.userID, ug.gameID, ug.wishlisted,
		); err != nil {
			t.Fatalf("insert user game %s: %v", ug.id, err)
		}
	}

	// The shared game counts once per user; the wishlisted one not at all.
	if got := totalGames(); got != 3 {
		t.Errorf("total_games = %d, want 3", got)
	}
}

func TestAdminStatistics_NonAdminForbidden(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, tok := loginNewUser(t, e, "stats-user", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/admin/statistics", tok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", rec.Code, rec.Body)
	}
}
