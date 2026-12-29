package externalgame

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// The writes of failed_at alone. The state and its transitions are in the
// package doc; state_test.go has a test per transition.

// MarkFailed records that the External game id's sync item failed: the game
// is Failed until a decision, a search result or a library write clears it,
// unless it is skipped. A missing game is not an error.
func MarkFailed(ctx context.Context, db bun.IDB, id string) error {
	if _, err := db.NewRaw(
		`UPDATE external_games SET failed_at = now(), updated_at = now() WHERE id = ?`, id,
	).Exec(ctx); err != nil {
		return fmt.Errorf("mark external_game failed: %w", err)
	}
	return nil
}

// ClearFailed records that the External game id's search ended without
// choosing a match and without failing: a failed game is Unmatched again.
func ClearFailed(ctx context.Context, db bun.IDB, id string) error {
	if _, err := db.NewRaw(
		`UPDATE external_games SET failed_at = NULL, updated_at = now() WHERE id = ? AND failed_at IS NOT NULL`, id,
	).Exec(ctx); err != nil {
		return fmt.Errorf("clear external_game failure: %w", err)
	}
	return nil
}
