package usergame

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
)

// promoteIfHoursRose flips a user game's play_status from 'not_started' or
// 'not_interested' to 'in_progress' when the write the caller just made raised
// the game's playtime (rose), and does nothing otherwise. Every write that can
// change hours_played calls it once, after writing them: only a raise
// promotes, so a Not Started the user set on a played game survives a write
// that leaves the hours as they were (#2051). Setting a status never calls it.
// Not Interested is promoted too: playtime that rises means the user started
// playing the game after all (#2020).
//
// The update is idempotent and atomic: the play_status guard guarantees we
// never clobber a user-chosen status such as 'completed' or 'shelved', and the
// hours check sums all of the game's platforms (not just the ones a given
// caller touched).
func promoteIfHoursRose(ctx context.Context, db bun.IDB, userGameID string, rose bool) error {
	if !rose {
		return nil
	}
	_, err := db.NewRaw(
		`UPDATE user_games
		 SET play_status = ?, updated_at = now()
		 WHERE id = ?
		   AND play_status IN (?)
		   AND (SELECT COALESCE(SUM(hours_played), 0)
		        FROM user_game_platforms WHERE user_game_id = ?) > 0`,
		string(enum.PlayStatusInProgress), userGameID,
		bun.List([]string{string(enum.PlayStatusNotStarted), string(enum.PlayStatusNotInterested)}), userGameID,
	).Exec(ctx)
	return err
}

// hoursRose reports whether a Copy's playtime went up from stored to next.
// A nil value (a NULL column, or a Copy that did not exist yet) counts as 0.
func hoursRose(stored, next *float64) bool {
	return hoursOrZero(next) > hoursOrZero(stored)
}

// hoursOrZero is a Copy's hours played, with a nil value counting as 0.
func hoursOrZero(h *float64) float64 {
	if h == nil {
		return 0
	}
	return *h
}
