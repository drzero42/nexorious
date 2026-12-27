package pricetracking

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// Wanted is which Platforms a wishlisted game is wanted on.
type Wanted struct {
	// Platforms are the names of the Platforms, in alphabetical order.
	Platforms []string
	// Chosen: the user chose them for this game. Otherwise they are the user's
	// default, for a tracked game the one it was tracked with.
	Chosen bool
}

// errOvertaken: the wanted Platforms or the tracking changed while the Sellers
// were asked, so what they answered is for another question.
var errOvertaken = errors.New("overtaken by another change")

// untilSettled runs do again as long as another change overtakes it. The
// prices are kept by then, so only the searches and IGDB are asked again.
func untilSettled(do func() error) error {
	for {
		if err := do(); !errors.Is(err, errOvertaken) {
			return err
		}
	}
}

// WantedPlatforms returns the Platforms the user wants the wishlisted game on.
func (m *Module) WantedPlatforms(ctx context.Context, userID, userGameID string) (Wanted, error) {
	if _, err := wishlisted(ctx, m.db, userID, userGameID, false); err != nil {
		return Wanted{}, err
	}
	chosen, err := chosenPlatforms(ctx, m.db, userGameID)
	if err != nil || len(chosen) > 0 {
		return Wanted{Platforms: chosen, Chosen: true}, err
	}
	target, err := loadTarget(ctx, m.db, userID, userGameID, false)
	if err == nil {
		return Wanted{Platforms: target.Platforms}, nil
	}
	if !errors.Is(err, ErrNotTracked) {
		return Wanted{}, err
	}
	defaults, err := m.Defaults(ctx, userID)
	return Wanted{Platforms: defaults.Platforms}, err
}

// SetWantedPlatforms chooses the Platforms the user wants the wishlisted game
// on, at least one. When the game is tracked, its Listings for none of them
// are removed, and products are looked for on the added ones, as by Track, at
// each default Storefront without a Listing for them. A Seller that doesn't
// answer doesn't fail it.
func (m *Module) SetWantedPlatforms(ctx context.Context, userID, userGameID string, platforms []string) error {
	platforms, err := knownPlatforms(ctx, m.db, platforms)
	if err != nil {
		return err
	}
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, platforms) })
}

// WantDefaultPlatforms undoes SetWantedPlatforms: the game is wanted on the
// user's default Platforms again, a tracked one on those of now.
func (m *Module) WantDefaultPlatforms(ctx context.Context, userID, userGameID string) error {
	return untilSettled(func() error { return m.want(ctx, userID, userGameID, nil) })
}

// want stores the choice, nil for the default, and brings the tracking in line.
func (m *Module) want(ctx context.Context, userID, userGameID string, choice []string) error {
	game, err := wishlisted(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return err
	}
	defaults, err := m.Defaults(ctx, userID)
	if err != nil {
		return err
	}
	platforms := choice
	if platforms == nil {
		platforms = defaults.Platforms
	}
	before, err := loadTarget(ctx, m.db, userID, userGameID, false)
	tracked := err == nil
	if err != nil && !errors.Is(err, ErrNotTracked) {
		return err
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return err
	}
	finds := make([]find, len(m.sellers))
	if tracked {
		if finds, err = m.findAdded(ctx, game, userGameID, before.Platforms, platforms, defaults.Storefronts, reg); err != nil {
			return err
		}
	}

	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := wishlisted(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		target, err := loadTarget(ctx, tx, userID, userGameID, true)
		if err != nil && !errors.Is(err, ErrNotTracked) {
			return err
		}
		if tracked != (err == nil) || !slices.Equal(target.Platforms, before.Platforms) {
			return errOvertaken
		}
		if err := storeChoice(ctx, tx, userGameID, choice); err != nil || !tracked {
			return err
		}
		if _, err := tx.NewRaw(
			`UPDATE price_targets SET platforms = ? WHERE user_game_id = ?`, pgdialect.Array(platforms), userGameID,
		).Exec(ctx); err != nil {
			return fmt.Errorf("set the platforms of a price target: %w", err)
		}
		if _, err := tx.NewRaw(
			`DELETE FROM price_listings WHERE user_game_id = ? AND NOT platforms && ?::text[]`, userGameID, pgdialect.Array(platforms),
		).Exec(ctx); err != nil {
			return fmt.Errorf("remove listings of platforms no longer wanted: %w", err)
		}
		now, err := region(ctx, tx, userID)
		if err != nil {
			return err
		}
		for i, s := range m.sellers {
			if !overlap(s.facts.Platforms, platforms) {
				if _, err := tx.NewRaw(
					`UPDATE price_target_sellers SET outcome = NULL WHERE user_game_id = ? AND seller = ?`, userGameID, s.facts.Name,
				).Exec(ctx); err != nil {
					return fmt.Errorf("leave out a seller: %w", err)
				}
				continue
			}
			if finds[i].outcome == "" {
				continue // not asked
			}
			if err := finds[i].save(ctx, tx, userGameID, s.facts.Name, target.MinDiscount, now == reg); err != nil {
				return err
			}
		}
		return nil
	})
}

