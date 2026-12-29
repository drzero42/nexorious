package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// Untracked is a wishlisted game that isn't tracked.
type Untracked struct {
	UserGameID string `bun:"id"`
	Title      string `bun:"title"`
}

// isUntracked holds in SQL for a user's (?) wishlisted games (alias ug) that
// aren't tracked, while price tracking is switched on.
const isUntracked = isOn + ` AND ug.user_id = ? AND ug.is_wishlisted
	AND NOT EXISTS (SELECT 1 FROM price_targets t WHERE t.user_game_id = ug.id)`

// UntrackedGames returns the user's wishlisted games that aren't tracked, by
// title; none while price tracking is switched off.
func UntrackedGames(ctx context.Context, db bun.IDB, userID string) ([]Untracked, error) {
	var out []Untracked
	if err := db.NewRaw(
		`SELECT ug.id, g.title FROM user_games ug JOIN games g ON g.id = ug.game_id WHERE `+isUntracked+` ORDER BY g.title, ug.id`, userID,
	).Scan(ctx, &out); err != nil {
		return nil, fmt.Errorf("load untracked games: %w", err)
	}
	return out, nil
}

// HasUntracked reports whether UntrackedGames has any.
func HasUntracked(ctx context.Context, db bun.IDB, userID string) (bool, error) {
	var any bool
	if err := db.NewRaw(`SELECT EXISTS (SELECT 1 FROM user_games ug WHERE `+isUntracked+`)`, userID).Scan(ctx, &any); err != nil {
		return false, fmt.Errorf("look for untracked games: %w", err)
	}
	return any, nil
}

// TrackUnattended is Track for when nobody waits on screen: it waits for the
// Sellers' rate limits for as long as they take. As the user doesn't see the
// prices it finds, those already on target are left for TakeStarted.
func (m *Module) TrackUnattended(ctx context.Context, userID, userGameID string) error {
	unattended := *m
	unattended.patience = 0
	return untilSettled(func() error { return unattended.track(ctx, userID, userGameID, true) })
}

// TakeStarted returns which Listings of the games were on target when
// TrackUnattended started tracking them, and marks them told. One that is off
// target since, or whose price the user has seen or been told of, is left out.
// Send it in the same transaction.
func TakeStarted(ctx context.Context, tx bun.Tx, userID string, userGameIDs []string) ([]Notice, error) {
	if len(userGameIDs) == 0 {
		return nil, nil
	}
	out, err := takeNotices(ctx, tx, userID, `l.pending_notice = ? AND l.user_game_id IN (?)`, noticeStarted, bun.List(userGameIDs))
	for i := range out {
		out[i].Kind = NoticeOnTarget
	}
	return out, err
}
