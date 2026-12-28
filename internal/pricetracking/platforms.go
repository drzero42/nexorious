package pricetracking

import (
	"context"
	"fmt"
	"slices"

	"github.com/uptrace/bun"
)

// Wanted is which Platforms a wishlisted game is wanted on.
type Wanted struct {
	// Platforms are the names of the Platforms, in alphabetical order.
	Platforms []string
	// Chosen: the user chose them for this game. Otherwise they are the user's
	// default, for a tracked game the one it was tracked with.
	Chosen bool
}

// WantedPlatforms returns the Platforms the user wants the wishlisted game on.
func (m *Module) WantedPlatforms(ctx context.Context, userID, userGameID string) (Wanted, error) {
	platforms, chosen, err := m.wanted(ctx, userID, userGameID, platformsWanted)
	return Wanted{Platforms: platforms, Chosen: chosen}, err
}

// SetWantedPlatforms chooses the Platforms the user wants the wishlisted game
// on, at least one. When the game is tracked, its Listings for none of them
// are removed, and products are looked for on the added ones, as by Track, at
// each of its Storefronts without a Listing for them. A Seller that doesn't
// answer doesn't fail it.
func (m *Module) SetWantedPlatforms(ctx context.Context, userID, userGameID string, platforms []string) error {
	platforms, err := knownPlatforms(ctx, m.db, platforms)
	if err != nil {
		return err
	}
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, platformsWanted, platforms) })
}

// WantDefaultPlatforms undoes SetWantedPlatforms: the game is wanted on the
// user's default Platforms again, a tracked one on those of now.
func (m *Module) WantDefaultPlatforms(ctx context.Context, userID, userGameID string) error {
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, platformsWanted, nil) })
}

// knownPlatforms returns platforms each once, in alphabetical order, or
// ErrInvalid when there are none or one is no Platform.
func knownPlatforms(ctx context.Context, db bun.IDB, platforms []string) ([]string, error) {
	out := slices.Compact(slices.Sorted(slices.Values(platforms)))
	if len(out) == 0 {
		return nil, fmt.Errorf("no platform: %w", ErrInvalid)
	}
	var known []string
	if err := db.NewRaw(`SELECT name FROM platforms WHERE name IN (?)`, bun.List(out)).Scan(ctx, &known); err != nil {
		return nil, fmt.Errorf("load platforms: %w", err)
	}
	for _, p := range out {
		if !slices.Contains(known, p) {
			return nil, fmt.Errorf("platform %q: %w", p, ErrInvalid)
		}
	}
	return out, nil
}

// overlap reports whether a and b have a Platform in common.
func overlap(a, b []string) bool {
	return slices.ContainsFunc(a, func(p string) bool { return slices.Contains(b, p) })
}
