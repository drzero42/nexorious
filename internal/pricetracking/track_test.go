package pricetracking

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

var ctx = context.Background()

func TestDefaults(t *testing.T) {
	f := setup(t)
	user := seedUser(t)

	d, err := f.Defaults(ctx, user)
	if err != nil {
		t.Fatalf("Defaults: %v", err)
	}
	if d.Confirmed || !slices.Equal(d.Storefronts, []string{"steam", "gog"}) || !slices.Equal(d.Platforms, []string{"pc-windows"}) || d.MinDiscount != 25 || d.Frequency != enum.SyncDaily {
		t.Errorf("before confirming = %+v, want Steam, GOG, PC (Windows), 25%%, daily, unconfirmed", d)
	}

	want := Defaults{Storefronts: []string{"gog"}, Platforms: []string{"nintendo-switch", "pc-linux"}, MinDiscount: 75, Frequency: enum.SyncWeekly}
	if err := f.SaveDefaults(ctx, user, want); err != nil {
		t.Fatalf("SaveDefaults: %v", err)
	}
	d, err = f.Defaults(ctx, user)
	if err != nil {
		t.Fatalf("Defaults: %v", err)
	}
	if !d.Confirmed || !slices.Equal(d.Storefronts, want.Storefronts) || !slices.Equal(d.Platforms, want.Platforms) || d.MinDiscount != 75 || d.Frequency != enum.SyncWeekly {
		t.Errorf("after saving = %+v, want %+v, confirmed", d, want)
	}

	for name, spoil := range map[string]func(*Defaults){
		"no discount":        func(d *Defaults) { d.MinDiscount = 0 },
		"discount over 100":  func(d *Defaults) { d.MinDiscount = 101 },
		"unknown storefront": func(d *Defaults) { d.Storefronts = []string{"humble"} },
		"no storefront":      func(d *Defaults) { d.Storefronts = []string{} },
		"no platform":        func(d *Defaults) { d.Platforms = []string{} },
		"unknown platform":   func(d *Defaults) { d.Platforms = []string{"pc-windows", "pc"} },
		"unknown frequency":  func(d *Defaults) { d.Frequency = "yearly" },
	} {
		bad := want
		spoil(&bad)
		if err := f.SaveDefaults(ctx, user, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

// TestSaveDefaults_NotChosen: Storefronts and Platforms left out are not stored
// as chosen, so a Storefront that gets a Seller later is among the defaults, and
// leaving them out later keeps the ones chosen.
func TestSaveDefaults_NotChosen(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	save := func(d Defaults) {
		t.Helper()
		d.Frequency = enum.SyncDaily
		if err := f.SaveDefaults(ctx, user, d); err != nil {
			t.Fatalf("SaveDefaults: %v", err)
		}
	}
	check := func(step string, discount int, storefronts, platforms []string) {
		t.Helper()
		d, err := f.Defaults(ctx, user)
		if err != nil {
			t.Fatalf("Defaults: %v", err)
		}
		if !d.Confirmed || d.MinDiscount != discount || !slices.Equal(d.Storefronts, storefronts) || !slices.Equal(d.Platforms, platforms) {
			t.Errorf("%s = %+v, want %d%%, %v, %v, confirmed", step, d, discount, storefronts, platforms)
		}
	}

	both := f.sellers
	f.sellers = both[:1]
	save(Defaults{MinDiscount: 30})
	check("nothing chosen", 30, []string{"steam"}, []string{"pc-windows"})
	f.sellers = both
	check("with a new Seller", 30, []string{"steam", "gog"}, []string{"pc-windows"})

	save(Defaults{MinDiscount: 40, Platforms: []string{"mac"}})
	check("platforms chosen", 40, []string{"steam", "gog"}, []string{"mac"})
	save(Defaults{MinDiscount: 40, Storefronts: []string{"gog"}})
	check("storefronts chosen", 40, []string{"gog"}, []string{"mac"})
	save(Defaults{MinDiscount: 60})
	check("both left out", 60, []string{"gog"}, []string{"mac"})
}

// TestTrack_PerStorefront is the rule of "Starting to track": one buyable IGDB
// product becomes a Listing, and so does the only one with the game's title where
// IGDB lists none. Anything else found asks the user.
func TestTrack_PerStorefront(t *testing.T) {
	hades := priced("1", "Hades II", 1739, 2899)
	cases := []struct {
		name    string
		title   string // Hades II when empty
		igdb    []string
		igdbErr error
		shelf   []func(*fakeSeller)
		outcome Outcome
		listed  string
	}{
		{name: "one product", igdb: []string{"1"}, shelf: put(hades), outcome: OutcomeFound, listed: "1"},
		{name: "one product left once dead ones are ignored", igdb: []string{"9", "1"}, shelf: put(hades), outcome: OutcomeFound, listed: "1"},
		{name: "one product, not out yet", igdb: []string{"1"}, shelf: put(product("1", "Hades II", enum.ListingNotReleased, 0, 0)), outcome: OutcomeFound, listed: "1"},
		{name: "one product, not sold here", igdb: []string{"1"}, shelf: put(product("1", "Hades II", enum.ListingNotInRegion, 0, 0)), outcome: OutcomeFound, listed: "1"},
		{name: "several products", igdb: []string{"1", "2"}, shelf: put(hades, priced("2", "Hades II Deluxe", 1, 2)), outcome: OutcomeFound},
		{name: "IGDB lists none, the only search result", shelf: put(hades), outcome: OutcomeFound, listed: "1"},
		{name: "IGDB lists a gone one", igdb: []string{"9"}, shelf: put(hades), outcome: OutcomeFound},
		{name: "IGDB lists one for another Platform", igdb: []string{"2"}, shelf: put(hades, on(priced("2", "Hades II", 1, 2), "mac")), outcome: OutcomeFound},
		{name: "search ignores case, marks and punctuation", shelf: put(priced("1", "HADES™ - II: Deluxe Edition", 1, 2)), outcome: OutcomeFound},
		{name: "search ignores the dots of initials", title: "S.T.A.L.K.E.R. 2", shelf: put(priced("1", "STALKER 2: Deluxe", 1, 2)), outcome: OutcomeFound},
		{name: "search result that only shares a start", shelf: put(priced("1", "Hades III", 1, 2)), outcome: OutcomeNotFound},
		{name: "unrelated search result", shelf: put(priced("1", "Not Hades II", 1, 2)), outcome: OutcomeNotFound},
		{name: "gone search result", shelf: put(product("1", "Hades II", enum.ListingGone, 0, 0)), outcome: OutcomeNotFound},
		{name: "IGDB not configured", igdbErr: igdb.ErrIGDBNotConfigured, outcome: OutcomeNotFound},
		{name: "IGDB not configured, search finds it", igdbErr: igdb.ErrIGDBNotConfigured, shelf: put(hades), outcome: OutcomeFound, listed: "1"},
		{name: "IGDB failed, search finds it", igdbErr: errors.New("boom"), shelf: put(hades), outcome: OutcomeFound},
		{name: "IGDB failed, search finds nothing", igdbErr: errors.New("boom"), outcome: OutcomeUnanswered},
		{name: "seller down", igdb: []string{"1"}, shelf: []func(*fakeSeller){func(s *fakeSeller) { s.down = true }}, outcome: OutcomeUnanswered},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			ug := seedWish(t, user, 1, cmp.Or(tc.title, "Hades II"))
			f.igdb.err = tc.igdbErr
			if tc.igdb != nil {
				f.igdb.ids[sourceSteam] = tc.igdb
			}
			for _, do := range tc.shelf {
				do(f.steam)
			}

			tr, err := f.Track(ctx, user, ug)
			if err != nil {
				t.Fatalf("Track: %v", err)
			}
			s := sellerOf(t, tr, "steam")
			if s.Outcome != tc.outcome {
				t.Errorf("outcome = %q, want %q", s.Outcome, tc.outcome)
			}
			var listed string
			if len(s.Listings) > 0 {
				listed = s.Listings[0].ProductID
			}
			if len(s.Listings) > 1 || listed != tc.listed {
				t.Errorf("listings = %+v, want product %q", s.Listings, tc.listed)
			}
		})
	}
}

func TestTrack_ListsThePriceAtOnce(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 2319, 2899))

	tr, err := f.Track(ctx, user, ug)
	if err != nil {
		t.Fatalf("Track: %v", err)
	}
	if tr.MinDiscount != 25 {
		t.Errorf("minimum discount = %d, want the default 25", tr.MinDiscount)
	}
	l := sellerOf(t, tr, "steam").Listings[0]
	if l.Title != "Hades II" || l.URL != "https://store.example/1" || l.State != enum.ListingPriced ||
		l.Price == nil || l.Price.Current != 2319 || l.Price.Regular != 2899 || l.Price.Currency != "EUR" ||
		l.Discount != 20 || l.OnTarget || l.CheckedAt == nil || !l.CheckedAt.Equal(f.clock) {
		t.Errorf("listing = %+v, want its price, 20%% off, checked now and not on target", l)
	}
	again, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := sellerOf(t, again, "steam").Listings; len(got) != 1 || got[0].ID != l.ID {
		t.Errorf("read back = %+v, want the same listing", got)
	}
}