// findAdded looks for a tracked game's products on the Platforms in wanted
// that are not in before, at the Sellers of storefronts that sell for them and
// have no Listing for them. A Seller that loses a Listing, as it is for none
// of wanted, is asked for the others it has no Listing for too. The find of a
// Seller that isn't asked is empty.
func (m *Module) findAdded(ctx context.Context, game wishlistedGame, userGameID string, before, wanted, storefronts []string, region string) ([]find, error) {
	var listed []struct {
		Seller    string   `bun:"seller"`
		Platforms []string `bun:"platforms,array"`
	}
	if err := m.db.NewRaw(
		`SELECT seller, platforms FROM price_listings WHERE user_game_id = ?`, userGameID,
	).Scan(ctx, &listed); err != nil {
		return nil, fmt.Errorf("load the platforms of listings: %w", err)
	}
	lookFor := make([][]string, len(m.sellers))
	keeps := make([]bool, len(m.sellers)) // a Listing
	for i, s := range m.sellers {
		loses := false
		for _, l := range listed {
			if l.Seller == s.facts.Name {
				stays := overlap(l.Platforms, wanted)
				keeps[i] = keeps[i] || stays
				loses = loses || !stays
			}
		}
		if !slices.Contains(storefronts, s.facts.Storefront) {
			continue
		}
		for _, p := range wanted {
			covered := !loses && slices.Contains(before, p)
			for _, l := range listed {
				covered = covered || (l.Seller == s.facts.Name && slices.Contains(l.Platforms, p))
			}
			if !covered {
				lookFor[i] = append(lookFor[i], p)
			}
		}
	}

	var stored []struct {
		Seller   string   `bun:"seller"`
		Products []string `bun:"igdb_product_ids,array"`
	}
	if err := m.db.NewRaw(
		`SELECT seller, igdb_product_ids FROM price_target_sellers WHERE user_game_id = ?`, userGameID,
	).Scan(ctx, &stored); err != nil {
		return nil, fmt.Errorf("load the products of a tracked game: %w", err)
	}
	products := map[string][]string{}
	for _, s := range stored {
		products[s.Seller] = s.Products
	}
	finds, err := m.findAll(ctx, game, lookFor, products, region)
	if err != nil {
		return nil, err
	}
	for i := range finds {
		if keeps[i] && finds[i].outcome == OutcomeNotFound {
			finds[i].outcome = OutcomeFound // for another Platform
		}
	}
	return finds, nil
}

// chosenPlatforms returns the Platforms the user chose for a game, nil when
// they chose none.
func chosenPlatforms(ctx context.Context, db bun.IDB, userGameID string) ([]string, error) {
	var out []string
	if err := db.NewRaw(
		`SELECT platform FROM price_wanted_platforms WHERE user_game_id = ? ORDER BY platform COLLATE "C"`, userGameID,
	).Scan(ctx, &out); err != nil {
		return nil, fmt.Errorf("load wanted platforms: %w", err)
	}
	return out, nil
}

// storeChoice replaces the Platforms chosen for a game; nil is none.
func storeChoice(ctx context.Context, tx bun.Tx, userGameID string, platforms []string) error {
	if _, err := tx.NewRaw(`DELETE FROM price_wanted_platforms WHERE user_game_id = ?`, userGameID).Exec(ctx); err != nil {
		return fmt.Errorf("clear wanted platforms: %w", err)
	}
	if _, err := tx.NewRaw(
		`INSERT INTO price_wanted_platforms (user_game_id, platform) SELECT ?, unnest(?::text[])`,
		userGameID, pgdialect.Array(append([]string{}, platforms...)),
	).Exec(ctx); err != nil {
		return fmt.Errorf("store wanted platforms: %w", err)
	}
	return nil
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
