package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

func insertJob(t *testing.T, db *bun.DB, id, userID, jobType, source, status string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, created_at)
		 VALUES (?, ?, ?, ?, ?, 'high', now())`,
		id, userID, jobType, source, status,
	)
	if err != nil {
		t.Fatalf("insertJob: %v", err)
	}
}

func insertJobItem(t *testing.T, db *bun.DB, id, jobID, userID, itemKey, sourceTitle, status string) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, now())`,
		id, jobID, userID, itemKey, sourceTitle, status,
	)
	if err != nil {
		t.Fatalf("insertJobItem: %v", err)
	}
}

// insertRiverJob inserts a minimal river_job row with the given state, whose
// args reference the provided job_item ID. Returns the generated bigserial id.
func insertRiverJob(t *testing.T, db *bun.DB, kind, state, jobItemID string) int64 {
	t.Helper()
	var id int64
	err := db.NewRaw(
		`INSERT INTO river_job (kind, max_attempts, state, args)
		 VALUES (?, 25, ?::river_job_state, jsonb_build_object('job_item_id', ?::text))
		 RETURNING id`,
		kind, state, jobItemID,
	).Scan(context.Background(), &id)
	if err != nil {
		t.Fatalf("insertRiverJob: %v", err)
	}
	return id
}

// riverJobState reads the current state of a river_job row by id.
func riverJobState(t *testing.T, db *bun.DB, id int64) string {
	t.Helper()
	var state string
	if err := db.NewRaw(`SELECT state::text FROM river_job WHERE id = ?`, id).
		Scan(context.Background(), &state); err != nil {
		t.Fatalf("riverJobState: %v", err)
	}
	return state
}

// ─── TestListJobs ─────────────────────────────────────────────────────────────

func TestListJobs(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-list", false)

	insertJob(t, testDB, "job-list-1", userID, "import", "steam", "completed")
	insertJob(t, testDB, "job-list-2", userID, "sync", "playstation-store", "processing")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	total, ok := resp["total"].(float64)
	if !ok || total != 2 {
		t.Fatalf("expected total=2, got %v", resp["total"])
	}

	items, ok := resp["jobs"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("expected 2 items, got %v", resp["jobs"])
	}

	if resp["page"].(float64) != 1 {
		t.Fatalf("expected page=1, got %v", resp["page"])
	}
}

// TestUnmatchedAPIPathReturns404 guards against the SPA catch-all silently
// serving index.html (HTTP 200) for unmatched API paths. A trailing-slash
// mismatch ("/api/jobs/" vs the registered "/api/jobs") previously fell through
// to the SPA handler and returned HTML with a 200, which the frontend then
// failed to parse as JSON — leaving the import/export Recent Activity blank.
func TestUnmatchedAPIPathReturns404(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-unmatched", false)

	for _, path := range []string{"/api/jobs/", "/api/does-not-exist"} {
		rec := sessionRequest(t, e, http.MethodGet, path, token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s: expected 404, got %d (body[:60]=%q)",
				path, rec.Code, rec.Body.String()[:min(60, len(rec.Body.String()))])
		}
		if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "text/html") {
			t.Fatalf("GET %s: expected JSON 404, got HTML (Content-Type=%q)", path, ct)
		}
	}
}

// ─── TestListJobs_ProgressCounts ─────────────────────────────────────────────

func TestListJobs_ProgressCounts(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-progress", false)

	jobID := uuid.New().String()
	insertJob(t, testDB, jobID, userID, "import", "steam", "completed")
	insertJobItem(t, testDB, uuid.New().String(), jobID, userID, "key-1", "Game A", "completed")
	insertJobItem(t, testDB, uuid.New().String(), jobID, userID, "key-2", "Game B", "completed")
	insertJobItem(t, testDB, uuid.New().String(), jobID, userID, "key-3", "Game C", "failed")
	insertJobItem(t, testDB, uuid.New().String(), jobID, userID, "key-4", "Game D", "skipped")
	insertJobItem(t, testDB, uuid.New().String(), jobID, userID, "key-5", "Game E", "pending_review")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	jobs, ok := resp["jobs"].([]any)
	if !ok || len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %v", resp["jobs"])
	}

	job, ok := jobs[0].(map[string]any)
	if !ok {
		t.Fatalf("job is not an object: %v", jobs[0])
	}

	progress, ok := job["progress"].(map[string]any)
	if !ok {
		t.Fatalf("progress missing or wrong type: %v", job["progress"])
	}

	if got := progress["completed"].(float64); got != 2 {
		t.Errorf("expected progress.completed=2, got %v", got)
	}
	if got := progress["failed"].(float64); got != 1 {
		t.Errorf("expected progress.failed=1, got %v", got)
	}
	if got := progress["total"]; got != float64(5) {
		t.Errorf("expected progress.total=5, got %v", got)
	}
	if got := progress["done"]; got != float64(3) {
		t.Errorf("expected progress.done=3, got %v", got)
	}
	if got := progress["percent"]; got != float64(60) {
		t.Errorf("expected progress.percent=60, got %v", got)
	}
}

// ─── TestGetJob ───────────────────────────────────────────────────────────────

func TestGetJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-get", false)

	insertJob(t, testDB, "job-get-1", userID, "import", "steam", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-get-1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if resp["id"] != "job-get-1" {
		t.Fatalf("expected id=job-get-1, got %v", resp["id"])
	}
	if resp["progress"] == nil {
		t.Fatal("expected progress field")
	}
}

