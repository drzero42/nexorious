package externalgame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/services/matching"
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
	// GameType is IGDB's game type; 0 also when IGDB leaves it empty.
	GameType int16
	// ReleaseYear is the year of its first release; 0 when unknown.
	ReleaseYear int16
	// ParentID, ParentTitle and ParentReleaseYear name the game's parent game
	// (an Episode's season); zero for a game without one.
	ParentID          int32
	ParentTitle       string
	ParentReleaseYear int16
}

// clearStaleStoreIDResult is Seen's SET clause that drops the stored lookup
// result when the game's IGDB store ID changed: it was a result for another
// ID. A sighting without an ID keeps the stored ID, so it changes nothing.
// Kept with Seen's other SET clauses, it ends with a comma.
const clearStaleStoreIDResult = `
			store_id_result = CASE WHEN ` + storeIDChanged + ` THEN NULL ELSE external_games.store_id_result END,
			store_id_igdb_id = CASE WHEN ` + storeIDChanged + ` THEN NULL ELSE external_games.store_id_igdb_id END,
			store_id_igdb_title = CASE WHEN ` + storeIDChanged + ` THEN NULL ELSE external_games.store_id_igdb_title END,
			store_id_igdb_year = CASE WHEN ` + storeIDChanged + ` THEN NULL ELSE external_games.store_id_igdb_year END,`

// storeIDChanged is true in Seen's upsert when the sighting brings an IGDB
// store ID other than the stored one.
const storeIDChanged = `(EXCLUDED.igdb_store_id IS NOT NULL AND external_games.igdb_store_id IS DISTINCT FROM EXCLUDED.igdb_store_id)`

// RecordStoreIDLookup stores a successful lookup of the IGDB store IDs looked
// on the user's games of storefront: per ID, the distinct IGDB games found
// names. An ID missing from found names no game. Every game with a looked ID
// gets its result, decided or not; a game whose ID was not looked keeps its
// own. A failed lookup is not recorded at all, so the stored results stand.
//
// loose is set for a storefront whose Store IDs name products loosely (the
// PlayStation Store's concepts, #2122). There an Episode counts as its parent
// game (the season), and the one game an ID names counts only for a game
// whose own title is close to that game's name: the title search's fuzzy
// score reaches its threshold (closeTitle). For any other game of the ID the
// result is none, and the title search decides. Without loose, the one game
// counts whatever its title.
func RecordStoreIDLookup(ctx context.Context, db bun.IDB, userID, storefront string, looked []string, found map[string][]StoreIDGame, loose bool) error {
	if len(looked) == 0 {
		return nil
	}
	var rows []struct {
		ID          string `bun:"id"`
		Title       string `bun:"title"`
		IGDBStoreID string `bun:"igdb_store_id"`
	}
	if err := db.NewRaw(
		`SELECT id, title, igdb_store_id FROM external_games
		 WHERE user_id = ? AND storefront = ? AND igdb_store_id IN (?)`,
		userID, storefront, bun.List(looked),
	).Scan(ctx, &rows); err != nil {
		return fmt.Errorf("load games of looked store IDs: %w", err)
	}
	for _, r := range rows {
		games := found[r.IGDBStoreID]
		if loose {
			games = seasonsOf(games)
		}
		result := models.StoreIDNone
		var igdbID *int32
		var title *string
		var year *int16
		switch {
		case len(games) == 1 && (!loose || closeTitle(r.Title, games[0].Title)):
			result, igdbID, title = models.StoreIDOne, &games[0].IGDBID, &games[0].Title
			if games[0].ReleaseYear != 0 {
				year = &games[0].ReleaseYear
			}
		case len(games) > 1:
			result = models.StoreIDSeveral
		}
		if _, err := db.NewRaw(`
			UPDATE external_games
			SET store_id_result = ?, store_id_igdb_id = ?, store_id_igdb_title = ?, store_id_igdb_year = ?
			WHERE id = ?`,
			result, igdbID, title, year, r.ID,
		).Exec(ctx); err != nil {
			return fmt.Errorf("record store ID lookup of %s: %w", r.IGDBStoreID, err)
		}
	}
	return nil
}

// closeTitle reports whether a store's title is close enough to the name of
// the game its Store ID names for the ID to count on a loose storefront: the
// title search's fuzzy score of the normalised pair reaches the search's own
// auto-resolve threshold, so case and trademark signs make no difference. Small differences pass ("Galak-Z" and "Galak-Z:
// The Dimensional", "Baldur's Gate 3" and "Baldur's Gate III"); another game
// or a DLC under the same concept does not ("Mafia III" and "Mafia:
// Trilogy").
func closeTitle(storeTitle, igdbName string) bool {
	return matching.FuzzyConfidence(matching.NormalizeTitle(storeTitle), matching.NormalizeTitle(igdbName)) >= matching.AutoResolveThreshold
}

// seasonsOf returns games with each Episode replaced by its parent game,
// distinct by IGDB id: two Episodes of one season name one game. An Episode
// without a parent is left out, so a game is never matched to an Episode.
func seasonsOf(games []StoreIDGame) []StoreIDGame {
	out := make([]StoreIDGame, 0, len(games))
	for _, g := range games {
		if g.GameType == enum.EpisodeGameType {
			if g.ParentID == 0 {
				continue
			}
			g = StoreIDGame{IGDBID: g.ParentID, Title: g.ParentTitle, ReleaseYear: g.ParentReleaseYear}
		}
		if !slices.ContainsFunc(out, func(o StoreIDGame) bool { return o.IGDBID == g.IGDBID }) {
			out = append(out, g)
		}
	}
	return out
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

// StoreLinks returns the stored Store links of the user's games of storefront
// among externalIDs, by External id; a game without one is absent. The
// PlayStation Store's sync reuses a game's stored concept as its Store ID
// instead of resolving it again (#2122).
func StoreLinks(ctx context.Context, db bun.IDB, userID, storefront string, externalIDs []string) (map[string]string, error) {
	out := make(map[string]string)
	if len(externalIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ExternalID string `bun:"external_id"`
		StoreLink  string `bun:"store_link"`
	}
	if err := db.NewRaw(
		`SELECT external_id, store_link FROM external_games
		 WHERE user_id = ? AND storefront = ? AND external_id IN (?) AND store_link IS NOT NULL AND store_link <> ''`,
		userID, storefront, bun.List(externalIDs),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load store links: %w", err)
	}
	for _, r := range rows {
		out[r.ExternalID] = r.StoreLink
	}
	return out, nil
}
