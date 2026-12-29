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
		{NewNintendoEShop(), "70010000036786", "dk", Price{Current: 5025, Regular: 12600, Currency: "DKK"}},
		{NewNintendoEShop(), "70010000105526", "us", Price{Current: 1799, Regular: 2999, Currency: "USD"}},
		{NewNintendoEShop(), "70010000033130", "jp", Price{Current: 70000, Regular: 280000, Currency: "JPY"}},
		// Included in PS Plus and Ubisoft+, whose offers of 0 surround the public one.
		{NewPlayStationStore(), "10000237/EP0001-PPSA01490_00-GAME000000000000", "dk", Price{Current: 7785, Regular: 51900, Currency: "DKK"}},
		// Has a free trial, and is included in EA Play.
		{NewPlayStationStore(), "10009568/UP0006-PPSA19534_00-SANTIAGOSTANDARD", "dk", Price{Current: 14850, Regular: 59400, Currency: "DKK"}},
		// Costs less with EA Play.
		{NewPlayStationStore(), "10009568/UP0006-PPSA19534_00-SANTIAGODELUXE00", "dk", Price{Current: 81900, Regular: 81900, Currency: "DKK"}},
		// The store shows ¥2,640, Rs 1,499 and 25,800원 for it, and 25% off.
		{NewPlayStationStore(), playStationMinecraft, "jp", Price{Current: 198000, Regular: 264000, Currency: "JPY"}},
		{NewPlayStationStore(), playStationMinecraft, "in", Price{Current: 112400, Regular: 149900, Currency: "INR"}},
		{NewPlayStationStore(), playStationMinecraft, "kr", Price{Current: 1935000, Regular: 2580000, Currency: "KRW"}},
		{NewPlayStationStore(), playStationMinecraft, "hu", Price{Current: 561700, Regular: 749000, Currency: "HUF"}},
		// The store shows 119,00 kr. and ¥2,800.
		{NewEpicGamesStore(), "min/2ae6edb2223c4f8c97e9839b5b6497bb", "dk", Price{Current: 11900, Regular: 11900, Currency: "DKK"}},
		{NewEpicGamesStore(), "min/2ae6edb2223c4f8c97e9839b5b6497bb", "jp", Price{Current: 280000, Regular: 280000, Currency: "JPY"}},
		{NewEpicGamesStore(), "min/2ae6edb2223c4f8c97e9839b5b6497bb", "hu", Price{Current: 690000, Regular: 690000, Currency: "HUF"}},
		// itch.io's recorded answers give "$4.39" of "$7.99", "£25.00",
		// "1.99€" of "4.99€", "9,999.99€", "$3.00" in CAD, "$25.00" in AUD
		// and "¥1000".
		{NewItchIO(), "adamgryu/a-short-hike", "dk", Price{Current: 439, Regular: 799, Currency: "USD"}},
		{NewItchIO(), "crossedpaths/ashes", "dk", Price{Current: 2500, Regular: 2500, Currency: "GBP"}},
		{NewItchIO(), "limsodgames/limsod", "dk", Price{Current: 199, Regular: 499, Currency: "EUR"}},
		{NewItchIO(), "m8si/ev-cruising-full-game-nes-rom", "us", Price{Current: 999999, Regular: 999999, Currency: "EUR"}},
		{NewItchIO(), "studio8502/gridlocker", "us", Price{Current: 300, Regular: 300, Currency: "CAD"}},
		{NewItchIO(), "rpg-megs/the-withering-of-otherwhere", "us", Price{Current: 2500, Regular: 2500, Currency: "AUD"}},
		{NewItchIO(), "dousurugames/mosquito-buster", "dk", Price{Current: 100000, Regular: 100000, Currency: "JPY"}},
		// Its Steam key, which the page shows first, costs 19.99.
		{NewHumbleBundle(), "legends-of-eisenwald", "dk", Price{Current: 300, Regular: 1999, Currency: "EUR"}},
		// Behind the age check.
		{NewHumbleBundle(), "ronin", "dk", Price{Current: 1299, Regular: 1299, Currency: "EUR"}},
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

