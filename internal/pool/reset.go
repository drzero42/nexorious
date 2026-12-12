package pool

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// DeleteForAllUsers deletes every pool of every user, an admin's too, for the
// admin reset. Their memberships go by the foreign key's cascade.
func DeleteForAllUsers(ctx context.Context, idb bun.IDB) error {
	if _, err := idb.NewRaw(`DELETE FROM pools`).Exec(ctx); err != nil {
		return fmt.Errorf("delete all pools: %w", err)
	}
	return nil
}
