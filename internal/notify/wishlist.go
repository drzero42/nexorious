package notify

import (
	"strings"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// maxWishlistBytes keeps a message within what a service takes, which refuses
// a longer one as a whole (Telegram: 4096 characters).
const maxWishlistBytes = 3500

// wishlistLines renders one line per Listing, each followed by its product's
// URL when productURLs. When they don't all fit, the last line says how many
// more there are.
func wishlistLines(lang string, listings []WishlistListing, productURLs bool) string {
	var lines []string
	size := 0
	for i, l := range listings {
		game := l.Game
		if l.Edition != "" {
			game += " (" + l.Edition + ")"
		}
		data := map[string]any{"Game": game, "Seller": l.Seller, "Discount": l.Discount}
		id := "wishlist_listing"
		switch {
		case l.Free:
			id += "_free"
		case l.Price != nil:
			data["Price"] = formatPrice(lang, *l.Price, l.Currency)
			id += "_priced"
			if l.Discount > 0 {
				id = "wishlist_listing_discounted"
			}
		}
		line := tr(lang, id, data, nil)
		if productURLs && l.URL != "" {
			line += "\n" + l.URL
		}
		if size += len(line) + 1; size > maxWishlistBytes {
			more := len(listings) - i
			lines = append(lines, tr(lang, "wishlist_more", map[string]any{"Count": more}, more))
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// formatPrice writes hundredths of a currency as "14.49 EUR", with the
// separators of lang and the decimals the currency has.
func formatPrice(lang string, hundredths int64, code string) string {
	decimals := 2
	if unit, err := currency.ParseISO(code); err == nil && hundredths%100 == 0 {
		decimals, _ = currency.Standard.Rounding(unit)
	}
	p := message.NewPrinter(language.Make(lang))
	return p.Sprint(number.Decimal(float64(hundredths)/100, number.Scale(decimals))) + " " + code
}
