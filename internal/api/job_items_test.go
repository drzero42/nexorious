package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// ─── TestGetJobItem ────────────────────────────────────────────────────────────

func TestGetJobItem(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "ji-get", false)

	insertJob(t, testDB, "job-ji-get", userID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-get-1", "job-ji-get", userID, "key1", "My Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodGet, "/api/job-items/ji-get-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if resp["id"] != "ji-get-1" {
		t.Fatalf("expected id=ji-get-1, got %v", resp["id"])
	}
	if resp["source_title"] != "My Game" {
		t.Fatalf("expected source_title=My Game, got %v", resp["source_title"])
	}
	if resp["status"] != "pending_review" {
		t.Fatalf("expected status=pending_review, got %v", resp["status"])
	}
}

// ─── TestGetJobItem_WrongOwner ────────────────────────────────────────────────

func TestGetJobItem_WrongOwner(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	ownerID := "u-ji-owner"
	insertAuthTestUser(t, testDB, ownerID, "jiowner", "pass123", true, false)

	insertJob(t, testDB, "job-ji-wrong", ownerID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-wrong-1", "job-ji-wrong", ownerID, "key2", "Other Game", "pending_review")

	_, token2 := loginNewUser(t, e, "ji-other", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/job-items/ji-wrong-1", token2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── TestRetryItem ────────────────────────────────────────────────────────────

func TestRetryItem(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "ji-retry", false)

	// An import is on the lifecycle module: only an active or completed Job's
	// items are retried.
	insertJob(t, testDB, "job-ji-retry", userID, "import", "steam", "completed")
	insertJobItem(t, testDB, "ji-retry-1", "job-ji-retry", userID, "key6", "Retry Game", "failed")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/ji-retry-1/retry", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify DB state.
	var status string
	err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM job_items WHERE id = 'ji-retry-1'",
	).Scan(&status)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "pending" {
		t.Fatalf("expected status=pending, got %s", status)
	}
}

// ─── TestRetryItem_NotFailed ──────────────────────────────────────────────────

func TestRetryItem_NotFailed(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "ji-retry-409", false)

	insertJob(t, testDB, "job-ji-retry-409", userID, "import", "steam", "completed")
	insertJobItem(t, testDB, "ji-retry-409-1", "job-ji-retry-409", userID, "key7", "Complete Game", "completed")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/ji-retry-409-1/retry", token, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── Resolve / Skip (import-scoped) ───────────────────────────────────────────

func TestResolveItem_ImportScopedRejectsSyncJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-resolve-sync", false)

	insertJob(t, testDB, "job-rs", userID, "sync", "steam", "processing")
	insertJobItem(t, testDB, "rs-1", "job-rs", userID, "k", "Sync Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/rs-1/resolve", token, map[string]any{"igdb_id": 1})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 (sync rejected), got %d: %s", rec.Code, rec.Body.String())
	}
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM job_items WHERE id = 'rs-1'").Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "pending_review" {
		t.Fatalf("sync item should be unchanged, got status=%s", status)
	}
}

func TestResolveItem_SetsResolvedAndMovesOutOfReview(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-resolve-dk", false)

	insertJob(t, testDB, "job-rd", userID, "import", "csv", "processing")
	insertJobItem(t, testDB, "rd-1", "job-rd", userID, "k", "CSV Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/rd-1/resolve", token, map[string]any{"igdb_id": 42})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resolved int
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT resolved_igdb_id, status FROM job_items WHERE id = 'rd-1'").Scan(&resolved, &status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if resolved != 42 {
		t.Fatalf("expected resolved_igdb_id=42, got %d", resolved)
	}
	if status == "pending_review" {
		t.Fatalf("expected item moved out of pending_review, got %s", status)
	}
}

func TestSkipItem_ImportScoped(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-skip-dk", false)

	insertJob(t, testDB, "job-sd", userID, "import", "csv", "processing")
	insertJobItem(t, testDB, "sd-1", "job-sd", userID, "k", "Skip Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/sd-1/skip", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM job_items WHERE id = 'sd-1'").Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "skipped" {
		t.Fatalf("expected status=skipped, got %s", status)
	}
}

// CSV import is a generic-pipeline source that is deliberately NOT in the
// importer Import source registry; its pending_review items must still resolve and
// skip through the import-scoped endpoints (regression for the resolve 400).
func TestResolveItem_AcceptsCSVImport(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-resolve-csv", false)

	insertJob(t, testDB, "job-rc", userID, "import", "csv", "processing")
	insertJobItem(t, testDB, "rc-1", "job-rc", userID, "k", "CSV Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/rc-1/resolve", token, map[string]any{"igdb_id": 7})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resolved int
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT resolved_igdb_id, status FROM job_items WHERE id = 'rc-1'").Scan(&resolved, &status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if resolved != 7 {
		t.Fatalf("expected resolved_igdb_id=7, got %d", resolved)
	}
	if status == "pending_review" {
		t.Fatalf("expected item moved out of pending_review, got %s", status)
	}
}

func TestSkipItem_AcceptsCSVImport(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-skip-csv", false)

	insertJob(t, testDB, "job-sc", userID, "import", "csv", "processing")
	insertJobItem(t, testDB, "sc-1", "job-sc", userID, "k", "Skip CSV Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/sc-1/skip", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM job_items WHERE id = 'sc-1'").Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "skipped" {
		t.Fatalf("expected status=skipped, got %s", status)
	}
}

func TestSkipItem_RejectsSyncJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-skip-sync", false)

	insertJob(t, testDB, "job-ss", userID, "sync", "playstation-store", "processing")
	insertJobItem(t, testDB, "ss-1", "job-ss", userID, "k", "Sync Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodPost, "/api/job-items/ss-1/skip", token, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 (sync rejected), got %d: %s", rec.Code, rec.Body.String())
	}
	var status string
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM job_items WHERE id = 'ss-1'").Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "pending_review" {
		t.Fatalf("sync item should be unchanged, got status=%s", status)
	}
}
