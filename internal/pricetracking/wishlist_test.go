package pricetracking

import (
	"context"
	"slices"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/filter"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
)

func in(p seller.Product, currency string) seller.Product {
	price := *p.Price
	price.Currency = currency
	p.Price = &price
	return p
}

// wishCases are wishlisted games tracked for 50% off, each with the products
// followed on Steam. best is the product whose price the Wishlist page shows,
// empty for none, and onTarget what both its badge and the filter say.
var wishCases = []struct {
	name     string
	products []seller.Product
	max      map[string]int64 // maximum prices by product
	best     string
	onTarget bool
}{
	{name: "the lowest price", products: []seller.Product{priced("1", "Hades", 90, 100), priced("2", "Hades Deluxe", 80, 100)}, best: "2"},
	{name: "a pre-order counts", products: []seller.Product{product("1", "Hades", enum.ListingNotReleased, 70, 70), priced("2", "Hades Deluxe", 80, 100)}, best: "1"},
	{name: "on target before a lower price", products: []seller.Product{priced("1", "Hades", 40, 50), priced("2", "Hades Deluxe", 60, 200)}, best: "2", onTarget: true},
	{name: "the lowest of those on target", products: []seller.Product{priced("1", "Hades", 60, 200), priced("2", "Hades Deluxe", 50, 100), priced("3", "Hades Demo", 10, 11)}, best: "2", onTarget: true},
	{name: "free first", products: []seller.Product{priced("1", "Hades", 1, 100), product("2", "Hades Deluxe", enum.ListingFree, 0, 0)}, best: "2", onTarget: true},
	{name: "free before a higher discount in another currency", products: []seller.Product{in(priced("1", "Hades", 1, 100), "USD"), product("2", "Hades Deluxe", enum.ListingFree, 0, 100)}, best: "2", onTarget: true},
	{name: "mixed currencies: the highest discount", products: []seller.Product{priced("1", "Hades", 90, 100), in(priced("2", "Hades Deluxe", 700, 1000), "JPY")}, best: "2"},
	{name: "only the prices compared count as mixed", products: []seller.Product{priced("1", "Hades", 50, 100), priced("2", "Hades Deluxe", 80, 400), in(priced("3", "Hades Demo", 70, 100), "USD")}, best: "1", onTarget: true},
	{name: "by its maximum price", products: []seller.Product{priced("1", "Hades", 90, 100), priced("2", "Hades Deluxe", 95, 100)}, max: map[string]int64{"2": 95}, best: "2", onTarget: true},
	{name: "above its maximum price", products: []seller.Product{priced("1", "Hades", 90, 100)}, max: map[string]int64{"1": 89}, best: "1"},
	{name: "a discount that rounds up to the target", products: []seller.Product{priced("1", "Hades", 505, 1000)}, best: "1", onTarget: true},
	{name: "a discount that rounds down below it", products: []seller.Product{priced("1", "Hades", 506, 1000)}, best: "1"},
	{name: "no price", products: []seller.Product{product("1", "Hades", enum.ListingNotInRegion, 0, 0)}},
}

// TestWishlist_BestPriceAndOnTarget also holds the badge, which is decided in
// Go, and the filter, which is decided in SQL, together.
func TestWishlist_BestPriceAndOnTarget(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.wantsHalfOff(t, user)
	ids := make([]string, len(wishCases))
	var want []string
	for i, tc := range wishCases {
		f.steam.shelf = tc.products
		f.igdb.ids[sourceSteam] = nil
		f.later(2 * quoteTTL) // each case has its own prices
		ids[i] = tracked(t, f, user, int32(i+1), "Hades")
		var products []string
		for _, p := range tc.products {
			products = append(products, p.ID)
		}
		tr, err := f.AddListings(ctx, user, ids[i], "steam", products)
		if err != nil {
			t.Fatalf("%s: AddListings: %v", tc.name, err)
		}
		for _, l := range sellerOf(t, tr, "steam").Listings {
			if limit, ok := tc.max[l.ProductID]; ok {
				if err := f.SetMaxPrice(ctx, user, l.ID, &limit); err != nil {
					t.Fatalf("%s: SetMaxPrice: %v", tc.name, err)
				}
			}
		}
		if tc.onTarget {
			want = append(want, tc.name)
		}
	}
	untracked := seedWish(t, user, 500, "Celeste")

	got, err := f.Summaries(ctx, append(slices.Clone(ids), untracked))
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if s, ok := got[untracked]; ok {
		t.Errorf("a game that isn't tracked has %+v", s)
	}
	for i, tc := range wishCases {
		s, ok := got[ids[i]]
		if !ok {
			t.Errorf("%s: no summary", tc.name)
			continue
		}
		best, onTarget := "", false
		if s.Best != nil {
			best, onTarget = s.Best.Listing.ProductID, s.Best.Listing.OnTarget
		}
		if best != tc.best || onTarget != tc.onTarget {
			t.Errorf("%s: best = %q, on target %v; want %q, %v", tc.name, best, onTarget, tc.best, tc.onTarget)
		}
	}

	filtered := func() []string {
		t.Helper()
		fb := filter.NewFilterBuilder()
		ApplyOnTarget(fb)
		var found []string
		if err := fb.Apply(testDB.NewSelect().TableExpr("user_games AS ug").ColumnExpr("ug.id").
			Where("ug.user_id = ?", user)).Scan(ctx, &found); err != nil {
			t.Fatalf("filter: %v", err)
		}
		var names []string
		for i, tc := range wishCases {
			if slices.Contains(found, ids[i]) {
				names = append(names, tc.name)
			}
		}
		return names
	}
	if names := filtered(); !slices.Equal(names, want) {
		t.Errorf("the filter keeps %q\nwant %q", names, want)
	}

	if err := SetEnabled(ctx, testDB, false); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Summaries(ctx, ids); err != nil || len(got) != 0 {
		t.Errorf("switched off: summaries = %v, %v; want none", got, err)
	}
	if names := filtered(); len(names) != 0 {
		t.Errorf("switched off: the filter keeps %q", names)
	}
}