// TestSteam_Kinds: a package is DLC when the game isn't in it. Demos and
// soundtracks, sold as apps and as packages, are left out.
func TestSteam_Kinds(t *testing.T) {
	s := NewSteam()
	found := searched(t, s, "Fallout 4")
	checkFound(t, s, found, map[string]bool{
		"Fallout 4": false, "Fallout 4: Game of the Year Edition": false,
		"Fallout 4 Far Harbor": true, "Fallout 4 Season Pass": true,
	})
	// The package of a DLC that is found itself.
	if p, ok := found["Fallout 4 - Far Harbor"]; ok {
		t.Errorf("found Far Harbor again as %+v", p)
	}
	// Steam says software of this set of a DLC and software.
	checkFound(t, s, searched(t, s, "Cyberpunk 2077"), map[string]bool{
		"Cyberpunk 2077": false, "Cyberpunk 2077: Ultimate Edition": false,
		"Cyberpunk 2077: Phantom Liberty": true, "Cyberpunk 2077: Phantom Liberty with Immerse Gamepack": true,
	})
	for search, titles := range map[string][]string{
		"Hades II":      {"Hades II Original Soundtrack", "Hades II Soundtrack"},
		"The Witcher 3": {"Immerse Gamepack Cyberpunk 2077 | The Witcher 3 Demo", "The Witcher 3: Wild Hunt Soundtrack"},
	} {
		found := searched(t, s, search)
		if len(found) == 0 {
			t.Errorf("found nothing for %q", search)
		}
		for _, title := range titles {
			if p, ok := found[title]; ok {
				t.Errorf("found %+v", p)
			}
		}
	}
}

// TestPrices_Extras: the price of what a search leaves out says what it is.
func TestPrices_Extras(t *testing.T) {
	for _, tc := range []struct {
		seller      Seller
		extra, game string
	}{
		{NewSteam(), "2950840", "1145350"},                                        // Hades II Original Soundtrack
		{NewSteam(), "3241970", "1145350"},                                        // Heroes of Might and Magic: Olden Era Demo
		{NewGOG(), "1570934743", "2093619782"},                                    // Glasshouse Demo
		{NewGOG(), "1884873240", "2093619782"},                                    // Wall World Original Soundtrack
		{NewMicrosoftStore(), "9NX1G4RDD17P", "9N2S04LGXXH4"},                     // Hero of the Kingdom III Demo, not marked as one
		{NewMicrosoftStore(), "9MZ7G5CM4R5D", "9N2S04LGXXH4"},                     // REPLACED Demo
		{NewItchIO(), "thepipiw/kingdom-of-marionettes", "adamgryu/a-short-hike"}, // Kingdom Of Marionettes (DEMO)
	} {
		c := NewClient(Rate{}, noLimit{}, replay(t, tc.seller.Facts().Name))
		got := pricesByID(t, tc.seller, c, []string{tc.extra, tc.game}, "dk")
		if !got[tc.extra].Extra || got[tc.game].Extra {
			t.Errorf("%s: %+v, want only the first to be an extra", tc.seller.Facts().Name, got)
		}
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

// TestMicrosoftStore_SearchLeavesOut: the search also answers with currency, and
// with demos, which would pass for the game at no cost.
func TestMicrosoftStore_SearchLeavesOut(t *testing.T) {
	const found = `{"Products":[{"ProductId":"GAME00000001","ProductKind":"Game"},
		{"ProductId":"DEMO00000001","ProductKind":"Game"},{"ProductId":"ADDON0000001","ProductKind":"Durable"},
		{"ProductId":"COINS0000001","ProductKind":"Consumable"}]}`
	const offer = `"DisplaySkuAvailabilities":[{"Sku":{},"Availabilities":[{"Actions":["Purchase"]}]}]`
	const products = `{"Products":[{"ProductId":"GAME00000001","ProductKind":"Game",` + offer + `},
		{"ProductId":"ADDON0000001","ProductKind":"Durable",` + offer + `},
		{"ProductId":"DEMO00000001","Properties":{"IsDemo":true},` + offer + `}]}`
	rt := roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Has("query") {
			return answer(http.StatusOK, found)(r)
		}
		if ids := r.URL.Query().Get("bigIds"); strings.Contains(ids, "COINS") {
			t.Errorf("asked for the price of currency: %s", ids)
		}
		return answer(http.StatusOK, products)(r)
	})
	got, err := NewMicrosoftStore().Search(context.Background(), NewClient(Rate{}, noLimit{}, rt), "Game", "dk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 || got[0].ID != "GAME00000001" || got[0].DLC || got[1].ID != "ADDON0000001" || !got[1].DLC {
		t.Errorf("found %+v, want only the game and its DLC", got)
	}
}

