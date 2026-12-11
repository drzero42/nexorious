package jobdiff

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
)

// Line is one line of a Job's Diff: one game, in one list.
type Line struct {
	// List is the list the line is in.
	List enum.ChangeType
	// Title is the library entry's title for a library line whose entry still
	// exists, otherwise the title the row was recorded under.
	Title string
	// UserGameID is the library entry of a library line, nil once the entry
	// is deleted and for removed and skipped lines.
	UserGameID *string
	// OldStatus and NewStatus are a status change's highest old and highest
	// new ownership; nil on other lines.
	OldStatus, NewStatus *enum.OwnershipStatus
	// Platforms are the platforms of the External games the line covers,
	// sorted: for a library line, every edition the Job wrote to the entry;
	// for a removed line, every edition of the game as they are now; for a
	// skipped line, the game itself. An import records no External game, so
	// its lines have none.
	Platforms []string
}

// libraryLists are the lists of a library line, in the order a library entry
// takes the first that applies.
var libraryLists = []enum.ChangeType{
	enum.ChangeAdded,
	enum.ChangeUpdated,
	enum.ChangeStatusChanged,
	enum.ChangeAlreadyInLibrary,
}

// row is a changes row as Lines reads it. GameTitle is the title of the
// library entry user_game_id points to.
type row struct {
	ChangeType enum.ChangeType       `bun:"change_type"`
	Title      string                `bun:"title"`
	GameTitle  *string               `bun:"game_title"`
	UserGameID *string               `bun:"user_game_id"`
	OldStatus  *enum.OwnershipStatus `bun:"old_status"`
	NewStatus  *enum.OwnershipStatus `bun:"new_status"`
	Platforms  string                `bun:"platforms"`
}

// Lines returns the Job's lines, in the order of each line's first row; see
// the package doc for how rows become lines.
func Lines(ctx context.Context, db bun.IDB, jobID string) ([]Line, error) {
	var rows []row
	// A removed row is written once per set of editions (for the last edition
	// to leave); its platforms are the set's as they are now. The set, not
	// externalgame.SameGame: the sweep counts a same-title game without a
	// decision as the same game only to hold the row back while it is still
	// available; it is not yet one of the game's editions.
	if err := db.NewRaw(
		`SELECT c.change_type, c.title, g.title AS game_title, c.user_game_id, c.old_status, c.new_status,
		        COALESCE((
		          SELECT string_agg(DISTINCT egp.platform, ',' ORDER BY egp.platform)
		            FROM external_game_platforms egp
		           WHERE egp.external_game_id = c.external_game_id
		              OR (c.change_type = ? AND egp.external_game_id IN (
		                    SELECT o.id FROM external_games me
		                      JOIN external_games o ON `+externalgame.SameEdition("o", "me")+`
		                     WHERE me.id = c.external_game_id))
		        ), '') AS platforms
		   FROM changes c
		   LEFT JOIN user_games ug ON ug.id = c.user_game_id
		   LEFT JOIN games g ON g.id = ug.game_id
		  WHERE c.job_id = ?
		  ORDER BY c.created_at, c.id`,
		enum.ChangeRemoved, jobID,
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("read diff: %w", err)
	}
	return linesOf(rows), nil
}

// entry gathers the library rows of one library entry.
type entry struct {
	line  *Line
	lists map[enum.ChangeType]bool
}

func linesOf(rows []row) []Line {
	var order []*Line
	entries := map[string]*entry{}
	for _, r := range rows {
		platforms := []string{}
		if r.Platforms != "" {
			platforms = strings.Split(r.Platforms, ",")
		}
		library := slices.Contains(libraryLists, r.ChangeType)
		if !library || r.UserGameID == nil {
			l := &Line{List: r.ChangeType, Title: r.Title, Platforms: platforms}
			if r.ChangeType == enum.ChangeStatusChanged {
				l.OldStatus, l.NewStatus = r.OldStatus, r.NewStatus
			}
			order = append(order, l)
			continue
		}
		e, ok := entries[*r.UserGameID]
		if !ok {
			title := r.Title
			if r.GameTitle != nil {
				title = *r.GameTitle
			}
			id := *r.UserGameID
			e = &entry{line: &Line{Title: title, UserGameID: &id, Platforms: []string{}}, lists: map[enum.ChangeType]bool{}}
			entries[id] = e
			order = append(order, e.line)
		}
		e.lists[r.ChangeType] = true
		if r.ChangeType == enum.ChangeStatusChanged {
			e.line.OldStatus = maxOwnership(e.line.OldStatus, r.OldStatus)
			e.line.NewStatus = maxOwnership(e.line.NewStatus, r.NewStatus)
		}
		for _, p := range platforms {
			if !slices.Contains(e.line.Platforms, p) {
				e.line.Platforms = append(e.line.Platforms, p)
			}
		}
	}
	for _, e := range entries {
		for _, list := range libraryLists {
			if e.lists[list] {
				e.line.List = list
				break
			}
		}
		if e.line.List != enum.ChangeStatusChanged {
			e.line.OldStatus, e.line.NewStatus = nil, nil
		}
		slices.Sort(e.line.Platforms)
	}
	out := make([]Line, len(order))
	for i, l := range order {
		out[i] = *l
	}
	return out
}

// maxOwnership returns whichever of cur and s ranks higher.
func maxOwnership(cur, s *enum.OwnershipStatus) *enum.OwnershipStatus {
	if s == nil {
		return cur
	}
	if cur == nil || s.Rank() > cur.Rank() {
		return s
	}
	return cur
}