func TestSummaries_Edition(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.steam.put(priced("1", "HADES II", 100, 100))
	f.igdb.ids[sourceSteam] = []string{"1"}
	ug := tracked(t, f, user, 1, "Hades II")
	edition := func() string {
		t.Helper()
		got, err := f.Summaries(ctx, []string{ug})
		if err != nil || got[ug].Best == nil {
			t.Fatalf("Summaries = %+v, %v", got, err)
		}
		return got[ug].Best.Edition
	}
	if e := edition(); e != "" {
		t.Errorf("edition = %q of a product with the game's own title, want none", e)
	}
	f.steam.put(priced("2", "Hades II Deluxe", 50, 100))
	if _, err := f.AddListings(ctx, user, ug, "steam", []string{"2"}); err != nil {
		t.Fatal(err)
	}
	if e := edition(); e != "Hades II Deluxe" {
		t.Errorf("edition = %q, want Hades II Deluxe", e)
	}
}

func TestSummaries_WithoutPrice(t *testing.T) {
	const region, unreleased = enum.ListingNotInRegion, enum.ListingNotReleased
	one := func(state enum.ListingState) func(*fixture) {
		return func(f *fixture) {
			f.igdb.ids[sourceSteam] = []string{"1"}
			f.steam.put(product("1", "Hades", state, 0, 0))
		}
	}
	cases := []struct {
		name  string
		stock func(f *fixture)
		after func(t *testing.T, f *fixture, user string)
		want  NoPrice
	}{
		{name: "not found", stock: func(*fixture) {}, want: NoPriceNotFound},
		{name: "one seller down", stock: func(f *fixture) { f.gog.down = true }, want: NoPriceUnanswered},
		{name: "not in the region", stock: one(region), want: NoPriceNotInRegion},
		{name: "not released", stock: one(unreleased), want: NoPriceNotReleased},
		{name: "products to choose from", stock: func(f *fixture) {
			one(unreleased)(f)
			f.gog.put(priced("7", "Hades Deluxe", 50, 100))
		}, want: NoPriceChoose},
		{name: "gone", stock: one(region), after: func(t *testing.T, f *fixture, user string) {
			f.steam.put(product("1", "Hades", enum.ListingGone, 0, 0))
			f.check(t, user, true)
		}, want: NoPriceGone},
		{name: "a new deal region", stock: func(f *fixture) {
			f.igdb.ids[sourceSteam] = []string{"1"}
			f.steam.put(priced("1", "Hades", 50, 100))
		}, after: func(t *testing.T, _ *fixture, user string) {
			if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return ForgetPrices(ctx, tx, user) }); err != nil {
				t.Fatal(err)
			}
		}, want: NoPriceUnchecked},
		{name: "nothing sold for its platforms", stock: func(f *fixture) {
			f.steam.facts.Platforms, f.gog.facts.Platforms = []string{"nintendo-switch"}, []string{"nintendo-switch"}
			f.Module = New(testDB, f.igdb, []seller.Seller{f.steam, f.gog}, func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
		}, want: NoPriceNothingSold},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			tc.stock(f)
			ug := tracked(t, f, user, 1, "Hades")
			if tc.after != nil {
				tc.after(t, f, user)
			}
			got, err := f.Summaries(ctx, []string{ug})
			if err != nil {
				t.Fatalf("Summaries: %v", err)
			}
			if s := got[ug]; s.Best != nil || s.NoPrice != tc.want {
				t.Errorf("summary = %+v, want no price as %q", s, tc.want)
			}
		})
	}
}
