package api

import (
	"context"
	"encoding/json"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
)

// JobItemResponse is a Job item with the library entry its result names. The
// entry's title is read with the item, so it follows a rename and disappears
// with the entry; an item with no library entry keeps only its source title.
type JobItemResponse struct {
	models.JobItem
	LibraryEntryID    *string `json:"library_entry_id"`
	LibraryEntryTitle *string `json:"library_entry_title"`
}

// libraryEntryTitle is a library entry's current title: the game's title, the
// way a Job Diff line reads it (internal/jobdiff, lines.go).
type libraryEntryTitle struct {
	UserGameID string `bun:"user_game_id"`
	Title      string `bun:"title"`
}

// resultLibraryEntryID is the library entry an item's result records, if any.
func resultLibraryEntryID(result json.RawMessage) string {
	if len(result) == 0 {
		return ""
	}
	var fields struct {
		UserGameID string `json:"user_game_id"`
	}
	if err := json.Unmarshal(result, &fields); err != nil {
		return ""
	}
	return fields.UserGameID
}

// withLibraryEntries fills in each item's library entry id and title. Items
// with no entry, or whose entry was deleted, keep both fields nil.
func withLibraryEntries(
	ctx context.Context, db *bun.DB, items []models.JobItem,
) ([]JobItemResponse, error) {
	responses := make([]JobItemResponse, len(items))
	entryOf := make([]string, len(items))
	idsByUser := make(map[string][]string, len(items))
	for index, item := range items {
		responses[index] = JobItemResponse{JobItem: item}
		entryOf[index] = resultLibraryEntryID(item.Result)
		if entryOf[index] != "" {
			idsByUser[item.UserID] = append(idsByUser[item.UserID], entryOf[index])
		}
	}

	titles := make(map[string]string, len(items))
	for userID, ids := range idsByUser {
		var rows []libraryEntryTitle
		if err := db.NewRaw(
			`SELECT ug.id AS user_game_id, g.title
			   FROM user_games ug
			   JOIN games g ON g.id = ug.game_id
			  WHERE ug.user_id = ? AND ug.id IN (?)`,
			userID, bun.List(ids),
		).Scan(ctx, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			titles[row.UserGameID] = row.Title
		}
	}

	for index := range responses {
		title, ok := titles[entryOf[index]]
		if !ok || title == "" {
			continue
		}
		entryID := entryOf[index]
		responses[index].LibraryEntryID = &entryID
		responses[index].LibraryEntryTitle = &title
	}
	return responses, nil
}