// searched returns what s finds in Denmark, by title.
func searched(t *testing.T, s Seller, title string) map[string]Product {
	t.Helper()
	found, err := s.Search(context.Background(), NewClient(Rate{}, noLimit{}, replay(t, s.Facts().Name)), title, "dk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	out := map[string]Product{}
	for _, p := range found {
		out[p.Title] = p
	}
	return out
}

// checkFound checks that the products titled as in want are found, and are DLC
// where it says so, by the search and by their prices.
func checkFound(t *testing.T, s Seller, found map[string]Product, want map[string]bool) {
	t.Helper()
	c := NewClient(Rate{}, noLimit{}, replay(t, s.Facts().Name))
	for title, dlc := range want {
		p, ok := found[title]
		if !ok || p.DLC != dlc {
			t.Errorf("%s = %+v, want it found, DLC: %v", title, p, dlc)
			continue
		}
		if again := pricesByID(t, s, c, []string{p.ID}, "dk")[p.ID]; again.DLC != dlc {
			t.Errorf("the price of %s = %+v, want DLC: %v", title, again, dlc)
		}
	}
}

// TestMicrosoftStore_Bundles: a bundle of add-ons only is a game to the
// catalogue, as is one with the game.
func TestMicrosoftStore_Bundles(t *testing.T) {
	want := map[string]bool{
		"9MZ0SR207MG8": true,  // Forza Horizon 5 Premium Add-Ons Bundle
		"9P1HX37NMJLT": false, // Forza Horizon 5 Deluxe Edition
		"9PNSZ7GMWCQZ": true,  // Forza Horizon 5: Hot Wheels
	}
	c := NewClient(Rate{}, noLimit{}, replay(t, "microsoft-store"))
	got := pricesByID(t, NewMicrosoftStore(), c, slices.Sorted(maps.Keys(want)), "dk")
	for id, dlc := range want {
		if p := got[id]; p.State != enum.ListingPriced || p.DLC != dlc {
			t.Errorf("%s = %+v, want it priced, DLC: %v", id, p, dlc)
		}
	}
}

// TestMicrosoftStore_BundleOfUnknownParts: what may include the game doesn't
// count as DLC.
func TestMicrosoftStore_BundleOfUnknownParts(t *testing.T) {
	const bundle = `{"Products":[{"ProductId":"BUNDLE000001","ProductKind":"Game","DisplaySkuAvailabilities":[
		{"Sku":{"Properties":{"BundledSkus":[{"BigId":"GONE00000001"}]}},"Availabilities":[{"Actions":["Purchase"]}]}]}]}`
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("bigIds") == "BUNDLE000001" {
			return answer(http.StatusOK, bundle)(r)
		}
		return answer(http.StatusOK, `{"Products":[]}`)(r)
	}))
	if p := pricesByID(t, NewMicrosoftStore(), c, []string{"BUNDLE000001"}, "dk")["BUNDLE000001"]; p.DLC {
		t.Errorf("%+v is DLC, want it not to be", p)
	}
}

// TestGOG_Packs: GOG files an expansion pass as a pack, as it does an edition.
// The first names the game it needs, the second only what it includes.
func TestGOG_Packs(t *testing.T) {
	g := NewGOG()
	checkFound(t, g, searched(t, g, "Kingdom Come: Deliverance II"), map[string]bool{
		"Kingdom Come: Deliverance II Expansion Pass": true,
		"Kingdom Come: Deliverance II":                false,
	})
	checkFound(t, g, searched(t, g, "Metro Exodus"), map[string]bool{
		"Metro Exodus Expansion Pass": true,
		"Metro Exodus - Gold Edition": false,
	})
}

