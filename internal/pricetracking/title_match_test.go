package pricetracking

import (
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

const (
	switch1 = "nintendo-switch"
	switch2 = "nintendo-switch-2"
)

// setupEShop is setup with GOG selling for the Switch consoles, with product
// IDs IGDB doesn't have.
func setupEShop(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	i := slices.IndexFunc(f.sellers, func(s registered) bool { return s.facts.Name == "gog" })
	f.sellers[i].facts.Platforms = []string{switch1, switch2}
	f.sellers[i].facts.IGDBSource = 0
	return f
}

// TestTrack_OnlyTitleMatch: where IGDB has no product IDs, the only product
// that matches the game's title is followed when it has just that title.
func TestTrack_OnlyTitleMatch(t *testing.T) {
	bananza := on(priced("1", "Donkey Kong Bananza", 10, 20), switch2)
	for _, tc := range []struct {
		name    string
		shelf   []seller.Product
		outcome Outcome
		listed  []string
	}{
		{"the only one", []seller.Product{bananza}, OutcomeFound, []string{"1"}},
		{"case, marks and punctuation", []seller.Product{on(priced("1", "DONKEY KONG™: Bananza", 10, 20), switch2)}, OutcomeFound, []string{"1"}},
		{"not out yet", []seller.Product{on(product("1", "Donkey Kong Bananza", enum.ListingNotReleased, 0, 0), switch2)}, OutcomeFound, []string{"1"}},
		{"beside another game", []seller.Product{bananza, on(priced("2", "Donkey Kong Country", 10, 20), switch2)}, OutcomeFound, []string{"1"}},
		{"beside a gone one", []seller.Product{bananza, on(product("2", "Donkey Kong Bananza", enum.ListingGone, 0, 0), switch2)}, OutcomeFound, []string{"1"}},
		{"beside one for a Platform not wanted", []seller.Product{bananza, on(priced("2", "Donkey Kong Bananza", 10, 20), switch1)}, OutcomeFound, []string{"1"}},
		{"beside a bundle", []seller.Product{bananza, on(priced("2", "Donkey Kong Bananza + DLC", 10, 20), switch2)}, OutcomeFound, []string{}},
		{"beside one with the same title", []seller.Product{bananza, on(priced("2", "Donkey Kong Bananza", 10, 20), switch2)}, OutcomeFound, []string{}},
		{"beside one not sold here", []seller.Product{bananza, on(product("2", "Donkey Kong Bananza + DLC", enum.ListingNotInRegion, 0, 0), switch2)}, OutcomeFound, []string{}},
		{"a longer title", []seller.Product{on(priced("1", "Donkey Kong Bananza Deluxe", 10, 20), switch2)}, OutcomeFound, []string{}},
		{"not sold here", []seller.Product{on(product("1", "Donkey Kong Bananza", enum.ListingNotInRegion, 0, 0), switch2)}, OutcomeFound, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupEShop(t)
			user := seedUser(t)
			f.gog.shelf = tc.shelf
			f.wantDefault(t, user, switch2)
			ug := tracked(t, f, user, 1, "Donkey Kong Bananza")
			f.checkAt(t, "tracked", user, ug, "gog", tc.outcome, tc.listed...)
		})
	}
}

// TestOnlyTitleMatch_AddedPlatform: every Platform the game is wanted on
// counts, not only the added one.
func TestOnlyTitleMatch_AddedPlatform(t *testing.T) {
	game := on(priced("1", "Hades II", 10, 20), switch1, switch2)
	edition := on(priced("2", "Hades II - Nintendo Switch 2 Edition", 10, 20), switch2)

	t.Run("the only one", func(t *testing.T) {
		f := setupEShop(t)
		user := seedUser(t)
		f.gog.put(game)
		ug := tracked(t, f, user, 1, "Hades II")
		f.checkAt(t, "PC only", user, ug, "gog", "")
		f.want(t, user, ug, "pc-windows", switch2)
		f.checkAt(t, "Switch 2 added", user, ug, "gog", OutcomeFound, "1")
	})
	t.Run("beside the followed edition", func(t *testing.T) {
		f := setupEShop(t)
		user := seedUser(t)
		f.gog.put(game)
		f.gog.put(edition)
		f.wantDefault(t, user, switch2)
		ug := tracked(t, f, user, 1, "Hades II")
		f.checkAt(t, "tracked", user, ug, "gog", OutcomeFound)
		if _, err := f.AddListings(ctx, user, ug, "gog", []string{"2"}); err != nil {
			t.Fatalf("AddListings: %v", err)
		}
		f.want(t, user, ug, switch1, switch2)
		f.checkAt(t, "Switch added", user, ug, "gog", OutcomeFound, "2")
	})
}

func TestOnlyTitleMatch_AddedStorefront(t *testing.T) {
	f := setupEShop(t)
	user := seedUser(t)
	f.gog.put(on(priced("1", "Hades II", 10, 20), switch2))
	f.wantDefault(t, user, "pc-windows", switch2)
	f.fromDefault(t, user, "steam")
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "tracked", user, ug, "gog", "")
	f.from(t, user, ug, "steam", "gog")
	f.checkAt(t, "storefront added", user, ug, "gog", OutcomeFound, "1")
}

// TestOnlyTitleMatch_Removed: a product the user removed stays away when what
// they add has nothing to do with it.
func TestOnlyTitleMatch_Removed(t *testing.T) {
	f := setupEShop(t)
	user := seedUser(t)
	f.gog.put(on(priced("1", "Hades II", 10, 20), switch2))
	f.wantDefault(t, user, switch2)
	f.fromDefault(t, user, "gog")
	ug := tracked(t, f, user, 1, "Hades II")
	s, _ := f.at(t, user, ug, "gog")
	if len(s.Listings) != 1 {
		t.Fatalf("listings = %+v, want the product", s.Listings)
	}
	if err := f.RemoveListing(ctx, user, s.Listings[0].ID); err != nil {
		t.Fatalf("RemoveListing: %v", err)
	}
	f.want(t, user, ug, "pc-windows", switch2)
	f.checkAt(t, "a Platform sold elsewhere added", user, ug, "gog", OutcomeFound)
	f.want(t, user, ug, "pc-windows", switch1, switch2)
	f.checkAt(t, "a Platform it isn't for added", user, ug, "gog", OutcomeFound)
	f.from(t, user, ug, "gog", "steam")
	f.checkAt(t, "a Storefront added", user, ug, "gog", OutcomeFound)

	if err := f.Stop(ctx, user, ug); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	f.checkAt(t, "tracked anew", user, ug, "gog", OutcomeFound, "1")
}
