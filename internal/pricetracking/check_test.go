package pricetracking

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// onSteam tracks a game whose one Listing is product 1 on Steam, at full
// price (100), with 50% as its minimum discount.
func onSteam(t *testing.T) (f *fixture, user, ug string) {
	t.Helper()
	f = setup(t)
	user = seedUser(t)
	f.wantsHalfOff(t, user)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 100, 100))
	ug = tracked(t, f, user, 1, "Hades II")
	return f, user, ug
}

func (f *fixture) listing(t *testing.T, user, ug string) Listing {
	t.Helper()
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return sellerOf(t, tr, "steam").Listings[0]
}

// notices takes what the user is to be told.
func (f *fixture) notices(t *testing.T, user string) []Notice {
	t.Helper()
	var out []Notice
	if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		out, err = TakeNotices(ctx, tx, user)
		return err
	}); err != nil {
		t.Fatalf("TakeNotices: %v", err)
	}
	return out
}

// check runs a check a day later, and returns what the user is to be told.
func (f *fixture) check(t *testing.T, user string, quiet bool) []Notice {
	t.Helper()
	f.later(24 * time.Hour)
	if err := f.Check(ctx, user, "steam", quiet); err != nil {
		t.Fatalf("Check: %v", err)
	}
	return f.notices(t, user)
}

// TestCheck_NotifiesOncePerSale is the example of #2189: target 50% off.
func TestCheck_NotifiesOncePerSale(t *testing.T) {
	f, user, ug := onSteam(t)
	for _, step := range []struct {
		off    int64
		notify bool
	}{{75, true}, {60, false}, {75, false}, {80, true}, {0, false}, {55, true}, {70, true}, {49, false}, {50, true}} {
		f.steam.put(priced("1", "Hades II", 100-step.off, 100))
		got := f.check(t, user, false)
		if (len(got) == 1) != step.notify {
			t.Fatalf("at %d%% off: notices = %+v, want one: %v", step.off, got, step.notify)
		}
		if !step.notify {
			continue
		}
		n := got[0]
		if n.Kind != NoticeOnTarget || n.UserGameID != ug || n.GameTitle != "Hades II" || n.Seller != "steam" ||
			n.Listing.Discount != int(step.off) || n.Listing.URL == "" {
			t.Errorf("at %d%% off: notice = %+v", step.off, n)
		}
	}
}

// TestNotified_PricesTheUserLooksAt: what the user sees on screen is not
// notified again, but a deeper price is.
func TestNotified_PricesTheUserLooksAt(t *testing.T) {
	sale := func(f *fixture, price int64) { f.steam.put(priced("1", "Hades II", price, 100)) }
	cases := []struct {
		name string
		look func(t *testing.T, f *fixture, user, ug string)
	}{
		{"check now", func(t *testing.T, f *fixture, user, _ string) {
			sale(f, 40)
			if got := f.check(t, user, true); len(got) != 0 {
				t.Errorf("a quiet check notifies: %+v", got)
			}
		}},
		{"loosened minimum discount", func(t *testing.T, f *fixture, user, ug string) {
			if err := f.SetMinDiscount(ctx, user, ug, 90); err != nil {
				t.Fatal(err)
			}
			sale(f, 40)
			f.check(t, user, false)
			if err := f.SetMinDiscount(ctx, user, ug, 50); err != nil {
				t.Fatal(err)
			}
		}},
		{"loosened maximum price", func(t *testing.T, f *fixture, user, ug string) {
			if err := f.SetMinDiscount(ctx, user, ug, 90); err != nil {
				t.Fatal(err)
			}
			sale(f, 40)
			f.check(t, user, false)
			if err := f.SetMaxPrice(ctx, user, f.listing(t, user, ug).ID, int64p(45)); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed deal region", func(t *testing.T, f *fixture, user, _ string) {
			sale(f, 40)
			setRegion(t, user, "dk")
			if err := ForgetPrices(ctx, testDB, user); err != nil {
				t.Fatal(err)
			}
			// Even when the first check to answer is a scheduled one.
			if got := f.check(t, user, false); len(got) != 0 {
				t.Errorf("the first price in a region notifies: %+v", got)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, user, ug := onSteam(t)
			tc.look(t, f, user, ug)
			if got := f.check(t, user, false); len(got) != 0 {
				t.Errorf("same price notifies: %+v", got)
			}
			sale(f, 30)
			if got := f.check(t, user, false); len(got) != 1 {
				t.Errorf("a lower price: notices = %+v, want one", got)
			}
		})
	}
}

// TestNotified_AtCreation: a game already on sale when tracked is on screen.
func TestNotified_AtCreation(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 40, 100))
	ug := tracked(t, f, user, 1, "Hades II")
	if !f.listing(t, user, ug).OnTarget {
		t.Fatal("60% off is not on target")
	}
	if got := f.check(t, user, false); len(got) != 0 {
		t.Errorf("notices = %+v, want none", got)
	}
}