// TestGOG_SearchLeavesOut: GOG files a soundtrack or artbook as DLC, and a demo
// as a game.
func TestGOG_SearchLeavesOut(t *testing.T) {
	for search, title := range map[string]string{
		"Kingdom Come: Deliverance II": "Kingdom Come: Deliverance II Digital Artbook",
		"Wall World":                   "Wall World Original Soundtrack",
		"Glasshouse":                   "Glasshouse Demo",
	} {
		found := searched(t, NewGOG(), search)
		if len(found) == 0 {
			t.Errorf("found nothing for %q", search)
		}
		if p, ok := found[title]; ok {
			t.Errorf("found %+v", p)
		}
	}
}

// nintendoSearch returns what the Nintendo eShop finds, by ID.
func nintendoSearch(t *testing.T, c *Client, title, region string) map[string]Product {
	t.Helper()
	found, err := NewNintendoEShop().Search(context.Background(), c, title, region)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	out := map[string]Product{}
	for _, p := range found {
		out[p.ID] = p
	}
	return out
}

// TestNintendoEShop_Areas: every area has a catalogue and product IDs of its
// own. Each search finds a Switch game, which Switch 2 plays too, and its
// Switch 2 Edition, but not the edition's upgrade pack.
func TestNintendoEShop_Areas(t *testing.T) {
	both, only2 := []string{"nintendo-switch", "nintendo-switch-2"}, []string{"nintendo-switch-2"}
	cases := []struct {
		region, search         string
		game, edition, upgrade string
		page                   string
	}{
		{"dk", "Tears of the Kingdom", "70010000063715", "70010000096822", "70050000056808", "https://ec.nintendo.com/DK/en/titles/"},
		{"us", "Hades II", "70010000060675", "70010000105526", "70050000062070", "https://ec.nintendo.com/US/en/titles/"},
		{"mx", "Hades II", "70010000060675", "70010000105526", "70050000062070", "https://ec.nintendo.com/MX/es/titles/"},
		{"jp", "HADES", "70010000103275", "70010000105970", "70050000061953", "https://ec.nintendo.com/JP/ja/titles/"},
	}
	for _, tc := range cases {
		t.Run(tc.region, func(t *testing.T) {
			c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
			found := nintendoSearch(t, c, tc.search, tc.region)
			if p, ok := found[tc.upgrade]; ok {
				t.Errorf("found the upgrade pack %+v", p)
			}
			priced := pricesByID(t, NewNintendoEShop(), c, []string{tc.game, tc.edition}, tc.region)
			for id, platforms := range map[string][]string{tc.game: both, tc.edition: only2} {
				p := priced[id]
				if p.State != enum.ListingPriced || p.Title == "" || p.URL != tc.page+id || !slices.Equal(p.Platforms, platforms) {
					t.Errorf("%s = %+v, want it priced for %v with its page", id, p, platforms)
				}
				f, ok := found[id]
				if !ok || f.Price == nil || p.Price == nil || *f.Price != *p.Price || f.Title != p.Title || !slices.Equal(f.Platforms, platforms) {
					t.Errorf("search found %+v, want %+v", f, p)
				}
			}
		})
	}
}

// TestNintendoEShop_EntryWithSeveralProducts: Europe names a game's upgrade
// pack or its free Friend's Pass in the entry of the game, under its title.
func TestNintendoEShop_EntryWithSeveralProducts(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
	const edition = "70010000096822" // the upgrade pack costs 75 kr.
	if p := nintendoSearch(t, c, "Tears of the Kingdom", "dk")[edition]; p.Price == nil || p.Price.Regular != 59900 {
		t.Errorf("the Switch 2 Edition = %+v, want 599 kr.", p)
	}
	const game, pass = "70010000097435", "70010000095423"
	found := nintendoSearch(t, c, "Split Fiction", "dk")
	if p := found[game]; p.State != enum.ListingPriced || p.Title != "SPLIT FICTION" {
		t.Errorf("the game = %+v, want it priced", p)
	}
	if p, ok := found[pass]; ok {
		t.Errorf("found the Friend's Pass as %+v", p)
	}
	// Sold only as a bundle, with a free Friend's Pass that is one too.
	const bundle, bundlePass = "70070000015106", "70070000014920"
	found = nintendoSearch(t, c, "It Takes Two", "dk")
	if p := found[bundle]; p.State != enum.ListingPriced || p.Title != "It Takes Two" || p.URL != "https://ec.nintendo.com/DK/en/bundles/"+bundle {
		t.Errorf("the bundle = %+v, want it priced with its page", p)
	}
	if p, ok := found[bundlePass]; ok {
		t.Errorf("found the Friend's Pass as %+v", p)
	}
}

