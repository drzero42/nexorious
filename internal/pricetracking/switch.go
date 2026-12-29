package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/pricetracking/seller"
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

// optIn are the names of the Sellers asked only while the admin allows it: both
// of Humble Bundle's.
var optIn = func() []string {
	names := []string{}
	for _, s := range seller.All() {
		if f := s.Facts(); f.OptIn {
			names = append(names, f.Name)
		}
	}
	return names
}()

const (
	humbleIsOn = `EXISTS (SELECT 1 FROM price_tracking_switch WHERE humble_bundle)`
	// mayAsk holds in SQL for a Listing (alias l) at a Seller that may be asked.
	// Its argument is optIn, as an array.
	mayAsk = `(l.seller <> ALL(?::text[]) OR ` + humbleIsOn + `)`
)

// HumbleBundleEnabled reports whether the admin lets the server ask Humble
// Bundle, which they don't until they say so.
func HumbleBundleEnabled(ctx context.Context, db bun.IDB) (bool, error) {
	var on bool
	if err := db.NewRaw(`SELECT `+humbleIsOn).Scan(ctx, &on); err != nil {
		return false, fmt.Errorf("load the Humble Bundle switch: %w", err)
	}
	return on, nil
}

// SetHumbleBundleEnabled lets the server ask Humble Bundle, or not. Off, its
// Sellers are neither asked nor shown, but what is followed there is kept.
func SetHumbleBundleEnabled(ctx context.Context, db bun.IDB, on bool) error {
	if _, err := db.NewRaw(
		`INSERT INTO price_tracking_switch (enabled, humble_bundle) VALUES (true, ?)
		 ON CONFLICT (id) DO UPDATE SET humble_bundle = EXCLUDED.humble_bundle`, on,
	).Exec(ctx); err != nil {
		return fmt.Errorf("save the Humble Bundle switch: %w", err)
	}
	return nil
}

// switchedOff returns the names of the Sellers that may not be asked now.
func switchedOff(ctx context.Context, db bun.IDB) ([]string, error) {
	on, err := HumbleBundleEnabled(ctx, db)
	if err != nil || on {
		return nil, err
	}
	return optIn, nil
}
