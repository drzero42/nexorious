package pricetracking

import (
	"context"
	"fmt"
	"slices"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/filter"
)

// Summary is what the Wishlist page shows of a tracked game's prices.
type Summary struct {
	// Best is nil when no Listing has a price; NoPrice then says why.
	Best    *Best
	NoPrice NoPrice
}

// Best is the Listing of a game with its best price.
type Best struct {
	Listing Listing
	// Edition is the product's title, empty when it is only the game's.
	Edition string
	Seller  string
	// SellerName is what the user knows the Seller by.
	SellerName string
	Storefront string
}

// NoPrice is why a tracked game has no price. When several hold, it is the
// first of noPriceOrder.
type NoPrice string

const (
	// NoPriceChoose: a Seller has products to choose from.
	NoPriceChoose      NoPrice = "choose_product"
	NoPriceNotReleased NoPrice = "not_released"
	NoPriceNotInRegion NoPrice = "not_in_region"
	// NoPriceUnchecked: the price is not looked up yet in the user's deal region.
	NoPriceUnchecked  NoPrice = "unchecked"
	NoPriceGone       NoPrice = "gone"
	NoPriceUnanswered NoPrice = "unanswered"
	NoPriceNotFound   NoPrice = "not_found"
	// NoPriceNothingSold: no Storefront the game is wanted from sells for its
	// wanted Platforms.
	NoPriceNothingSold NoPrice = "nothing_sold"
)

// noPriceOrder starts with what the user can do something about.
// NoPriceNothingSold is left: it holds when none of these does.
var noPriceOrder = []NoPrice{
	NoPriceChoose, NoPriceNotReleased, NoPriceNotInRegion, NoPriceUnchecked, NoPriceGone, NoPriceUnanswered, NoPriceNotFound,
}

// Summaries returns the Summary of each of the games that is tracked, by user
// game ID, and none while price tracking is switched off. It asks no Seller.
func (m *Module) Summaries(ctx context.Context, userGameIDs []string) (map[string]Summary, error) {
	out := map[string]Summary{}
	if len(userGameIDs) == 0 {
		return out, nil
	}
	var games []struct {
		UserGameID  string `bun:"user_game_id"`
		Title       string `bun:"title"`
		MinDiscount int    `bun:"min_discount"`
	}
	if err := m.db.NewRaw(
		`SELECT t.user_game_id, g.title, t.min_discount FROM price_targets t
		 JOIN user_games ug ON ug.id = t.user_game_id JOIN games g ON g.id = ug.game_id
		 WHERE `+isOn+` AND t.user_game_id IN (?)`, bun.List(userGameIDs),
	).Scan(ctx, &games); err != nil {
		return nil, fmt.Errorf("load tracked games: %w", err)
	}
	if len(games) == 0 {
		return out, nil
	}
	var looked []struct {
		UserGameID string  `bun:"user_game_id"`
		Seller     string  `bun:"seller"`
		Outcome    Outcome `bun:"outcome"`
	}
	if err := m.db.NewRaw(
		`SELECT user_game_id, seller, outcome FROM price_target_sellers WHERE outcome IS NOT NULL AND user_game_id IN (?)`, bun.List(userGameIDs),
	).Scan(ctx, &looked); err != nil {
		return nil, fmt.Errorf("load the sellers of tracked games: %w", err)
	}
	var rows []listingRow
	if err := m.db.NewRaw(
		`SELECT `+listingColumns+` FROM price_listings l WHERE l.user_game_id IN (?) ORDER BY l.created_at, l.id`, bun.List(userGameIDs),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load listings: %w", err)
	}

	names, err := LoadSellerNames(ctx, m.db)
	if err != nil {
		return nil, err
	}

	type at struct{ userGameID, seller string }
	outcomes, listings := map[at]Outcome{}, map[at][]listingRow{}
	for _, l := range looked {
		outcomes[at{l.UserGameID, l.Seller}] = l.Outcome
	}
	for _, r := range rows {
		key := at{r.UserGameID, r.Seller}
		listings[key] = append(listings[key], r)
	}
	off, err := switchedOff(ctx, m.db)
	if err != nil {
		return nil, err
	}
	for _, g := range games {
		var priced []Best
		holds := map[NoPrice]bool{}
		for _, s := range m.sellers {
			if slices.Contains(off, s.facts.Name) {
				continue
			}
			key := at{g.UserGameID, s.facts.Name}
			if len(listings[key]) == 0 {
				holds[noPriceOfOutcome(outcomes[key])] = true
			}
			for _, r := range listings[key] {
				l := r.listing(g.MinDiscount)
				if l.Price == nil && l.State != enum.ListingFree {
					holds[noPriceOfState(l.State)] = true
					continue
				}
				priced = append(priced, Best{Listing: l, Edition: edition(r.Title, g.Title), Seller: s.facts.Name, SellerName: names.Of(s.facts.Name), Storefront: s.facts.Storefront})
			}
		}
		if len(priced) > 0 {
			best := bestOf(priced)
			out[g.UserGameID] = Summary{Best: &best}
			continue
		}
		s := Summary{NoPrice: NoPriceNothingSold}
		for _, why := range noPriceOrder {
			if holds[why] {
				s.NoPrice = why
				break
			}
		}
		out[g.UserGameID] = s
	}
	return out, nil
}