// TestNintendoEShop_Bundles: a game sold with its DLC isn't DLC, DLC sold
// together is. Japan doesn't tell them apart, so none is found there.
func TestNintendoEShop_Bundles(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
	found := nintendoSearch(t, c, "Fire Emblem Warriors Season Pass Bundle", "us")
	if !slices.ContainsFunc(slices.Collect(maps.Values(found)), func(p Product) bool {
		return p.Title == "Fire Emblem Warriors + Season Pass Bundle" && !p.DLC && strings.HasPrefix(p.URL, "https://ec.nintendo.com/US/en/bundles/7007")
	}) {
		t.Errorf("no game with its season pass in %+v", found)
	}
	const dlc, pass = "70070000013454", "70070000030298"
	if p := nintendoSearch(t, c, "Dead Cells: DLC Bundle", "us")[dlc]; !p.DLC || p.State != enum.ListingPriced {
		t.Errorf("the DLC bundle = %+v, want it as DLC", p)
	}
	if p := nintendoSearch(t, c, "Sonic Racing: CrossWorlds Season Pass", "dk")[pass]; !p.DLC || p.State != enum.ListingPriced {
		t.Errorf("the season pass = %+v, want it as DLC", p)
	}
	found = nintendoSearch(t, c, "ゼノブレイド3", "jp")
	if len(found) == 0 {
		t.Error("found nothing in Japan")
	}
	for id := range found {
		if strings.HasPrefix(id, "7007") {
			t.Errorf("found a bundle in Japan: %+v", found[id])
		}
	}
}

// TestNintendoEShop_DLC: each area names DLC in its own way.
func TestNintendoEShop_DLC(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
	both := []string{"nintendo-switch", "nintendo-switch-2"}
	for region, tc := range map[string]struct{ search, id, page string }{
		"dk": {"Outer Wilds: Echoes of the Eye", "70050000045024", "https://ec.nintendo.com/DK/en/aocs/"},
		"us": {"Dead Cells: Return to Castlevania", "70050000036097", "https://ec.nintendo.com/US/en/aocs/"},
		"jp": {"HADES", "70050000071423", "https://ec.nintendo.com/JP/ja/aocs/"},
	} {
		priced := pricesByID(t, NewNintendoEShop(), c, []string{tc.id}, region)[tc.id]
		if !priced.DLC || priced.State != enum.ListingPriced || priced.Title == "" || priced.URL != tc.page+tc.id || !slices.Equal(priced.Platforms, both) {
			t.Errorf("in %s: %+v, want DLC priced with its page", region, priced)
		}
		if p := nintendoSearch(t, c, tc.search, region)[tc.id]; !p.DLC || p.Title != priced.Title || p.Price == nil || *p.Price != *priced.Price {
			t.Errorf("in %s: search found %+v, want %+v", region, p, priced)
		}
	}
}

// TestNintendoEShop_RegionWithoutShop: a Listing survives a deal region
// without an eShop, and a search there asks for nothing.
func TestNintendoEShop_RegionWithoutShop(t *testing.T) {
	s := NewNintendoEShop()
	for _, region := range []string{"ua", "in", "ru", "kr"} {
		found, err := s.Search(context.Background(), NewClient(Rate{}, noLimit{}, answer(http.StatusInternalServerError, "")), "Hades", region)
		if err != nil || len(found) != 0 {
			t.Errorf("search in %s = %+v, %v, want nothing", region, found, err)
		}
	}
	c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
	want := map[string]enum.ListingState{
		"70010000063715": enum.ListingNotInRegion, // Europe
		"70010000063714": enum.ListingNotInRegion, // the Americas
		"70010000063713": enum.ListingNotInRegion, // Japan
		"70010000035704": enum.ListingGone,
	}
	got := pricesByID(t, s, c, slices.Sorted(maps.Keys(want)), "ua")
	for id, state := range want {
		if p := got[id]; p.State != state || p.Price != nil || p.Title == "" || p.URL == "" {
			t.Errorf("%s = %+v, want %s with its title and page", id, p, state)
		}
	}
}