// A failure's code and params are returned next to its message, for the Job
// and for its items; both are null for a failure without a code.
func TestGetJob_FailureCodes(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-codes", false)
	ctx := context.Background()

	insertJob(t, testDB, "job-codes", userID, "sync", "gog", "failed")
	insertJobItem(t, testDB, "item-coded", "job-codes", userID, "k1", "Coded", "failed")
	insertJobItem(t, testDB, "item-raw", "job-codes", userID, "k2", "Raw", "failed")
	for _, q := range []string{
		`UPDATE jobs SET error_message = 'the storefront returned an empty library while 3 games are known', error_code = 'empty_library_fetch', error_params = '{"count": 3}' WHERE id = 'job-codes'`,
		`UPDATE job_items SET error_message = 'external game not found', error_code = 'external_game_removed' WHERE id = 'item-coded'`,
		`UPDATE job_items SET error_message = 'parse payload: boom' WHERE id = 'item-raw'`,
	} {
		if _, err := testDB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-codes", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("get job: %d %s", rec.Code, rec.Body.String())
	}
	var job map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}
	params, _ := job["error_params"].(map[string]any)
	if job["error_code"] != "empty_library_fetch" || params["count"] != float64(3) {
		t.Errorf("job error_code = %v, error_params = %v", job["error_code"], job["error_params"])
	}

	rec = sessionRequest(t, e, http.MethodGet, "/api/jobs/job-codes/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("get items: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	for _, it := range list.Items {
		got[it["id"].(string)] = it
	}
	if c := got["item-coded"]["error_code"]; c != "external_game_removed" {
		t.Errorf("coded item error_code = %v", c)
	}
	raw := got["item-raw"]
	if v, ok := raw["error_code"]; !ok || v != nil {
		t.Errorf("raw item error_code = %v (present %v), want null", v, ok)
	}
	if v, ok := raw["error_params"]; !ok || v != nil {
		t.Errorf("raw item error_params = %v (present %v), want null", v, ok)
	}
}

// ─── TestGetJob_WrongOwner ────────────────────────────────────────────────────

func TestGetJob_WrongOwner(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID1 := "u-jobs-owner1"
	insertAuthTestUser(t, testDB, userID1, "jobowner1", "pass123", true, false)
	insertJob(t, testDB, "job-wrong-owner", userID1, "import", "steam", "completed")

	_, token2 := loginNewUser(t, e, "jobs-wrong", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-wrong-owner", token2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── TestCancelJob ────────────────────────────────────────────────────────────

func TestCancelJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-cancel", false)

	insertJob(t, testDB, "job-cancel-1", userID, "sync", "steam", "processing")
	insertJobItem(t, testDB, "ji-cancel-1", "job-cancel-1", userID, "key-1", "Game 1", "pending")
	// A sync item's River job: Cancel cancels the River jobs of the Job's kind.
	riverID := insertRiverJob(t, testDB, "igdb_match", "available", "ji-cancel-1")

	rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/job-cancel-1/cancel", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify status changed.
	var status string
	err := testDB.QueryRowContext(context.Background(),
		"SELECT status FROM jobs WHERE id = 'job-cancel-1'",
	).Scan(&status)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("expected status=cancelled, got %s", status)
	}

	// Verify the queued river_job was cancelled too.
	if state := riverJobState(t, testDB, riverID); state != "cancelled" {
		t.Errorf("expected river_job state=cancelled, got %q", state)
	}
}

// ─── TestCancelJob_AlreadyTerminal ────────────────────────────────────────────

func TestCancelJob_AlreadyTerminal(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-cancel-term", false)

	insertJob(t, testDB, "job-cancel-term", userID, "sync", "steam", "completed")

	rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/job-cancel-term/cancel", token, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── TestDeleteJob ────────────────────────────────────────────────────────────

func TestDeleteJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-delete", false)

	insertJob(t, testDB, "job-del-1", userID, "import", "steam", "completed")

	rec := sessionRequest(t, e, http.MethodDelete, "/api/jobs/job-del-1", token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify deleted.
	var count int
	err := testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM jobs WHERE id = 'job-del-1'",
	).Scan(&count)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected job to be deleted, count=%d", count)
	}
}

// ─── TestDeleteJob_ActiveReturns409 ───────────────────────────────────────────

func TestDeleteJob_ActiveReturns409(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())

	userID, token := loginNewUser(t, e, "jobs-del-active", false)

	insertJob(t, testDB, "job-del-active", userID, "sync", "steam", "processing")

	rec := sessionRequest(t, e, http.MethodDelete, "/api/jobs/job-del-active", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

// Another user's Job answers as a missing one, and is kept.
func TestDeleteJob_AnotherUsersJobReturns404(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	owner, _ := loginNewUser(t, e, "jobs-del-owner", false)
	_, otherToken := loginNewUser(t, e, "jobs-del-other", false)
	insertJob(t, testDB, "job-del-owned", owner, "import", "steam", "completed")

	rec := sessionRequest(t, e, http.MethodDelete, "/api/jobs/job-del-owned", otherToken)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := testDB.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM jobs WHERE id = 'job-del-owned'",
	).Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 1 {
		t.Fatalf("another user's delete removed the job (count=%d)", count)
	}
}

// ─── TestPendingReviewCount ───────────────────────────────────────────────────

func TestPendingReviewCount_Empty(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-prc-empty", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/pending-review-count", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["pending_review_count"].(float64) != 0 {
		t.Fatalf("expected pending_review_count=0, got %v", resp["pending_review_count"])
	}
	if _, ok := resp["counts_by_source"]; !ok {
		t.Fatal("expected counts_by_source key in response")
	}
}

