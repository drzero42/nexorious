package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
)

// SetMinDiscount changes the minimum discount of the user's tracked game. A
// price that is now on target is on screen, so it is not notified.
func (m *Module) SetMinDiscount(ctx context.Context, userID, userGameID string, percent int) error {
	if err := validDiscount(percent); err != nil {
		return err
	}
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := loadTarget(ctx, tx, userID, userGameID, true); err != nil {
			return err
		}
		if _, err := tx.NewRaw(`UPDATE price_targets SET min_discount = ? WHERE user_game_id = ?`, percent, userGameID).Exec(ctx); err != nil {
			return fmt.Errorf("set minimum discount: %w", err)
		}
		var listings []listingRow
		if err := tx.NewRaw(
			`SELECT `+listingColumns+` FROM price_listings l WHERE l.user_game_id = ? ORDER BY l.id FOR UPDATE`, userGameID,
		).Scan(ctx, &listings); err != nil {
			return fmt.Errorf("load listings: %w", err)
		}
		for _, l := range listings {
			l.settle(percent, true)
			if err := l.save(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetMaxPrice changes the maximum price of one of the user's Listings, in
// hundredths of the currency its price is in; nil removes it. A Listing
// without a price has no currency to set one in.
func (m *Module) SetMaxPrice(ctx context.Context, userID, listingID string, price *int64) error {
	if price != nil && *price < 0 {
		return fmt.Errorf("maximum price %d: %w", *price, ErrInvalid)
	}
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		l, err := lockListing(ctx, tx, userID, listingID)
		if err != nil {
			return err
		}
		l.MaxPrice, l.MaxPriceCurrency = price, nil
		if price != nil {
			if l.Currency == nil {
				return fmt.Errorf("a maximum price for a listing without a price: %w", ErrInvalid)
			}
			l.MaxPriceCurrency = l.Currency
		}
		l.settle(l.MinDiscount, true)
		return l.save(ctx, tx)
	})
}

// save stores what can change of the listing.
func (l *listingRow) save(ctx context.Context, tx bun.Tx) error {
	if _, err := tx.NewRaw(
		`UPDATE price_listings SET state = ?, price = ?, regular_price = ?, currency = ?, platforms = ?, checked_at = ?,
		   max_price = ?, max_price_currency = ?, notified_price = ?, pending_notice = ?
		 WHERE id = ?`,
		l.State, l.Price, l.Regular, l.Currency, pgdialect.Array(l.Platforms), l.CheckedAt, l.MaxPrice, l.MaxPriceCurrency, l.NotifiedPrice, l.PendingNotice, l.ID,
	).Exec(ctx); err != nil {
		return fmt.Errorf("save listing: %w", err)
	}
	return nil
}

// ForgetPrices clears the prices of the user's Listings, as their deal region
// changed; call it in the transaction that changes it. The Listings and their
// maximum prices stay, and the next check fills in the prices without
// notifying. A Gone Listing stays Gone: that holds in every region.
func ForgetPrices(ctx context.Context, db bun.IDB, userID string) error {
	if _, err := db.NewRaw(
		`UPDATE price_listings SET state = NULL, price = NULL, regular_price = NULL, currency = NULL, checked_at = NULL,
		   notified_price = NULL, pending_notice = NULL
		 WHERE state IS DISTINCT FROM ? AND user_game_id IN (SELECT id FROM user_games WHERE user_id = ?)`,
		enum.ListingGone, userID,
	).Exec(ctx); err != nil {
		return fmt.Errorf("forget prices: %w", err)
	}
	return nil
}
