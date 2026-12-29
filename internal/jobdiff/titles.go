package jobdiff

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// libraryEntries is the SQL of the library entries under the title a Diff
// shows them by: the game's current title.
const libraryEntries = `(SELECT ug.id, ug.user_id, g.title
	FROM user_games ug JOIN games g ON g.id = ug.game_id)`

// EntryTitles returns the current title of each of the user's library entries
// in userGameIDs, by id: the title Lines shows the entry under. An entry that
// was deleted, or is another user's, is not in the map.
func EntryTitles(ctx context.Context, db bun.IDB, userID string, userGameIDs []string) (map[string]string, error) {
	titles := make(map[string]string, len(userGameIDs))
	if len(userGameIDs) == 0 {
		return titles, nil
	}
	var rows []struct {
		ID    string `bun:"id"`
		Title string `bun:"title"`
	}
	if err := db.NewRaw(
		`SELECT le.id, le.title FROM `+libraryEntries+` le WHERE le.user_id = ? AND le.id IN (?)`,
		userID, bun.List(userGameIDs),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("read library entry titles: %w", err)
	}
	for _, r := range rows {
		titles[r.ID] = r.Title
	}
	return titles, nil
}
