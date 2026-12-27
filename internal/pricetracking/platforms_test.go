package pricetracking

import (
	"errors"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// want chooses the Platforms the user wants the game on.
func (f *fixture) want(t *testing.T, user, ug string, platforms ...string) {
	t.Helper()
	if err := f.SetWantedPlatforms(ctx, user, ug, platforms); err != nil {
		t.Fatalf("SetWantedPlatforms(%v): %v", platforms, err)
	}
}

// wantDefault saves platforms as the user's default Platforms.
func (f *fixture) wantDefault(t *testing.T, user string, platforms ...string) {
	t.Helper()
	d, err := f.Defaults(ctx, user)
	if err != nil {
		t.Fatalf("Defaults: %v", err)
	}
	d.Platforms = platforms
	if err := f.SaveDefaults(ctx, user, d); err != nil {
		t.Fatalf("SaveDefaults: %v", err)
	}
}

func (f *fixture) wanted(t *testing.T, user, ug string) Wanted {
	t.Helper()
	w, err := f.WantedPlatforms(ctx, user, ug)
	if err != nil {
		t.Fatalf("WantedPlatforms: %v", err)
	}
	return w
}

// at returns what is tracked at a Seller, and the products listed there.
func (f *fixture) at(t *testing.T, user, ug, sellerName string) (SellerTracking, []string) {
	t.Helper()
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	s := sellerOf(t, tr, sellerName)
	listed := []string{}
	for _, l := range s.Listings {
		listed = append(listed, l.ProductID)
	}
	return s, listed
}

// sellsForSwitchToo makes GOG a Seller of Switch games as well.
func (f *fixture) sellsForSwitchToo(t *testing.T) {
	t.Helper()
	i := slices.IndexFunc(f.sellers, func(s registered) bool { return s.facts.Name == "gog" })
	f.sellers[i].facts.Platforms = append(slices.Clone(pcs), "nintendo-switch")
}

// TestSellersPlatformsAreInTheCatalogue: what the registered Sellers report
// can be wanted.
func TestSellersPlatformsAreInTheCatalogue(t *testing.T) {
	for _, s := range seller.All() {
		if _, err := knownPlatforms(ctx, testDB, s.Facts().Platforms); err != nil {
			t.Errorf("%s: %v", s.Facts().Name, err)
		}
	}
}

// TestWantedPlatforms: a game is wanted on the user's default Platforms until
// they choose others, before or after tracking it.
func TestWantedPlatforms(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug, other := seedWish(t, user, 1, "Hades II"), seedWish(t, user, 2, "Hades")
	check := func(step, game string, chosen bool, platforms ...string) {
		t.Helper()
		if w := f.wanted(t, user, game); w.Chosen != chosen || !slices.Equal(w.Platforms, platforms) {
			t.Errorf("%s: wanted = %+v, want %v, chosen %v", step, w, platforms, chosen)
		}
	}
	check("at first", ug, false, "pc-windows")
	f.wantDefault(t, user, "pc-linux")
	check("another default", ug, false, "pc-linux")
	f.want(t, user, ug, "playstation-5", "nintendo-switch", "playstation-5")
	check("chosen", ug, true, "nintendo-switch", "playstation-5")
	check("the other game", other, false, "pc-linux")

	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	check("tracked", ug, true, "nintendo-switch", "playstation-5")
	if err := f.Stop(ctx, user, ug); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	check("stopped", ug, true, "nintendo-switch", "playstation-5")
	if err := f.WantDefaultPlatforms(ctx, user, ug); err != nil {
		t.Fatalf("WantDefaultPlatforms: %v", err)
	}
	check("back to the default", ug, false, "pc-linux")
}

func TestSetWantedPlatforms_Refused(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug, owned := seedWish(t, user, 1, "Hades II"), seedWish(t, user, 2, "Hades")
	execT(t, `UPDATE user_games SET is_wishlisted = false WHERE id = ?`, owned)
	pc := []string{"pc-windows"}
	for name, tc := range map[string]struct {
		user, ug  string
		platforms []string
		want      error
	}{
		"none":                {user, ug, nil, ErrInvalid},
		"unknown":             {user, ug, []string{"pc"}, ErrInvalid},
		"another user's game": {seedUser(t), ug, pc, ErrNotFound},
		"a library game":      {user, owned, pc, ErrNotWishlisted},
	} {
		if err := f.SetWantedPlatforms(ctx, tc.user, tc.ug, tc.platforms); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	if _, err := f.WantedPlatforms(ctx, seedUser(t), ug); !errors.Is(err, ErrNotFound) {
		t.Errorf("read another user's: err = %v, want ErrNotFound", err)
	}
	if err := f.WantDefaultPlatforms(ctx, seedUser(t), ug); !errors.Is(err, ErrNotFound) {
		t.Errorf("reset another user's: err = %v, want ErrNotFound", err)
	}
}

// TestTrack_WantedPlatforms: "exactly one product" is counted per wanted
// Platform, over the products for one of them. GOG sells for PC and Switch.
func TestTrack_WantedPlatforms(t *testing.T) {
	pc := on(priced("1", "Hades II", 10, 20), "pc-windows")
	pcDeluxe := on(priced("2", "Hades II Deluxe", 10, 20), "pc-windows")
	sw := on(priced("3", "Hades II", 10, 20), "nintendo-switch")
	both := on(priced("4", "Hades II", 10, 20), "pc-windows", "nintendo-switch")
	for _, tc := range []struct {
		name    string
		igdb    bool // IGDB names the products; else only the search finds them
		shelf   []seller.Product
		outcome Outcome
		listed  []string
	}{
		{"one for each", true, []seller.Product{pc, sw}, OutcomeFound, []string{"1", "3"}},
		{"one for both", true, []seller.Product{both}, OutcomeFound, []string{"4"}},
		{"several for one, one for the other", true, []seller.Product{pc, pcDeluxe, sw}, OutcomeFound, []string{"3"}},
		{"only one for a Platform not wanted", true, []seller.Product{on(pc, "mac")}, OutcomeNotFound, []string{}},
		{"one is not wanted, so one is left", true, []seller.Product{pc, on(pcDeluxe, "mac")}, OutcomeFound, []string{"1"}},
		{"search finds one", false, []seller.Product{sw}, OutcomeFound, []string{}},
		{"search finds one not wanted", false, []seller.Product{on(pc, "mac")}, OutcomeNotFound, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			f.sellsForSwitchToo(t)
			user := seedUser(t)
			for _, p := range tc.shelf {
				f.gog.put(p)
				if tc.igdb {
					f.igdb.ids[sourceGOG] = append(f.igdb.ids[sourceGOG], p.ID)
				}
			}
			f.wantDefault(t, user, "pc-windows", "nintendo-switch")
			ug := tracked(t, f, user, 1, "Hades II")
			if s, listed := f.at(t, user, ug, "gog"); s.Outcome != tc.outcome || !slices.Equal(listed, tc.listed) {
				t.Errorf("outcome %q, listed %v, want %q, %v", s.Outcome, listed, tc.outcome, tc.listed)
			}
		})
	}
}

// TestSellerOfNoWantedPlatform_NotAsked: neither tracking nor the chooser
// asks a Seller that sells nothing for the wanted Platforms.
func TestSellerOfNoWantedPlatform_NotAsked(t *testing.T) {
	f := setup(t)
	f.sellsForSwitchToo(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 10, 20))
	ug := seedWish(t, user, 1, "Hades II")
	f.want(t, user, ug, "nintendo-switch")
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	choices, err := f.Choices(ctx, user, ug, "steam", "")
	if err != nil || len(choices) != 0 {
		t.Errorf("choices = %+v, %v, want none", choices, err)
	}
	if s, listed := f.at(t, user, ug, "steam"); s.Outcome != "" || len(listed) != 0 {
		t.Errorf("steam = %+v, want it left out", s)
	}
	if s, _ := f.at(t, user, ug, "gog"); s.Outcome != OutcomeNotFound {
		t.Errorf("gog = %+v, want it asked", s)
	}
	if len(f.steam.asked)+len(f.steam.searches) != 0 {
		t.Errorf("steam was asked for %v and searched for %v", f.steam.asked, f.steam.searches)
	}
}

