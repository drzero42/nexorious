package seller

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

func TestPrices_AmountsAndCurrency(t *testing.T) {
	cases := []struct {
		seller Seller
		id     string
		region string
		want   Price
	}{
		// Steam's recorded answers show these as 17,39€ (was 28,99€) and
		// ¥2,040 (was ¥3,400); GOG's give 900 of 5950 and 15000 of 99900.
		{NewSteam(), "1145350", "dk", Price{Current: 1739, Regular: 2899, Currency: "EUR"}},
		{NewSteam(), "1145350", "jp", Price{Current: 204000, Regular: 340000, Currency: "JPY"}},
		{NewGOG(), "1207658924", "dk", Price{Current: 900, Regular: 5950, Currency: "DKK"}},
		{NewGOG(), "1207658924", "jp", Price{Current: 15000, Regular: 99900, Currency: "JPY"}},
	}
	for _, tc := range cases {
		name := tc.seller.Facts().Name
		t.Run(name+"/"+tc.region, func(t *testing.T) {
			c := NewClient(Rate{}, noLimit{}, replay(t, name))
			p := pricesByID(t, tc.seller, c, []string{tc.id}, tc.region)[tc.id]
			if p.Price == nil || *p.Price != tc.want {
				t.Errorf("price = %+v, want %+v", p.Price, tc.want)
			}
		})
	}
}

// TestSteam_Editions: the search lists an app's editions, sold as packages, as
// products of their own, and their IDs can be priced.
func TestSteam_Editions(t *testing.T) {
	s := NewSteam()
	c := NewClient(Rate{}, noLimit{}, replay(t, "steam"))
	found, err := s.Search(context.Background(), c, "ELDEN RING", "dk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	const deluxe = "sub/1010506"
	i := slices.IndexFunc(found, func(p Product) bool { return p.ID == deluxe })
	if i < 0 {
		t.Fatalf("no %s in %+v", deluxe, found)
	}
	want := "ELDEN RING Shadow of the Erdtree Deluxe Edition"
	if found[i].Title != want || found[i].URL != "https://store.steampowered.com/sub/1010506" {
		t.Errorf("edition = %+v, want title %q and its page", found[i], want)
	}
	p := pricesByID(t, s, c, []string{deluxe}, "dk")[deluxe]
	if p.State != enum.ListingPriced || p.Price == nil || *p.Price != *found[i].Price {
		t.Errorf("priced alone = %+v, want the price the search gave, %+v", p, found[i].Price)
	}
}

// TestSteam_PageWithoutOffer: a page shown with nothing for sale is "not sold
// in your region" when another country sells it.
func TestSteam_PageWithoutOffer(t *testing.T) {
	const empty = `{"response":{"store_items":[{"item_type":0,"id":10,"success":1,"name":"Shown"}]}}`
	const sold = `{"response":{"store_items":[{"item_type":0,"id":10,"success":1,"name":"Shown",
		"best_purchase_option":{"packageid":7,"final_price_in_cents":"999"}}]}}`
	for region, other := range map[string]string{"dk": "US", "us": "DE"} {
		rt := roundTrip(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Query().Get("input_json"), `"country_code":"`+other+`"`) {
				return answer(http.StatusOK, sold)(r)
			}
			return answer(http.StatusOK, empty)(r)
		})
		p := pricesByID(t, NewSteam(), NewClient(Rate{}, noLimit{}, rt), []string{"10"}, region)["10"]
		if p.State != enum.ListingNotInRegion || p.Price != nil {
			t.Errorf("in %s: %+v, want not sold there, without a price", region, p)
		}
	}
}

func TestPrices_UnreadableIDIsGone(t *testing.T) {
	for _, s := range All() {
		c := NewClient(Rate{}, noLimit{}, answer(http.StatusInternalServerError, ""))
		for _, id := range []string{"", "witcher", "../admin", "sub/x"} {
			p := pricesByID(t, s, c, []string{id}, "dk")[id]
			if p.State != enum.ListingGone {
				t.Errorf("%s: %q = %+v, want gone without asking", s.Facts().Name, id, p)
			}
		}
	}
}

type countingLimit struct{ n int }

func (l *countingLimit) Wait(context.Context) error { l.n++; return nil }

// TestGOG_OnlyTheProductsAPIIsLimited: the search costs one of the 200
// requests an hour, whatever else it asks.
func TestGOG_OnlyTheProductsAPIIsLimited(t *testing.T) {
	g := NewGOG()
	limit := &countingLimit{}
	c := NewClient(g.Facts().Rate, limit, replay(t, "gog"))
	if _, err := g.Search(context.Background(), c, "The Witcher 3", "dk"); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if limit.n != 1 {
		t.Errorf("waited for the limit %d times, want 1", limit.n)
	}
	if r := g.Facts().Rate; r.PerHour+r.Burst > 200 {
		t.Errorf("rate = %+v, over GOG's 200 an hour", r)
	}
}