// bestOf returns the best of one game's prices, at least one: those on target
// go before the others, then free, then the lowest price. Prices in different
// currencies can't be compared, so then the highest discount wins.
func bestOf(prices []Best) Best {
	var compared []Best
	for _, p := range prices {
		if p.Listing.OnTarget {
			compared = append(compared, p)
		}
	}
	if len(compared) == 0 {
		compared = prices
	}
	mixed := false
	for _, p := range compared {
		if p.Listing.State == enum.ListingFree {
			return p
		}
		mixed = mixed || p.Listing.Price.Currency != compared[0].Listing.Price.Currency
	}
	best := compared[0]
	for _, p := range compared[1:] {
		if mixed && p.Listing.Discount > best.Listing.Discount || !mixed && p.Listing.Price.Current < best.Listing.Price.Current {
			best = p
		}
	}
	return best
}

func noPriceOfState(s enum.ListingState) NoPrice {
	switch s {
	case enum.ListingNotReleased:
		return NoPriceNotReleased
	case enum.ListingNotInRegion:
		return NoPriceNotInRegion
	case enum.ListingGone:
		return NoPriceGone
	}
	return NoPriceUnchecked
}

// noPriceOfOutcome is for a Seller the game has no Listing at.
func noPriceOfOutcome(o Outcome) NoPrice {
	switch o {
	case OutcomeFound:
		return NoPriceChoose
	case OutcomeUnanswered:
		return NoPriceUnanswered
	case OutcomeNotFound:
		return NoPriceNotFound
	}
	return NoPriceNothingSold
}

// hasOnTarget is listingRow.onTarget, with Discount, in SQL: it holds for a user
// game (alias ug) with a Listing on target. TestWishlist_BestPriceAndOnTarget
// keeps the two the same.
const hasOnTarget = `EXISTS (
	SELECT 1 FROM price_targets t JOIN price_listings l ON l.user_game_id = t.user_game_id
	WHERE t.user_game_id = ug.id AND ` + mayAsk + ` AND (l.state = 'free' OR (l.price IS NOT NULL AND (
		(l.regular_price > 0 AND (200 * (l.regular_price - l.price) + l.regular_price) / (2 * l.regular_price) >= t.min_discount)
		OR (l.max_price_currency = l.currency AND l.price <= l.max_price)))))`

// ApplyOnTarget keeps the games with a Listing on target; none while price
// tracking is switched off.
func ApplyOnTarget(fb *filter.FilterBuilder) {
	fb.AddWhere(func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where(isOn+` AND `+hasOnTarget, pgdialect.Array(optIn))
	})
}
