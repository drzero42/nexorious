package pricetracking

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// choice is something the user chooses for one wishlisted game and otherwise
// has a default for. Only what they chose has rows in its table.
type choice struct {
	table, column string
	ofDefaults    func(Defaults) []string
	// of is where a tracked game's Price target keeps it.
	of func(*target) *[]string
}

var (
	platformsWanted = choice{
		table: "price_wanted_platforms", column: "platform",
		ofDefaults: func(d Defaults) []string { return d.Platforms },
		of:         func(t *target) *[]string { return &t.Platforms },
	}
	storefrontsWanted = choice{
		table: "price_wanted_storefronts", column: "storefront",
		ofDefaults: func(d Defaults) []string { return d.Storefronts },
		of:         func(t *target) *[]string { return &t.Storefronts },
	}
)

// errOvertaken: what the user wants or the tracking changed while the Sellers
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

// wanted returns what holds for the user's wishlisted game, and whether they
// chose it for this game.
func (m *Module) wanted(ctx context.Context, userID, userGameID string, c choice) (values []string, chosen bool, err error) {
	if _, err := wishlisted(ctx, m.db, userID, userGameID, false); err != nil {
		return nil, false, err
	}
	values, err = c.load(ctx, m.db, userGameID)
	if err != nil || len(values) > 0 {
		return values, true, err
	}
	target, err := loadTarget(ctx, m.db, userID, userGameID, false)
	if err == nil {
		return *c.of(&target), false, nil
	}
	if !errors.Is(err, ErrNotTracked) {
		return nil, false, err
	}
	defaults, err := m.Defaults(ctx, userID)
	return c.ofDefaults(defaults), false, err
}

// want stores what the user chose, nil for the default, and brings the tracking
// in line.
func (m *Module) want(ctx context.Context, userID, userGameID string, c choice, values []string) error {
	game, err := wishlisted(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return err
	}
	before, err := loadTarget(ctx, m.db, userID, userGameID, false)
	tracked := err == nil
	if err != nil && !errors.Is(err, ErrNotTracked) {
		return err
	}
	after := before
	*c.of(&after) = values
	if values == nil {
		defaults, err := m.Defaults(ctx, userID)
		if err != nil {
			return err
		}
		*c.of(&after) = c.ofDefaults(defaults)
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return err
	}
	finds := make([]find, len(m.sellers))
	if tracked {
		if finds, err = m.findAdded(ctx, game, userGameID, before, after, reg); err != nil {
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
		if tracked != (err == nil) || !slices.Equal(target.Platforms, before.Platforms) || !slices.Equal(target.Storefronts, before.Storefronts) {
			return errOvertaken
		}
		if err := c.store(ctx, tx, userGameID, values); err != nil || !tracked {
			return err
		}
		if err := after.save(ctx, tx, userGameID); err != nil {
			return err
		}
		asked := []string{}
		for _, s := range m.sellers {
			if after.asks(s) {
				asked = append(asked, s.facts.Name)
			}
		}
		if _, err := tx.NewRaw(
			`DELETE FROM price_listings WHERE user_game_id = ? AND (NOT platforms && ?::text[] OR seller <> ALL(?::text[]))`,
			userGameID, pgdialect.Array(after.Platforms), pgdialect.Array(asked),
		).Exec(ctx); err != nil {
			return fmt.Errorf("remove listings no longer wanted: %w", err)
		}
		if _, err := tx.NewRaw(
			`UPDATE price_target_sellers SET outcome = NULL WHERE user_game_id = ? AND seller <> ALL(?::text[])`,
			userGameID, pgdialect.Array(asked),
		).Exec(ctx); err != nil {
			return fmt.Errorf("leave out sellers: %w", err)
		}
		now, err := region(ctx, tx, userID)
		if err != nil {
			return err
		}
		for i, s := range m.sellers {
			if finds[i].outcome == "" {
				continue // not asked
			}
			if err := finds[i].save(ctx, tx, userGameID, s.facts.Name, target.MinDiscount, now == reg, false); err != nil {
				return err
			}
		}
		return nil
	})
}

