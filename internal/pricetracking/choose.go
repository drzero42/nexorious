package pricetracking

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// Choice is a product the user can add as a Listing.
type Choice struct {
	Product  seller.Product
	Discount int
	// Listed: the game already has a Listing for it.
	Listed bool
}

// search returns what s finds for title, and keeps the prices, so adding one
// of the products asks for nothing again.
func (m *Module) search(ctx context.Context, s registered, title, region string) ([]quote, error) {
	products, err := s.Search(ctx, s.client, title, region)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return m.keep(ctx, s, products, region)
}

// Choices returns the products of a Seller to choose Listings from: those
// IGDB named when it was last asked, then what the Seller's search finds for
// query, by default the game's title, those titled so first. A product that is
// Gone or for none of the wanted Platforms is left out.
func (m *Module) Choices(ctx context.Context, userID, userGameID, sellerName, query string) ([]Choice, error) {
	s, err := m.sellerNamed(sellerName)
	if err != nil {
		return nil, err
	}
	target, err := loadTarget(ctx, m.db, userID, userGameID, false)
	if err != nil {
		return nil, err
	}
	if !overlap(s.facts.Platforms, target.Platforms) {
		return nil, nil
	}
	var game struct {
		Title    string   `bun:"title"`
		Products []string `bun:"igdb_product_ids,array"`
	}
	if err := m.db.NewRaw(
		`SELECT g.title, COALESCE(s.igdb_product_ids, '{}') AS igdb_product_ids
		 FROM user_games ug JOIN games g ON g.id = ug.game_id
		 LEFT JOIN price_target_sellers s ON s.user_game_id = ug.id AND s.seller = ?
		 WHERE ug.id = ?`, sellerName, userGameID,
	).Scan(ctx, &game); err != nil {
		return nil, fmt.Errorf("load tracked game: %w", err)
	}
	var listed []string
	if err := m.db.NewRaw(
		`SELECT product_id FROM price_listings WHERE user_game_id = ? AND seller = ?`, userGameID, sellerName,
	).Scan(ctx, &listed); err != nil {
		return nil, fmt.Errorf("load listed products: %w", err)
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return nil, err
	}
	if query == "" {
		query = game.Title
	}

	var named map[string]quote
	var found []quote
	if err := m.withPatience(ctx, func(ctx context.Context) (err error) {
		if named, err = m.quotes(ctx, s, game.Products, reg, nil); err != nil {
			return err
		}
		found, err = m.search(ctx, s, query, reg)
		return err
	}); err != nil {
		return nil, err
	}
	// A search finds what only shares a word too.
	titled := map[bool][]quote{}
	for _, q := range found {
		match := titleMatches(q.Title, query)
		titled[match] = append(titled[match], q)
	}
	var all []quote
	for _, id := range game.Products {
		if q, ok := named[id]; ok {
			all = append(all, q)
		}
	}
	all = append(append(all, titled[true]...), titled[false]...)

	isListed := map[string]bool{}
	for _, id := range listed {
		isListed[id] = true
	}
	var out []Choice
	seen := map[string]bool{}
	for _, q := range all {
		if q.State == enum.ListingGone || seen[q.ID] || !overlap(q.Platforms, target.Platforms) {
			continue
		}
		seen[q.ID] = true
		out = append(out, Choice{Product: q.Product, Discount: Discount(q.Price), Listed: isListed[q.ID]})
	}
	return out, nil
}

// AddListings adds products of a Seller to the user's tracked game, with
// their prices. A product that is Gone, unknown to the Seller or for none of
// the wanted Platforms is left out, and one that is already listed stays as it is.
// Adding where the game was not found, or from a Storefront it isn't wanted from,
// chooses the Storefront for the game too.
func (m *Module) AddListings(ctx context.Context, userID, userGameID, sellerName string, productIDs []string) (Tracking, error) {
	s, err := m.sellerNamed(sellerName)
	if err != nil {
		return Tracking{}, err
	}
	if _, err := loadTarget(ctx, m.db, userID, userGameID, false); err != nil {
		return Tracking{}, err
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return Tracking{}, err
	}
	var quotes map[string]quote
	if err := m.withPatience(ctx, func(ctx context.Context) (err error) {
		quotes, err = m.quotes(ctx, s, productIDs, reg, nil)
		return err
	}); err != nil {
		return Tracking{}, err
	}
	err = m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Locked in the order want does.
		if _, err := wishlisted(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		target, err := loadTarget(ctx, tx, userID, userGameID, true)
		if err != nil {
			return err
		}
		now, err := region(ctx, tx, userID)
		if err != nil {
			return err
		}
		added := false
		for _, id := range productIDs {
			q, ok := quotes[id]
			if !ok || q.State == enum.ListingGone || !overlap(q.Platforms, target.Platforms) {
				continue
			}
			added = true
			if err := insertListing(ctx, tx, userGameID, sellerName, q, target.MinDiscount, now == reg, false); err != nil {
				return err
			}
		}
		if !added {
			return nil
		}
		_, outcomes, err := storedSellers(ctx, tx, userGameID)
		if err != nil {
			return err
		}
		if _, err := tx.NewRaw(
			`INSERT INTO price_target_sellers (user_game_id, seller, igdb_product_ids, outcome) VALUES (?, ?, '{}', ?)
			 ON CONFLICT (user_game_id, seller) DO UPDATE SET outcome = EXCLUDED.outcome`,
			userGameID, sellerName, OutcomeFound,
		).Exec(ctx); err != nil {
			return fmt.Errorf("record found seller: %w", err)
		}
		if outcomes[sellerName] == OutcomeFound {
			return nil
		}
		if !slices.Contains(target.Storefronts, s.facts.Storefront) {
			target.Storefronts = append(target.Storefronts, s.facts.Storefront)
			if err := target.save(ctx, tx, userGameID); err != nil {
				return err
			}
		}
		return storefrontsWanted.store(ctx, tx, userGameID, target.Storefronts)
	})
	if err != nil {
		return Tracking{}, err
	}
	return m.Get(ctx, userID, userGameID)
}

// RemoveListing removes one of the user's Listings. The game stays tracked.
func (m *Module) RemoveListing(ctx context.Context, userID, listingID string) error {
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := lockListing(ctx, tx, userID, listingID); err != nil {
			return err
		}
		if _, err := tx.NewRaw(`DELETE FROM price_listings WHERE id = ?`, listingID).Exec(ctx); err != nil {
			return fmt.Errorf("remove listing: %w", err)
		}
		return nil
	})
}

// lockListing loads one of the user's Listings and its game's minimum
// discount, locking both.
func lockListing(ctx context.Context, tx bun.Tx, userID, listingID string) (targetedRow, error) {
	var row targetedRow
	err := tx.NewRaw(
		`SELECT `+listingColumns+`, t.min_discount FROM price_listings l
		 JOIN price_targets t ON t.user_game_id = l.user_game_id
		 JOIN user_games ug ON ug.id = l.user_game_id
		 WHERE l.id = ? AND ug.user_id = ? FOR UPDATE OF t, l`, listingID, userID,
	).Scan(ctx, &row)
	if errors.Is(err, sql.ErrNoRows) {
		return targetedRow{}, ErrNotFound
	}
	if err != nil {
		return targetedRow{}, fmt.Errorf("load listing: %w", err)
	}
	return row, nil
}
