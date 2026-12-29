package dlcimport

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// Store replaces the Owned extras stored for the user's storefront with
// extras, the storefront's whole list. An extra listed twice is stored once.
func Store(ctx context.Context, db bun.IDB, userID, storefront string, extras []storefrontadapter.OwnedExtra) error {
	rows := make([]models.OwnedExtra, 0, len(extras))
	ids := make([]string, 0, len(extras))
	seen := make(map[string]bool, len(extras))
	for _, e := range extras {
		if seen[e.ExternalID] {
			continue
		}
		seen[e.ExternalID] = true
		ownership := e.OwnershipStatus
		if ownership == "" {
			ownership = enum.OwnershipOwned
		}
		platforms := e.Platforms
		if platforms == nil {
			platforms = []string{} // the column is NOT NULL
		}
		ids = append(ids, e.ExternalID)
		rows = append(rows, models.OwnedExtra{
			UserID: userID, Storefront: storefront, ExternalID: e.ExternalID,
			IGDBStoreID: e.IGDBStoreID, Title: e.Title,
			Platforms: platforms, OwnershipStatus: ownership,
			ParentExternalID: e.ParentExternalID, ParentTitle: e.ParentTitle,
		})
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		del := tx.NewDelete().Model((*models.OwnedExtra)(nil)).
			Where("user_id = ? AND storefront = ?", userID, storefront)
		if len(ids) > 0 {
			del = del.Where("external_id NOT IN (?)", bun.List(ids))
		}
		if _, err := del.Exec(ctx); err != nil {
			return fmt.Errorf("delete owned extras no longer listed: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		if _, err := tx.NewInsert().Model(&rows).
			On("CONFLICT (user_id, storefront, external_id) DO UPDATE").
			Set("igdb_store_id = EXCLUDED.igdb_store_id").
			Set("title = EXCLUDED.title").
			Set("platforms = EXCLUDED.platforms").
			Set("ownership_status = EXCLUDED.ownership_status").
			Set("parent_external_id = EXCLUDED.parent_external_id").
			Set("parent_title = EXCLUDED.parent_title").
			Set("updated_at = now()").
			Exec(ctx); err != nil {
			return fmt.Errorf("upsert owned extras: %w", err)
		}
		return nil
	})
}

// StoredIDs returns the ids of the Owned extras stored for the user's
// storefront.
func StoredIDs(ctx context.Context, db bun.IDB, userID, storefront string) ([]string, error) {
	var ids []string
	if err := db.NewSelect().Model((*models.OwnedExtra)(nil)).Column("external_id").
		Where("user_id = ? AND storefront = ?", userID, storefront).
		Scan(ctx, &ids); err != nil {
		return nil, fmt.Errorf("read owned extra ids: %w", err)
	}
	return ids, nil
}

// Parents returns a check of each parent game the user's storefront has
// Owned extras of, to insert as River jobs.
func Parents(ctx context.Context, db bun.IDB, userID, storefront string) ([]CheckArgs, error) {
	var parents []string
	if err := db.NewSelect().Model((*models.OwnedExtra)(nil)).
		ColumnExpr("DISTINCT parent_external_id").
		Where("user_id = ? AND storefront = ?", userID, storefront).
		OrderExpr("parent_external_id").
		Scan(ctx, &parents); err != nil {
		return nil, fmt.Errorf("read owned extra parents: %w", err)
	}
	checks := make([]CheckArgs, len(parents))
	for i, p := range parents {
		checks[i] = CheckArgs{UserID: userID, Storefront: storefront, ParentExternalID: p}
	}
	return checks, nil
}

// DeleteForStorefront deletes the Owned extras stored for the user's
// storefront, as a reset of its sync data does.
func DeleteForStorefront(ctx context.Context, db bun.IDB, userID, storefront string) error {
	if _, err := db.NewDelete().Model((*models.OwnedExtra)(nil)).
		Where("user_id = ? AND storefront = ?", userID, storefront).Exec(ctx); err != nil {
		return fmt.Errorf("delete owned extras of %s: %w", storefront, err)
	}
	return nil
}

// DeleteForAllUsers deletes every user's Owned extras, as the admin reset does.
func DeleteForAllUsers(ctx context.Context, db bun.IDB) error {
	if _, err := db.NewDelete().Model((*models.OwnedExtra)(nil)).Where("TRUE").Exec(ctx); err != nil {
		return fmt.Errorf("delete all owned extras: %w", err)
	}
	return nil
}
