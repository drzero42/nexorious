package notify

import (
	"strings"

	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// wishlistLines renders one line per Listing, each followed by its product's
// URL when productURLs.
func wishlistLines(lang string, listings []WishlistListing, productURLs bool) string {
	var lines []string
	for _, l := range listings {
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
		lines = append(lines, tr(lang, id, data, nil))
		if productURLs && l.URL != "" {
			lines = append(lines, l.URL)
		}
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
