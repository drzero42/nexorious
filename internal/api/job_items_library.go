package api

import (
	"context"
	"log/slog"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/logging"
)

// JobItemResponse is a Job item with the library entry its result names. The
// entry's title is read with the item, so it follows a rename; both fields are
// null for an item with no library entry, or whose entry was deleted.
type JobItemResponse struct {
	models.JobItem
	LibraryEntryID    *string `json:"library_entry_id"`
	LibraryEntryTitle *string `json:"library_entry_title"`
}

// withLibraryEntries returns the user's items with their library entries. An
// item whose result cannot be read is returned without one.
func withLibraryEntries(ctx context.Context, db *bun.DB, userID string, items []models.JobItem) ([]JobItemResponse, error) {
	responses := make([]JobItemResponse, len(items))
	entryIDs := make([]string, len(items))
	var named []string
	for i, item := range items {
		responses[i].JobItem = item
		id, err := importer.ResultLibraryEntry(item.Result)
		if err != nil {
			slog.WarnContext(ctx, "job items: read library entry", "job_item_id", item.ID, logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
			continue
		}
		if id != "" {
			entryIDs[i] = id
			named = append(named, id)
		}
	}
	titles, err := jobdiff.EntryTitles(ctx, db, userID, named)
	if err != nil {
		return nil, err
	}
	for i, id := range entryIDs {
		if title, ok := titles[id]; ok {
			responses[i].LibraryEntryID, responses[i].LibraryEntryTitle = &id, &title
		}
	}
	return responses, nil
}
