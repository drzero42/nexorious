package importer

import (
	"encoding/json"
	"fmt"

	"github.com/uptrace/bun"
)

// ItemResult is what a completed game item records as its result: the library
// entry it created or matched.
type ItemResult struct {
	GameID        int32  `json:"game_id"`
	UserGameID    string `json:"user_game_id"`
	IsNewAddition bool   `json:"is_new_addition"`
	AlreadyExists bool   `json:"already_exists"`
	// RestoredListings is how many Listings the item restored, nil when it
	// carried no price tracking.
	RestoredListings *int `json:"restored_listings,omitempty"`
}

// ResultLibraryEntry returns the id of the library entry a Job item's result
// names, or an empty string when it names none: only a completed game item of
// an Import records one.
func ResultLibraryEntry(result json.RawMessage) (string, error) {
	if len(result) == 0 {
		return "", nil
	}
	var r struct {
		UserGameID string `json:"user_game_id"`
	}
	if err := json.Unmarshal(result, &r); err != nil {
		return "", fmt.Errorf("parse item result: %w", err)
	}
	return r.UserGameID, nil
}

// RestoredListingsOnly narrows a query on job_items to the items that restored
// Listings.
func RestoredListingsOnly(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Where("(result->>'restored_listings')::int > 0")
}
