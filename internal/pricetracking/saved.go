package pricetracking

import (
	"context"
	"errors"
	"fmt"

	"github.com/uptrace/bun"
)

// Saved is what a Nexorious export carries of one wishlisted game's price
// tracking. It has no prices.
type Saved struct {
	// Platforms and Storefronts are those the user chose for the game, nil for
	// their defaults.
	Platforms   []string
	Storefronts []string
	// Target is nil for a game that isn't tracked.
	Target *SavedTarget
}

// SavedTarget is a tracked game's Price target and Listings.
type SavedTarget struct {
	MinDiscount int
	// Platforms and Storefronts are those the game is tracked for, chosen or
	// not.
	Platforms   []string
	Storefronts []string
	Sellers     []SavedSeller
	Listings    []SavedListing
}

// SavedSeller is what was found of a tracked game at a Seller.
type SavedSeller struct {
	Seller string
	// Products are the ones IGDB names there.
	Products []string
	Outcome  Outcome
}

// SavedListing is a Listing without its price.
type SavedListing struct {
	Seller    string
	ProductID string
	Title     string
	URL       string
	Platforms []string
	// MaxPrice is nil for none; it is in MaxPriceCurrency.
	MaxPrice         *int64
	MaxPriceCurrency string
}

// LoadSaved returns the price tracking of the user's wishlisted games, by user game
// ID. A game with none is left out.
func LoadSaved(ctx context.Context, db bun.IDB, userID string) (map[string]*Saved, error) {
	out := map[string]*Saved{}
	of := func(userGameID string) *Saved {
		if out[userGameID] == nil {
			out[userGameID] = &Saved{}
		}
		return out[userGameID]
	}

	for _, c := range []struct {
		choice
		saved func(*Saved) *[]string
	}{
		{platformsWanted, func(s *Saved) *[]string { return &s.Platforms }},
		{storefrontsWanted, func(s *Saved) *[]string { return &s.Storefronts }},
	} {
		var rows []struct {
			UserGameID string `bun:"user_game_id"`
			Value      string `bun:"value"`
		}
		if err := db.NewRaw(
			`SELECT w.user_game_id, w.? AS value FROM ? w JOIN user_games ug ON ug.id = w.user_game_id
			 WHERE ug.user_id = ? ORDER BY w.? COLLATE "C"`, bun.Ident(c.column), bun.Ident(c.table), userID, bun.Ident(c.column),
		).Scan(ctx, &rows); err != nil {
			return nil, fmt.Errorf("load %s: %w", c.table, err)
		}
		for _, r := range rows {
			values := c.saved(of(r.UserGameID))
			*values = append(*values, r.Value)
		}
	}

	var targets []struct {
		UserGameID string `bun:"user_game_id"`
		target
	}
	if err := db.NewRaw(
		`SELECT t.user_game_id, t.min_discount, t.platforms, t.storefronts FROM price_targets t
		 JOIN user_games ug ON ug.id = t.user_game_id WHERE ug.user_id = ?`, userID,
	).Scan(ctx, &targets); err != nil {
		return nil, fmt.Errorf("load price targets: %w", err)
	}
	for _, t := range targets {
		of(t.UserGameID).Target = &SavedTarget{MinDiscount: t.MinDiscount, Platforms: t.Platforms, Storefronts: t.Storefronts}
	}
	// tracked returns nil for a game tracked since then.
	tracked := func(userGameID string) *SavedTarget {
		if s := out[userGameID]; s != nil {
			return s.Target
		}
		return nil
	}

	var sellers []struct {
		UserGameID string   `bun:"user_game_id"`
		Seller     string   `bun:"seller"`
		Products   []string `bun:"igdb_product_ids,array"`
		Outcome    Outcome  `bun:"outcome"`
	}
	if err := db.NewRaw(
		`SELECT s.user_game_id, s.seller, s.igdb_product_ids, COALESCE(s.outcome, '') AS outcome FROM price_target_sellers s
		 JOIN user_games ug ON ug.id = s.user_game_id
		 WHERE ug.user_id = ? AND (s.outcome IS NOT NULL OR s.igdb_product_ids <> '{}') ORDER BY s.seller`, userID,
	).Scan(ctx, &sellers); err != nil {
		return nil, fmt.Errorf("load price target sellers: %w", err)
	}
	for _, s := range sellers {
		if t := tracked(s.UserGameID); t != nil {
			t.Sellers = append(t.Sellers, SavedSeller{Seller: s.Seller, Products: s.Products, Outcome: s.Outcome})
		}
	}

	var listings []listingRow
	if err := db.NewRaw(
		`SELECT `+listingColumns+` FROM price_listings l JOIN user_games ug ON ug.id = l.user_game_id
		 WHERE ug.user_id = ? ORDER BY l.created_at, l.id`, userID,
	).Scan(ctx, &listings); err != nil {
		return nil, fmt.Errorf("load listings: %w", err)
	}
	for _, l := range listings {
		if t := tracked(l.UserGameID); t != nil {
			s := SavedListing{Seller: l.Seller, ProductID: l.ProductID, Title: l.Title, URL: l.URL, Platforms: l.Platforms, MaxPrice: l.MaxPrice}
			if l.MaxPriceCurrency != nil {
				s.MaxPriceCurrency = *l.MaxPriceCurrency
			}
			t.Listings = append(t.Listings, s)
		}
	}
	return out, nil
}

