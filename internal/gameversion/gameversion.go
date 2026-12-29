// Package gameversion owns a game's Versions as a user sees them (#2018):
// the IGDB games that are one game (editions, ports, re-releases), how the
// library lists them once, and what a game's page says about its versions,
// remakes and remasters.
//
// Every games row stores the game it is a version of
// (games.igdb_original_game_id, filled in by the IGDB fetch with
// enum.NextVersionStep) and how many steps away it is. Two of the user's
// games are versions of one game when they share that original; a game whose
// original is not known yet is a game of its own. A remake or remaster is
// always a game of its own, and games.igdb_remake_of_game_id is the original
// of the game it remakes.
//
// Everything here is read from the database; no IGDB request is made.
package gameversion

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/filter"
)

// originalOf is the original of the games row aliased alias.
func originalOf(alias string) string {
	return "COALESCE(" + alias + ".igdb_original_game_id, " + alias + ".id)"
}

// ApplyOnePerGame narrows the user games fb matches (userID's, from
// user_games AS ug) to one per game: among the matching versions of each
// game, the one nearest the original, then the earliest released, then the
// lowest game id. Call it after every other filter is applied to fb, as
// those choose the versions a game can be listed by.
func ApplyOnePerGame(db bun.IDB, fb *filter.FilterBuilder, userID string) {
	matched := fb.Apply(db.NewSelect().
		TableExpr("user_games AS ug").
		ColumnExpr("ug.id").
		Where("ug.user_id = ?", userID))
	listed := db.NewSelect().
		TableExpr("user_games AS lu").
		Join("JOIN games AS lg ON lg.id = lu.game_id").
		ColumnExpr("DISTINCT ON ("+originalOf("lg")+") lu.id").
		Where("lu.id IN (?)", matched).
		OrderExpr(originalOf("lg") + ", COALESCE(lg.igdb_version_steps, 0), lg.release_date NULLS LAST, lg.id")
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("ug.id IN (?)", listed)
	})
}

// CountVersions returns, for each of userGameIDs, how many versions of its
// game its user has on the same side of the library: in the library, or on
// the wishlist. An id that is not a user game is left out.
func CountVersions(ctx context.Context, db bun.IDB, userGameIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(userGameIDs))
	if len(userGameIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    string `bun:"id"`
		Count int    `bun:"versions"`
	}
	if err := db.NewRaw(
		`SELECT ug.id,
		        (SELECT count(*) FROM user_games AS vu JOIN games AS vg ON vg.id = vu.game_id
		         WHERE vu.user_id = ug.user_id AND vu.is_wishlisted = ug.is_wishlisted
		           AND `+originalOf("vg")+` = `+originalOf("g")+`) AS versions
		 FROM user_games AS ug JOIN games AS g ON g.id = ug.game_id
		 WHERE ug.id IN (?)`, bun.List(userGameIDs),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("count versions: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = r.Count
	}
	return out, nil
}

// Platform is one platform of a user's copy of a game, and its storefront.
type Platform struct {
	Platform   string  `json:"platform"`
	Storefront *string `json:"storefront"`
}

// Entry is one of the user's games in the library, as a game's page lists it.
type Entry struct {
	UserGameID  string             `json:"user_game_id"`
	IgdbID      int32              `json:"igdb_id"`
	Title       string             `json:"title"`
	CoverArtURL *string            `json:"cover_art_url"`
	CoverSource customcover.Source `json:"cover_source"`
	ReleaseDate *string            `json:"release_date"`
	GameType    *int16             `json:"game_type"`
	PlayStatus  enum.PlayStatus    `json:"play_status"`
	Platforms   []Platform         `json:"platforms"`
}

// RemakeOf is the game a remake or remaster remakes: the user's versions of
// it, or when they have none, the game IGDB names as its parent, by the title
// and slug stored when the remake was fetched (nil when none was).
type RemakeOf struct {
	GameType int16   `json:"game_type"`
	Versions []Entry `json:"versions"`
	Title    *string `json:"title"`
	IgdbSlug *string `json:"igdb_slug"`
}

// Related is what a game's page shows about its versions: the user's other
// versions of the game, their remakes and remasters of it, and for a remake
// or remaster, the game it remakes.
type Related struct {
	OtherVersions []Entry   `json:"other_versions"`
	Remakes       []Entry   `json:"remakes"`
	RemakeOf      *RemakeOf `json:"remake_of"`
}

// gameRow is the game of the user game asked about.
type gameRow struct {
	ID          int32   `bun:"id"`
	Original    int32   `bun:"original"`
	Type        *int16  `bun:"igdb_game_type"`
	RemakeOf    *int32  `bun:"igdb_remake_of_game_id"`
	ParentID    *int32  `bun:"igdb_parent_game_id"`
	ParentTitle *string `bun:"igdb_parent_game_title"`
	ParentSlug  *string `bun:"igdb_parent_game_slug"`
}

