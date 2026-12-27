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

// What a user who saved no defaults gets.
const (
	defaultMinDiscount = 50
	defaultFrequency   = enum.SyncDaily
	defaultPlatform    = "pc-windows"
)

// Defaults are what a user starts tracking a game with, and how often their
// prices are checked.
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

// Defaults returns the user's defaults, or the ones a new user is offered:
// every Storefront there is a Seller for, PC (Windows), 50% and daily.
func (m *Module) Defaults(ctx context.Context, userID string) (Defaults, error) {
	var row struct {
		Storefronts []string           `bun:"storefronts,array"`
		Platforms   []string           `bun:"platforms,array"`
		MinDiscount int                `bun:"min_discount"`
		Frequency   enum.SyncFrequency `bun:"frequency"`
	}
	err := m.db.NewRaw(
		`SELECT storefronts, platforms, min_discount, frequency FROM price_tracking_defaults WHERE user_id = ?`, userID,
	).Scan(ctx, &row)
	if errors.Is(err, sql.ErrNoRows) {
		return Defaults{
			Storefronts: m.Storefronts(), Platforms: []string{defaultPlatform}, MinDiscount: defaultMinDiscount, Frequency: defaultFrequency,
		}, nil
	}
	if err != nil {
		return Defaults{}, fmt.Errorf("load price tracking defaults: %w", err)
	}
	return Defaults{
		Storefronts: row.Storefronts, Platforms: row.Platforms, MinDiscount: row.MinDiscount, Frequency: row.Frequency, Confirmed: true,
	}, nil
}

// Storefronts returns the slugs of the Storefronts there is a Seller for, each once.
func (m *Module) Storefronts() []string {
	var out []string
	for _, s := range m.sellers {
		if !slices.Contains(out, s.facts.Storefront) {
			out = append(out, s.facts.Storefront)
		}
	}
	return out
}

// SaveDefaults stores the user's defaults. They apply to games tracked from
// then on.
func (m *Module) SaveDefaults(ctx context.Context, userID string, d Defaults) error {
	if err := validDiscount(d.MinDiscount); err != nil {
		return err
	}
	if !d.Frequency.Valid() {
		return fmt.Errorf("frequency %q: %w", d.Frequency, ErrInvalid)
	}
	known := m.Storefronts()
	for _, s := range d.Storefronts {
		if !slices.Contains(known, s) {
			return fmt.Errorf("storefront %q: %w", s, ErrInvalid)
		}
	}
	platforms, err := knownPlatforms(ctx, m.db, d.Platforms)
	if err != nil {
		return err
	}
	storefronts := d.Storefronts
	if storefronts == nil {
		storefronts = []string{}
	}
	if _, err := m.db.NewRaw(
		`INSERT INTO price_tracking_defaults (user_id, storefronts, platforms, min_discount, frequency)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (user_id) DO UPDATE SET storefronts = EXCLUDED.storefronts, platforms = EXCLUDED.platforms,
		   min_discount = EXCLUDED.min_discount, frequency = EXCLUDED.frequency, updated_at = now()`,
		userID, pgdialect.Array(storefronts), pgdialect.Array(platforms), d.MinDiscount, d.Frequency,
	).Exec(ctx); err != nil {
		return fmt.Errorf("save price tracking defaults: %w", err)
	}
	return nil
}

func validDiscount(percent int) error {
	if percent < 1 || percent > 100 {
		return fmt.Errorf("minimum discount %d: %w", percent, ErrInvalid)
	}
	return nil
}