// TestChooser_OnlyWantedPlatforms: a product for no wanted Platform is neither
// offered nor added.
func TestChooser_OnlyWantedPlatforms(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1", "2"}
	for _, p := range []seller.Product{
		on(priced("1", "Hades II", 10, 20), "mac"), on(priced("2", "Hades II", 10, 20), "pc-windows"),
		on(priced("3", "Hades II Deluxe", 10, 20), "mac"), on(priced("4", "Hades II Deluxe", 10, 20), "pc-windows", "mac"),
	} {
		f.steam.put(p)
	}
	ug := tracked(t, f, user, 1, "Hades II")
	choices, err := f.Choices(ctx, user, ug, "steam", "")
	if err != nil {
		t.Fatalf("Choices: %v", err)
	}
	if got := choiceIDs(choices); !slices.Equal(got, []string{"2", "4"}) {
		t.Errorf("choices = %v, want 2 and 4", got)
	}
	if !slices.Equal(choices[1].Product.Platforms, []string{"pc-windows", "mac"}) {
		t.Errorf("platforms = %v, want all the product is for", choices[1].Product.Platforms)
	}
	if _, err := f.AddListings(ctx, user, ug, "steam", []string{"3", "4"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	if _, listed := f.at(t, user, ug, "steam"); !slices.Equal(listed, []string{"2", "4"}) {
		t.Errorf("listed = %v, want 2 and 4", listed)
	}
}

// TestChangingDefaultPlatforms_LeavesTrackedGames alone.
func TestChangingDefaultPlatforms_LeavesTrackedGames(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 10, 20))
	ug := tracked(t, f, user, 1, "Hades II")
	f.wantDefault(t, user, "nintendo-switch")

	if w := f.wanted(t, user, ug); w.Chosen || !slices.Equal(w.Platforms, []string{"pc-windows"}) {
		t.Errorf("wanted = %+v, want still PC (Windows)", w)
	}
	if _, listed := f.at(t, user, ug, "steam"); len(listed) != 1 {
		t.Errorf("listed = %v, want the listing kept", listed)
	}
	// Going back to the default takes the one of now.
	if err := f.WantDefaultPlatforms(ctx, user, ug); err != nil {
		t.Fatalf("WantDefaultPlatforms: %v", err)
	}
	if w := f.wanted(t, user, ug); w.Chosen || !slices.Equal(w.Platforms, []string{"nintendo-switch"}) {
		t.Errorf("wanted = %+v, want the new default", w)
	}
	if s, listed := f.at(t, user, ug, "steam"); len(listed) != 0 || s.Outcome != "" {
		t.Errorf("steam = %+v, want it left out", s)
	}
}

