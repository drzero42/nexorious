package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// isOn holds in SQL while price tracking is switched on.
const isOn = `NOT EXISTS (SELECT 1 FROM price_tracking_switch WHERE NOT enabled)`

// Enabled reports whether price tracking is switched on for the server, as it
// is until an admin switches it off.
func Enabled(ctx context.Context, db bun.IDB) (bool, error) {
	var on bool
	if err := db.NewRaw(`SELECT `+isOn).Scan(ctx, &on); err != nil {
		return false, fmt.Errorf("load the price tracking switch: %w", err)
	}
	return on, nil
}

// SetEnabled switches price tracking on or off for the server. Off, there is
// nothing to check (Schedules, SellersToCheck), but everything tracked is kept.
// It does not end a check that has started.
func SetEnabled(ctx context.Context, db bun.IDB, on bool) error {
	if _, err := db.NewRaw(
		`INSERT INTO price_tracking_switch (enabled) VALUES (?) ON CONFLICT (id) DO UPDATE SET enabled = EXCLUDED.enabled`, on,
	).Exec(ctx); err != nil {
		return fmt.Errorf("save the price tracking switch: %w", err)
	}
	return nil
}