// TestTrack_UsesOwnDefaults: only the default Storefronts are searched, with
// the user's own minimum discount.
func TestTrack_UsesOwnDefaults(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	f.steam.put(priced("1", "Hades II", 1, 2))
	f.gog.put(priced("1", "Hades II", 1, 2))
	if err := f.SaveDefaults(ctx, user, Defaults{Storefronts: []string{"gog"}, Platforms: []string{"pc-windows"}, MinDiscount: 70, Frequency: enum.SyncDaily}); err != nil {
		t.Fatalf("SaveDefaults: %v", err)
	}
	tr, err := f.Track(ctx, user, ug)
	if err != nil {
		t.Fatalf("Track: %v", err)
	}
	if tr.MinDiscount != 70 || sellerOf(t, tr, "steam").Outcome != "" || sellerOf(t, tr, "gog").Outcome != OutcomeFound {
		t.Errorf("tracking = %+v, want 70%%, GOG found and Steam not asked", tr)
	}
}

func TestTrack_OnlyTheUsersWishlist(t *testing.T) {
	f := setup(t)
	user, other := seedUser(t), seedUser(t)
	theirs := seedWish(t, other, 1, "Hades II")
	owned := seedWish(t, user, 2, "Hades")
	execT(t, `UPDATE user_games SET is_wishlisted = false WHERE id = ?`, owned)

	if _, err := f.Track(ctx, user, theirs); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's game: err = %v, want ErrNotFound", err)
	}
	if _, err := f.Track(ctx, user, owned); !errors.Is(err, ErrNotWishlisted) {
		t.Errorf("a library game: err = %v, want ErrNotWishlisted", err)
	}
	if _, err := f.Track(ctx, other, theirs); err != nil {
		t.Fatalf("Track: %v", err)
	}
	if _, err := f.Get(ctx, user, theirs); !errors.Is(err, ErrNotTracked) {
		t.Errorf("another user's tracking: err = %v, want ErrNotTracked", err)
	}
	if err := f.Stop(ctx, user, theirs); !errors.Is(err, ErrNotTracked) {
		t.Errorf("stop another user's: err = %v, want ErrNotTracked", err)
	}
}

// TestTrack_Twice keeps the first tracking, with what the user changed.
func TestTrack_Twice(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades II")
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	if err := f.SetMinDiscount(ctx, user, ug, 80); err != nil {
		t.Fatalf("SetMinDiscount: %v", err)
	}
	tr, err := f.Track(ctx, user, ug)
	if err != nil || tr.MinDiscount != 80 {
		t.Errorf("Track again = %+v, %v, want 80%% kept", tr, err)
	}
	if err := f.Stop(ctx, user, ug); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if _, err := f.Get(ctx, user, ug); !errors.Is(err, ErrNotTracked) {
		t.Errorf("after stopping: err = %v, want ErrNotTracked", err)
	}
}
