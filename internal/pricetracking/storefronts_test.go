package pricetracking

import (
	"errors"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// from chooses the Storefronts the user wants the game from.
func (f *fixture) from(t *testing.T, user, ug string, storefronts ...string) {
	t.Helper()
	if err := f.SetWantedStorefronts(ctx, user, ug, storefronts); err != nil {
		t.Fatalf("SetWantedStorefronts(%v): %v", storefronts, err)
	}
}

// fromDefault saves storefronts as the user's default Storefronts.
func (f *fixture) fromDefault(t *testing.T, user string, storefronts ...string) {
	t.Helper()
	d, err := f.Defaults(ctx, user)
	if err != nil {
		t.Fatalf("Defaults: %v", err)
	}
	d.Storefronts = storefronts
	if err := f.SaveDefaults(ctx, user, d); err != nil {
		t.Fatalf("SaveDefaults: %v", err)
	}
}

func (f *fixture) checkFrom(t *testing.T, step, user, ug string, chosen bool, storefronts ...string) {
	t.Helper()
	got, isChosen, err := f.WantedStorefronts(ctx, user, ug)
	if err != nil {
		t.Fatalf("%s: WantedStorefronts: %v", step, err)
	}
	if isChosen != chosen || !slices.Equal(got, storefronts) {
		t.Errorf("%s: wanted from %v, chosen %v, want %v, %v", step, got, isChosen, storefronts, chosen)
	}
}

func (f *fixture) checkAt(t *testing.T, step, user, ug, sellerName string, outcome Outcome, products ...string) {
	t.Helper()
	if s, listed := f.at(t, user, ug, sellerName); s.Outcome != outcome || !slices.Equal(listed, products) {
		t.Errorf("%s: %s: outcome %q, listed %v, want %q, %v", step, sellerName, s.Outcome, listed, outcome, products)
	}
}

// soldAtBoth returns a fixture whose Sellers both have the game Hades II.
func soldAtBoth(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	f.igdb.ids = map[int][]string{sourceSteam: {"1"}, sourceGOG: {"2"}}
	f.steam.put(priced("1", "Hades II", 10, 20))
	f.gog.put(priced("2", "Hades II", 10, 20))
	return f
}

// TestWantedStorefronts: a game is tracked on the user's default Storefronts
// until they choose others for it, before tracking it as well.
func TestWantedStorefronts(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	f.fromDefault(t, user, "steam")
	f.checkFrom(t, "at first", user, ug, false, "steam")

	f.from(t, user, ug, "gog", "gog")
	f.checkFrom(t, "chosen", user, ug, true, "gog")
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	f.checkAt(t, "chosen", user, ug, "steam", "")
	f.checkAt(t, "chosen", user, ug, "gog", OutcomeFound, "2")
	if len(f.steam.asked)+len(f.steam.searches) != 0 {
		t.Errorf("steam was asked for %v and searched for %v", f.steam.asked, f.steam.searches)
	}
	if err := f.Stop(ctx, user, ug); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	f.checkFrom(t, "stopped", user, ug, true, "gog")
	if err := f.WantDefaultStorefronts(ctx, user, ug); err != nil {
		t.Fatalf("WantDefaultStorefronts: %v", err)
	}
	f.checkFrom(t, "back to the default", user, ug, false, "steam")

	f.from(t, user, ug, "gog")
	if err := LeaveWishlist(ctx, testDB, ug); err != nil {
		t.Fatalf("LeaveWishlist: %v", err)
	}
	f.checkFrom(t, "after leaving the Wishlist", user, ug, false, "steam")
}

func TestSetWantedStorefronts_Refused(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	for name, tc := range map[string]struct {
		user        string
		storefronts []string
		want        error
	}{
		"none":                {user, nil, ErrInvalid},
		"without a Seller":    {user, []string{"steam", "physical"}, ErrInvalid},
		"another user's game": {seedUser(t), []string{"steam"}, ErrNotFound},
	} {
		if err := f.SetWantedStorefronts(ctx, tc.user, ug, tc.storefronts); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if _, err := f.FindStorefronts(ctx, seedUser(t), ug); !errors.Is(err, ErrNotFound) {
		t.Errorf("find another user's: err = %v, want ErrNotFound", err)
	}
}

// TestSetWantedStorefronts_Tracked: an added Storefront is looked at and a
// removed one loses its Listings; the others keep theirs and aren't asked.
func TestSetWantedStorefronts_Tracked(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	f.fromDefault(t, user, "steam")
	ug := tracked(t, f, user, 1, "Hades II")
	f.fromDefault(t, user, "gog")
	f.checkFrom(t, "another default", user, ug, false, "steam")
	f.checkAt(t, "another default", user, ug, "steam", OutcomeFound, "1")

	f.later(2 * quoteTTL)
	f.steam.asked = nil
	f.from(t, user, ug, "steam", "gog")
	f.checkAt(t, "gog added", user, ug, "steam", OutcomeFound, "1")
	f.checkAt(t, "gog added", user, ug, "gog", OutcomeFound, "2")
	if len(f.steam.asked) != 0 {
		t.Errorf("steam was asked for %v, want nothing", f.steam.asked)
	}
	// The price is on screen, so it is not notified.
	if got := f.check(t, user, false); len(got) != 0 {
		t.Errorf("notices = %+v, want none", got)
	}

	if err := f.WantDefaultStorefronts(ctx, user, ug); err != nil {
		t.Fatalf("WantDefaultStorefronts: %v", err)
	}
	f.checkFrom(t, "the default of now", user, ug, false, "gog")
	f.checkAt(t, "the default of now", user, ug, "steam", "")
	f.checkAt(t, "the default of now", user, ug, "gog", OutcomeFound, "2")

	// The Platforms change, the Storefronts don't.
	f.want(t, user, ug, "mac")
	f.checkFrom(t, "another platform", user, ug, false, "gog")
	f.checkAt(t, "another platform", user, ug, "steam", "")
}

// TestAddListings_ChoosesTheStorefront: following a product from a Storefront
// the game isn't wanted from adds it to the game's.
func TestAddListings_ChoosesTheStorefront(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	f.fromDefault(t, user, "steam")
	ug := tracked(t, f, user, 1, "Hades II")
	if _, err := f.AddListings(ctx, user, ug, "steam", []string{"1"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	f.checkFrom(t, "from a default one", user, ug, false, "steam")
	if _, err := f.AddListings(ctx, user, ug, "gog", []string{"2"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	f.checkFrom(t, "from another", user, ug, true, "gog", "steam")
	f.want(t, user, ug, "pc-windows")
	f.checkAt(t, "from another", user, ug, "gog", OutcomeFound, "2")
}

// TestSetWantedStorefronts_FoundByNow: a Storefront of the game's where it was
// not found when tracking started is asked again.
func TestSetWantedStorefronts_FoundByNow(t *testing.T) {
	for name, unavailable := range map[string]func(f *fixture){
		"did not answer": func(f *fixture) { f.gog.down = true },
		"not there":      func(f *fixture) { f.gog.shelf = nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := soldAtBoth(t)
			shelf := f.gog.shelf
			user := seedUser(t)
			unavailable(f)
			ug := tracked(t, f, user, 1, "Hades II")
			f.gog.down, f.gog.shelf = false, shelf
			f.later(2 * quoteTTL)
			f.from(t, user, ug, "gog")
			f.checkAt(t, "steam dropped", user, ug, "steam", "")
			f.checkAt(t, "steam dropped", user, ug, "gog", OutcomeFound, "2")
		})
	}
}

// TestAddListings_WhereNotFound: following a product at a default Storefront
// where the game was not found chooses that Storefront for the game.
func TestAddListings_WhereNotFound(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	f.igdb.ids = map[int][]string{sourceSteam: {"1"}}
	f.gog.shelf = []seller.Product{priced("2", "Hades 2", 10, 20)}
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "at first", user, ug, "gog", OutcomeNotFound)
	if _, err := f.AddListings(ctx, user, ug, "gog", []string{"2"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	f.checkFrom(t, "followed", user, ug, true, "gog", "steam")
	f.checkAt(t, "followed", user, ug, "gog", OutcomeFound, "2")
}

// TestFindStorefronts: every Storefront that sells for the wanted Platforms is
// looked at, whatever the user's defaults, and nothing is stored of it.
func TestFindStorefronts(t *testing.T) {
	const game = "Hades II"
	for _, tc := range []struct {
		name  string
		setup func(f *fixture)
		track bool
		want  []StorefrontOutcome
	}{
		{"named by IGDB, untracked", func(f *fixture) {}, false, []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeFound}}},
		{"found by search", func(f *fixture) { f.igdb.ids = nil }, false, []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeFound}}},
		{"not there", func(f *fixture) { f.gog.shelf = nil }, true, []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeNotFound}}},
		{"no answer", func(f *fixture) { f.gog.down = true }, true, []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeUnanswered}}},
		{"sells nothing for the platforms", func(f *fixture) {
			f.sellers[0].facts.Platforms = []string{"nintendo-switch"}
		}, false, []StorefrontOutcome{{"gog", OutcomeFound}}},
		{"another seller has it for the storefront", func(f *fixture) {
			f.steam.shelf = nil
			f.sellers[1].facts.Storefront = "steam"
		}, false, []StorefrontOutcome{{"steam", OutcomeFound}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := soldAtBoth(t)
			user := seedUser(t)
			f.fromDefault(t, user, "steam")
			tc.setup(f)
			ug := seedWish(t, user, 1, game)
			if tc.track {
				if _, err := f.Track(ctx, user, ug); err != nil {
					t.Fatalf("Track: %v", err)
				}
				f.steam.asked = nil
				f.later(2 * quoteTTL)
			}
			got, err := f.FindStorefronts(ctx, user, ug)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("found %v, %v, want %v", got, err, tc.want)
			}
			if tc.track {
				if len(f.steam.asked) != 0 {
					t.Errorf("steam was asked for %v, where the game is known to be", f.steam.asked)
				}
				f.checkAt(t, "after", user, ug, "gog", "")
			}
			f.checkFrom(t, "after", user, ug, false, "steam")
		})
	}
	t.Run("there by now", func(t *testing.T) {
		f := soldAtBoth(t)
		user := seedUser(t)
		f.gog.shelf, f.igdb.ids = nil, map[int][]string{sourceSteam: {"1"}}
		ug := tracked(t, f, user, 1, game)
		f.checkAt(t, "before", user, ug, "gog", OutcomeNotFound)
		f.gog.put(priced("2", game, 10, 20))
		got, err := f.FindStorefronts(ctx, user, ug)
		if want := []StorefrontOutcome{{"steam", OutcomeFound}, {"gog", OutcomeFound}}; err != nil || !slices.Equal(got, want) {
			t.Errorf("found %v, %v, want %v", got, err, want)
		}
	})
}

// TestWantedStorefrontsChange_WhileSellersAreAsked: tracking follows the choice
// made meanwhile.
func TestWantedStorefrontsChange_WhileSellersAreAsked(t *testing.T) {
	f := soldAtBoth(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	f.steam.during = func() { f.from(t, user, ug, "gog") }
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	f.checkAt(t, "tracked", user, ug, "steam", "")
	f.checkAt(t, "tracked", user, ug, "gog", OutcomeFound, "2")
}

func TestTracksAny(t *testing.T) {
	f := setup(t)
	user, other := seedUser(t), seedUser(t)
	f.steam.put(seller.Product{ID: "1"})
	ug := tracked(t, f, user, 1, "Hades II")
	check := func(step, user string, want bool) {
		t.Helper()
		if got, err := TracksAny(ctx, testDB, user); err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", step, got, err, want)
		}
	}
	check("tracked", user, true)
	check("another user", other, false)
	if err := f.Stop(ctx, user, ug); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	check("stopped", user, false)
}
