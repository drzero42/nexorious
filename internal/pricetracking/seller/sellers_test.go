package seller

import (
	"context"
	"maps"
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
		// On Game Pass, whose offers of 0 come after the public one.
		{NewMicrosoftStore(), "9N2S04LGXXH4", "dk", Price{Current: 7475, Regular: 29900, Currency: "DKK"}},
		// Has a free trial.
		{NewMicrosoftStore(), "9P0617LN3SF9", "dk", Price{Current: 28320, Regular: 35400, Currency: "DKK"}},
	}
	for _, tc := range cases {
		name := tc.seller.Facts().Name
		t.Run(name+"/"+tc.id+"/"+tc.region, func(t *testing.T) {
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

func TestMicrosoftStore_Platforms(t *testing.T) {
	const pc, one, series = "pc-windows", "xbox-one", "xbox-series"
	s := NewMicrosoftStore()
	c := NewClient(Rate{}, noLimit{}, replay(t, "microsoft-store"))
	want := map[string][]string{
		"9P0617LN3SF9": {pc},              // 7 Days to Die (Game Preview)
		"9MT8PTGVHX2P": {one, series},     // Halo: The Master Chief Collection
		"9N431PX143P8": {pc, series},      // Forza Horizon 6 Standard Edition
		"9NR3W8070GLN": {pc, one, series}, // Pro Flight Simulator, for Xbox without a generation
		"9N9LG3F28FBS": {pc, series},      // ONTOS, announced without an offer
	}
	got := pricesByID(t, s, c, slices.Sorted(maps.Keys(want)), "dk")
	for id, platforms := range want {
		if !slices.Equal(got[id].Platforms, platforms) {
			t.Errorf("%s (%s): platforms = %v, want %v", id, got[id].Title, got[id].Platforms, platforms)
		}
	}
	// Without an offer in Denmark, the product names every platform there.
	const consoleOnly = "9NGN7D8GJN02"
	if p := pricesByID(t, s, c, []string{consoleOnly}, "dk")[consoleOnly]; !slices.Equal(p.Platforms, []string{series}) {
		t.Errorf("%s: platforms = %v, want those of the offer elsewhere", consoleOnly, p.Platforms)
	}
}

// TestMicrosoftStore_NoOffer: a game that is out but sold only through its
// editions has the release date of an announced one, 9998.
func TestMicrosoftStore_NoOffer(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "microsoft-store"))
	want := map[string]enum.ListingState{
		"9N9LG3F28FBS": enum.ListingNotReleased, // ONTOS
		"9NR1R1XWLCNB": enum.ListingGone,        // Forza Horizon 6
	}
	got := pricesByID(t, NewMicrosoftStore(), c, slices.Sorted(maps.Keys(want)), "dk")
	for id, state := range want {
		if p := got[id]; p.State != state || p.Price != nil {
			t.Errorf("%s = %+v, want %s without a price", id, p, state)
		}
	}
}

// TestMicrosoftStore_SearchFindsOnlyGames: the search also answers with
// add-ons, and with demos, which would pass for the game at no cost.
func TestMicrosoftStore_SearchFindsOnlyGames(t *testing.T) {
	const found = `{"Products":[{"ProductId":"GAME00000001","ProductKind":"Game"},
		{"ProductId":"DEMO00000001","ProductKind":"Game"},{"ProductId":"ADDON0000001","ProductKind":"Durable"}]}`
	const offer = `"DisplaySkuAvailabilities":[{"Sku":{},"Availabilities":[{"Actions":["Purchase"]}]}]`
	const products = `{"Products":[{"ProductId":"GAME00000001",` + offer + `},
		{"ProductId":"DEMO00000001","Properties":{"IsDemo":true},` + offer + `}]}`
	rt := roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Has("query") {
			return answer(http.StatusOK, found)(r)
		}
		if ids := r.URL.Query().Get("bigIds"); strings.Contains(ids, "ADDON") {
			t.Errorf("asked for the price of an add-on: %s", ids)
		}
		return answer(http.StatusOK, products)(r)
	})
	got, err := NewMicrosoftStore().Search(context.Background(), NewClient(Rate{}, noLimit{}, rt), "Game", "dk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 || got[0].ID != "GAME00000001" {
		t.Errorf("found %+v, want only the game", got)
	}
}

func TestPrices_UnreadableIDIsGone(t *testing.T) {
	for _, s := range All() {
		c := NewClient(Rate{}, noLimit{}, answer(http.StatusInternalServerError, ""))
		for _, id := range []string{"", "witcher", "../admin", "sub/x", "xbox36066acd000-1111"} {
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
