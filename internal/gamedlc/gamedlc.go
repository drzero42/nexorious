// Package gamedlc owns a game's DLC as a user sees it (#2017): the DLC of a
// game the user has added, and the parent game a DLC belongs to. DLC is a game
// whose IGDB game type counts as DLC (enum.DLCGameTypes);
// games.igdb_parent_game_id links it to its parent.
//
// Everything here is read from the database; no IGDB request is made. DLC the
// user hasn't added is not listed, and a parent no one added is named by the
// title stored when its DLC was fetched (games.igdb_parent_game_title).
package gamedlc

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/enum"
)

// Entry is the user's library entry for a game: in the library or on the
// wishlist.
type Entry struct {
	UserGameID   string          `json:"user_game_id"`
	PlayStatus   enum.PlayStatus `json:"play_status"`
	IsWishlisted bool            `json:"is_wishlisted"`
}

// DLC is one DLC of a game that the user has added.
type DLC struct {
	IgdbID      int32              `json:"igdb_id"`
	Title       string             `json:"title"`
	CoverArtURL *string            `json:"cover_art_url"`
	CoverSource customcover.Source `json:"cover_source"`
	ReleaseDate *string            `json:"release_date"`
	GameType    *int16             `json:"game_type"`
	Library     Entry              `json:"library"`
	// Platforms names the platforms of the user's copies of the DLC, each
	// once and in name order; it is empty for a DLC on the wishlist.
	Platforms []string `json:"platforms"`
}

// Parent is the game a DLC belongs to, with the user's entry for it when
// there is one. Title is nil when nothing names the parent.
type Parent struct {
	IgdbID  int32   `json:"igdb_id"`
	Title   *string `json:"title"`
	Library *Entry  `json:"library"`
}

// Related is a game's DLC that the user has added and, for a DLC, its parent.
// HasDLC is whether IGDB listed any DLC of the game when it was last fetched;
// it is false for a game not fetched since that was first recorded.
type Related struct {
	Parent *Parent `json:"parent"`
	DLC    []DLC   `json:"dlc"`
	HasDLC bool    `json:"has_dlc"`
}

// gameRow is the game of the user game asked about.
type gameRow struct {
	ID          int32   `bun:"id"`
	Type        *int16  `bun:"igdb_game_type"`
	ParentID    *int32  `bun:"igdb_parent_game_id"`
	ParentTitle *string `bun:"igdb_parent_game_title"`
	HasDLC      bool    `bun:"has_dlc"`
}

// dlcRow is one of the user's entries for a DLC of the game asked about.
type dlcRow struct {
	UserGameID   string             `bun:"user_game_id"`
	PlayStatus   string             `bun:"play_status"`
	IsWishlisted bool               `bun:"is_wishlisted"`
	GameID       int32              `bun:"game_id"`
	Title        string             `bun:"title"`
	CoverArtURL  *string            `bun:"cover_art_url"`
	CoverSource  customcover.Source `bun:"cover_source"`
	ReleaseDate  *time.Time         `bun:"release_date"`
	GameType     *int16             `bun:"igdb_game_type"`
	Platforms    []string           `bun:"platforms,array"`
}

// parentRow is the parent game's own games row and the user's entry for it;
// every column is nil when neither exists.
type parentRow struct {
	Title        *string `bun:"title"`
	UserGameID   *string `bun:"user_game_id"`
	PlayStatus   *string `bun:"play_status"`
	IsWishlisted *bool   `bun:"is_wishlisted"`
}

// ForUserGame returns the DLC and parent of the game of userID's user game
// userGameID. It returns sql.ErrNoRows when the user has no such user game.
func ForUserGame(ctx context.Context, db bun.IDB, userID, userGameID string) (Related, error) {
	var g gameRow
	if err := db.NewRaw(
		`SELECT g.id, g.igdb_game_type, g.igdb_parent_game_id, g.igdb_parent_game_title,
		        COALESCE(g.igdb_has_dlc, false) AS has_dlc
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.id = ? AND ug.user_id = ?`, userGameID, userID,
	).Scan(ctx, &g); err != nil {
		return Related{}, err
	}

	var rows []dlcRow
	if err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.play_status, ug.is_wishlisted, g.id AS game_id, g.title,
		        `+customcover.Columns+`, g.release_date, g.igdb_game_type,
		        ARRAY(SELECT DISTINCT ugp.platform FROM user_game_platforms ugp
		              WHERE ugp.user_game_id = ug.id ORDER BY ugp.platform) AS platforms
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ? AND g.igdb_parent_game_id = ? AND g.igdb_game_type IN (?)
		 ORDER BY g.release_date NULLS LAST, g.title, g.id`,
		userID, g.ID, bun.List(enum.DLCGameTypes),
	).Scan(ctx, &rows); err != nil {
		return Related{}, fmt.Errorf("load DLC of game %d: %w", g.ID, err)
	}
	out := Related{DLC: make([]DLC, 0, len(rows)), HasDLC: g.HasDLC}
	for _, r := range rows {
		out.DLC = append(out.DLC, DLC{
			IgdbID: r.GameID, Title: r.Title, CoverArtURL: r.CoverArtURL, CoverSource: r.CoverSource,
			ReleaseDate: isoDate(r.ReleaseDate), GameType: r.GameType,
			Library:   Entry{UserGameID: r.UserGameID, PlayStatus: enum.PlayStatus(r.PlayStatus), IsWishlisted: r.IsWishlisted},
			Platforms: append([]string{}, r.Platforms...),
		})
	}

	if g.ParentID != nil && g.Type != nil && enum.IsDLCGameType(*g.Type) {
		p, err := parent(ctx, db, userID, *g.ParentID, g.ParentTitle)
		if err != nil {
			return Related{}, err
		}
		out.Parent = p
	}
	return out, nil
}

// parent returns the parent game id, named by its own games row or else by
// storedTitle, with userID's entry for it.
func parent(ctx context.Context, db bun.IDB, userID string, id int32, storedTitle *string) (*Parent, error) {
	var r parentRow
	if err := db.NewRaw(
		`SELECT (SELECT title FROM games WHERE id = ?) AS title,
		        ug.id AS user_game_id, ug.play_status, ug.is_wishlisted
		 FROM (SELECT 1) one
		 LEFT JOIN user_games ug ON ug.game_id = ? AND ug.user_id = ?`,
		id, id, userID,
	).Scan(ctx, &r); err != nil {
		return nil, fmt.Errorf("load parent game %d: %w", id, err)
	}
	p := &Parent{IgdbID: id, Title: storedTitle}
	if r.Title != nil {
		p.Title = r.Title
	}
	if r.UserGameID != nil {
		p.Library = &Entry{UserGameID: *r.UserGameID, PlayStatus: enum.PlayStatus(*r.PlayStatus), IsWishlisted: *r.IsWishlisted}
	}
	return p, nil
}

func isoDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}
