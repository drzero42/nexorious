package externalgame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/igdbgame"
)

// Store-ID matching (#2121): a sync looks up each game's IGDB store ID
// (igdb_store_id) in IGDB's store records and stores what they say on the
// game: one IGDB game, no game, or several. A game without a decision whose
// stored result names one game is matched to it (MatchByStoreID) before it
// would take a same-title game's decision (ADR 0008).

// ErrNoStoreIDMatch: the game's stored lookup result names no single IGDB
// game (no game, several, or never looked up), so it cannot be matched by
// its store ID.
var ErrNoStoreIDMatch = errors.New("external game's store ID names no single IGDB game")

// StoreIDGame is an IGDB game a store record names.
type StoreIDGame struct {
	IGDBID int32
	Title  string
}

// clearStaleStoreIDResult is Seen's SET clause that drops the stored lookup
// result when the game's IGDB store ID changed: it was a result for another
// ID. Kept with Seen's other SET clauses, it ends with a comma.
const clearStaleStoreIDResult = `
			store_id_result = CASE WHEN external_games.igdb_store_id IS DISTINCT FROM EXCLUDED.igdb_store_id THEN NULL ELSE external_games.store_id_result END,
			store_id_igdb_id = CASE WHEN external_games.igdb_store_id IS DISTINCT FROM EXCLUDED.igdb_store_id THEN NULL ELSE external_games.store_id_igdb_id END,
			store_id_igdb_title = CASE WHEN external_games.igdb_store_id IS DISTINCT FROM EXCLUDED.igdb_store_id THEN NULL ELSE external_games.store_id_igdb_title END,`

// RecordStoreIDLookup stores a successful lookup of the IGDB store IDs looked
// on the user's games of storefront: per ID, the distinct IGDB games found
// names. An ID missing from found names no game. Every game with a looked ID
// gets its result, decided or not; a game whose ID was not looked keeps its
// own. A failed lookup is not recorded at all, so the stored results stand.
func RecordStoreIDLookup(ctx context.Context, db bun.IDB, userID, storefront string, looked []string, found map[string][]StoreIDGame) error {
	for _, uid := range looked {
		result := models.StoreIDNone
		var igdbID *int32
		var title *string
		switch games := found[uid]; {
		case len(games) == 1:
			result, igdbID, title = models.StoreIDOne, &games[0].IGDBID, &games[0].Title
		case len(games) > 1:
			result = models.StoreIDSeveral
		}
		if _, err := db.NewRaw(`
			UPDATE external_games
			SET store_id_result = ?, store_id_igdb_id = ?, store_id_igdb_title = ?
			WHERE user_id = ? AND storefront = ? AND igdb_store_id = ?`,
			result, igdbID, title, userID, storefront, uid,
		).Exec(ctx); err != nil {
			return fmt.Errorf("record store ID lookup of %s: %w", uid, err)
		}
	}
	return nil
}

// MatchByStoreID matches the External game id to the IGDB game its stored
// lookup result names, as IGDB records it, whatever its type: no version is
// followed to its original. Unlike AutoMatch it takes no same-title game's
// decision first: a store-ID match comes before precedent (ADR 0008). A games
// row it creates takes the IGDB title.
//
// It returns the match it wrote, nil when the game has a decision (a Match or
// Skip that committed meanwhile wins), or ErrNoStoreIDMatch when the stored
// result names no single game. It locks the game's row, so run it in a
// transaction.
func MatchByStoreID(ctx context.Context, db bun.IDB, id string) (*int32, error) {
	var row struct {
		Resolved  *int32                `bun:"resolved_igdb_id"`
		IsSkipped bool                  `bun:"is_skipped"`
		Result    *models.StoreIDResult `bun:"store_id_result"`
		IGDBID    *int32                `bun:"store_id_igdb_id"`
		Title     *string               `bun:"store_id_igdb_title"`
	}
	if err := db.NewRaw(
		`SELECT resolved_igdb_id, is_skipped, store_id_result, store_id_igdb_id, store_id_igdb_title
		 FROM external_games WHERE id = ? FOR UPDATE`, id,
	).Scan(ctx, &row); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("lock external game: %w", err)
	}
	if row.Resolved != nil || row.IsSkipped {
		return nil, nil
	}
	if row.Result == nil || *row.Result != models.StoreIDOne || row.IGDBID == nil || row.Title == nil {
		return nil, ErrNoStoreIDMatch
	}
	if err := igdbgame.EnsureStub(ctx, db, *row.IGDBID, *row.Title); err != nil {
		return nil, err
	}
	if _, err := db.NewRaw(
		`UPDATE external_games SET resolved_igdb_id = ?, failed_at = NULL, updated_at = now() WHERE id = ?`,
		*row.IGDBID, id,
	).Exec(ctx); err != nil {
		return nil, fmt.Errorf("match external_game by store ID: %w", err)
	}
	return row.IGDBID, nil
}