func TestCheck_States(t *testing.T) {
	cases := []struct {
		name   string
		now    seller.Product
		target bool
		notice NoticeKind
	}{
		{"free meets every target", product("1", "Hades II", enum.ListingFree, 0, 0), true, NoticeOnTarget},
		{"a pre-order price counts", product("1", "Hades II", enum.ListingNotReleased, 40, 100), true, NoticeOnTarget},
		{"not out, no price", product("1", "Hades II", enum.ListingNotReleased, 0, 0), false, ""},
		{"not sold here", product("1", "Hades II", enum.ListingNotInRegion, 0, 0), false, ""},
		{"gone", product("1", "Hades II", enum.ListingGone, 0, 0), false, NoticeGone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, user, ug := onSteam(t)
			f.steam.put(tc.now)
			got := f.check(t, user, false)
			if tc.notice == "" && len(got) != 0 || tc.notice != "" && (len(got) != 1 || got[0].Kind != tc.notice) {
				t.Errorf("notices = %+v, want %q", got, tc.notice)
			}
			if l := f.listing(t, user, ug); l.State != tc.now.State || l.OnTarget != tc.target {
				t.Errorf("listing = %+v, want %s, on target %v", l, tc.now.State, tc.target)
			}
			if got := f.check(t, user, false); len(got) != 0 {
				t.Errorf("the next check repeats it: %+v", got)
			}
		})
	}
}

// TestCheck_GoneWaits: a Gone Listing is not asked about again, and keeps the
// title and page its Seller has forgotten.
func TestCheck_GoneWaits(t *testing.T) {
	f, user, ug := onSteam(t)
	f.steam.shelf = nil
	f.check(t, user, false)
	if l := f.listing(t, user, ug); l.State != enum.ListingGone || l.Title != "Hades II" || l.URL == "" || l.Price != nil {
		t.Errorf("listing = %+v, want gone, with its title and page", l)
	}
	asked := len(f.steam.asked)
	f.check(t, user, false)
	if len(f.steam.asked) != asked {
		t.Error("a gone listing was looked up again")
	}
}

// TestCheck_NoAnswer keeps what was seen last.
func TestCheck_NoAnswer(t *testing.T) {
	f, user, ug := onSteam(t)
	before := f.listing(t, user, ug)
	f.later(24 * time.Hour)
	f.steam.down = true
	if err := f.Check(ctx, user, "steam", false); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("err = %v, want ErrNoAnswer", err)
	}
	after := f.listing(t, user, ug)
	if after.State != before.State || !after.CheckedAt.Equal(*before.CheckedAt) || *after.Price != *before.Price {
		t.Errorf("listing = %+v, want it as it was, %+v", after, before)
	}
}

// TestNotices_OutdatedOnesAreDropped: a sale that ended before the user was
// told, or that they have since seen, is not announced.
func TestNotices_OutdatedOnesAreDropped(t *testing.T) {
	for name, next := range map[string]struct {
		price int64
		quiet bool
	}{"the sale ended": {100, false}, "seen on screen": {40, true}} {
		t.Run(name, func(t *testing.T) {
			f, user, _ := onSteam(t)
			f.steam.put(priced("1", "Hades II", 40, 100))
			f.later(24 * time.Hour)
			if err := f.Check(ctx, user, "steam", false); err != nil {
				t.Fatalf("Check: %v", err)
			}
			f.steam.put(priced("1", "Hades II", next.price, 100))
			if got := f.check(t, user, next.quiet); len(got) != 0 {
				t.Errorf("notices = %+v, want none", got)
			}
		})
	}
}

// TestForgetPrices: a maximum in the old region's currency is ignored until
// the user sets a new one.
func TestForgetPrices(t *testing.T) {
	f, user, ug := onSteam(t)
	if err := f.SetMaxPrice(ctx, user, f.listing(t, user, ug).ID, int64p(50)); err != nil {
		t.Fatalf("SetMaxPrice: %v", err)
	}
	dkk := priced("1", "Hades II", 45, 60)
	dkk.Price.Currency = "DKK"
	f.steam.regional = map[string][]seller.Product{"dk": {dkk}}
	setRegion(t, user, "dk")
	if err := ForgetPrices(ctx, testDB, user); err != nil {
		t.Fatalf("ForgetPrices: %v", err)
	}
	if l := f.listing(t, user, ug); l.Price != nil || l.State != "" || l.CheckedAt != nil || l.OnTarget {
		t.Errorf("listing = %+v, want no price", l)
	}
	f.check(t, user, true)
	l := f.listing(t, user, ug)
	if l.Price == nil || l.Price.Currency != "DKK" || !l.MaxPriceIgnored || l.OnTarget {
		t.Errorf("listing = %+v, want a DKK price and the EUR maximum ignored", l)
	}
	if err := f.SetMaxPrice(ctx, user, l.ID, int64p(45)); err != nil {
		t.Fatalf("SetMaxPrice: %v", err)
	}
	if l := f.listing(t, user, ug); l.MaxPriceIgnored || !l.OnTarget {
		t.Errorf("after a new maximum: %+v, want on target", l)
	}
}

