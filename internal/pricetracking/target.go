package pricetracking

import (
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// Discount is how much lower than its regular price p is, in whole percent,
// rounded to the nearest.
func Discount(p *seller.Price) int {
	if p == nil || p.Regular <= 0 {
		return 0
	}
	return int((200*(p.Regular-p.Current) + p.Regular) / (2 * p.Regular))
}

// onTarget reports whether the listing meets the Price target: it is free, its
// discount is at least the game's minimum, or its price is at most its own
// maximum. A maximum in another currency than the price is ignored.
func (l *listingRow) onTarget(minDiscount int) bool {
	if l.State != nil && *l.State == enum.ListingFree {
		return true
	}
	p := l.price()
	if p == nil {
		return false
	}
	if Discount(p) >= minDiscount {
		return true
	}
	return l.MaxPrice != nil && !l.maxPriceIgnored() && p.Current <= *l.MaxPrice
}

// maxPriceIgnored reports whether the listing's maximum price is in another
// currency than its price, as after a change of deal region.
func (l *listingRow) maxPriceIgnored() bool {
	return l.MaxPrice != nil && l.Currency != nil && (l.MaxPriceCurrency == nil || *l.MaxPriceCurrency != *l.Currency)
}
