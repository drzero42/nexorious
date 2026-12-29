package notify

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func targetMet(t *testing.T, listings ...WishlistListing) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(WishlistTargetMetPayload{Listings: listings})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A price is written with the decimals its currency has and the separators of
// the recipient's language.
func TestFormatWishlist_Prices(t *testing.T) {
	price := func(p int64, currency string) WishlistListing {
		return WishlistListing{Game: "Hades", Seller: "GOG", Price: &p, Currency: currency, Discount: 50}
	}
	cases := []struct {
		lang    string
		listing WishlistListing
		want    string
	}{
		{"en", price(1449, "EUR"), "Hades on GOG: 14.49 EUR (50% off)"},
		{"es", price(1449, "EUR"), "Hades en GOG: 14,49 EUR (50 % de descuento)"},
		{"en", price(204000, "JPY"), "Hades on GOG: 2,040 JPY (50% off)"},
		{"en", price(1000, "XX"), "Hades on GOG: 10.00 XX (50% off)"},
		{"en", WishlistListing{Game: "Hades", Seller: "GOG", Free: true, Price: new(int64(0)), Currency: "EUR", Discount: 100}, "Hades on GOG: free"},
		{"es", WishlistListing{Game: "Hades", Seller: "GOG", Free: true}, "Hades en GOG: gratis"},
	}
	for _, c := range cases {
		if _, body, err := Format(c.lang, TypeWishlistTargetMet, targetMet(t, c.listing)); err != nil || body != c.want {
			t.Errorf("%s: %q, %v; want %q", c.lang, body, err, c.want)
		}
	}
}

// A push opens the Wishlist, so it leaves out the product URLs that a Shoutrrr
// message carries.
func TestFormatPush_LeavesOutProductURLs(t *testing.T) {
	raw := targetMet(t, WishlistListing{Game: "Hades", Seller: "GOG", Free: true, URL: "https://gog.example/h"})
	if _, body, _ := Format("en", TypeWishlistTargetMet, raw); !strings.Contains(body, "https://gog.example/h") {
		t.Errorf("Format body = %q, want the product URL", body)
	}
	if _, body, _ := FormatPush("en", TypeWishlistTargetMet, raw); body != "Hades on GOG: free" {
		t.Errorf("FormatPush body = %q, want no URL", body)
	}
	// Other events read the same in a push.
	sync := json.RawMessage(`{"storefront":"Steam"}`)
	_, want, _ := Format("en", TypeSyncCompleted, sync)
	if _, body, _ := FormatPush("en", TypeSyncCompleted, sync); body != want {
		t.Errorf("FormatPush body = %q, want %q", body, want)
	}
}

func TestFormatWishlist_SellerAnswersAgain(t *testing.T) {
	title, body, _ := Format("en", TypeWishlistSellerStatus, json.RawMessage(`{"seller":"GOG","answering":true}`))
	if title != "GOG is answering again" || body != "Your prices on GOG are being checked again." {
		t.Errorf("got %q, %q", title, body)
	}
}

// A message longer than a service takes is refused as a whole (Telegram: 4096
// characters), and the sale would never be told of: a long list is cut.
func TestFormatWishlist_LongListIsCut(t *testing.T) {
	var many []WishlistListing
	for range 100 {
		many = append(many, WishlistListing{Game: "A Game With a Fairly Long Name", Seller: "Steam", Free: true, URL: "https://store.steampowered.com/app/1145350"})
	}
	_, body, _ := Format("en", TypeWishlistTargetMet, targetMet(t, many...))
	lines := strings.Split(body, "\n")
	shown := strings.Count(body, "https://")
	if len(body) > 4000 || shown < 20 {
		t.Errorf("body has %d bytes and %d listings", len(body), shown)
	}
	if want := fmt.Sprintf("and %d more on your wishlist", 100-shown); lines[len(lines)-1] != want {
		t.Errorf("last line = %q, want %q", lines[len(lines)-1], want)
	}
}
