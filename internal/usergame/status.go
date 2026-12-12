package usergame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/notehtml"
)

// UpdateFieldsParams holds the parameters for UpdateFields.
// Non-nil pointer fields are written; nil means "leave unchanged".
// ClearPersonalRating explicitly sets personal_rating to NULL (distinct from
// PersonalRating==nil which means "leave unchanged").
// ClearPersonalNotes explicitly sets personal_notes to NULL (distinct from
// PersonalNotes==nil which means "leave unchanged"). A written note is stored
// cleaned by internal/notehtml.
type UpdateFieldsParams struct {
	UserID              string
	UserGameID          string
	PlayStatus          *enum.PlayStatus
	PersonalNotes       *string
	ClearPersonalNotes  bool
	PersonalRating      *int32
	ClearPersonalRating bool
	IsLoved             *bool
}

// UpdateFields applies a partial update to a user_games row. Only non-nil
// fields are written. A PlayStatus that makes the game Finished takes it out
// of every pool in the same transaction. Returns ErrNotFound if the row does
// not belong to the user, ErrValidation if play_status is invalid.
func UpdateFields(ctx context.Context, db *bun.DB, p UpdateFieldsParams) error {
	if p.PlayStatus != nil && !p.PlayStatus.Valid() {
		return fmt.Errorf("invalid play_status %q: %w", *p.PlayStatus, ErrValidation)
	}

	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		oldStatus, err := lockPlayStatus(ctx, tx, p.UserGameID, p.UserID)
		if err != nil {
			return err
		}

		setClauses := []string{"updated_at = NOW()"}
		args := []any{}

		if p.PlayStatus != nil {
			setClauses = append(setClauses, "play_status = ?")
			args = append(args, *p.PlayStatus)
		}
		switch {
		case p.ClearPersonalNotes:
			setClauses = append(setClauses, "personal_notes = ?")
			args = append(args, nil)
		case p.PersonalNotes != nil:
			setClauses = append(setClauses, "personal_notes = ?")
			args = append(args, notehtml.Sanitize(*p.PersonalNotes))
		}
		switch {
		case p.ClearPersonalRating:
			setClauses = append(setClauses, "personal_rating = ?")
			args = append(args, nil)
		case p.PersonalRating != nil:
			setClauses = append(setClauses, "personal_rating = ?")
			args = append(args, *p.PersonalRating)
		}
		if p.IsLoved != nil {
			setClauses = append(setClauses, "is_loved = ?")
			args = append(args, *p.IsLoved)
		}

		if len(args) == 0 {
			// only updated_at — still a valid no-op, but return early
			return nil
		}

		args = append(args, p.UserGameID, p.UserID)
		query := fmt.Sprintf(
			`UPDATE user_games SET %s WHERE id = ? AND user_id = ?`,
			strings.Join(setClauses, ", "),
		)

		res, err := tx.NewRaw(query, args...).Exec(ctx)
		if err != nil {
			return fmt.Errorf("update user_game: %w", err)
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("rows affected: %w", err)
		}
		if rows == 0 {
			return ErrNotFound
		}

		if p.PlayStatus != nil {
			if err := leavePoolsIfFinished(ctx, tx, p.UserGameID, oldStatus, *p.PlayStatus); err != nil {
				return fmt.Errorf("leave pools: %w", err)
			}
		}
		return nil
	})
}

// ProgressParams holds the parameters for RecordProgress.
type ProgressParams struct {
	UserID     string
	UserGameID string
	PlayStatus enum.PlayStatus
}

// RecordProgress verifies ownership, sets play_status on the user_games row
// (taking the game out of every pool when it becomes Finished), then calls
// promoteToInProgressIfPlayed so any accrued platform hours are
// reflected in the status when transitioning from not_started.
// RowsAffected==0 → ErrNotFound. Returns ErrValidation for an invalid status.
func RecordProgress(ctx context.Context, db *bun.DB, p ProgressParams) error {
	if !p.PlayStatus.Valid() {
		return fmt.Errorf("invalid play_status %q: %w", p.PlayStatus, ErrValidation)
	}

	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		oldStatus, err := lockPlayStatus(ctx, tx, p.UserGameID, p.UserID)
		if err != nil {
			return err
		}

		res, err := tx.NewRaw(
			`UPDATE user_games SET play_status = ?, updated_at = NOW() WHERE id = ? AND user_id = ?`,
			p.PlayStatus, p.UserGameID, p.UserID,
		).Exec(ctx)
		if err != nil {
			return fmt.Errorf("update play_status: %w", err)
		}
		rows, _ := res.RowsAffected() //nolint:errcheck // RowsAffected never errors for the pgdriver; count is advisory
		if rows == 0 {
			return ErrNotFound
		}
		if err := leavePoolsIfFinished(ctx, tx, p.UserGameID, oldStatus, p.PlayStatus); err != nil {
			return fmt.Errorf("leave pools: %w", err)
		}

		return promoteToInProgressIfPlayed(ctx, tx, p.UserGameID)
	})
}

// BulkStatusParams holds the parameters for SetPlayStatusBulk.
type BulkStatusParams struct {
	UserID      string
	UserGameIDs []string
	PlayStatus  enum.PlayStatus
}

// SetPlayStatusBulk updates play_status on each supplied user_game row (owned
// by UserID), taking each game that becomes Finished out of every pool, all in
// one transaction. Ids that are not the user's are skipped. Returns the count
// of rows actually updated.
func SetPlayStatusBulk(ctx context.Context, db *bun.DB, p BulkStatusParams) (int, error) {
	if !p.PlayStatus.Valid() {
		return 0, fmt.Errorf("invalid play_status %q: %w", p.PlayStatus, ErrValidation)
	}

	var updated int
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, ugID := range p.UserGameIDs {
			oldStatus, err := lockPlayStatus(ctx, tx, ugID, p.UserID)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("lock user_game %s: %w", ugID, err)
			}
			// The lock proved the row is the user's, so the update hits it.
			if _, err := tx.NewRaw(
				`UPDATE user_games SET play_status = ?, updated_at = NOW() WHERE id = ? AND user_id = ?`,
				p.PlayStatus, ugID, p.UserID,
			).Exec(ctx); err != nil {
				return fmt.Errorf("bulk update user_game %s: %w", ugID, err)
			}
			updated++
			if err := leavePoolsIfFinished(ctx, tx, ugID, oldStatus, p.PlayStatus); err != nil {
				return fmt.Errorf("leave pools: %w", err)
			}
		}
		return nil
	})
	return updated, err
}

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
