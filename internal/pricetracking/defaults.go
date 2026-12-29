package pricetracking

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
)

// What a user gets who has not chosen otherwise.
const (
	defaultMinDiscount = 25
	defaultFrequency   = enum.SyncDaily
	defaultPlatform    = "pc-windows"
)

// Defaults are what a user starts tracking a game with, and how often their
// prices are checked. Defaults always fills in Storefronts and Platforms; to
// SaveDefaults, nil leaves them as they are.
type Defaults struct {
	// Storefronts are the slugs of the Storefronts the user buys from.
	Storefronts []string
	// Platforms are the names of the Platforms the user wants games on.
	Platforms   []string
	MinDiscount int
	Frequency   enum.SyncFrequency
	// Confirmed is false until the user has saved them once.
	Confirmed bool
}

// Defaults returns the user's defaults. What they have not chosen is what a new
// user is offered: every Storefront of Offered now, PC (Windows), 25% and daily.
func (m *Module) Defaults(ctx context.Context, userID string) (Defaults, error) {
	offered, err := m.Offered(ctx)
	if err != nil {
		return Defaults{}, err
	}
	d := Defaults{
		Storefronts: offered, Platforms: []string{defaultPlatform}, MinDiscount: defaultMinDiscount, Frequency: defaultFrequency,
	}
	var row struct {
		// Nil when the user has not chosen them.
		Storefronts []string           `bun:"storefronts,array"`
		Platforms   []string           `bun:"platforms,array"`
		MinDiscount int                `bun:"min_discount"`
		Frequency   enum.SyncFrequency `bun:"frequency"`
	}
	err = m.db.NewRaw(
		`SELECT storefronts, platforms, min_discount, frequency FROM price_tracking_defaults WHERE user_id = ?`, userID,
	).Scan(ctx, &row)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return Defaults{}, fmt.Errorf("load price tracking defaults: %w", err)
	}
	if row.Storefronts != nil {
		d.Storefronts = row.Storefronts
	}
	if row.Platforms != nil {
		d.Platforms = row.Platforms
	}
	d.MinDiscount, d.Frequency, d.Confirmed = row.MinDiscount, row.Frequency, true
	return d, nil
}

// Storefronts returns the slugs of the Storefronts there is a Seller for, each
// once. A user can have chosen any of them, also one that is switched off since.
func (m *Module) Storefronts() []string { return m.storefrontsWithout(nil) }

// Offered returns those of Storefronts with a Seller that isn't switched off.
func (m *Module) Offered(ctx context.Context) ([]string, error) {
	off, err := switchedOff(ctx, m.db)
	return m.storefrontsWithout(off), err
}

func (m *Module) storefrontsWithout(off []string) []string {
	var out []string
	for _, s := range m.sellers {
		if !slices.Contains(off, s.facts.Name) && !slices.Contains(out, s.facts.Storefront) {
			out = append(out, s.facts.Storefront)
		}
	}
	return out
}

// Sellers returns the names of the registered Sellers.
func (m *Module) Sellers() []string {
	out := make([]string, len(m.sellers))
	for i, s := range m.sellers {
		out[i] = s.facts.Name
	}
	return out
}

// SaveDefaults stores the user's defaults. They apply to games tracked from
// then on. Nil Storefronts or Platforms are left as they are, chosen or not;
// otherwise the user chooses at least one.
func (m *Module) SaveDefaults(ctx context.Context, userID string, d Defaults) error {
	if err := validDiscount(d.MinDiscount); err != nil {
		return err
	}
	if !d.Frequency.Valid() {
		return fmt.Errorf("frequency %q: %w", d.Frequency, ErrInvalid)
	}
	if d.Storefronts != nil && len(d.Storefronts) == 0 {
		return fmt.Errorf("no storefront: %w", ErrInvalid)
	}
	known := m.Storefronts()
	for _, s := range d.Storefronts {
		if !slices.Contains(known, s) {
			return fmt.Errorf("storefront %q: %w", s, ErrInvalid)
		}
	}
	var platforms []string
	if d.Platforms != nil {
		var err error
		if platforms, err = knownPlatforms(ctx, m.db, d.Platforms); err != nil {
			return err
		}
	}
	if _, err := m.db.NewRaw(
		`INSERT INTO price_tracking_defaults (user_id, storefronts, platforms, min_discount, frequency)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET
		   storefronts = COALESCE(EXCLUDED.storefronts, price_tracking_defaults.storefronts),
		   platforms = COALESCE(EXCLUDED.platforms, price_tracking_defaults.platforms),
		   min_discount = EXCLUDED.min_discount, frequency = EXCLUDED.frequency, updated_at = now()`,
		userID, pgdialect.Array(d.Storefronts), pgdialect.Array(platforms), d.MinDiscount, d.Frequency,
	).Exec(ctx); err != nil {
		return fmt.Errorf("save price tracking defaults: %w", err)
	}
	return nil
}

// ValidMinDiscount reports whether percent can be a minimum discount.
func ValidMinDiscount(percent int) bool { return percent >= 1 && percent <= 100 }

func validDiscount(percent int) error {
	if !ValidMinDiscount(percent) {
		return fmt.Errorf("minimum discount %d: %w", percent, ErrInvalid)
	}
	return nil
}
