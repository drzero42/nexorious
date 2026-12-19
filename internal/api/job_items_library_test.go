package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/uptrace/bun"
)

// insertImportItem inserts a completed import item whose result records the
// library entry it wrote, the way internal/worker/tasks/import_item.go does.
func insertImportItem(t *testing.T, db *bun.DB, id, jobID, userID, sourceTitle, entryID string) {
	t.Helper()
	result := fmt.Sprintf(`{"game_id": 1, "user_game_id": %q}`, entryID)
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, status, result, created_at)
		 VALUES (?, ?, ?, ?, ?, 'completed', ?::jsonb, now())`,
		id, jobID, userID, "key-"+id, sourceTitle, result,
	)
	if err != nil {
		t.Fatalf("insertImportItem: %v", err)
	}
}

// insertLibraryGame inserts a game row and a library entry that points at it.
func insertLibraryGame(t *testing.T, db *bun.DB, gameID int, title, entryID, userID string) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(),
		`INSERT INTO games (id, title) VALUES (?, ?)`, gameID, title); err != nil {
		t.Fatalf("insert game: %v", err)
	}
	if _, err := db.ExecContext(context.Background(),
		`INSERT INTO user_games (id, user_id, game_id) VALUES (?, ?, ?)`, entryID, userID, gameID); err != nil {
		t.Fatalf("insert library entry: %v", err)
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
	insertLibraryGame(t, testDB, 9001, "Metroid Prime", "ug-entry", userID)
	insertImportItem(t, testDB, "ji-entry", "job-ji-entry", userID, "Metroid Prime (Switch)", "ug-entry")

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
	insertLibraryGame(t, testDB, 9002, "Hades", "ug-rename", userID)
	insertImportItem(t, testDB, "ji-rename", "job-ji-rename", userID, "Hades", "ug-rename")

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
	insertLibraryGame(t, testDB, 9003, "Celeste", "ug-deleted", userID)
	insertImportItem(t, testDB, "ji-deleted", "job-ji-deleted", userID, "Celeste", "ug-deleted")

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
	insertLibraryGame(t, testDB, 9004, "Outer Wilds", "ug-one", userID)
	insertImportItem(t, testDB, "ji-one", "job-ji-one", userID, "Outer Wilds", "ug-one")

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