func TestPendingReviewCount_WithItems(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-prc-items", false)

	insertJob(t, testDB, "job-prc-1", userID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-prc-1", "job-prc-1", userID, "key-prc-1", "Game A", "pending_review")
	insertJobItem(t, testDB, "ji-prc-2", "job-prc-1", userID, "key-prc-2", "Game B", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/pending-review-count", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["pending_review_count"].(float64) != 1 {
		t.Fatalf("expected pending_review_count=1, got %v", resp["pending_review_count"])
	}
	bySource, ok := resp["counts_by_source"].(map[string]any)
	if !ok {
		t.Fatal("expected counts_by_source to be an object")
	}
	if bySource["steam"].(float64) != 1 {
		t.Fatalf("expected counts_by_source.steam=1, got %v", bySource["steam"])
	}
}

func TestPendingReviewCount_AllJobStatuses(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-prc-allstatuses", false)

	// pending_review item under a cancelled job — must be counted
	insertJob(t, testDB, "job-prc-cancelled", userID, "import", "steam", "cancelled")
	insertJobItem(t, testDB, "ji-prc-c1", "job-prc-cancelled", userID, "key-c1", "Game C", "pending_review")

	// pending_review item under an active job — must also be counted
	insertJob(t, testDB, "job-prc-active", userID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-prc-a1", "job-prc-active", userID, "key-a1", "Game A", "pending_review")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/pending-review-count", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["pending_review_count"].(float64) != 2 {
		t.Fatalf("expected pending_review_count=2, got %v", resp["pending_review_count"])
	}
	bySource, ok := resp["counts_by_source"].(map[string]any)
	if !ok {
		t.Fatal("expected counts_by_source to be an object")
	}
	if bySource["steam"].(float64) != 2 {
		t.Fatalf("expected counts_by_source.steam=2, got %v", bySource["steam"])
	}
}

func TestPendingReviewCount_Deduplicates(t *testing.T) {
	// Two editions with a pending_review job_item each are one set and count
	// once.
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "prc-dedup", false)

	insertJob(t, testDB, "job-prc-dedup", userID, "sync", "playstation-store", "processing")

	// The first edition and its job_item.
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-prc-ed-a", UserID: userID, Storefront: "playstation-store", ExternalID: "CUSA12345_00", Title: "Call of Duty"})
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, external_game_id, source_metadata, status, result, igdb_candidates, created_at)
		 VALUES ('ji-prc-dedup-1', 'job-prc-dedup', ?, 'CUSA12345_00', 'Call of Duty', 'eg-prc-ed-a', '{}', 'pending_review', '{}', '[]', now())`,
		userID,
	)
	if err != nil {
		t.Fatalf("insert first job_item: %v", err)
	}

	// The second edition and its job_item.
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-prc-ed-b", UserID: userID, Storefront: "playstation-store", ExternalID: "PPSA07890_00", Title: "Call of Duty"})
	_, err = testDB.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, external_game_id, source_metadata, status, result, igdb_candidates, created_at)
		 VALUES ('ji-prc-dedup-2', 'job-prc-dedup', ?, 'PPSA07890_00', 'Call of Duty', 'eg-prc-ed-b', '{}', 'pending_review', '{}', '[]', now())`,
		userID,
	)
	if err != nil {
		t.Fatalf("insert second job_item: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/pending-review-count", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["pending_review_count"].(float64) != 1 {
		t.Fatalf("expected pending_review_count=1 (one set), got %v", resp["pending_review_count"])
	}
	bySource := resp["counts_by_source"].(map[string]any)
	if bySource["playstation-store"].(float64) != 1 {
		t.Fatalf("expected counts_by_source.psn=1, got %v", bySource["playstation-store"])
	}
}

func TestPendingReviewCount_AnyEditionInReview_CountsTheSet(t *testing.T) {
	// A set of editions counts when any edition is in review, also when the
	// oldest edition has no pending_review item.
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "prc-any-edition", false)

	insertJob(t, testDB, "job-prc-ed", userID, "sync", "playstation-store", "processing")

	// The oldest edition: no pending_review item.
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-prc-ed-1", UserID: userID, Storefront: "playstation-store", ExternalID: "CUSA999", Title: "Ratchet", CreatedAt: time.Now().Add(-time.Hour)})
	// A younger edition with a pending_review item: the set counts.
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-prc-ed-2", UserID: userID, Storefront: "playstation-store", ExternalID: "PPSA999", Title: "Ratchet"})
	_, _ = testDB.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, external_game_id, source_metadata, status, result, igdb_candidates, created_at)
		 VALUES ('ji-prc-ed-2', 'job-prc-ed', ?, 'PPSA999', 'Ratchet', 'eg-prc-ed-2', '{}', 'pending_review', '{}', '[]', now())`,
		userID,
	)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/pending-review-count", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["pending_review_count"].(float64) != 1 {
		t.Fatalf("expected pending_review_count=1 (the set), got %v", resp["pending_review_count"])
	}
}

// ─── TestHandleJobTypeStatus ──────────────────────────────────────────────────

func TestHandleJobTypeStatus_NoJobs(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-status-none", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/status/import", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["is_active"].(bool) {
		t.Fatal("expected is_active=false")
	}
	if resp["active_job_id"] != nil {
		t.Fatalf("expected active_job_id=null, got %v", resp["active_job_id"])
	}
	if resp["last_completed_job_id"] != nil {
		t.Fatalf("expected last_completed_job_id=null, got %v", resp["last_completed_job_id"])
	}
}

func TestHandleJobTypeStatus_ActiveJob(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-status-active", false)

	insertJob(t, testDB, "job-status-active", userID, "import", "nexorious", "processing")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/status/import", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !resp["is_active"].(bool) {
		t.Fatal("expected is_active=true")
	}
	if resp["active_job_id"] != "job-status-active" {
		t.Fatalf("expected active_job_id=job-status-active, got %v", resp["active_job_id"])
	}
}

func TestHandleJobTypeStatus_LastCompleted(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-status-completed", false)

	// Completed job with an explicit completed_at; no active job of this type.
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, created_at, completed_at)
		 VALUES ('job-status-done', ?, 'export', 'nexorious', 'completed', 'high', now(), now())`,
		userID,
	)
	if err != nil {
		t.Fatalf("insert completed job: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/status/export", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["is_active"].(bool) {
		t.Fatal("expected is_active=false")
	}
	if resp["last_completed_job_id"] != "job-status-done" {
		t.Fatalf("expected last_completed_job_id=job-status-done, got %v", resp["last_completed_job_id"])
	}
	if resp["last_completed_at"] == nil {
		t.Fatal("expected last_completed_at to be set")
	}
}

func TestHandleJobTypeStatus_ScopedToUser(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, tokenA := loginNewUser(t, e, "jobs-status-user-a", false)
	userB, _ := loginNewUser(t, e, "jobs-status-user-b", false)

	// User B has an active import job; user A has none.
	insertJob(t, testDB, "job-other-user", userB, "import", "nexorious", "processing")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/status/import", tokenA)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["is_active"].(bool) {
		t.Fatal("expected is_active=false — must not see another user's job")
	}
	if resp["active_job_id"] != nil {
		t.Fatalf("expected active_job_id=null, got %v", resp["active_job_id"])
	}
}

// ─── TestHandleRecentJobs ─────────────────────────────────────────────────────

func TestHandleRecentJobs_Empty(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-recent-empty", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?source=steam", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	jobs, _ := resp["jobs"].([]any)
	if len(jobs) != 0 {
		t.Fatalf("expected empty list, got %d", len(jobs))
	}
}

