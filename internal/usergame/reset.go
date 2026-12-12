package usergame

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
)

// DeleteForAllUsers deletes every user game of every user, for the admin
// reset, and returns how many it deleted. Their platforms, tag links and pool
// memberships go by the foreign keys' cascades.
func DeleteForAllUsers(ctx context.Context, db bun.IDB) (int64, error) {
	res, err := db.NewDelete().Model((*models.UserGame)(nil)).Where("TRUE").Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete all user games: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete all user games: rows affected: %w", err)
	}
	return n, nil
}

// DeleteAllTags deletes every tag of every user, an admin's too, for the
// admin reset. Their links to user games go by the foreign key's cascade.
func DeleteAllTags(ctx context.Context, db bun.IDB) error {
	if _, err := db.NewDelete().Model((*models.Tag)(nil)).Where("TRUE").Exec(ctx); err != nil {
		return fmt.Errorf("delete all tags: %w", err)
	}
	return nil
}
