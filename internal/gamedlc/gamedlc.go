// Package gamedlc owns a game's DLC as a user sees it (#2017): the DLC IGDB
// links to a game, which of them are in the user's library, and the parent
// game a DLC belongs to. DLC is a game whose IGDB game type counts as DLC
// (enum.DLCGameTypes); games.igdb_parent_game_id links it to its parent.
//
// IGDB is the source of a game's full DLC list. Without IGDB, or when IGDB
// fails, the list is the user's library entries linked to the game, so a
// game's page never fails for want of IGDB.
package gamedlc

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

// IGDB is the part of the IGDB client this package calls; *igdb.Client is
// the one implementation outside tests.
type IGDB interface {
	Configured() bool
	ListDLC(ctx context.Context, parentID int, types []int16) ([]igdb.GameMetadata, error)
	GetGameByID(ctx context.Context, igdbID int) (*igdb.GameMetadata, error)
}

// Entry is the user's library entry for a game: in the library or on the
// wishlist.
type Entry struct {
	UserGameID   string          `json:"user_game_id"`
	PlayStatus   enum.PlayStatus `json:"play_status"`
	IsWishlisted bool            `json:"is_wishlisted"`
}

// DLC is one DLC of a game, with the user's entry for it when there is one.
type DLC struct {
	IgdbID      int32   `json:"igdb_id"`
	Title       string  `json:"title"`
	CoverArtURL *string `json:"cover_art_url"`
	ReleaseDate *string `json:"release_date"`
	GameType    *int16  `json:"game_type"`
	Library     *Entry  `json:"library"`
}

// Parent is the game a DLC belongs to. Title is nil when the parent is not
// in the games table and IGDB cannot name it.
type Parent struct {
	IgdbID  int32   `json:"igdb_id"`
	Title   *string `json:"title"`
	Library *Entry  `json:"library"`
}

// Related is a game's DLC and, for a DLC, its parent. IGDBListed reports
// whether DLC is IGDB's full list; when false it holds only the user's
// library entries linked to the game.
type Related struct {
	Parent     *Parent `json:"parent"`
	DLC        []DLC   `json:"dlc"`
	IGDBListed bool    `json:"igdb_listed"`
}

// gameRow is the game of the user game asked about.
type gameRow struct {
	ID     int32  `bun:"id"`
	Type   *int16 `bun:"igdb_game_type"`
	Parent *int32 `bun:"igdb_parent_game_id"`
}

// libraryRow is one of the user's entries for a game related to the one
// asked about.
type libraryRow struct {
	UserGameID   string     `bun:"user_game_id"`
	PlayStatus   string     `bun:"play_status"`
	IsWishlisted bool       `bun:"is_wishlisted"`
	GameID       int32      `bun:"game_id"`
	Title        string     `bun:"title"`
	CoverArtURL  *string    `bun:"cover_art_url"`
	ReleaseDate  *time.Time `bun:"release_date"`
	GameType     *int16     `bun:"igdb_game_type"`
	ParentID     *int32     `bun:"igdb_parent_game_id"`
}

func (r libraryRow) entry() *Entry {
	return &Entry{UserGameID: r.UserGameID, PlayStatus: enum.PlayStatus(r.PlayStatus), IsWishlisted: r.IsWishlisted}
}