func TestHandleRecentJobs_WithJobs(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-recent-with", false)

	insertJob(t, testDB, "job-recent-1", userID, "sync", "steam", "completed")
	insertJobItem(t, testDB, "ji-recent-1", "job-recent-1", userID, "key-r1", "Recent Game", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?source=steam", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	jobs, _ := resp["jobs"].([]any)
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
}

// ─── TestHandleGetJobItems ────────────────────────────────────────────────────

func TestHandleGetJobItems_Success(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-items-ok", false)

	insertJob(t, testDB, "job-items-1", userID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-items-1", "job-items-1", userID, "key-i1", "Game 1", "pending_review")
	insertJobItem(t, testDB, "ji-items-2", "job-items-1", userID, "key-i2", "Game 2", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-items-1/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["total"].(float64) != 2 {
		t.Fatalf("expected total=2, got %v", resp["total"])
	}
}

func TestHandleGetJobItems_WithStatusFilter(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-items-filter", false)

	insertJob(t, testDB, "job-items-f", userID, "import", "steam", "processing")
	insertJobItem(t, testDB, "ji-items-f1", "job-items-f", userID, "key-f1", "Game X", "pending_review")
	insertJobItem(t, testDB, "ji-items-f2", "job-items-f", userID, "key-f2", "Game Y", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-items-f/items?status=pending_review", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["total"].(float64) != 1 {
		t.Fatalf("expected filtered total=1, got %v", resp["total"])
	}
}

func TestHandleGetJobItems_NotFound(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-items-notfound", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/nonexistent-job/items", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// An unknown status or job_type is a 400 naming the valid values, not an empty
// 200 a client can't tell from "no rows match" (#1514). Each endpoint
// checks its own status set: processing is a Job status but not a Job item
// status, pending_review the other way round.
func TestListJobsAndItems_RejectUnknownFilter(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-unknown-status", false)
	insertJob(t, testDB, "job-unknown-status", userID, "import", "steam", "processing")

	cases := []struct {
		name, path, valid string
	}{
		{"jobs misspelt", "/api/jobs?status=pendng",
			"pending, processing, completed, failed, cancelled"},
		{"jobs item status", "/api/jobs?status=pending_review",
			"pending, processing, completed, failed, cancelled"},
		{"items misspelt", "/api/jobs/job-unknown-status/items?status=pendng",
			"pending, completed, pending_review, skipped, failed, cancelled"},
		{"items job status", "/api/jobs/job-unknown-status/items?status=processing",
			"pending, completed, pending_review, skipped, failed, cancelled"},
		{"jobs misspelt job_type", "/api/jobs?job_type=snyc",
			"sync, import, export, metadata_refresh, store_link_refresh"},
		{"recent misspelt job_type in a list", "/api/jobs/recent?job_type=import,snyc",
			"sync, import, export, metadata_refresh, store_link_refresh"},
		{"job type status misspelt", "/api/jobs/status/snyc",
			"sync, import, export, metadata_refresh, store_link_refresh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := sessionRequest(t, e, http.MethodGet, tc.path, token)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.valid) {
				t.Fatalf("expected the valid statuses %q in the body, got %s", tc.valid, rec.Body.String())
			}
		})
	}
}

// ─── TestHandleRetryFailed ────────────────────────────────────────────────────

func TestHandleRetryFailed_NoFailedItems(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-retry-nofail", false)

	insertJob(t, testDB, "job-retry-nf", userID, "import", "steam", "processing")
	// No failed items.

	rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/job-retry-nf/retry-failed", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["retried_count"].(float64) != 0 {
		t.Fatalf("expected retried_count=0, got %v", resp["retried_count"])
	}
	if resp["success"] != true {
		t.Fatalf("expected success=true, got %v", resp["success"])
	}
}

// TestHandleRetryFailed_WithFailedItems exercises retry-failed across every job
// type (import, sync, metadata_refresh). For each it inserts two failed items
// and one completed item, then asserts the response retried_count and that the
// failed items are reset to pending in the DB while the completed item is
// untouched — the superset assertions formerly split across separate tests.
func TestHandleRetryFailed_WithFailedItems(t *testing.T) {
	tests := []struct {
		name    string
		suffix  string
		jobID   string
		jobType string
		source  string
		status  string
	}{
		{name: "import", suffix: "jobs-retry-withfail", jobID: "job-retry-wf", jobType: "import", source: "steam", status: "completed"},
		// A failed sync is never reopened (TestRetryFailed_LifecycleKindEndedJobIs409).
		{name: "sync", suffix: "jobs-retry-sync", jobID: "job-retry-sync", jobType: "sync", source: "steam", status: "completed"},
		// A kind on the lifecycle module (import, metadata_refresh) is retried
		// only while active or completed (TestRetryFailed_LifecycleKindEndedJobIs409).
		{name: "metadata_refresh", suffix: "jobs-retry-meta", jobID: "job-retry-meta", jobType: "metadata_refresh", source: "system", status: "completed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newTestEchoPool(t, testDB, testCfg())
			userID, token := loginNewUser(t, e, tt.suffix, false)

			status := tt.status
			if status == "" {
				status = "failed"
			}
			insertJob(t, testDB, tt.jobID, userID, tt.jobType, tt.source, status)
			failed1 := tt.jobID + "-f1"
			failed2 := tt.jobID + "-f2"
			insertJobItem(t, testDB, failed1, tt.jobID, userID, "key-rf1", "Failed Game 1", "failed")
			insertJobItem(t, testDB, failed2, tt.jobID, userID, "key-rf2", "Failed Game 2", "failed")
			insertJobItem(t, testDB, tt.jobID+"-c1", tt.jobID, userID, "key-rc1", "Completed Game", "completed")

			rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/"+tt.jobID+"/retry-failed", token, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			var resp map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if resp["retried_count"].(float64) != 2 {
				t.Fatalf("expected retried=2, got %v", resp["retried_count"])
			}

			// Both failed items must be reset to pending; the completed item left alone.
			var s1, s2 string
			_ = testDB.NewRaw(`SELECT status FROM job_items WHERE id = ?`, failed1).Scan(context.Background(), &s1)
			_ = testDB.NewRaw(`SELECT status FROM job_items WHERE id = ?`, failed2).Scan(context.Background(), &s2)
			if s1 != "pending" || s2 != "pending" {
				t.Errorf("expected failed items reset to pending, got %q and %q", s1, s2)
			}
		})
	}
}

