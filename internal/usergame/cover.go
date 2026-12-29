package usergame

import (
	"context"
	"fmt"
	"io"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/db/models"
)

// SetCustomCoverParams is the parameter struct for SetCustomCover.
type SetCustomCoverParams struct {
	UserID     string
	UserGameID string
	// StoragePath is STORAGE_PATH, where the cover's file goes.
	StoragePath string
	// Image is the uploaded file, as the user sent it.
	Image io.Reader
}

// SetCustomCover makes an uploaded image the game's Custom cover, in place of
// any it had. Returns ErrNotFound when the game is not the user's, before the
// image is read, and the coded error of customcover.Process for an image it
// refuses. The replaced cover's file is left to the nightly cleanup.
func SetCustomCover(ctx context.Context, db bun.IDB, p SetCustomCoverParams) error {
	exists, err := db.NewSelect().Model((*models.UserGame)(nil)).
		Where("id = ?", p.UserGameID).
		Where("user_id = ?", p.UserID).
		Exists(ctx)
	if err != nil {
		return fmt.Errorf("find user_game: %w", err)
	}
	if !exists {
		return ErrNotFound
	}
	cover, err := customcover.Process(ctx, p.Image)
	if err != nil {
		return err
	}
	name, err := customcover.Save(p.StoragePath, cover)
	if err != nil {
		return err
	}
	return writeCustomCover(ctx, db, p.UserID, p.UserGameID, &name)
}

// RemoveCustomCover takes the game's Custom cover away, so the user sees
// IGDB's again. A game without one is left as it is. Returns ErrNotFound when
// the game is not the user's.
func RemoveCustomCover(ctx context.Context, db bun.IDB, userID, userGameID string) error {
	return writeCustomCover(ctx, db, userID, userGameID, nil)
}

func writeCustomCover(ctx context.Context, db bun.IDB, userID, userGameID string, name *string) error {
	res, err := db.NewRaw(
		`UPDATE user_games SET custom_cover = ?, updated_at = NOW() WHERE id = ? AND user_id = ?`,
		name, userGameID, userID,
	).Exec(ctx)
	if err != nil {
		return fmt.Errorf("write custom_cover: %w", err)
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
