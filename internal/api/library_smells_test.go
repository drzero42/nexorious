package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSmellsSummary(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "summary", false)

	// One orphan game (no platform, not wishlisted).
	gid := insertTestGame(t, testDB, "Orphan")
	insertTestUserGame(t, testDB, "ug-orphan", userID, int(gid))

	rec := sessionRequest(t, e, http.MethodGet, "/api/library/smells", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var summary []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(summary) != 12 {
		t.Fatalf("expected 12 checks, got %d", len(summary))
	}
	for _, s := range summary {
		if s["id"] == "orphan-game" {
			if int(s["count"].(float64)) != 1 {
				t.Fatalf("expected orphan count 1, got %v", s["count"])
			}
			return
		}
	}
	t.Fatal("orphan-game check missing from summary")
}

func TestSmellsListAndUnknownCheck(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "list", false)
	gid := insertTestGame(t, testDB, "Orphan")
	insertTestUserGame(t, testDB, "ug-orphan", userID, int(gid))

	rec := sessionRequest(t, e, http.MethodGet, "/api/library/smells/orphan-game", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 {
		t.Fatalf("expected 1 item, got total=%d len=%d", resp.Total, len(resp.Items))
	}
	if resp.Items == nil {
		t.Fatal("items must be [] not null")
	}

	// Unknown check → 404.
	rec404 := sessionRequest(t, e, http.MethodGet, "/api/library/smells/not-a-check", token)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown check, got %d", rec404.Code)
	}
}

func TestSmellsApplyNotAutoFixable(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "apply422", false)
	rec := sessionRequest(t, e, http.MethodPost, "/api/library/smells/orphan-game/apply", token, map[string]any{"user_game_ids": []string{"x"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for non-auto-fixable check, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSmellsIgnoreOverCap(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "overcap", false)
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = "ug-fake"
	}
	rec := sessionRequest(t, e, http.MethodPost, "/api/library/smells/wishlisted-yet-owned/ignore", token, map[string]any{"user_game_ids": ids})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for over-cap list, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSmellsIgnoreRestoreAndListDismissed(t *testing.T) {
	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ignore", false)
	gid := insertTestGame(t, testDB, "Orphan")
	insertTestUserGame(t, testDB, "ug-orphan", userID, int(gid))

	// Ignore it → listing drops to 0, dismissed listing shows 1.
	recIg := sessionRequest(t, e, http.MethodPost, "/api/library/smells/orphan-game/ignore", token, map[string]any{"user_game_ids": []string{"ug-orphan"}})
	if recIg.Code != http.StatusOK {
		t.Fatalf("ignore: expected 200, got %d: %s", recIg.Code, recIg.Body.String())
	}

	recList := sessionRequest(t, e, http.MethodGet, "/api/library/smells/orphan-game", token)
	var listResp struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(recList.Body.Bytes(), &listResp)
	if listResp.Total != 0 {
		t.Fatalf("expected 0 flagged after ignore, got %d", listResp.Total)
	}

	recDismissed := sessionRequest(t, e, http.MethodGet, "/api/library/smells/orphan-game/ignored", token)
	var dis struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(recDismissed.Body.Bytes(), &dis)
	if dis.Total != 1 {
		t.Fatalf("expected 1 dismissed, got %d", dis.Total)
	}

	// Restore → flagged again.
	recRestore := sessionRequest(t, e, http.MethodDelete, "/api/library/smells/orphan-game/ignore", token, map[string]any{"user_game_ids": []string{"ug-orphan"}})
	if recRestore.Code != http.StatusOK {
		t.Fatalf("restore: expected 200, got %d: %s", recRestore.Code, recRestore.Body.String())
	}
	recList2 := sessionRequest(t, e, http.MethodGet, "/api/library/smells/orphan-game", token)
	var l2 struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(recList2.Body.Bytes(), &l2)
	if l2.Total != 1 {
		t.Fatalf("expected 1 flagged after restore, got %d", l2.Total)
	}
}