// ForUserGame returns the DLC and parent of the game of userID's user game
// userGameID. It returns sql.ErrNoRows when the user has no such user game.
// An IGDB failure is logged, not returned: the DLC list falls back to the
// library.
func ForUserGame(ctx context.Context, db bun.IDB, client IGDB, userID, userGameID string) (Related, error) {
	var g gameRow
	if err := db.NewRaw(
		`SELECT g.id, g.igdb_game_type, g.igdb_parent_game_id
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.id = ? AND ug.user_id = ?`, userGameID, userID,
	).Scan(ctx, &g); err != nil {
		return Related{}, err
	}

	var listed []igdb.GameMetadata
	igdbListed := false
	if client.Configured() {
		var err error
		listed, err = client.ListDLC(ctx, int(g.ID), enum.DLCGameTypes)
		if err != nil {
			slog.WarnContext(ctx, "gamedlc: list DLC from IGDB failed, showing the library's",
				"game_id", g.ID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		} else {
			igdbListed = true
		}
	}

	parentID := int32(0)
	if g.Parent != nil && g.Type != nil && enum.IsDLCGameType(*g.Type) {
		parentID = *g.Parent
	}
	ids := make([]int32, 0, len(listed)+1)
	for _, md := range listed {
		ids = append(ids, int32(md.IgdbID)) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
	}
	if parentID != 0 {
		ids = append(ids, parentID)
	}
	rows, err := loadLibrary(ctx, db, userID, g.ID, ids)
	if err != nil {
		return Related{}, err
	}
	byGame := make(map[int32]libraryRow, len(rows))
	for _, r := range rows {
		byGame[r.GameID] = r
	}

	out := Related{DLC: []DLC{}, IGDBListed: igdbListed}
	seen := make(map[int32]bool, len(listed))
	for _, md := range listed {
		id := int32(md.IgdbID) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
		seen[id] = true
		d := DLC{IgdbID: id, Title: md.Title, CoverArtURL: md.CoverArtURL, ReleaseDate: md.ReleaseDate, GameType: md.GameType}
		if r, ok := byGame[id]; ok {
			d.Library = r.entry()
			if r.CoverArtURL != nil {
				d.CoverArtURL = r.CoverArtURL
			}
		}
		out.DLC = append(out.DLC, d)
	}
	for _, r := range rows {
		if seen[r.GameID] || !isDLCOf(r, g.ID) {
			continue
		}
		out.DLC = append(out.DLC, DLC{
			IgdbID: r.GameID, Title: r.Title, CoverArtURL: r.CoverArtURL,
			ReleaseDate: isoDate(r.ReleaseDate), GameType: r.GameType, Library: r.entry(),
		})
	}

	if parentID != 0 {
		p, err := parent(ctx, db, client, parentID)
		if err != nil {
			return Related{}, err
		}
		if r, ok := byGame[parentID]; ok {
			p.Library = r.entry()
		}
		out.Parent = p
	}
	return out, nil
}

// loadLibrary returns userID's entries for the DLC linked to gameID and for
// the games ids, ordered by release date and title.
func loadLibrary(ctx context.Context, db bun.IDB, userID string, gameID int32, ids []int32) ([]libraryRow, error) {
	if len(ids) == 0 {
		ids = []int32{0} // IN () is not valid SQL; no game has id 0
	}
	var rows []libraryRow
	if err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.play_status, ug.is_wishlisted, g.id AS game_id, g.title,
		        g.cover_art_url, g.release_date, g.igdb_game_type, g.igdb_parent_game_id
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ((g.igdb_parent_game_id = ? AND g.igdb_game_type IN (?)) OR g.id IN (?))
		 ORDER BY g.release_date NULLS LAST, g.title, g.id`,
		userID, gameID, bun.List(enum.DLCGameTypes), bun.List(ids),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load library DLC of game %d: %w", gameID, err)
	}
	return rows, nil
}

// isDLCOf reports whether r is a DLC linked to gameID.
func isDLCOf(r libraryRow, gameID int32) bool {
	return r.ParentID != nil && *r.ParentID == gameID && r.GameType != nil && slices.Contains(enum.DLCGameTypes, *r.GameType)
}

// parent names the parent game id from the games table, or else from IGDB.
// An IGDB failure leaves the title nil.
func parent(ctx context.Context, db bun.IDB, client IGDB, id int32) (*Parent, error) {
	p := &Parent{IgdbID: id}
	var titles []string
	if err := db.NewRaw(`SELECT title FROM games WHERE id = ?`, id).Scan(ctx, &titles); err != nil {
		return nil, fmt.Errorf("load parent game %d: %w", id, err)
	}
	if len(titles) > 0 {
		p.Title = &titles[0]
		return p, nil
	}
	if !client.Configured() {
		return p, nil
	}
	md, err := client.GetGameByID(ctx, int(id))
	if err != nil {
		slog.WarnContext(ctx, "gamedlc: name parent game from IGDB failed",
			"game_id", id, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return p, nil
	}
	p.Title = &md.Title
	return p, nil
}

func isoDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}