// TestNintendoEShop_NotSoldAtHome: the countries asked elsewhere include
// another one of the user's own area.
func TestNintendoEShop_NotSoldAtHome(t *testing.T) {
	for region, other := range map[string]string{"dk": "GB", "gb": "DE", "us": "CA", "mx": "US"} {
		rt := roundTrip(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			switch {
			case r.URL.Host != "api.ec.nintendo.com":
				return answer(http.StatusOK, `{"response":{"docs":[]},"hits":[],"result":{"items":[]}}`)(r)
			case q.Get("country") == other:
				return answer(http.StatusOK, `{"prices":[{"title_id":70010000000001,"sales_status":"unreleased"}]}`)(r)
			}
			return answer(http.StatusOK, `{"prices":[{"title_id":70010000000001,"sales_status":"not_found"}]}`)(r)
		})
		p := pricesByID(t, NewNintendoEShop(), NewClient(Rate{}, noLimit{}, rt), []string{"70010000000001"}, region)["70010000000001"]
		if p.State != enum.ListingNotInRegion {
			t.Errorf("in %s, sold in %s: %+v, want not sold in the region", region, other, p)
		}
	}
}

// TestNintendoEShop_CommandInSearch: Europe's search refuses "{!" and excludes
// a word after "!".
func TestNintendoEShop_CommandInSearch(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "nintendo-eshop"))
	if found := nintendoSearch(t, c, "{!Hades}", "dk"); found["70010000033132"].Title != "Hades" {
		t.Errorf("no Hades in %+v", found)
	}
}

const playStationMinecraft = "212779/UP4433-PPSA17221_00-MINECRAFTPS50000"

func TestPlayStationStore_Platforms(t *testing.T) {
	const ps4, ps5 = "playstation-4", "playstation-5"
	want := map[string][]string{
		"10000956/EP9001-CUSA24767_00-GT7STD0000000PS4": {ps4},      // Gran Turismo 7
		"10000956/EP9001-PPSA01316_00-GT7STD0000000PS5": {ps4, ps5}, // the same, for both
		"10002684/EP9000-PPSA21567_00-0000000000000000": {ps5},      // ASTRO BOT
	}
	c := NewClient(Rate{}, noLimit{}, replay(t, "playstation-store"))
	got := pricesByID(t, NewPlayStationStore(), c, slices.Sorted(maps.Keys(want)), "dk")
	for id, platforms := range want {
		if !slices.Equal(got[id].Platforms, platforms) {
			t.Errorf("%s (%s): platforms = %v, want %v", id, got[id].Title, got[id].Platforms, platforms)
		}
	}
}

// TestPlayStationStore_Search: a set with the DLC isn't DLC, and a concept's
// trials, which would pass for the game, are left out.
func TestPlayStationStore_Search(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "playstation-store"))
	search := func(title string) map[string]Product {
		t.Helper()
		found, err := NewPlayStationStore().Search(context.Background(), c, title, "dk")
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		out := map[string]Product{}
		for _, p := range found {
			out[p.Title] = p
		}
		return out
	}
	found := search("Elden Ring")
	for _, title := range []string{"ELDEN RING", "ELDEN RING Shadow of the Erdtree Edition", "ELDEN RING Shadow of the Erdtree Deluxe Edition"} {
		if p := found[title]; p.State != enum.ListingPriced || p.DLC || !strings.HasPrefix(p.URL, "https://store.playstation.com/en-dk/product/EP0700-") {
			t.Errorf("%s = %+v, want it priced with its page", title, p)
		}
	}
	if p := found["ELDEN RING Shadow of the Erdtree"]; !p.DLC || p.State != enum.ListingPriced {
		t.Errorf("the DLC = %+v, want it priced, as DLC", p)
	}
	found = search("It Takes Two")
	if p := found["It Takes Two"]; p.State != enum.ListingPriced {
		t.Errorf("It Takes Two = %+v, want it priced", p)
	}
	if p, ok := found["It Takes Two - Friend's Pass"]; ok {
		t.Errorf("found the trial as %+v", p)
	}
}

