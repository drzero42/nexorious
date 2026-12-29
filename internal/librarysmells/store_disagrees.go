package librarysmells

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/externalgame"
)

const storeDisagreesWithMatchID = "store-disagrees-with-match"

// storeDisagreesWithMatchCheck flags each matched storefront entry whose
// Store ID, by the sync's stored lookup, names one other IGDB game, another
// Version of the matched game included (#2124). Only an entry matched to a
// Version of the store's game that the store's own names name is left out
// (namedVersions). A Store ID can be wrong or stale, so the Check only asks:
// it has no Apply, and the SPA confirms the store's game with a Rematch of the
// entry alone.
var storeDisagreesWithMatchCheck = Check{
	ID:                 storeDisagreesWithMatchID,
	Title:              "Matched to another game than its store",
	Description:        "This storefront entry is matched to another game than the one its store's ID names.",
	Tier:               TierInconsistency,
	PerStorefrontEntry: true,
	Detect:             detectStoreDisagreesWithMatch,
}

// entryColumns are a StorefrontEntry's columns, from external_games eg,
// storefronts sf and the matched game's games row g.
const entryColumns = `eg.id AS external_game_id, eg.storefront, sf.display_name AS storefront_name,
	eg.title AS external_title, EXTRACT(YEAR FROM g.release_date)::smallint AS matched_year,
	eg.store_id_igdb_id AS store_igdb_id, eg.store_id_igdb_title AS store_igdb_title,
	eg.store_id_igdb_year AS store_igdb_year`

// disagreeingEntries selects the user's matched entries whose stored Store ID
// lookup names one other game, with the user game of the match, leaving out
// the entries of its second argument, namedVersions. Ignores are not applied.
const disagreeingEntries = `
	SELECT ug.id AS user_game_id, ug.game_id, g.title, ` + customcover.Columns + `, ` + entryColumns + `
	FROM external_games eg
	JOIN user_games ug ON ug.user_id = eg.user_id AND ug.game_id = eg.resolved_igdb_id
	JOIN games g ON g.id = ug.game_id
	JOIN storefronts sf ON sf.name = eg.storefront
	WHERE eg.user_id = ?
	  AND eg.id <> ALL(?::text[])
	  AND eg.state = 'matched'
	  AND eg.store_id_result = 'one'
	  AND eg.store_id_igdb_id <> eg.resolved_igdb_id`

// namedVersions returns the ids of the user's entries that are rightly matched
// to another game than the one their Store ID names (#2149): that game is the
// stored original of the matched one, and the store's own names for the copy
// say it is the matched Version. IGDB often links a Store ID to the original
// although the product is a Version of it.
func namedVersions(ctx context.Context, db bun.IDB, userID string) ([]string, error) {
	var rows []struct {
		ID             string          `bun:"id"`
		Title          string          `bun:"title"`
		SourceMetadata json.RawMessage `bun:"source_metadata"`
		MatchedTitle   string          `bun:"matched_title"`
		StoreIGDBTitle string          `bun:"store_igdb_title"`
	}
	if err := db.NewRaw(
		`SELECT eg.id, eg.title, eg.source_metadata, g.title AS matched_title, eg.store_id_igdb_title AS store_igdb_title
		 FROM external_games eg
		 JOIN games g ON g.id = eg.resolved_igdb_id
		 WHERE eg.user_id = ?
		   AND eg.store_id_result = 'one'
		   AND eg.store_id_igdb_id = g.igdb_original_game_id
		   AND eg.store_id_igdb_title IS NOT NULL`,
		userID,
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load entries matched to a version of their store's game: %w", err)
	}
	var ids []string
	for _, r := range rows {
		if externalgame.NamesVersion(r.Title, r.SourceMetadata, r.MatchedTitle, r.StoreIGDBTitle) {
			ids = append(ids, r.ID)
		}
	}
	return ids, nil
}

// detectStoreDisagreesWithMatch lists the disagreeing entries, one row each,
// leaving out an entry Ignored for the store's game it names now.
func detectStoreDisagreesWithMatch(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	named, err := namedVersions(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	var items []FlaggedItem
	err = db.NewRaw(
		`SELECT d.* FROM (`+disagreeingEntries+`) d
		 WHERE NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ? AND si.check_id = ?
		                     AND si.external_game_id = d.external_game_id
		                     AND si.store_igdb_id = d.store_igdb_id)
		 ORDER BY d.title, d.storefront_name, d.external_game_id`,
		userID, idArray(named), userID, storeDisagreesWithMatchID,
	).Scan(ctx, &items)
	return items, err
}