func TestHandleRetryFailed_NotFound(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-retry-notfound", false)

	rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/nonexistent-job/retry-failed", token, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── TestListJobs_WithFilters ─────────────────────────────────────────────────

func TestListJobs_WithFilters(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-list-filters", false)

	insertJob(t, testDB, "job-filter-1", userID, "sync", "steam", "completed")
	insertJob(t, testDB, "job-filter-2", userID, "import", "csv", "failed")
	insertJob(t, testDB, "job-filter-3", userID, "sync", "playstation-store", "processing")

	t.Run("filter by job_type", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/jobs?job_type=sync", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["total"].(float64) != 2 {
			t.Fatalf("expected 2 sync jobs, got %v", resp["total"])
		}
	})

	t.Run("filter by source", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/jobs?source=steam", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["total"].(float64) != 1 {
			t.Fatalf("expected 1 steam job, got %v", resp["total"])
		}
	})

	t.Run("filter by status", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/jobs?status=failed", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp["total"].(float64) != 1 {
			t.Fatalf("expected 1 failed job, got %v", resp["total"])
		}
	})

	t.Run("sort by job_type asc", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodGet, "/api/jobs?sort_by=job_type&sort_order=asc", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

// ─── TestCancelJob_NotFound ───────────────────────────────────────────────────

func TestCancelJob_NotFound(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-cancel-notfound", false)

	rec := sessionRequest(t, e, http.MethodPost, "/api/jobs/nonexistent-job/cancel", token, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// ─── TestDeleteJob_NotFound ───────────────────────────────────────────────────

func TestDeleteJob_NotFound(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	_, token := loginNewUser(t, e, "jobs-del-notfound", false)

	rec := sessionRequest(t, e, http.MethodDelete, "/api/jobs/nonexistent-job", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestJobProgress_IncludesFailedCount(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "failed-progress", false)

	jobID := uuid.NewString()
	insertJob(t, testDB, jobID, userID, "sync", "steam", "processing")
	insertJobItem(t, testDB, uuid.NewString(), jobID, userID, "k1", "Game A", "completed")
	insertJobItem(t, testDB, uuid.NewString(), jobID, userID, "k2", "Game B", "failed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/"+jobID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	progress, ok := resp["progress"].(map[string]any)
	if !ok {
		t.Fatalf("expected progress map, got %T", resp["progress"])
	}
	if failed, ok := progress["failed"].(float64); !ok || failed != 1 {
		t.Errorf("expected failed=1 in progress, got %v", progress["failed"])
	}
}

func TestRecentJobs_ReturnsProgressAndAddedItems(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "recent-progress", false)

	jobID := uuid.NewString()
	insertJob(t, testDB, jobID, userID, "sync", "steam", "completed")
	insertJobItem(t, testDB, uuid.NewString(), jobID, userID, "k1", "Game A", "completed")
	insertJobItem(t, testDB, uuid.NewString(), jobID, userID, "k2", "Game B", "failed")
	insertJobItem(t, testDB, uuid.NewString(), jobID, userID, "k3", "Game C", "skipped")

	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO changes (id, job_id, user_id, title, change_type, created_at)
         VALUES (gen_random_uuid(), ?, ?, 'Game A', 'added', now())`,
		jobID, userID,
	)
	if err != nil {
		t.Fatalf("insert changes: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?source=steam", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	rawJobs, _ := resp["jobs"].([]any)
	if len(rawJobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(rawJobs))
	}
	job, _ := rawJobs[0].(map[string]any)

	progress, _ := job["progress"].(map[string]any)
	if progress == nil {
		t.Fatal("expected progress object in response")
	}
	if progress["completed"].(float64) != 1 {
		t.Errorf("expected completed=1, got %v", progress["completed"])
	}
	if progress["failed"].(float64) != 1 {
		t.Errorf("expected failed=1, got %v", progress["failed"])
	}
	if progress["skipped"].(float64) != 1 {
		t.Errorf("expected skipped=1, got %v", progress["skipped"])
	}

	addedItems, _ := job["added_items"].([]any)
	if len(addedItems) != 1 {
		t.Errorf("expected 1 added_item, got %d", len(addedItems))
	}
	if len(addedItems) == 1 {
		item, _ := addedItems[0].(map[string]any)
		if item["title"] != "Game A" {
			t.Errorf("expected title=Game A, got %v", item["title"])
		}
	}

	if removedItems, ok := job["removed_items"].([]any); !ok {
		t.Error("removed_items should be a JSON array (not null/missing)")
	} else if len(removedItems) != 0 {
		t.Errorf("expected 0 removed_items, got %d", len(removedItems))
	}
	if statusChangedItems, ok := job["status_changed_items"].([]any); !ok {
		t.Error("status_changed_items should be a JSON array (not null/missing)")
	} else if len(statusChangedItems) != 0 {
		t.Errorf("expected 0 status_changed_items, got %d", len(statusChangedItems))
	}
	if skippedItems, ok := job["skipped_items"].([]any); !ok {
		t.Error("skipped_items should be a JSON array (not null/missing)")
	} else if len(skippedItems) != 0 {
		t.Errorf("expected 0 skipped_items, got %d", len(skippedItems))
	}
	if alreadyInLibraryItems, ok := job["already_in_library_items"].([]any); !ok {
		t.Error("already_in_library_items should be a JSON array (not null/missing)")
	} else if len(alreadyInLibraryItems) != 0 {
		t.Errorf("expected 0 already_in_library_items, got %d", len(alreadyInLibraryItems))
	}

	if _, ok := job["completed_items"]; ok {
		t.Error("completed_items should not be present in response")
	}
	if _, ok := job["failed_items"]; ok {
		t.Error("failed_items should not be present in response")
	}
}

// TestRecentJobs_SurfacesUserGameID verifies that a change row carrying a
// user_game_id surfaces it in the recent-jobs payload (so the UI can link to
// /games/$id), while a change without one (e.g. removed) omits the field.
func TestRecentJobs_SurfacesUserGameID(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "recent-usergame-link", false)

	insertTestGameWithID(t, testDB, 4242, "Game A")
	insertTestUserGame(t, testDB, "ug-link-1", userID, 4242)

	jobID := uuid.NewString()
	insertJob(t, testDB, jobID, userID, "sync", "steam", "completed")

	// 'added' change points at the resulting library entry.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO changes (id, job_id, user_id, user_game_id, title, change_type, created_at)
         VALUES (gen_random_uuid(), ?, ?, ?, 'Game A', 'added', now())`,
		jobID, userID, "ug-link-1",
	); err != nil {
		t.Fatalf("insert added change: %v", err)
	}
	// 'removed' change has no resulting library entry → no user_game_id.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO changes (id, job_id, user_id, title, change_type, created_at)
         VALUES (gen_random_uuid(), ?, ?, 'Gone Game', 'removed', now())`,
		jobID, userID,
	); err != nil {
		t.Fatalf("insert removed change: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?source=steam", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	job := resp["jobs"].([]any)[0].(map[string]any)

	addedItems, _ := job["added_items"].([]any)
	if len(addedItems) != 1 {
		t.Fatalf("expected 1 added_item, got %d", len(addedItems))
	}
	added := addedItems[0].(map[string]any)
	if added["user_game_id"] != "ug-link-1" {
		t.Errorf("expected added user_game_id=ug-link-1, got %v", added["user_game_id"])
	}

	removedItems, _ := job["removed_items"].([]any)
	if len(removedItems) != 1 {
		t.Fatalf("expected 1 removed_item, got %d", len(removedItems))
	}
	removed := removedItems[0].(map[string]any)
	if _, present := removed["user_game_id"]; present {
		t.Errorf("removed item should omit user_game_id, got %v", removed["user_game_id"])
	}
}

func TestHandleGetJobItems_SortsPendingReviewAlphabetically(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "items-sort", false)

	insertJob(t, testDB, "job-sort", userID, "import", "steam", "processing")
	// Insert in reverse alphabetical order to prove sorting isn't by insertion order.
	insertJobItem(t, testDB, "ji-sort-z", "job-sort", userID, "key-z", "Zebra Game", "pending_review")
	insertJobItem(t, testDB, "ji-sort-a", "job-sort", userID, "key-a", "Apple Game", "pending_review")
	insertJobItem(t, testDB, "ji-sort-m", "job-sort", userID, "key-m", "Mango Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-sort/items?status=pending_review", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	items := resp["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	want := []string{"Apple Game", "Mango Game", "Zebra Game"}
	for i, title := range want {
		got := items[i].(map[string]any)["source_title"].(string)
		if got != title {
			t.Errorf("position %d: got %q, want %q", i, got, title)
		}
	}
}

func TestHandleRecentJobs_FiltersByJobType(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-recent-type", false)

	insertJob(t, testDB, "job-imp-1", userID, "import", "nexorious", "completed")
	insertJobItem(t, testDB, "ji-imp-1", "job-imp-1", userID, "key-imp", "Imp Game", "completed")
	insertJob(t, testDB, "job-exp-1", userID, "export", "nexorious", "completed")
	insertJobItem(t, testDB, "ji-exp-1", "job-exp-1", userID, "key-exp", "Exp Game", "completed")
	insertJob(t, testDB, "job-syn-1", userID, "sync", "steam", "completed")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?job_type=import,export", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	jobs, _ := resp["jobs"].([]any)
	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs (import+export), got %d", len(jobs))
	}
}

func TestHandleRecentJobs_GroupsUpdatedItems(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-recent-updated", false)

	insertJob(t, testDB, "job-upd-1", userID, "import", "nexorious", "completed")
	if _, err := testDB.NewRaw(
		`INSERT INTO changes (id, job_id, user_id, external_game_id, change_type, title, created_at)
		 VALUES (?, ?, ?, NULL, 'updated', 'Updated Game', now())`,
		"chg-upd-1", "job-upd-1", userID,
	).Exec(context.Background()); err != nil {
		t.Fatalf("insert change: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent?source=nexorious", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Jobs []struct {
			UpdatedItems []map[string]any `json:"updated_items"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Jobs) != 1 || len(resp.Jobs[0].UpdatedItems) != 1 {
		t.Fatalf("expected 1 job with 1 updated item, got %+v", resp.Jobs)
	}
}

func TestHandleRecentJobs_FiltersByDaysBack(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-recent-days", false)

	insertJob(t, testDB, "job-new", userID, "sync", "steam", "completed")
	insertJob(t, testDB, "job-old", userID, "sync", "steam", "completed")
	// Backdate the old job beyond the default 7-day window.
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE jobs SET created_at = now() - interval '30 days' WHERE id = 'job-old'`,
	); err != nil {
		t.Fatalf("backdate: %v", err)
	}

	countJobs := func(url string) int {
		rec := sessionRequest(t, e, http.MethodGet, url, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d: %s", url, rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		jobs, _ := resp["jobs"].([]any)
		return len(jobs)
	}

	// Default window (7 days) excludes the 30-day-old job.
	if got := countJobs("/api/jobs/recent?source=steam"); got != 1 {
		t.Fatalf("default window: expected 1 job, got %d", got)
	}
	// A wider window includes both.
	if got := countJobs("/api/jobs/recent?source=steam&days_back=60"); got != 2 {
		t.Fatalf("60-day window: expected 2 jobs, got %d", got)
	}
}

func TestHandleGetJobItems_DeduplicatesPendingReview(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "items-dedup", false)

	insertJob(t, testDB, "job-dedup", userID, "sync", "playstation-store", "processing")
	// Same source_title, different item_key (PS4 and PS5 SKUs of the same game).
	insertJobItem(t, testDB, "ji-dedup-ps4", "job-dedup", userID, "CUSA12345_00", "Call of Duty", "pending_review")
	insertJobItem(t, testDB, "ji-dedup-ps5", "job-dedup", userID, "PPSA07890_00", "Call of Duty", "pending_review")
	insertJobItem(t, testDB, "ji-dedup-a", "job-dedup", userID, "SKU-3", "Call of Duty", "pending_review")
	if _, err := testDB.ExecContext(context.Background(), `UPDATE job_items SET created_at =
		CASE WHEN id = 'ji-dedup-ps4' THEN TIMESTAMPTZ '2026-01-02' ELSE TIMESTAMPTZ '2026-01-01' END
		WHERE job_id = ?`, "job-dedup"); err != nil {
		t.Fatalf("set test timestamps: %v", err)
	}
	// A distinct title to verify other items still appear.
	insertJobItem(t, testDB, "ji-dedup-other", "job-dedup", userID, "CUSA99999_00", "Other Game", "pending_review")

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-dedup/items?status=pending_review", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["total"].(float64) != 2 {
		t.Fatalf("expected total=2 (deduplicated), got %v", resp["total"])
	}
	items := resp["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 items (deduplicated), got %d", len(items))
	}
	if got := items[0].(map[string]any)["id"]; got != "ji-dedup-a" {
		t.Errorf("representative item ID = %v, want the earliest timestamp then smallest ID", got)
	}
	// Items must be sorted alphabetically.
	titles := []string{
		items[0].(map[string]any)["source_title"].(string),
		items[1].(map[string]any)["source_title"].(string),
	}
	if titles[0] != "Call of Duty" || titles[1] != "Other Game" {
		t.Errorf("expected [Call of Duty, Other Game], got %v", titles)
	}
}

// insertTiedJobItems inserts four items of jobID, ids prefix-1..4, in
// tiedInsertOrder, all with one identical created_at. It returns the ids in
// ascending order, the order the item list must use.
func insertTiedJobItems(t *testing.T, jobID, userID, prefix string) []string {
	t.Helper()
	for _, n := range tiedInsertOrder {
		id := fmt.Sprintf("%s-%d", prefix, n)
		insertJobItem(t, testDB, id, jobID, userID, "key-"+id, "Game "+id, "completed")
	}
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE job_items SET created_at = '2026-01-01T00:00:00Z' WHERE job_id = ?`, jobID,
	); err != nil {
		t.Fatalf("tie created_at: %v", err)
	}
	return []string{prefix + "-1", prefix + "-2", prefix + "-3", prefix + "-4"}
}

func TestHandleGetJobItems_TiedCreatedAt_PagesByIDAsc(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-items-tie", false)
	insertJob(t, testDB, "job-tie", userID, "import", "csv", "processing")
	want := insertTiedJobItems(t, "job-tie", userID, "ji-tie")

	got := pagedIDs(t, e, "/api/jobs/job-tie/items", token, "items", len(want))
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("one-per-page ids = %v, want %v (each once, id ascending)", got, want)
	}
}