// findAdded looks for a tracked game's products where after asks for more than
// before: at the Sellers of an added Storefront, and on added Platforms at those
// that have no Listing for them. A Seller where the game was not found so far is
// asked again. A Seller that loses a Listing, as it is for no
// Platform still wanted, is asked for the others it has no Listing for too. The
// find of a Seller that isn't asked is empty.
func (m *Module) findAdded(ctx context.Context, game wishlistedGame, userGameID string, before, after target, region string) ([]find, error) {
	var listed []struct {
		Seller    string   `bun:"seller"`
		Platforms []string `bun:"platforms,array"`
	}
	if err := m.db.NewRaw(
		`SELECT seller, platforms FROM price_listings WHERE user_game_id = ?`, userGameID,
	).Scan(ctx, &listed); err != nil {
		return nil, fmt.Errorf("load the platforms of listings: %w", err)
	}
	stored, outcomes, err := storedSellers(ctx, m.db, userGameID)
	if err != nil {
		return nil, err
	}
	lookFor := make([][]string, len(m.sellers))
	keeps := make([]bool, len(m.sellers)) // a Listing
	for i, s := range m.sellers {
		if !after.asks(s) {
			continue
		}
		loses := false
		for _, l := range listed {
			if l.Seller == s.facts.Name {
				stays := overlap(l.Platforms, after.Platforms)
				keeps[i] = keeps[i] || stays
				loses = loses || !stays
			}
		}
		for _, p := range after.Platforms {
			covered := !loses && outcomes[s.facts.Name] == OutcomeFound && slices.Contains(before.Platforms, p)
			for _, l := range listed {
				covered = covered || (l.Seller == s.facts.Name && slices.Contains(l.Platforms, p))
			}
			if !covered {
				lookFor[i] = append(lookFor[i], p)
			}
		}
	}

	finds, err := m.findAll(ctx, game, after.Platforms, lookFor, stored, region)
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

// storedSellers returns the products IGDB named for a tracked game when it was
// last asked, and what looking for them came to, by Seller.
func storedSellers(ctx context.Context, db bun.IDB, userGameID string) (products map[string][]string, outcomes map[string]Outcome, err error) {
	var stored []struct {
		Seller   string   `bun:"seller"`
		Products []string `bun:"igdb_product_ids,array"`
		Outcome  Outcome  `bun:"outcome"`
	}
	if err := db.NewRaw(
		`SELECT seller, igdb_product_ids, COALESCE(outcome, '') AS outcome FROM price_target_sellers WHERE user_game_id = ?`, userGameID,
	).Scan(ctx, &stored); err != nil {
		return nil, nil, fmt.Errorf("load the sellers of a tracked game: %w", err)
	}
	products, outcomes = map[string][]string{}, map[string]Outcome{}
	for _, s := range stored {
		products[s.Seller], outcomes[s.Seller] = s.Products, s.Outcome
	}
	return products, outcomes, nil
}

// load returns what the user chose for a game, nil when they chose nothing.
func (c choice) load(ctx context.Context, db bun.IDB, userGameID string) ([]string, error) {
	var out []string
	if err := db.NewRaw(
		`SELECT ? FROM ? WHERE user_game_id = ? ORDER BY ? COLLATE "C"`, bun.Ident(c.column), bun.Ident(c.table), userGameID, bun.Ident(c.column),
	).Scan(ctx, &out); err != nil {
		return nil, fmt.Errorf("load %s: %w", c.table, err)
	}
	return out, nil
}

// store replaces what the user chose for a game; nil is nothing.
func (c choice) store(ctx context.Context, tx bun.Tx, userGameID string, values []string) error {
	if err := c.clear(ctx, tx, userGameID); err != nil {
		return err
	}
	if _, err := tx.NewRaw(
		`INSERT INTO ? (user_game_id, ?) SELECT ?, unnest(?::text[])`,
		bun.Ident(c.table), bun.Ident(c.column), userGameID, pgdialect.Array(append([]string{}, values...)),
	).Exec(ctx); err != nil {
		return fmt.Errorf("store %s: %w", c.table, err)
	}
	return nil
}

func (c choice) clear(ctx context.Context, db bun.IDB, userGameIDs ...string) error {
	if _, err := db.NewRaw(`DELETE FROM ? WHERE user_game_id IN (?)`, bun.Ident(c.table), bun.List(userGameIDs)).Exec(ctx); err != nil {
		return fmt.Errorf("clear %s: %w", c.table, err)
	}
	return nil
}