// Restore gives the user's game the price tracking an export carried, in the
// transaction that imports the game, and returns how many Listings it restored.
// Only a game on the Wishlist gets it, and only when it isn't tracked and has
// no Platforms or Storefronts chosen for it. It asks neither IGDB nor a Seller:
// the Listings wait for their first price. The caller has checked the values.
func Restore(ctx context.Context, tx bun.Tx, userID, userGameID string, s Saved) (listings int, err error) {
	if _, err := wishlisted(ctx, tx, userID, userGameID, true); errors.Is(err, ErrNotWishlisted) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	if _, err := loadTarget(ctx, tx, userID, userGameID, false); !errors.Is(err, ErrNotTracked) {
		return 0, err
	}
	choices := []choice{platformsWanted, storefrontsWanted}
	for _, c := range choices {
		if chosen, err := c.load(ctx, tx, userGameID); err != nil || len(chosen) > 0 {
			return 0, err
		}
	}
	for i, values := range [][]string{s.Platforms, s.Storefronts} {
		if err := choices[i].store(ctx, tx, userGameID, values); err != nil {
			return 0, err
		}
	}
	t := s.Target
	if t == nil {
		return 0, nil
	}
	if err := insertTarget(ctx, tx, userGameID, target{MinDiscount: t.MinDiscount, Platforms: t.Platforms, Storefronts: t.Storefronts}); err != nil {
		return 0, err
	}
	for _, f := range t.Sellers {
		found := find{igdbProducts: f.Products, outcome: f.Outcome}
		if err := found.save(ctx, tx, userGameID, f.Seller, t.MinDiscount, false, false); err != nil {
			return 0, err
		}
	}
	for _, l := range t.Listings {
		q := quote{}
		q.ID, q.Title, q.URL, q.Platforms = l.ProductID, l.Title, l.URL, l.Platforms
		if err := insertListing(ctx, tx, userGameID, l.Seller, q, t.MinDiscount, false, false); err != nil {
			return 0, err
		}
		if l.MaxPrice == nil {
			continue
		}
		if _, err := tx.NewRaw(
			`UPDATE price_listings SET max_price = ?, max_price_currency = ? WHERE user_game_id = ? AND seller = ? AND product_id = ?`,
			*l.MaxPrice, l.MaxPriceCurrency, userGameID, l.Seller, l.ProductID,
		).Exec(ctx); err != nil {
			return 0, fmt.Errorf("restore maximum price: %w", err)
		}
	}
	return len(t.Listings), nil
}