// TestPriceReuse: a price is fetched once an hour for all users in a region,
// but a user's own check is never answered with what they already have.
func TestPriceReuse(t *testing.T) {
	f, first, _ := onSteam(t)
	second, abroad := seedUser(t), seedUser(t)
	setRegion(t, abroad, "dk")
	asked := func() int { return len(f.steam.asked) }
	check := func(user string) {
		t.Helper()
		if err := f.Check(ctx, user, "steam", false); err != nil {
			t.Fatalf("Check: %v", err)
		}
	}
	n := asked()

	ug := tracked(t, f, second, 1, "Hades II")
	if asked() != n {
		t.Errorf("a second user's lookup asked the Seller again")
	}
	if l := f.listing(t, second, ug); !l.CheckedAt.Equal(f.clock) {
		t.Errorf("checked at %v, want when the price was fetched", l.CheckedAt)
	}
	tracked(t, f, abroad, 1, "Hades II")
	if asked() != n+1 {
		t.Errorf("another region reused the price")
	}

	f.later(10 * time.Minute)
	check(first)
	if asked() != n+2 {
		t.Errorf("the user's own check reused what they had already seen")
	}
	check(second)
	if asked() != n+2 {
		t.Errorf("the second user's check did not reuse the newer price")
	}
	f.later(61 * time.Minute)
	check(second)
	if asked() != n+3 {
		t.Errorf("a price over an hour old was reused")
	}
}

// TestCheck_Batches: a Seller gets at most its batch size, each product once.
func TestCheck_Batches(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	for i, id := range []string{"1", "2", "3"} {
		f.igdb.ids[sourceSteam] = []string{id}
		f.steam.put(priced(id, "Game "+id, 100, 100))
		tracked(t, f, user, int32(i+1), "Game "+id)
	}
	f.steam.asked = nil
	f.check(t, user, false)
	if len(f.steam.asked) != 2 {
		t.Fatalf("calls = %v, want 2", f.steam.asked)
	}
	all := slices.Concat(f.steam.asked...)
	slices.Sort(all)
	if !slices.Equal(all, []string{"1", "2", "3"}) {
		t.Errorf("asked for %v, want each product once", all)
	}
}

// TestCheck_OvertakenByANewerPrice: a check that took long does not undo what
// the user saw on screen meanwhile.
func TestCheck_OvertakenByANewerPrice(t *testing.T) {
	f, user, ug := onSteam(t)
	f.later(24 * time.Hour)
	f.steam.during = func() { // full price fetched, then the sale starts
		f.steam.put(priced("1", "Hades II", 40, 100))
		// The slow check's prices were fetched before these.
		slow := f.now
		f.now = func() time.Time { return slow().Add(time.Minute) }
		if err := f.Check(ctx, user, "steam", true); err != nil {
			t.Errorf("Check now: %v", err)
		}
		f.now = slow
	}
	if err := f.Check(ctx, user, "steam", false); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if l := f.listing(t, user, ug); l.Price == nil || l.Price.Current != 40 {
		t.Errorf("listing = %+v, want the newer price, 40", l)
	}
	if got := f.check(t, user, false); len(got) != 0 {
		t.Errorf("notices = %+v, want none for a price seen on screen", got)
	}
}

// TestNotices_GoneSurvivesAChangedTarget: a Gone listing is never checked
// again, so its one notice must not be lost.
func TestNotices_GoneSurvivesAChangedTarget(t *testing.T) {
	f, user, ug := onSteam(t)
	f.steam.shelf = nil
	f.later(24 * time.Hour)
	if err := f.Check(ctx, user, "steam", false); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := f.SetMinDiscount(ctx, user, ug, 70); err != nil {
		t.Fatalf("SetMinDiscount: %v", err)
	}
	if got := f.notices(t, user); len(got) != 1 || got[0].Kind != NoticeGone {
		t.Errorf("notices = %+v, want that it is gone", got)
	}
}