func TestHandleGetJobItems_TiedCreatedAt_OnePageInIDOrder(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-items-tone", false)
	insertJob(t, testDB, "job-tone", userID, "import", "csv", "processing")
	want := insertTiedJobItems(t, "job-tone", userID, "ji-tone")

	got := listIDs(t, e, "/api/jobs/job-tone/items", token, "items")
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("one page: ids = %v, want %v (id ascending)", got, want)
	}
}

// pageThroughIDs reads a list endpoint one row per page and returns the ids in
// the order the pages yield them. basePath must already carry a query string.
func pageThroughIDs(t *testing.T, e http.Handler, basePath, listKey, token string, total int) []string {
	t.Helper()
	ids := make([]string, 0, total)
	for page := 1; page <= total; page++ {
		rec := sessionRequest(t, e, http.MethodGet, fmt.Sprintf("%s&per_page=1&page=%d", basePath, page), token)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s page %d: status %d: %s", basePath, page, rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		rows, _ := resp[listKey].([]any)
		if len(rows) != 1 {
			t.Fatalf("GET %s page %d: got %d rows, want 1", basePath, page, len(rows))
		}
		ids = append(ids, fmt.Sprint(rows[0].(map[string]any)["id"]))
	}
	return ids
}

// Sorting jobs by a column that ties (status here ties on every row) must fall
// back to created_at and then id, so offset paging neither repeats nor drops a
// row (#1313). Job ids are random UUIDs, hence created_at before id.
func TestListJobs_TiedSortPagesDeterministically(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "jobs-tiebreak", false)

	// Inserted in an order that is neither the ascending nor the descending
	// expected order. Two pairs share a created_at, so id must break those.
	for _, j := range []struct {
		id      string
		minutes int
	}{{"job-c", 1}, {"job-a", 2}, {"job-e", 1}, {"job-b", 2}, {"job-d", 0}} {
		if _, err := testDB.ExecContext(context.Background(),
			`INSERT INTO jobs (id, user_id, job_type, source, status, priority, created_at)
			 VALUES (?, ?, 'import', 'steam', 'completed', 'high',
			         TIMESTAMPTZ '2026-01-01 00:00:00+00' + make_interval(mins => ?))`,
			j.id, userID, j.minutes,
		); err != nil {
			t.Fatalf("insert job %s: %v", j.id, err)
		}
	}

	for order, want := range map[string]string{
		"asc":  "job-d,job-c,job-e,job-a,job-b",
		"desc": "job-b,job-a,job-e,job-c,job-d",
	} {
		got := pageThroughIDs(t, e, "/api/jobs?sort_by=status&sort_order="+order, "jobs", token, 5)
		if strings.Join(got, ",") != want {
			t.Errorf("sort_order=%s: paged ids = %v, want %s", order, got, want)
		}
	}
}

