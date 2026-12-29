package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/importer"
)

// insertImportItem inserts a completed import item whose result records the
// library entry it wrote, the way internal/worker/tasks/import_pipeline.go does.
func insertImportItem(t *testing.T, db *bun.DB, id, jobID, userID, sourceTitle, entryID string, created bool) {
	t.Helper()
	result, err := json.Marshal(importer.ItemResult{
		GameID: 1, UserGameID: entryID, IsNewAddition: created, AlreadyExists: !created,
	})
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	_, err = db.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, status, result, created_at)
		 VALUES (?, ?, ?, ?, ?, 'completed', ?::jsonb, now())`,
		id, jobID, userID, "key-"+id, sourceTitle, string(result),
	)
	if err != nil {
		t.Fatalf("insertImportItem: %v", err)
	}
}

// itemPayloads reads the items of one page of a Job's item list.
func itemPayloads(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal items: %v", err)
	}
	return resp.Items
}

func TestHandleGetJobItemsLinksTheLibraryEntry(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-entry", false)

	insertJob(t, testDB, "job-ji-entry", userID, "import", "steam", "completed")
	insertTestGameWithID(t, testDB, 9001, "Metroid Prime")
	insertTestUserGame(t, testDB, "ug-entry", userID, 9001)
	insertImportItem(t, testDB, "ji-entry", "job-ji-entry", userID, "Metroid Prime (Switch)", "ug-entry", true)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-ji-entry/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	items := itemPayloads(t, rec.Body.Bytes())
	if len(items) != 1 {
		t.Fatalf("expected one item, got %d", len(items))
	}
	item := items[0]
	if item["library_entry_id"] != "ug-entry" {
		t.Fatalf("library_entry_id = %v, want ug-entry", item["library_entry_id"])
	}
	if item["library_entry_title"] != "Metroid Prime" {
		t.Fatalf("library_entry_title = %v, want Metroid Prime", item["library_entry_title"])
	}
	if item["source_title"] != "Metroid Prime (Switch)" {
		t.Fatalf("source_title = %v, want the import's own title", item["source_title"])
	}
}

func TestHandleGetJobItemsTitleFollowsARename(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-rename", false)

	insertJob(t, testDB, "job-ji-rename", userID, "import", "steam", "completed")
	insertTestGameWithID(t, testDB, 9002, "Hades")
	insertTestUserGame(t, testDB, "ug-rename", userID, 9002)
	insertImportItem(t, testDB, "ji-rename", "job-ji-rename", userID, "Hades", "ug-rename", true)

	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE games SET title = 'Hades II' WHERE id = 9002`); err != nil {
		t.Fatalf("rename game: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-ji-rename/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	items := itemPayloads(t, rec.Body.Bytes())
	if item := items[0]; item["library_entry_title"] != "Hades II" {
		t.Fatalf("library_entry_title = %v, want the renamed title", item["library_entry_title"])
	}
}

func TestHandleGetJobItemsDeletedEntryHasNoLink(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-deleted", false)

	insertJob(t, testDB, "job-ji-deleted", userID, "import", "steam", "completed")
	insertTestGameWithID(t, testDB, 9003, "Celeste")
	insertTestUserGame(t, testDB, "ug-deleted", userID, 9003)
	insertImportItem(t, testDB, "ji-deleted", "job-ji-deleted", userID, "Celeste", "ug-deleted", true)

	if _, err := testDB.ExecContext(context.Background(),
		`DELETE FROM user_games WHERE id = 'ug-deleted'`); err != nil {
		t.Fatalf("delete library entry: %v", err)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-ji-deleted/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	item := itemPayloads(t, rec.Body.Bytes())[0]
	if item["library_entry_id"] != nil {
		t.Fatalf("library_entry_id = %v, want null for a deleted entry", item["library_entry_id"])
	}
	if item["library_entry_title"] != nil {
		t.Fatalf("library_entry_title = %v, want null for a deleted entry", item["library_entry_title"])
	}
	if item["source_title"] != "Celeste" {
		t.Fatalf("source_title = %v, want the source title kept", item["source_title"])
	}
}

func TestHandleGetJobItemLinksTheLibraryEntry(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-one", false)

	insertJob(t, testDB, "job-ji-one", userID, "import", "steam", "completed")
	insertTestGameWithID(t, testDB, 9004, "Outer Wilds")
	insertTestUserGame(t, testDB, "ug-one", userID, 9004)
	insertImportItem(t, testDB, "ji-one", "job-ji-one", userID, "Outer Wilds", "ug-one", true)

	rec := sessionRequest(t, e, http.MethodGet, "/api/job-items/ji-one", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var item map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
		t.Fatalf("unmarshal item: %v", err)
	}
	if item["library_entry_id"] != "ug-one" || item["library_entry_title"] != "Outer Wilds" {
		t.Fatalf("got id=%v title=%v, want ug-one / Outer Wilds", item["library_entry_id"], item["library_entry_title"])
	}
}

// An item that matched an entry already in the library links to it, like one
// that created its entry.
func TestHandleGetJobItemsLinksAMatchedEntry(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-matched", false)

	insertJob(t, testDB, "job-ji-matched", userID, "import", "csv", "completed")
	insertTestGameWithID(t, testDB, 9005, "Hollow Knight")
	insertTestUserGame(t, testDB, "ug-matched", userID, 9005)
	insertImportItem(t, testDB, "ji-matched", "job-ji-matched", userID, "hollow knight", "ug-matched", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-ji-matched/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	item := itemPayloads(t, rec.Body.Bytes())[0]
	if item["library_entry_id"] != "ug-matched" || item["library_entry_title"] != "Hollow Knight" {
		t.Fatalf("got id=%v title=%v, want ug-matched / Hollow Knight", item["library_entry_id"], item["library_entry_title"])
	}
}

// An open, failed or skipped item wrote nothing to the library, so it names no
// entry, even when the user has the game.
func TestHandleGetJobItemsWithoutAnEntryHaveNoLink(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	userID, token := loginNewUser(t, e, "ji-none", false)

	insertJob(t, testDB, "job-ji-none", userID, "import", "csv", "processing")
	insertTestGameWithID(t, testDB, 9006, "Tunic")
	insertTestUserGame(t, testDB, "ug-none", userID, 9006)
	statuses := []string{"pending", "pending_review", "failed", "skipped"}
	for _, status := range statuses {
		insertJobItem(t, testDB, "ji-"+status, "job-ji-none", userID, "key-"+status, "Tunic", status)
	}

	rec := sessionRequest(t, e, http.MethodGet, "/api/jobs/job-ji-none/items", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	items := itemPayloads(t, rec.Body.Bytes())
	if len(items) != len(statuses) {
		t.Fatalf("got %d items, want %d", len(items), len(statuses))
	}
	for _, item := range items {
		if item["library_entry_id"] != nil || item["library_entry_title"] != nil {
			t.Errorf("%v item: got id=%v title=%v, want null", item["status"], item["library_entry_id"], item["library_entry_title"])
		}
		if item["source_title"] != "Tunic" {
			t.Errorf("%v item: source_title = %v, want Tunic", item["status"], item["source_title"])
		}
	}
}