// TestPlayStationStore_SearchLooksUpFew: looking up every product found, at two
// requests each, used up the rate limit after five games.
func TestPlayStationStore_SearchLooksUpFew(t *testing.T) {
	s := NewPlayStationStore()
	rec := replay(t, "playstation-store")
	for title, atMost := range map[string]int{
		"Split Fiction": 3, // one concept
		"Elden Ring":    7, // with Nightreign's, and the DLC of both
		"Stalker 2":     7, // titled S.T.A.L.K.E.R. 2: the best three
	} {
		limit := &countingLimit{}
		c := NewClient(s.Facts().Rate, limit, rec)
		found, err := s.Search(context.Background(), c, title, "dk")
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		if len(found) == 0 || limit.n > atMost {
			t.Errorf("%q: found %d products with %d requests, want some with at most %d", title, len(found), limit.n, atMost)
		}
	}
}

// TestPlayStationStore_AddOnPages: a game can have hundreds of add-ons, which
// come in pages. They are asked for until the DLC is there, or there are no more.
func TestPlayStationStore_AddOnPages(t *testing.T) {
	const page = `{"data":{"addOnProductsByTitleIdRetrieve":{"addOnProducts":[{"id":"EP0001-CUSA00745_00-000000000000000%s",
		"name":"Song","platforms":["PS4"],"mobilectas":[{"type":"ADD_TO_CART","price":{"basePriceValue":10,"discountedValue":5,"currencyCode":"DKK"}}]}],
		"pageInfo":{"totalCount":250}}}}`
	asked := 0
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		asked++
		for offset, n := range map[string]string{"0": "0", "100": "1", "200": "2"} {
			if strings.Contains(r.URL.Query().Get("variables"), `"offset":`+offset+`,`) {
				return answer(http.StatusOK, strings.Replace(page, "%s", n, 1))(r)
			}
		}
		t.Errorf("asked past the last page: %s", r.URL.Query().Get("variables"))
		return answer(http.StatusTeapot, "")(r)
	}))
	const second, missing = "addon/EP0001-CUSA00745_00-0000000000000001", "addon/EP0001-CUSA00745_00-0000000000000009"
	if p := pricesByID(t, NewPlayStationStore(), c, []string{second}, "dk")[second]; !p.DLC || p.State != enum.ListingPriced || asked != 2 {
		t.Errorf("%+v after %d requests, want it priced as DLC after 2", p, asked)
	}
	if p := pricesByID(t, NewPlayStationStore(), c, []string{missing}, "dk")[missing]; p.State != enum.ListingGone {
		t.Errorf("%+v, want it gone", p)
	}
}

// TestPlayStationStore_NoPublicOffer: what only subscribers or a trial get
// can't be bought, and never costs 0.
func TestPlayStationStore_NoPublicOffer(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "playstation-store"))
	ids := []string{
		"200450/EP0006-CUSA00633_00-BFHSTANDARDEDITI", // Battlefield Hardline, only with EA Play
		"234689/EP0006-PPSA02343_00-HAZELIGHTNUTS000", // It Takes Two - Friend's Pass
	}
	for id, p := range pricesByID(t, NewPlayStationStore(), c, ids, "dk") {
		if p.State != enum.ListingGone || p.Price != nil || p.Title == "" {
			t.Errorf("%s = %+v, want it gone, with its title", id, p)
		}
	}
}

// TestPlayStationStore_Titles: a title that ends with the consoles would never
// be the game's own.
func TestPlayStationStore_Titles(t *testing.T) {
	for name, want := range map[string]string{
		"ELDEN RING PS4 & PS5":                    "ELDEN RING",
		"Grand Theft Auto V (PS4™ & PS5™)":        "Grand Theft Auto V",
		"Grand Theft Auto Online (PlayStation®5)": "Grand Theft Auto Online",
		"Tekken 6  PS4® & PS5®":                   "Tekken 6",
		"NBA 2K26 for PS5®":                       "NBA 2K26",
		"ELDEN RING PS4 & PS5 (English)":          "ELDEN RING (English)",
		"The Trilogy (PS5 & PS4) (English, Thai)": "The Trilogy (English, Thai)",
		"Red Dead Redemption (PS5 & PS4)":         "Red Dead Redemption",
		"Persona 5":                               "Persona 5",
	} {
		body := `{"data":{"conceptRetrieve":{"selectableProducts":{"purchasableProducts":[{"id":"EP0000-PPSA00000_00-0000000000000000",
			"name":"` + name + `","platforms":["PS5"],"mobilectas":[{"type":"DOWNLOAD","price":{"basePriceValue":0,"discountedValue":0,"currencyCode":"DKK"}}]}]}}}}`
		const id = "1/EP0000-PPSA00000_00-0000000000000000"
		c := NewClient(Rate{}, noLimit{}, answer(http.StatusOK, body))
		if p := pricesByID(t, NewPlayStationStore(), c, []string{id}, "dk")[id]; p.Title != want {
			t.Errorf("title of %q = %q, want %q", name, p.Title, want)
		}
	}
}

