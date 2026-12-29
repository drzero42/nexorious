package pricetracking

import (
	"errors"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/filter"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
)

const (
	humbleKeys     = "humble-bundle-steam"
	humbleKeysName = "Humble Bundle (Steam key)"
)

// withKeySeller adds the Seller of Humble Bundle's Steam keys, next to Steam, as
// an update of the server does, and switches it on. It sells products.
func (f *fixture) withKeySeller(t *testing.T, products ...seller.Product) *fakeSeller {
	t.Helper()
	f.humble(t, true)
	facts := f.steam.facts
	facts.Name, facts.DisplayName, facts.IGDBSource = humbleKeys, humbleKeysName, 0
	keys := &fakeSeller{facts: facts, shelf: products}
	now := f.now
	f.Module = New(testDB, f.igdb, []seller.Seller{f.steam, keys, f.gog},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	f.now = now
	return keys
}

// humble switches Humble Bundle on or off for the server.
func (f *fixture) humble(t *testing.T, on bool) {
	t.Helper()
	if err := SetHumbleBundleEnabled(ctx, testDB, on); err != nil {
		t.Fatalf("SetHumbleBundleEnabled(%v): %v", on, err)
	}
}

// TestHumbleBundleSwitch: a Seller that is switched off is neither asked nor
// shown, and what is followed there is back when it is switched on.
func TestHumbleBundleSwitch(t *testing.T) {
	f := soldAtBoth(t)
	keys := f.withKeySeller(t, priced("hades-ii", "Hades II", 5, 20))
	user := seedUser(t)
	f.fromDefault(t, user, "steam")
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "on", user, ug, humbleKeys, OutcomeFound, "hades-ii")
	// Only the key is 60% off.
	if err := f.SetMinDiscount(ctx, user, ug, 60); err != nil {
		t.Fatalf("SetMinDiscount: %v", err)
	}
	onTarget := func(step string, want int64) {
		t.Helper()
		fb := filter.NewFilterBuilder()
		ApplyOnTarget(fb)
		n, err := fb.Apply(testDB.NewSelect().TableExpr("user_games AS ug").Where("ug.id = ?", ug)).Count(ctx)
		if err != nil || n != want {
			t.Errorf("%s: %d games on target, %v, want %d", step, n, err, want)
		}
	}
	onTarget("on", 1)

	f.humble(t, false)
	onTarget("off", 0)
	f.later(2 * quoteTTL)
	keys.asked, keys.searches = nil, nil
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if slices.ContainsFunc(tr.Sellers, func(s SellerTracking) bool { return s.Seller == humbleKeys }) {
		t.Errorf("off: shown in %+v", tr.Sellers)
	}
	sums, err := f.Summaries(ctx, []string{ug})
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if b := sums[ug].Best; b == nil || b.Seller != "steam" {
		t.Errorf("off: best = %+v, want Steam's", b)
	}
	if got, err := SellersToCheck(ctx, testDB, user); err != nil || !slices.Equal(got, []string{"steam"}) {
		t.Errorf("off: to check %v, %v, want steam alone", got, err)
	}
	if err := f.Check(ctx, user, humbleKeys, false); err != nil {
		t.Errorf("off: a check that had started: %v", err)
	}
	if _, err := f.Choices(ctx, user, ug, humbleKeys, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("off: Choices: %v, want ErrNotFound", err)
	}
	if _, err := f.AddListings(ctx, user, ug, humbleKeys, []string{"x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("off: AddListings: %v, want ErrNotFound", err)
	}
	if _, err := f.FindStorefronts(ctx, user, ug); err != nil {
		t.Errorf("FindStorefronts: %v", err)
	}
	other := tracked(t, f, user, 2, "Hades II")
	f.want(t, user, ug, "pc-windows", "mac")
	if len(keys.asked)+len(keys.searches) != 0 {
		t.Errorf("off: asked for %v and searched for %v", keys.asked, keys.searches)
	}

	f.humble(t, true)
	f.checkAt(t, "on again", user, ug, humbleKeys, OutcomeFound, "hades-ii")
	if s, _ := f.at(t, user, other, humbleKeys); !s.NeverAsked {
		t.Errorf("tracked while it was off: %+v, want it never asked", s)
	}
}

// TestHumbleBundleSwitch_Storefront: Humble Bundle's own Storefront is offered
// only while it is switched on, and starts off. Neither switch touches the other.
func TestHumbleBundleSwitch_Storefront(t *testing.T) {
	f := setup(t)
	f.Module = New(testDB, f.igdb, seller.All(), func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	user := seedUser(t)
	offered := func(step string, want bool) {
		t.Helper()
		d, err := f.Defaults(ctx, user)
		if err != nil {
			t.Fatalf("Defaults: %v", err)
		}
		if got := slices.Contains(d.Storefronts, "humble-bundle"); got != want || !slices.Contains(d.Storefronts, "steam") {
			t.Errorf("%s: the default Storefronts are %v, want Humble Bundle among them: %v", step, d.Storefronts, want)
		}
	}
	offered("at first", false)
	f.humble(t, true)
	offered("switched on", true)
	if on, err := Enabled(ctx, testDB); err != nil || !on {
		t.Errorf("price tracking is on: %v, %v", on, err)
	}
	if err := SetEnabled(ctx, testDB, false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	offered("price tracking off", true)
	f.humble(t, false)
	offered("switched off", false)
	if on, err := Enabled(ctx, testDB); err != nil || on {
		t.Errorf("price tracking is on: %v, %v, want it still off", on, err)
	}
}

// TestNew_SharedRateLimit: the Sellers of one site wait for one rate limit.
func TestNew_SharedRateLimit(t *testing.T) {
	perHour := map[string]float64{}
	calls := 0
	New(testDB, &fakeIGDB{}, seller.All(), func(key string, rps float64, burst int) ratelimit.Limiter {
		calls++
		perHour[key] = rps*3600 + float64(burst)
		return ratelimit.NewLocal(rps, burst)
	})
	if n := perHour["price_humble-bundle"]; n > 600.001 || n == 0 {
		t.Errorf("Humble Bundle is asked at most %v times an hour, want 600", n)
	}
	if _, ok := perHour["price_"+humbleKeys]; ok || calls != len(seller.All())-1 {
		t.Errorf("%d limiters for %d Sellers: %v, want one for both of Humble Bundle's", calls, len(seller.All()), perHour)
	}
}

// TestKeySeller_IsAskedWithItsStorefront: a game wanted from Steam is looked for
// at a key seller of it too, which has a name of its own everywhere.
func TestKeySeller_IsAskedWithItsStorefront(t *testing.T) {
	f := soldAtBoth(t)
	f.withKeySeller(t, priced("hades-ii", "Hades II", 5, 20))
	user := seedUser(t)
	f.fromDefault(t, user, "steam")
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "tracked", user, ug, humbleKeys, OutcomeFound, "hades-ii")
	names := map[string]string{"steam": "Steam", humbleKeys: humbleKeysName, "gog": "GOG"}
	for name, want := range names {
		if s, _ := f.at(t, user, ug, name); s.SellerName != want || s.NeverAsked {
			t.Errorf("%s = %+v, want it named %q, and nothing left to ask", name, s, want)
		}
	}
	got, err := f.Summaries(ctx, []string{ug})
	if err != nil {
		t.Fatalf("Summaries: %v", err)
	}
	if b := got[ug].Best; b == nil || b.Seller != humbleKeys || b.SellerName != humbleKeysName || b.Storefront != "steam" {
		t.Errorf("best = %+v, want the key", b)
	}
}

// TestKeySeller_AddedLater: a game tracked before the Seller existed says that it
// was never looked for there, and can get a product from there.
func TestKeySeller_AddedLater(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	ug := tracked(t, f, user, 1, "Hades II")
	onGOG := seedWish(t, user, 2, "Hades II")
	f.from(t, user, onGOG, "gog")
	if _, err := f.Track(ctx, user, onGOG); err != nil {
		t.Fatalf("Track: %v", err)
	}
	keys := f.withKeySeller(t, on(priced("hades-ii", "Hades II", 5, 20), "pc-windows"))

	neverAsked := func(step, ug string, want bool) {
		t.Helper()
		if s, _ := f.at(t, user, ug, humbleKeys); s.NeverAsked != want {
			t.Errorf("%s: never asked = %v, want %v", step, s.NeverAsked, want)
		}
	}
	neverAsked("wanted from Steam", ug, true)
	neverAsked("wanted from GOG alone", onGOG, false)
	keys.facts.Platforms = []string{"nintendo-switch"}
	f.sellers[1].facts.Platforms = keys.facts.Platforms
	neverAsked("sells for no wanted Platform", ug, false)
	f.sellers[1].facts.Platforms = pcs

	choices, err := f.Choices(ctx, user, ug, humbleKeys, "")
	if err != nil || len(choices) != 1 {
		t.Fatalf("Choices = %+v, %v, want the key", choices, err)
	}
	if _, err := f.AddListings(ctx, user, ug, humbleKeys, []string{"hades-ii"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	neverAsked("followed", ug, false)
	f.checkAt(t, "followed", user, ug, humbleKeys, OutcomeFound, "hades-ii")
	// The game was wanted from Steam, and found there, already.
	f.checkFrom(t, "followed", user, ug, false, "steam", "gog")
}

// TestChoices_FirstLook: opening the chooser where a game was never looked for
// tells whether the Seller has it. A product that only shares a word isn't it, and
// other words than the title say nothing of the game.
func TestChoices_FirstLook(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		sells       []seller.Product
		down        bool
		want        Outcome
	}{
		{name: "nothing", want: OutcomeNotFound},
		{name: "another game", sells: []seller.Product{priced("x", "Hades Star", 5, 20)}, want: OutcomeNotFound},
		{name: "the game", sells: []seller.Product{priced("x", "Hades II Deluxe", 5, 20)}, want: OutcomeFound},
		{name: "the title typed", query: "hades ii", want: OutcomeNotFound},
		{name: "other words", query: "Celeste"},
		{name: "no answer", down: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := soldAtBoth(t)
			user := seedUser(t)
			ug := tracked(t, f, user, 1, "Hades II")
			f.withKeySeller(t, tc.sells...).down = tc.down
			if _, err := f.Choices(ctx, user, ug, humbleKeys, tc.query); (err != nil) != tc.down {
				t.Fatalf("Choices: %v", err)
			}
			f.checkAt(t, "looked", user, ug, humbleKeys, tc.want)
			// Where it was looked for before, a search changes nothing.
			f.steam.shelf = nil
			if _, err := f.Choices(ctx, user, ug, "steam", ""); err != nil {
				t.Fatalf("Choices: %v", err)
			}
			f.checkAt(t, "looked again", user, ug, "steam", OutcomeFound, "1")
		})
	}
}

// TestFindStorefronts_FoundAtOneSeller: a Storefront known to have the game isn't
// asked again through its other Seller.
func TestFindStorefronts_FoundAtOneSeller(t *testing.T) {
	f := soldAtBoth(t)
	keys := f.withKeySeller(t)
	user := seedUser(t)
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "tracked", user, ug, humbleKeys, OutcomeNotFound)
	keys.searches = nil
	got, err := f.FindStorefronts(ctx, user, ug)
	if want := []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeFound}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v, %v, want %v", got, err, want)
	}
	if len(keys.searches) != 0 {
		t.Errorf("the key seller was searched for %v", keys.searches)
	}
}
