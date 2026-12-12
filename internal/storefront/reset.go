package storefront

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
)

// DeleteAllSyncConfigs deletes every user's sync config, an admin's too, for
// the admin reset. A Connection is stored on its sync config row, so every
// Connection goes with it.
func DeleteAllSyncConfigs(ctx context.Context, db bun.IDB) error {
	if _, err := db.NewDelete().Model((*models.UserSyncConfig)(nil)).
		Where("TRUE").Exec(ctx); err != nil {
		return fmt.Errorf("delete all sync configs: %w", err)
	}
	return nil
}