// TestPlayStationStore_RefusedRequest: a request ID Sony retired, or an error
// inside an answer, is no answer. Taken for Gone, it would end every Listing.
func TestPlayStationStore_RefusedRequest(t *testing.T) {
	for name, rt := range map[string]roundTrip{
		"retired": answer(http.StatusBadRequest, `{"message":"Query abc not whitelisted"}`),
		"moved":   answer(http.StatusNotFound, ""),
		"failed":  answer(http.StatusOK, `{"errors":[{"message":"upstream","statusCode":503}],"data":{}}`),
	} {
		c := NewClient(Rate{}, noLimit{}, rt)
		if got, err := NewPlayStationStore().Prices(context.Background(), c, []string{playStationMinecraft}, "dk"); err == nil {
			t.Errorf("%s: Prices = %+v, want an error", name, got)
		}
		if got, err := NewPlayStationStore().Search(context.Background(), c, "Minecraft", "dk"); err == nil {
			t.Errorf("%s: Search = %+v, want an error", name, got)
		}
	}
}

// TestPlayStationStore_RegionWithoutStore: a Listing survives a deal region
// without a store, and a search there asks for nothing.
func TestPlayStationStore_RegionWithoutStore(t *testing.T) {
	s := NewPlayStationStore()
	for _, region := range []string{"cn", "ru", "vn"} {
		found, err := s.Search(context.Background(), NewClient(Rate{}, noLimit{}, answer(http.StatusInternalServerError, "")), "Minecraft", region)
		if err != nil || len(found) != 0 {
			t.Errorf("search in %s = %+v, %v, want nothing", region, found, err)
		}
	}
	c := NewClient(Rate{}, noLimit{}, replay(t, "playstation-store"))
	for _, id := range []string{
		"10002684/EP9000-PPSA21567_00-0000000000000000", // Europe
		"10002684/UP9000-PPSA21564_00-0000000000000000", // the Americas
		"10000333/JP0506-PPSA03169_00-2465683171993968", // Japan
		"10000333/HP0700-PPSA04608_00-ELDENRING0000000", // the rest of Asia
	} {
		p := pricesByID(t, s, c, []string{id}, "ru")[id]
		if p.State != enum.ListingNotInRegion || p.Price != nil || p.Title == "" || p.URL == "" {
			t.Errorf("%s = %+v, want it not sold in the region, with its title and page", id, p)
		}
	}
}

// TestPlayStationStore_SoldElsewhere: a product taken to be Gone is no longer
// checked, so every area with products of its own is asked before that.
func TestPlayStationStore_SoldElsewhere(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "playstation-store"))
	for id, soldIn := range map[string]string{
		"234567/EP4497-PPSA04029_00-0000000000000N22":   "Europe, but not the UK",
		"10000237/EP0001-PPSA01533_00-GAME000000000000": "Saudi Arabia",
		"10000237/EP0001-PPSA01532_00-GAME000000000000": "Turkey and Ukraine",
	} {
		p := pricesByID(t, NewPlayStationStore(), c, []string{id}, "us")[id]
		if p.State != enum.ListingNotInRegion || p.Price != nil || p.Title == "" {
			t.Errorf("%s, sold in %s = %+v, want it not sold in the region", id, soldIn, p)
		}
	}
}

func TestPrices_UnreadableIDIsGone(t *testing.T) {
	for _, s := range All() {
		c := NewClient(Rate{}, noLimit{}, answer(http.StatusInternalServerError, ""))
		for _, id := range []string{"", "witcher", "../admin", "sub/x y", "xbox36066acd000-1111"} {
			if strings.HasPrefix(s.Facts().Name, "humble-bundle") && humbleID.MatchString(id) {
				continue // any word can be the name of a page there
			}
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
