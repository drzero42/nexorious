package usergame

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
)

// DeleteParams is the parameter struct for Delete.
type DeleteParams struct {
	UserID     string
	UserGameID string
}

// Delete removes a single user_game row scoped to the caller's user_id.
// Returns ErrNotFound when the row does not exist or belongs to another user.
// Cascades handle user_game_platforms, user_game_tags, and pool_games.
// Accepts bun.IDB so a caller can run it inside its own transaction.
func Delete(ctx context.Context, db bun.IDB, p DeleteParams) error {
	res, err := db.NewDelete().
		Model((*models.UserGame)(nil)).
		Where("user_game.id = ?", p.UserGameID).
		Where("user_game.user_id = ?", p.UserID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete user_game: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// UnlinkExternalGame deletes every user_game_platforms row linked to the given
// external game, scoped to the caller's user_id. A single external game can
// back several platform rows (e.g. Steam Windows + Linux). Removing zero rows
// is not an error. Accepts bun.IDB so a caller can run it inside its own
// transaction (sync rematch, #1253).
func UnlinkExternalGame(ctx context.Context, db bun.IDB, userID, externalGameID string) error {
	_, err := db.NewDelete().
		TableExpr("user_game_platforms").
		Where("external_game_id = ?", externalGameID).
		Where("user_game_id IN (SELECT id FROM user_games WHERE user_id = ?)", userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("unlink external game: %w", err)
	}
	return nil
}

// BulkDeleteParams is the parameter struct for DeleteBulk.
type BulkDeleteParams struct {
	UserID      string
	UserGameIDs []string
}

// DeleteBulk removes each user_game in UserGameIDs that is owned by UserID,
// silently skipping any ids that belong to other users or do not exist.
// Returns the number of rows actually deleted.
func DeleteBulk(ctx context.Context, db *bun.DB, p BulkDeleteParams) (int, error) {
	var deleted int64
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewDelete().
			Model((*models.UserGame)(nil)).
			Where("id IN (?)", bun.List(p.UserGameIDs)).
			Where("user_game.user_id = ?", p.UserID).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("bulk delete user_games: %w", err)
		}
		deleted, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	return int(deleted), nil
}

// JobDeleter deletes a user's Jobs in the caller's transaction. It is the
// Job lifecycle module (internal/joblifecycle). This package does not import
// it: internal/externalgame and internal/jobdiff link this package, and their
// guards forbid them to link the Job lifecycle.
type JobDeleter interface {
	DeleteForUser(ctx context.Context, tx bun.Tx, userID string) error
}

// ClearLibrary deletes all user_games for the given user, and all their Jobs,
// in one transaction: the Jobs through jobs (which cancels their River jobs),
// then the user_games (cascades user_game_platforms + user_game_tags).
// Returns the number of user_game rows deleted.
func ClearLibrary(ctx context.Context, db *bun.DB, jobs JobDeleter, userID string) (int, error) {
	var deleted int64
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := jobs.DeleteForUser(ctx, tx, userID); err != nil {
			return fmt.Errorf("delete jobs: %w", err)
		}
		// Delete user games (cascades user_game_platforms + user_game_tags).
		res, err := tx.NewDelete().Model((*models.UserGame)(nil)).
			Where("user_id = ?", userID).Exec(ctx)
		if err != nil {
			return fmt.Errorf("delete user_games: %w", err)
		}
		deleted, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	return int(deleted), nil
}