func TestListPagination_PastTheEnd(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "past-end", false)
	insertJob(t, testDB, "job-past-end", userID, "import", "csv", "processing")
	insertJobItem(t, testDB, "ji-past-end", "job-past-end", userID, "key", "Title", "pending_review")
	gameID := insertTestGame(t, testDB, "Title")
	insertTestUserGame(t, testDB, "ug-past-end", userID, int(gameID))

	for _, endpoint := range []struct{ url, key, pages string }{
		{"/api/user-games?", "user_games", "pages"},
		{"/api/jobs?", "jobs", "total_pages"},
		{"/api/jobs/job-past-end/items?", "items", "total_pages"},
		{"/api/jobs/job-past-end/items?status=pending_review&", "items", "total_pages"},
	} {
		for _, page := range []string{"2", "4611686018427387905", "18446744073709551616"} {
			t.Run(endpoint.url+page, func(t *testing.T) {
				rec := sessionRequest(t, e, http.MethodGet, endpoint.url+"page="+page+"&per_page=4", token)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
				}
				var resp map[string]json.RawMessage
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
				if string(resp[endpoint.key]) != "[]" || string(resp["total"]) != "1" || string(resp[endpoint.pages]) != "1" {
					t.Errorf("expected empty page with total 1 and one page, got %s", rec.Body.String())
				}
			})
		}
	}
}