// TestSetWantedPlatforms_Tracked: Listings for no remaining Platform go, and
// products are looked for on the added ones that no Listing covers.
func TestSetWantedPlatforms_Tracked(t *testing.T) {
	win := on(priced("1", "Hades II", 10, 100), "pc-windows", "pc-linux")
	sw := on(priced("2", "Hades II", 10, 100), "nintendo-switch")
	// start tracks the game for PC (Windows), listed at both Sellers.
	start := func(t *testing.T) (*fixture, string, string) {
		f := setup(t)
		f.sellsForSwitchToo(t)
		user := seedUser(t)
		f.igdb.ids = map[int][]string{sourceSteam: {"1"}, sourceGOG: {"1", "2"}}
		f.steam.put(win)
		f.gog.put(win)
		f.gog.put(sw)
		ug := tracked(t, f, user, 1, "Hades II")
		f.steam.asked, f.gog.asked = nil, nil
		f.later(2 * quoteTTL)
		return f, user, ug
	}
	check := func(t *testing.T, f *fixture, user, ug, sellerName string, outcome Outcome, products ...string) {
		t.Helper()
		if s, listed := f.at(t, user, ug, sellerName); s.Outcome != outcome || !slices.Equal(listed, products) {
			t.Errorf("%s: outcome %q, listed %v, want %q, %v", sellerName, s.Outcome, listed, outcome, products)
		}
	}

	t.Run("added, covered by the listing", func(t *testing.T) {
		f, user, ug := start(t)
		f.want(t, user, ug, "pc-windows", "pc-linux")
		check(t, f, user, ug, "steam", OutcomeFound, "1")
		if len(f.steam.asked)+len(f.gog.asked) != 0 {
			t.Errorf("asked steam %v, gog %v, want neither", f.steam.asked, f.gog.asked)
		}
	})
	t.Run("added, with a product of its own", func(t *testing.T) {
		f, user, ug := start(t)
		f.want(t, user, ug, "pc-windows", "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeFound, "1", "2")
		check(t, f, user, ug, "steam", OutcomeFound, "1")
		if len(f.steam.asked) != 0 {
			t.Errorf("asked steam %v, which sells nothing for the added platform", f.steam.asked)
		}
		// The price is on screen, so it is not notified.
		if got := f.check(t, user, false); len(got) != 0 {
			t.Errorf("notices = %+v, want none", got)
		}
	})
	t.Run("replaced", func(t *testing.T) {
		f, user, ug := start(t)
		f.want(t, user, ug, "nintendo-switch")
		check(t, f, user, ug, "steam", "")
		check(t, f, user, ug, "gog", OutcomeFound, "2")
		f.want(t, user, ug, "pc-linux")
		check(t, f, user, ug, "steam", OutcomeFound, "1")
		check(t, f, user, ug, "gog", OutcomeFound, "1")
	})
	t.Run("added, with no product, beside a listing", func(t *testing.T) {
		f, user, ug := start(t)
		f.gog.shelf = []seller.Product{win}
		f.want(t, user, ug, "pc-windows", "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeFound, "1")
	})
	t.Run("the one with the listing removed", func(t *testing.T) {
		f, user, _ := start(t)
		f.gog.shelf = []seller.Product{win}
		f.wantDefault(t, user, "pc-windows", "nintendo-switch")
		ug := tracked(t, f, user, 2, "Hades")
		check(t, f, user, ug, "gog", OutcomeFound, "1")
		f.want(t, user, ug, "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeNotFound)
	})
	t.Run("a gone listing too", func(t *testing.T) {
		f, user, ug := start(t)
		f.steam.put(product("1", "", enum.ListingGone, 0, 0))
		f.steam.shelf[0].Platforms = nil
		f.check(t, user, true)
		f.want(t, user, ug, "pc-linux")
		check(t, f, user, ug, "steam", OutcomeFound, "1")
		f.want(t, user, ug, "nintendo-switch")
		check(t, f, user, ug, "steam", "")
	})
	t.Run("only at the default storefronts", func(t *testing.T) {
		f, user, ug := start(t)
		d, err := f.Defaults(ctx, user)
		if err != nil {
			t.Fatalf("Defaults: %v", err)
		}
		d.Storefronts = []string{"steam"}
		if err := f.SaveDefaults(ctx, user, d); err != nil {
			t.Fatalf("SaveDefaults: %v", err)
		}
		f.want(t, user, ug, "pc-windows", "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeFound, "1")
	})
	t.Run("the seller doesn't answer", func(t *testing.T) {
		f, user, ug := start(t)
		f.gog.down = true
		f.want(t, user, ug, "nintendo-switch")
		if w := f.wanted(t, user, ug); !w.Chosen || !slices.Equal(w.Platforms, []string{"nintendo-switch"}) {
			t.Errorf("wanted = %+v, want the choice kept", w)
		}
		check(t, f, user, ug, "gog", OutcomeUnanswered)
	})
	t.Run("IGDB doesn't answer", func(t *testing.T) {
		f, user, ug := start(t)
		f.igdb.err = errors.New("boom")
		f.want(t, user, ug, "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeFound, "2")
	})
	t.Run("IGDB names a new product", func(t *testing.T) {
		f, user, ug := start(t)
		f.gog.shelf = []seller.Product{win, on(priced("3", "Hades II", 10, 100), "nintendo-switch")}
		f.igdb.ids[sourceGOG] = []string{"1", "3"}
		f.want(t, user, ug, "nintendo-switch")
		check(t, f, user, ug, "gog", OutcomeFound, "3")
	})
}

// TestWantedPlatformsChange_WhileSellersAreAsked: what is listed is for the
// Platforms chosen last.
func TestWantedPlatformsChange_WhileSellersAreAsked(t *testing.T) {
	for name, ask := range map[string]func(f *fixture, user, ug string) error{
		"track": func(f *fixture, user, ug string) error {
			_, err := f.Track(ctx, user, ug)
			return err
		},
		"add": func(f *fixture, user, ug string) error {
			_, err := f.AddListings(ctx, user, ug, "steam", []string{"1"})
			return err
		},
		"choose": func(f *fixture, user, ug string) error {
			return f.SetWantedPlatforms(ctx, user, ug, []string{"pc-windows"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			ug := seedWish(t, user, 1, "Hades II")
			f.steam.put(on(priced("1", "Hades II", 10, 20), "pc-windows"))
			switch name {
			case "add":
				f.wantDefault(t, user, "pc-windows")
			case "choose":
				f.want(t, user, ug, "pc-linux")
			}
			if name != "track" {
				if _, err := f.Track(ctx, user, ug); err != nil {
					t.Fatalf("Track: %v", err)
				}
				f.later(2 * quoteTTL) // so the Seller is asked again
			}
			f.igdb.ids[sourceSteam] = []string{"1"}
			f.steam.during = func() { f.want(t, user, ug, "nintendo-switch") }
			if err := ask(f, user, ug); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			w := f.wanted(t, user, ug)
			_, listed := f.at(t, user, ug, "steam")
			// The choice that is stored last holds, and the listings follow it.
			if onPC := slices.Contains(w.Platforms, "pc-windows"); (len(listed) == 1) != onPC {
				t.Errorf("wanted %v, listed %v", w.Platforms, listed)
			}
			if name != "choose" && !slices.Equal(w.Platforms, []string{"nintendo-switch"}) {
				t.Errorf("wanted = %v, want the choice made meanwhile", w.Platforms)
			}
		})
	}
}

// TestLeaveWishlist: the choice goes with the game, tracked or not.
func TestLeaveWishlist(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	trackedGame, untracked, stays := seedWish(t, user, 1, "Hades II"), seedWish(t, user, 2, "Hades"), seedWish(t, user, 3, "Portal")
	for _, ug := range []string{trackedGame, untracked, stays} {
		f.want(t, user, ug, "mac")
	}
	if _, err := f.Track(ctx, user, trackedGame); err != nil {
		t.Fatalf("Track: %v", err)
	}
	if err := LeaveWishlist(ctx, testDB, trackedGame, untracked); err != nil {
		t.Fatalf("LeaveWishlist: %v", err)
	}
	for ug, chosen := range map[string]bool{trackedGame: false, untracked: false, stays: true} {
		if w := f.wanted(t, user, ug); w.Chosen != chosen {
			t.Errorf("%s: wanted = %+v, want chosen %v", ug, w, chosen)
		}
	}
	if _, err := f.Get(ctx, user, trackedGame); !errors.Is(err, ErrNotTracked) {
		t.Errorf("err = %v, want ErrNotTracked", err)
	}
}

// TestSetWantedPlatforms_OvertakenByAnother: a listing the game had when the
// Sellers were asked is looked for again when another change removed it.
func TestSetWantedPlatforms_OvertakenByAnother(t *testing.T) {
	f := setup(t)
	f.sellsForSwitchToo(t)
	user := seedUser(t)
	f.igdb.ids = map[int][]string{sourceSteam: {"1"}, sourceGOG: {"2"}}
	f.steam.put(on(priced("1", "Hades II", 10, 20), "pc-windows"))
	f.gog.put(on(priced("2", "Hades II", 10, 20), "nintendo-switch"))
	ug := tracked(t, f, user, 1, "Hades II")
	f.later(2 * quoteTTL) // so GOG is asked again
	f.gog.during = func() { f.want(t, user, ug, "nintendo-switch") }
	f.want(t, user, ug, "nintendo-switch", "pc-windows")
	if _, listed := f.at(t, user, ug, "steam"); !slices.Equal(listed, []string{"1"}) {
		t.Errorf("listed on steam = %v, want the product for PC (Windows)", listed)
	}
}
