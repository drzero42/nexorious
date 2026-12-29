package externalgame

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/services/matching"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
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
	// VersionParentID is the game IGDB lists this one as a version of (an
	// edition's base game); 0 for a game without one.
	VersionParentID int32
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
// game (the season), and the one game an ID names counts only for a game the
// store's own names for the copy name (namesGame). For any other game of the
// ID the result is none, and the title search decides. Without loose, the one
// game counts whatever its title.
func RecordStoreIDLookup(ctx context.Context, db bun.IDB, userID, storefront string, looked []string, found map[string][]StoreIDGame, loose bool) error {
	if len(looked) == 0 {
		return nil
	}
	var rows []struct {
		ID             string          `bun:"id"`
		Title          string          `bun:"title"`
		IGDBStoreID    string          `bun:"igdb_store_id"`
		SourceMetadata json.RawMessage `bun:"source_metadata"`
	}
	if err := db.NewRaw(
		`SELECT id, title, igdb_store_id, source_metadata FROM external_games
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
		case len(games) == 1 && (!loose || namesGame(storeNames(r.Title, r.SourceMetadata), games[0])):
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

// storeNames returns the names a store gives a copy: its library name, the
// game's title, and the title name and product name a PlayStation Store sync
// stored in its source metadata (#2131), when it has them.
//
// The product name is left out when the title name has every word of it and
// more: the title is then an extra of that product, not the product itself.
// "WipEout Omega Collection Digital art book", granted by "WipEout Omega
// Collection", is not that game.
func storeNames(title string, sourceMetadata json.RawMessage) []string {
	names := []string{title}
	var meta map[string]string
	if len(sourceMetadata) == 0 || json.Unmarshal(sourceMetadata, &meta) != nil {
		return names
	}
	titleName, productName := meta[storefrontadapter.MetaTitleName], meta[storefrontadapter.MetaProductName]
	if titleName != "" {
		names = append(names, titleName)
	}
	extraOfProduct := noExtraWord(productName, titleName) && !noExtraWord(titleName, productName)
	if productName != "" && !extraOfProduct {
		names = append(names, productName)
	}
	return names
}

// namesGame reports whether a loose storefront's names for a copy name g, the
// one game its Store ID names (#2131). A Store ID there groups every edition
// of a game and IGDB pins it to one of them, so the names must tell that the
// copy is that one.
//
// Any name that equals g's title after the title search's normalising is
// enough: case, trademark signs and punctuation the search drops make no
// difference. One name suffices, and a name that differs never rules g out:
// the product name often names a bundle.
//
// Otherwise g counts only as the same game spelt differently: IGDB lists it
// as an original, with no version parent and no parent game, and a name is
// close to its title (closeTitle) and has no word the title lacks
// (noExtraWord). "Alan Wake 2" names "Alan Wake II" and "Galak-Z" names
// "Galak-Z: The Dimensional". "Farming Simulator 19" does not name "Farming
// Simulator 19: Premium Edition", a version of the base game, and "The Art
// of Horizon Zero Dawn" does not name "Horizon Zero Dawn".
func namesGame(names []string, g StoreIDGame) bool {
	title := matching.NormalizeTitle(g.Title)
	for _, n := range names {
		if matching.NormalizeTitle(n) == title {
			return true
		}
	}
	if g.VersionParentID != 0 || g.ParentID != 0 {
		return false
	}
	for _, n := range names {
		if closeTitle(n, g.Title) && noExtraWord(n, g.Title) {
			return true
		}
	}
	return false
}

// closeTitle reports whether a store's name is close to an IGDB game's title:
// the title search's fuzzy score of the normalised pair reaches the search's
// own auto-resolve threshold. A missing subtitle or edition passes, whichever
// side lacks it, so it never decides alone (namesGame).
func closeTitle(storeName, igdbTitle string) bool {
	return matching.FuzzyConfidence(matching.NormalizeTitle(storeName), matching.NormalizeTitle(igdbTitle)) >= matching.AutoResolveThreshold
}

// noExtraWord reports whether every word of a store's name is a word of the
// IGDB game's title, so the name adds nothing the title lacks: no edition, no
// "Art of". The title may have more words, a subtitle.
func noExtraWord(storeName, igdbTitle string) bool {
	in := titleWords(igdbTitle)
	for w := range titleWords(storeName) {
		if !in[w] {
			return false
		}
	}
	return true
}

// reTitleWord matches a word of a normalised title: a run of letters and
// digits, so "1 + 2" and "1+2" are the same two words.
var reTitleWord = regexp.MustCompile(`[\p{L}\p{N}]+`)

// romanNumerals maps a Roman numeral, as a normalised title spells it, to its
// Arabic one: "Baldur's Gate 3" and "Baldur's Gate III" have the same words.
var romanNumerals = map[string]string{
	"i": "1", "ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8", "ix": "9", "x": "10",
	"xi": "11", "xii": "12", "xiii": "13", "xiv": "14", "xv": "15", "xvi": "16", "xvii": "17", "xviii": "18", "xix": "19", "xx": "20",
}

// titleWords returns the words of a title after the title search's
// normalising, a Roman numeral as its Arabic one.
func titleWords(title string) map[string]bool {
	words := make(map[string]bool)
	for _, w := range reTitleWord.FindAllString(matching.NormalizeTitle(title), -1) {
		if arabic, ok := romanNumerals[w]; ok {
			w = arabic
		}
		words[w] = true
	}
	return words
}

// NamesVersion reports whether a store's names for a copy, an External game's
// title and source metadata, say that it is the Version titled version rather
// than its original (#2149): one name has every word the version's title adds
// to the original's. "Borderlands GOTY" names "Borderlands: Game of the Year
// Edition". The word "edition" is not counted: names often leave it out, and
// it tells no Version from another. A title that adds no other word is never
// named: nothing in a name could tell it from the original.
func NamesVersion(title string, sourceMetadata json.RawMessage, version, original string) bool {
	added := titleWords(version)
	delete(added, "edition")
	for w := range titleWords(original) {
		delete(added, w)
	}
	if len(added) == 0 {
		return false
	}
	return slices.ContainsFunc(storeNames(title, sourceMetadata), func(name string) bool {
		words := titleWords(name)
		for w := range added {
			if !words[w] {
				return false
			}
		}
		return true
	})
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
