package usergame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pool"
)

// lockPlayStatus locks the user's game row and returns its play status, so a
// status write in the same transaction knows the status it replaces. It
// returns ErrNotFound when the game is not the user's.
func lockPlayStatus(ctx context.Context, tx bun.IDB, ugID, userID string) (enum.PlayStatus, error) {
	var status sql.NullString
	err := tx.NewRaw(
		`SELECT play_status FROM user_games WHERE id = ? AND user_id = ? FOR UPDATE`, ugID, userID,
	).Scan(ctx, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock play status: %w", err)
	}
	return enum.PlayStatus(status.String), nil
}

// leavePoolsIfFinished takes the game out of every pool when its play status
// changes from a non-Finished status to a Finished one (ADR 0012).
func leavePoolsIfFinished(ctx context.Context, tx bun.IDB, ugID string, from, to enum.PlayStatus) error {
	if !pool.BecomesFinished(from, to) {
		return nil
	}
	return pool.LeaveAllPools(ctx, tx, ugID)
}