// entryRow is one of the user's games in an Entry list.
type entryRow struct {
	UserGameID  string             `bun:"user_game_id"`
	PlayStatus  string             `bun:"play_status"`
	GameID      int32              `bun:"game_id"`
	Title       string             `bun:"title"`
	CoverArtURL *string            `bun:"cover_art_url"`
	CoverSource customcover.Source `bun:"cover_source"`
	ReleaseDate *time.Time         `bun:"release_date"`
	GameType    *int16             `bun:"igdb_game_type"`
	Platforms   []string           `bun:"platforms,array"`
	Storefronts []string           `bun:"storefronts,array"`
}

// ForUserGame returns what the page of userID's user game userGameID shows
// about its versions. Only games in the library are listed, not the wishlist.
// It returns sql.ErrNoRows when the user has no such user game.
func ForUserGame(ctx context.Context, db bun.IDB, userID, userGameID string) (Related, error) {
	var g gameRow
	if err := db.NewRaw(
		`SELECT g.id, `+originalOf("g")+` AS original, g.igdb_game_type, g.igdb_remake_of_game_id,
		        g.igdb_parent_game_id, g.igdb_parent_game_title, g.igdb_parent_game_slug
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.id = ? AND ug.user_id = ?`, userGameID, userID,
	).Scan(ctx, &g); err != nil {
		return Related{}, err
	}

	var out Related
	var err error
	if out.OtherVersions, err = entries(ctx, db, userID,
		originalOf("g")+` = ? AND g.id <> ?`, g.Original, g.ID); err != nil {
		return Related{}, fmt.Errorf("load versions of game %d: %w", g.ID, err)
	}
	if out.Remakes, err = entries(ctx, db, userID,
		`g.igdb_game_type IN (?) AND g.igdb_remake_of_game_id = ? AND g.id <> ?`,
		bun.List(enum.RemakeGameTypes), g.Original, g.ID); err != nil {
		return Related{}, fmt.Errorf("load remakes of game %d: %w", g.ID, err)
	}

	if g.Type == nil || !enum.IsRemakeGameType(*g.Type) {
		return out, nil
	}
	ro := &RemakeOf{GameType: *g.Type, Versions: []Entry{}}
	// A remake fetched before its original's steps could be followed still
	// names its parent.
	remade := g.RemakeOf
	if remade == nil {
		remade = g.ParentID
	}
	if remade != nil {
		// The parent itself may be a version, so it matches by its own id too.
		if ro.Versions, err = entries(ctx, db, userID, `(`+originalOf("g")+` = ? OR g.id = ?)`, *remade, *remade); err != nil {
			return Related{}, fmt.Errorf("load what game %d remakes: %w", g.ID, err)
		}
	}
	if len(ro.Versions) == 0 {
		ro.Title, ro.IgdbSlug = g.ParentTitle, g.ParentSlug
	}
	out.RemakeOf = ro
	return out, nil
}

// entries lists userID's games in the library whose games row g matches
// where, oldest release first.
func entries(ctx context.Context, db bun.IDB, userID, where string, args ...any) ([]Entry, error) {
	var rows []entryRow
	if err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.play_status, g.id AS game_id, g.title, `+customcover.Columns+`,
		        g.release_date, g.igdb_game_type,
		        ARRAY(SELECT ugp.platform FROM user_game_platforms ugp
		              WHERE ugp.user_game_id = ug.id ORDER BY ugp.platform, ugp.storefront NULLS LAST, ugp.id) AS platforms,
		        ARRAY(SELECT COALESCE(ugp.storefront, '') FROM user_game_platforms ugp
		              WHERE ugp.user_game_id = ug.id ORDER BY ugp.platform, ugp.storefront NULLS LAST, ugp.id) AS storefronts
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ? AND NOT ug.is_wishlisted AND `+where+`
		 ORDER BY g.release_date NULLS LAST, g.title, g.id`,
		append([]any{userID}, args...)...,
	).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e := Entry{
			UserGameID: r.UserGameID, IgdbID: r.GameID, Title: r.Title, CoverArtURL: r.CoverArtURL, CoverSource: r.CoverSource,
			ReleaseDate: isoDate(r.ReleaseDate), GameType: r.GameType,
			PlayStatus: enum.PlayStatus(r.PlayStatus), Platforms: make([]Platform, len(r.Platforms)),
		}
		for i, p := range r.Platforms {
			e.Platforms[i] = Platform{Platform: p}
			if sf := r.Storefronts[i]; sf != "" {
				e.Platforms[i].Storefront = &sf
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func isoDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}
