package librarysmells

import (
	"context"
	"errors"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// ErrNotPerStorefrontEntry refuses storefront entries for a Check that flags
// games: its Ignores are by user game only.
var ErrNotPerStorefrontEntry = errors.New("this check flags games, not storefront entries")

// Targets names what an Ignore or Restore acts on. A Check that flags games
// takes UserGameIDs only. A PerStorefrontEntry Check takes either: an
// External game id is that entry, a user game id every entry of that game.
type Targets struct {
	UserGameIDs     []string
	ExternalGameIDs []string
}

// IgnoredItem is one Ignore of a Check, as the ignored list shows it. An
// Ignore of a PerStorefrontEntry Check fills the entry's fields.
type IgnoredItem struct {
	UserGameID string `bun:"user_game_id" json:"user_game_id"`
	Title      string `bun:"title"        json:"title"`
	CreatedAt  string `bun:"created_at"   json:"created_at"`

	ExternalGameID *string `bun:"external_game_id" json:"external_game_id,omitempty"`
	Storefront     *string `bun:"storefront"       json:"storefront,omitempty"`
	StorefrontName *string `bun:"storefront_name"  json:"storefront_name,omitempty"`
	ExternalTitle  *string `bun:"external_title"   json:"external_title,omitempty"`
	StoreIGDBID    *int32  `bun:"store_igdb_id"    json:"store_igdb_id,omitempty"`
	StoreIGDBTitle *string `bun:"store_igdb_title" json:"store_igdb_title,omitempty"`
}

func idArray(ids []string) any {
	if ids == nil {
		ids = []string{}
	}
	return pgdialect.Array(ids)
}

// Ignore hides targets from check for userID and returns how many Ignores it
// added or renewed; a target that is not the user's, or already ignored, is
// left alone.
//
// An Ignore of a game covers that game for good. An Ignore of a
// PerStorefrontEntry Check covers one currently flagged entry for the store's
// game its Store ID names now: once a sync stores another game, the entry is
// flagged again, and ignoring it again covers the new game.
func Ignore(ctx context.Context, db bun.IDB, userID string, check Check, t Targets) (int, error) {
	var (
		res sqlResult
		err error
	)
	if check.PerStorefrontEntry {
		res, err = db.NewRaw(
			`INSERT INTO smell_ignores (id, user_id, user_game_id, check_id, external_game_id, store_igdb_id)
			 SELECT gen_random_uuid()::text, ?, d.user_game_id, ?, d.external_game_id, d.store_igdb_id
			 FROM (`+disagreeingEntries+`) d
			 WHERE d.external_game_id = ANY(?::text[]) OR d.user_game_id = ANY(?::text[])
			 ON CONFLICT (user_id, external_game_id, check_id) WHERE external_game_id IS NOT NULL
			 DO UPDATE SET store_igdb_id = EXCLUDED.store_igdb_id, user_game_id = EXCLUDED.user_game_id,
			               created_at = now()
			 WHERE smell_ignores.store_igdb_id IS DISTINCT FROM EXCLUDED.store_igdb_id`,
			userID, check.ID, userID, idArray(t.ExternalGameIDs), idArray(t.UserGameIDs),
		).Exec(ctx)
	} else {
		if len(t.ExternalGameIDs) > 0 {
			return 0, ErrNotPerStorefrontEntry
		}
		res, err = db.NewRaw(
			`INSERT INTO smell_ignores (id, user_id, user_game_id, check_id)
			 SELECT gen_random_uuid()::text, ?, ug.id, ?
			 FROM user_games ug WHERE ug.user_id = ? AND ug.id = ANY(?::text[])
			 ON CONFLICT (user_id, user_game_id, check_id) WHERE external_game_id IS NULL DO NOTHING`,
			userID, check.ID, userID, idArray(t.UserGameIDs),
		).Exec(ctx)
	}
	return rowsAffected(res, err)
}

// Restore removes userID's Ignores of check for targets and returns how many
// it removed.
func Restore(ctx context.Context, db bun.IDB, userID string, check Check, t Targets) (int, error) {
	if !check.PerStorefrontEntry && len(t.ExternalGameIDs) > 0 {
		return 0, ErrNotPerStorefrontEntry
	}
	res, err := db.NewRaw(
		`DELETE FROM smell_ignores
		 WHERE user_id = ? AND check_id = ?
		   AND (user_game_id = ANY(?::text[]) OR external_game_id = ANY(?::text[]))`,
		userID, check.ID, idArray(t.UserGameIDs), idArray(t.ExternalGameIDs),
	).Exec(ctx)
	return rowsAffected(res, err)
}

// ListIgnored returns userID's Ignores of check, newest first. An Ignore of a
// PerStorefrontEntry Check that has lapsed (its store names another game now)
// is left out.
func ListIgnored(ctx context.Context, db bun.IDB, userID string, check Check) ([]IgnoredItem, error) {
	var items []IgnoredItem
	var err error
	if check.PerStorefrontEntry {
		err = db.NewRaw(
			`SELECT si.user_game_id, g.title, si.created_at::text AS created_at,
			        eg.id AS external_game_id, eg.storefront, sf.display_name AS storefront_name,
			        eg.title AS external_title,
			        eg.store_id_igdb_id AS store_igdb_id, eg.store_id_igdb_title AS store_igdb_title
			 FROM smell_ignores si
			 JOIN external_games eg ON eg.id = si.external_game_id AND eg.store_id_igdb_id = si.store_igdb_id
			 JOIN storefronts sf ON sf.name = eg.storefront
			 JOIN user_games ug ON ug.id = si.user_game_id
			 JOIN games g ON g.id = ug.game_id
			 WHERE si.user_id = ? AND si.check_id = ?
			 ORDER BY si.created_at DESC, si.external_game_id`,
			userID, check.ID,
		).Scan(ctx, &items)
	} else {
		err = db.NewRaw(
			`SELECT si.user_game_id, g.title, si.created_at::text AS created_at
			 FROM smell_ignores si
			 JOIN user_games ug ON ug.id = si.user_game_id
			 JOIN games g ON g.id = ug.game_id
			 WHERE si.user_id = ? AND si.check_id = ?
			 ORDER BY si.created_at DESC, si.user_game_id`,
			userID, check.ID,
		).Scan(ctx, &items)
	}
	if items == nil {
		items = []IgnoredItem{}
	}
	return items, err
}

type sqlResult interface{ RowsAffected() (int64, error) }

func rowsAffected(res sqlResult, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