// A Job's library lists show each library entry once (#1443, #1739), whatever
// its kind: its rows are grouped by user_game_id under the library entry's
// title, in the first list that applies of added, updated, status changed and
// already in library; a merged status change shows the highest old → the
// highest new ownership. A row whose library entry is gone (NULL user_game_id)
// stays its own line.
func TestHandleRecentJobs_ListsEachLibraryEntryOnce(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "recent-per-game", false)

	insertTestGameWithID(t, testDB, 100, "Hades")
	insertTestGameWithID(t, testDB, 200, "Celeste")
	insertTestGameWithID(t, testDB, 300, "Inside")
	insertTestUserGame(t, testDB, "ug-hades", userID, 100)
	insertTestUserGame(t, testDB, "ug-celeste", userID, 200)
	insertTestUserGame(t, testDB, "ug-inside", userID, 300)

	syncJob := uuid.NewString()
	importJob := uuid.NewString()
	insertJob(t, testDB, syncJob, userID, "sync", "psn", "completed")
	insertJob(t, testDB, importJob, userID, "import", "nexorious", "completed")
	if _, err := testDB.ExecContext(ctx, `UPDATE jobs SET created_at = now() - interval '1 hour' WHERE id = ?`, importJob); err != nil {
		t.Fatalf("backdate import job: %v", err)
	}

	n := 0
	insertChange := func(jobID string, ug any, changeType, title string, oldStatus, newStatus any) {
		t.Helper()
		n++
		if _, err := testDB.ExecContext(ctx,
			`INSERT INTO changes (id, job_id, user_id, user_game_id, change_type, title, old_status, new_status, created_at)
			 VALUES (gen_random_uuid(), ?, ?, ?, ?, ?, ?, ?, now() + make_interval(secs => ?))`,
			jobID, userID, ug, changeType, title, oldStatus, newStatus, n,
		); err != nil {
			t.Fatalf("insert %s change: %v", changeType, err)
		}
	}
	// Hades: one edition added, the other already in library.
	insertChange(syncJob, "ug-hades", "already_in_library", "HADES (PS5)", nil, nil)
	insertChange(syncJob, "ug-hades", "added", "HADES (PS4)", nil, nil)
	// Celeste: two upgrades and an edition already in library.
	insertChange(syncJob, "ug-celeste", "status_changed", "Celeste PS4", "no_longer_owned", "owned")
	insertChange(syncJob, "ug-celeste", "already_in_library", "Celeste PS5", nil, nil)
	insertChange(syncJob, "ug-celeste", "status_changed", "Celeste PS5", "subscription", "borrowed")
	// Inside: two editions already in library.
	insertChange(syncJob, "ug-inside", "already_in_library", "INSIDE PS4", nil, nil)
	insertChange(syncJob, "ug-inside", "already_in_library", "INSIDE PS5", nil, nil)
	// Library entry deleted since: one line per row.
	insertChange(syncJob, nil, "already_in_library", "Gone", nil, nil)
	insertChange(syncJob, nil, "already_in_library", "Gone", nil, nil)
	// An import's rows are grouped too: one entry, listed as added.
	insertChange(importJob, "ug-hades", "added", "Hades", nil, nil)
	insertChange(importJob, "ug-hades", "updated", "Hades", nil, nil)
	insertChange(importJob, "ug-hades", "added", "Hades", nil, nil)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/recent", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	type item struct {
		Title      string  `json:"title"`
		UserGameID *string `json:"user_game_id"`
		OldStatus  *string `json:"old_status"`
		NewStatus  *string `json:"new_status"`
	}
	var resp struct {
		Jobs []struct {
			ID                    string `json:"id"`
			AddedItems            []item `json:"added_items"`
			UpdatedItems          []item `json:"updated_items"`
			StatusChangedItems    []item `json:"status_changed_items"`
			AlreadyInLibraryItems []item `json:"already_in_library_items"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Jobs) != 2 || resp.Jobs[0].ID != syncJob || resp.Jobs[1].ID != importJob {
		t.Fatalf("expected the sync then the import job, got %+v", resp.Jobs)
	}
	titles := func(items []item) []string {
		out := []string{}
		for _, it := range items {
			out = append(out, it.Title)
		}
		return out
	}

	s := resp.Jobs[0]
	if got := titles(s.AddedItems); !slices.Equal(got, []string{"Hades"}) {
		t.Errorf("sync added = %v, want [Hades]", got)
	}
	if got := titles(s.StatusChangedItems); !slices.Equal(got, []string{"Celeste"}) {
		t.Errorf("sync status changed = %v, want [Celeste]", got)
	} else if sc := s.StatusChangedItems[0]; sc.OldStatus == nil || *sc.OldStatus != "subscription" || sc.NewStatus == nil || *sc.NewStatus != "owned" {
		t.Errorf("merged status change = %v → %v, want subscription → owned", sc.OldStatus, sc.NewStatus)
	} else if sc.UserGameID == nil || *sc.UserGameID != "ug-celeste" {
		t.Errorf("merged status change links to %v, want ug-celeste", sc.UserGameID)
	}
	if got := titles(s.AlreadyInLibraryItems); !slices.Equal(got, []string{"Inside", "Gone", "Gone"}) {
		t.Errorf("sync already in library = %v, want [Inside Gone Gone]", got)
	}

	imp := resp.Jobs[1]
	if got := titles(imp.AddedItems); !slices.Equal(got, []string{"Hades"}) || len(imp.UpdatedItems) != 0 {
		t.Errorf("import added = %v, updated = %d, want [Hades] and 0", got, len(imp.UpdatedItems))
	}
}
