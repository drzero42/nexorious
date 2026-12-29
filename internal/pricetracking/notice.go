package pricetracking

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
)

// NoticeKind is what a user is told about a Listing.
type NoticeKind string

const (
	// NoticeOnTarget: the Listing met the Price target.
	NoticeOnTarget NoticeKind = "on_target"
	// NoticeGone: the Listing's product can no longer be bought.
	NoticeGone NoticeKind = "gone"

	// noticeStarted is NoticeOnTarget for TakeStarted alone.
	noticeStarted NoticeKind = "started"
)

// Notice is one thing to tell a user about a Listing.
type Notice struct {
	Kind       NoticeKind
	UserGameID string
	GameTitle  string
	// Edition is the product's title, empty when it is only the game's.
	Edition string
	Seller  string
	Listing Listing
}

// see records on the listing what its Seller reported, and what that makes
// the user to be told. quiet: the user is looking at it. The first price in a
// deal region is always quiet.
func (l *listingRow) see(q quote, minDiscount int, quiet bool) {
	quiet = quiet || l.CheckedAt == nil
	wasGone := l.State != nil && *l.State == enum.ListingGone
	l.State, l.CheckedAt = &q.State, &q.FetchedAt
	l.Price, l.Regular, l.Currency = columns(q.Price)
	if len(q.Platforms) > 0 { // unknown of a product that is gone
		l.Platforms = q.Platforms
	}
	l.settle(minDiscount, quiet)
	if q.State == enum.ListingGone && !wasGone && !quiet {
		kind := NoticeGone
		l.PendingNotice = &kind
	}
}

// settle decides whether the user is to be told that the listing is on
// target, once per sale: when it comes on target, and again only for a lower
// price than they were told of. A price seen on screen counts as told. When
// it goes off target the sale is over, and the next one is told of again.
func (l *listingRow) settle(minDiscount int, quiet bool) {
	if l.PendingNotice != nil && *l.PendingNotice != NoticeGone && (quiet || !l.onTarget(minDiscount)) {
		l.PendingNotice = nil
	}
	if !l.onTarget(minDiscount) {
		l.NotifiedPrice = nil
		return
	}
	var price int64 // a free product may come without a price
	if l.Price != nil {
		price = *l.Price
	}
	if l.NotifiedPrice != nil && price >= *l.NotifiedPrice {
		return
	}
	l.NotifiedPrice = &price
	if !quiet {
		kind := NoticeOnTarget
		l.PendingNotice = &kind
	}
}

// Check looks up the prices of the user's Listings at one Seller, but not of
// those that are Gone: they wait for the user. What the user is to be told
// stays on the Listings until TakeNotices, unless quiet, when they are looking
// at the result. When the Seller doesn't answer (ErrNoAnswer), every Listing
// stays as it was.
func (m *Module) Check(ctx context.Context, userID, sellerName string, quiet bool) error {
	s, err := m.sellerNamed(sellerName)
	if err != nil {
		return err
	}
	if off, err := switchedOff(ctx, m.db); err != nil || slices.Contains(off, sellerName) {
		return err // switched off since the check started
	}
	reg, err := region(ctx, m.db, userID)
	if err != nil {
		return err
	}
	listings, err := checkable(ctx, m.db, userID, sellerName, false)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(listings))
	seen := map[string]time.Time{}
	for _, l := range listings {
		ids = append(ids, l.ProductID)
		if l.CheckedAt != nil && l.CheckedAt.After(seen[l.ProductID]) {
			seen[l.ProductID] = *l.CheckedAt
		}
	}
	quotes, err := m.quotes(ctx, s, ids, reg, seen)
	if err != nil {
		return err
	}
	return m.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		listings, err := checkable(ctx, tx, userID, sellerName, true)
		if err != nil {
			return err
		}
		// ForgetPrices waits for the listings: a region changed before they
		// were locked is seen here, and one changed after clears them again.
		if now, err := region(ctx, tx, userID); err != nil || now != reg {
			return err
		}
		for _, l := range listings {
			q, ok := quotes[l.ProductID]
			if !ok {
				continue // added since
			}
			if l.CheckedAt != nil && q.FetchedAt.Before(*l.CheckedAt) {
				continue // another check overtook this one
			}
			l.see(q, l.MinDiscount, quiet)
			if err := l.save(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

// targetedRow is a listing with the minimum discount of its game.
type targetedRow struct {
	listingRow
	MinDiscount int `bun:"min_discount"`
}

// checkable loads the user's Listings at a Seller that aren't Gone, and with
// lock keeps them and their targets as they are until the transaction ends.
func checkable(ctx context.Context, db bun.IDB, userID, sellerName string, lock bool) ([]targetedRow, error) {
	query := `SELECT ` + listingColumns + `, t.min_discount FROM price_listings l
		JOIN price_targets t ON t.user_game_id = l.user_game_id
		JOIN user_games ug ON ug.id = l.user_game_id
		WHERE ug.user_id = ? AND l.seller = ? AND l.state IS DISTINCT FROM ?
		ORDER BY l.user_game_id, l.id`
	if lock {
		query += ` FOR UPDATE OF t, l`
	}
	var rows []targetedRow
	if err := db.NewRaw(query, userID, sellerName, enum.ListingGone).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load listings to check: %w", err)
	}
	return rows, nil
}

// TakeNotices returns what the user is to be told, and marks it told. Send it
// in the same transaction. What TakeStarted takes is left out.
func TakeNotices(ctx context.Context, tx bun.Tx, userID string) ([]Notice, error) {
	return takeNotices(ctx, tx, userID, `l.pending_notice <> ?`, noticeStarted)
}

// takeNotices is TakeNotices for the Listings (alias l) where holds for.
func takeNotices(ctx context.Context, tx bun.Tx, userID, where string, args ...any) ([]Notice, error) {
	var rows []struct {
		targetedRow
		GameTitle string `bun:"game_title"`
	}
	if err := tx.NewRaw(
		`SELECT `+listingColumns+`, t.min_discount, g.title AS game_title FROM price_listings l
		 JOIN price_targets t ON t.user_game_id = l.user_game_id
		 JOIN user_games ug ON ug.id = l.user_game_id
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ? AND `+where+`
		 ORDER BY l.user_game_id, l.id FOR UPDATE OF t, l`, append([]any{userID}, args...)...,
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load price notices: %w", err)
	}
	var out []Notice
	for _, r := range rows {
		n := Notice{
			Kind: *r.PendingNotice, UserGameID: r.UserGameID, GameTitle: r.GameTitle, Seller: r.Seller,
			Edition: edition(r.Title, r.GameTitle), Listing: r.listing(r.MinDiscount),
		}
		out = append(out, n)
		if _, err := tx.NewRaw(`UPDATE price_listings SET pending_notice = NULL WHERE id = ?`, r.ID).Exec(ctx); err != nil {
			return nil, fmt.Errorf("mark price notice told: %w", err)
		}
	}
	// Sorted here, as the rows are locked in the order every check locks them.
	slices.SortStableFunc(out, func(a, b Notice) int { return strings.Compare(a.GameTitle, b.GameTitle) })
	return out, nil
}

// edition returns the title of a game's product, empty when it is only the
// game's.
func edition(product, game string) string {
	if plainTitle(product) == plainTitle(game) {
		return ""
	}
	return product
}
