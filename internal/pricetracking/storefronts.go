package pricetracking

import (
	"context"
	"fmt"
	"slices"
)

// WantedStorefronts returns the slugs of the Storefronts the user would buy the
// wishlisted game from, and whether they chose them for this game. Otherwise
// they are the user's default, for a tracked game the one it was tracked with.
func (m *Module) WantedStorefronts(ctx context.Context, userID, userGameID string) (storefronts []string, chosen bool, err error) {
	return m.wanted(ctx, userID, userGameID, storefrontsWanted)
}

// SetWantedStorefronts chooses the Storefronts the user would buy the
// wishlisted game from, at least one. When the game is tracked, its Listings at
// other ones are removed, and products are looked for at the added ones, as by
// Track. A Seller that doesn't answer doesn't fail it.
func (m *Module) SetWantedStorefronts(ctx context.Context, userID, userGameID string, storefronts []string) error {
	storefronts = slices.Compact(slices.Sorted(slices.Values(storefronts)))
	if len(storefronts) == 0 {
		return fmt.Errorf("no storefront: %w", ErrInvalid)
	}
	known := m.Storefronts()
	for _, s := range storefronts {
		if !slices.Contains(known, s) {
			return fmt.Errorf("storefront %q: %w", s, ErrInvalid)
		}
	}
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, storefrontsWanted, storefronts) })
}

// WantDefaultStorefronts undoes SetWantedStorefronts: the game goes back to the
// user's default Storefronts, a tracked one to those of now.
func (m *Module) WantDefaultStorefronts(ctx context.Context, userID, userGameID string) error {
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, storefrontsWanted, nil) })
}

// foundAt reports whether a Seller of the Storefront had the tracked game when it
// was last looked for, by the outcomes of storedSellers.
func (m *Module) foundAt(storefront string, outcomes map[string]Outcome) bool {
	return slices.ContainsFunc(m.sellers, func(s registered) bool {
		return s.facts.Storefront == storefront && outcomes[s.facts.Name] == OutcomeFound
	})
}

// StorefrontOutcome is what looking for a game at a Storefront came to.
type StorefrontOutcome struct {
	Storefront string
	Outcome    Outcome
}

// FindStorefronts looks for the user's wishlisted game, tracked or not, at
// every Storefront that sells for its wanted Platforms, to choose from. One
// where the tracked game was found before isn't asked again. It stores nothing
// about the game.
func (m *Module) FindStorefronts(ctx context.Context, userID, userGameID string) ([]StorefrontOutcome, error) {
	game, err := wishlisted(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return nil, err
	}
	wanted, err := m.WantedPlatforms(ctx, userID, userGameID)
	if err != nil {
		return nil, err
	}
	// Both empty while the game is not tracked.
	stored, known, err := storedSellers(ctx, m.db, userGameID)
	if err != nil {
		return nil, err
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return nil, err
	}
	off, err := switchedOff(ctx, m.db)
	if err != nil {
		return nil, err
	}
	outcomes := make([]Outcome, len(m.sellers))
	lookFor := make([][]string, len(m.sellers))
	for i, s := range m.sellers {
		if slices.Contains(off, s.facts.Name) {
			continue
		}
		if m.foundAt(s.facts.Storefront, known) {
			outcomes[i] = OutcomeFound
		} else {
			lookFor[i] = wanted.Platforms
		}
	}
	finds, err := m.findAll(ctx, game, wanted.Platforms, lookFor, stored, reg)
	if err != nil {
		return nil, err
	}
	var out []StorefrontOutcome
	for i, s := range m.sellers {
		if outcomes[i] == "" {
			outcomes[i] = finds[i].outcome
		}
		if outcomes[i] == "" {
			continue // sells nothing for the wanted Platforms
		}
		// One Seller that has the game is enough for its Storefront.
		at := slices.IndexFunc(out, func(o StorefrontOutcome) bool { return o.Storefront == s.facts.Storefront })
		switch {
		case at < 0:
			out = append(out, StorefrontOutcome{Storefront: s.facts.Storefront, Outcome: outcomes[i]})
		case out[at].Outcome != OutcomeFound && outcomes[i] != OutcomeNotFound:
			out[at].Outcome = outcomes[i]
		}
	}
	return out, nil
}
