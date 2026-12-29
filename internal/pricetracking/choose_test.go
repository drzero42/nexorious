package pricetracking

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
)

func choiceIDs(choices []Choice) []string {
	out := []string{}
	for _, c := range choices {
		out = append(out, c.Product.ID)
	}
	return out
}

// tracked puts a game on the user's wishlist and tracks it.
func tracked(t *testing.T, f *fixture, user string, gameID int32, title string) string {
	t.Helper()
	ug := seedWish(t, user, gameID, title)
	if _, err := f.Track(ctx, user, ug); err != nil {
		t.Fatalf("Track: %v", err)
	}
	return ug
}

func int64p(n int64) *int64 { return &n }

// TestChoices lists IGDB's products first, then what the search finds, each
// once and without what can't be bought any more.
func TestChoices(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"2", "9", "1"}
	f.steam.shelf = nil
	for _, do := range put(
		priced("3", "Hades II Soundtrack", 500, 500), priced("1", "Hades II", 1739, 2899),
		priced("2", "Hades II Deluxe", 2000, 4000), product("4", "Hades Classic", enum.ListingGone, 0, 0),
		priced("5", "Portal", 100, 200),
	) {
		do(f.steam)
	}
	ug := tracked(t, f, user, 1, "Hades II")
	f.igdb.err = errors.New("the chooser must not ask IGDB")

	got, err := f.Choices(ctx, user, ug, "steam", "")
	if err != nil {
		t.Fatalf("Choices: %v", err)
	}
	if want := []string{"2", "1", "3"}; !slices.Equal(choiceIDs(got), want) {
		t.Errorf("choices = %v, want %v", choiceIDs(got), want)
	}
	if got[0].Discount != 50 || got[0].Listed {
		t.Errorf("first choice = %+v, want 50%% off and not listed", got[0])
	}

	got, err = f.Choices(ctx, user, ug, "steam", "portal")
	if err != nil {
		t.Fatalf("Choices with other words: %v", err)
	}
	if want := []string{"2", "1", "5"}; !slices.Equal(choiceIDs(got), want) {
		t.Errorf("choices for portal = %v, want %v", choiceIDs(got), want)
	}

	if _, err := f.Choices(ctx, user, ug, "humble", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown seller: err = %v, want ErrNotFound", err)
	}
	if _, err := f.Choices(ctx, seedUser(t), ug, "steam", ""); !errors.Is(err, ErrNotTracked) {
		t.Errorf("another user: err = %v, want ErrNotTracked", err)
	}
	f.steam.down = true
	if _, err := f.Choices(ctx, user, ug, "steam", "hades"); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("seller down: err = %v, want ErrNoAnswer", err)
	}
}

// TestChoices_TitlesFirst: a Seller's search also finds games that only share
// a word, so those titled as searched for come first.
func TestChoices_TitlesFirst(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	for _, do := range put(
		priced("1", "Portal Knights", 1, 2), priced("2", "The Portal", 1, 2),
		priced("3", "Portal 2: Deluxe", 1, 2), priced("4", "PORTAL™ 2", 1, 2),
	) {
		do(f.gog)
	}
	ug := tracked(t, f, user, 1, "Portal 2")
	for query, want := range map[string][]string{
		"":               {"3", "4", "1", "2"},
		"portal knights": {"1", "2", "3", "4"},
	} {
		got, err := f.Choices(ctx, user, ug, "gog", query)
		if err != nil {
			t.Fatalf("Choices %q: %v", query, err)
		}
		if !slices.Equal(choiceIDs(got), want) {
			t.Errorf("choices for %q = %v, want %v", query, choiceIDs(got), want)
		}
	}
}

// TestSellerKeepsWaiting: what the user waits for on screen gives up on a
// Seller that doesn't get to them, as one that didn't answer.
func TestSellerKeepsWaiting(t *testing.T) {
	f := setup(t)
	f.patience = 20 * time.Millisecond
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 1739, 2899))
	f.gog.put(priced("2", "Hades II", 1739, 2899))
	f.gog.hangs = true

	ug := tracked(t, f, user, 1, "Hades II")
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got := sellerOf(t, tr, "gog").Outcome; got != OutcomeUnanswered {
		t.Errorf("gog outcome = %q, want unanswered", got)
	}
	if got := len(sellerOf(t, tr, "steam").Listings); got != 1 {
		t.Errorf("%d steam listings, want 1", got)
	}
	if _, err := f.Choices(ctx, user, ug, "gog", ""); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("Choices: err = %v, want ErrNoAnswer", err)
	}
	if _, err := f.AddListings(ctx, user, ug, "gog", []string{"2"}); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("AddListings: err = %v, want ErrNoAnswer", err)
	}
}

func TestAddAndRemoveListings(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	for _, do := range put(priced("1", "Hades II", 1739, 2899), priced("2", "Hades II Deluxe", 2000, 4000)) {
		do(f.gog)
	}
	f.gog.put(product("3", "Hades II Soundtrack", enum.ListingNotInRegion, 0, 0))
	ug := tracked(t, f, user, 1, "Hades II")

	// 9 is unknown to the Seller, so it is not added; 1 twice is once.
	tr, err := f.AddListings(ctx, user, ug, "gog", []string{"1", "9", "3", "1"})
	if err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	got := sellerOf(t, tr, "gog").Listings
	if len(got) != 2 || got[0].ProductID != "1" || got[1].ProductID != "3" || got[1].State != enum.ListingNotInRegion {
		t.Fatalf("listings = %+v, want products 1 and 3", got)
	}
	choices, err := f.Choices(ctx, user, ug, "gog", "hades")
	if err != nil {
		t.Fatalf("Choices: %v", err)
	}
	for _, c := range choices {
		if c.Listed != (c.Product.ID != "2") {
			t.Errorf("choice %s: listed = %v", c.Product.ID, c.Listed)
		}
	}

	if err := f.RemoveListing(ctx, seedUser(t), got[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user removes it: err = %v, want ErrNotFound", err)
	}
	for _, l := range got {
		if err := f.RemoveListing(ctx, user, l.ID); err != nil {
			t.Fatalf("RemoveListing: %v", err)
		}
	}
	tr, err = f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if s := sellerOf(t, tr, "gog"); len(s.Listings) != 0 || s.Outcome != OutcomeFound {
		t.Errorf("after removing all = %+v, want no listing and something to choose", s)
	}
}

// TestAddListings_AfterNotFound: a product found with other words means the
// Seller does have the game.
func TestAddListings_AfterNotFound(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := tracked(t, f, user, 1, "Hades II")
	f.steam.put(priced("1", "Haides 2", 1, 2))
	tr, err := f.AddListings(ctx, user, ug, "steam", []string{"1"})
	if err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	if s := sellerOf(t, tr, "steam"); s.Outcome != OutcomeFound || len(s.Listings) != 1 {
		t.Errorf("steam = %+v, want found with a listing", s)
	}
}

func TestSetMaxPrice(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids = map[int][]string{sourceSteam: {"1"}, sourceGOG: {"2"}}
	f.steam.put(priced("1", "Hades II", 1739, 2899))
	f.gog.put(product("2", "Hades II", enum.ListingNotReleased, 0, 0))
	f.wantsHalfOff(t, user)
	ug := tracked(t, f, user, 1, "Hades II")
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	steam, gog := sellerOf(t, tr, "steam").Listings[0], sellerOf(t, tr, "gog").Listings[0]

	set := func(price *int64) Listing {
		t.Helper()
		if err := f.SetMaxPrice(ctx, user, steam.ID, price); err != nil {
			t.Fatalf("SetMaxPrice: %v", err)
		}
		tr, err := f.Get(ctx, user, ug)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		return sellerOf(t, tr, "steam").Listings[0]
	}
	if l := set(int64p(1738)); l.OnTarget {
		t.Errorf("a cent under the price: %+v is on target", l)
	}
	if l := set(int64p(1739)); !l.OnTarget || l.MaxPriceCurrency != "EUR" || l.MaxPriceIgnored {
		t.Errorf("at the price: %+v, want on target, in EUR", l)
	}
	if l := set(nil); l.OnTarget || l.MaxPrice != nil {
		t.Errorf("cleared: %+v, want no maximum", l)
	}

	if err := f.SetMaxPrice(ctx, user, steam.ID, int64p(-1)); !errors.Is(err, ErrInvalid) {
		t.Errorf("negative: err = %v, want ErrInvalid", err)
	}
	// Without a price there is no currency for the maximum.
	if err := f.SetMaxPrice(ctx, user, gog.ID, int64p(1000)); !errors.Is(err, ErrInvalid) {
		t.Errorf("no currency: err = %v, want ErrInvalid", err)
	}
	if err := f.SetMaxPrice(ctx, seedUser(t), steam.ID, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user: err = %v, want ErrNotFound", err)
	}
}

// TestAddListings_IDInAnotherForm: the Seller answers with its own form of an
// ID ("10" for "app/10"), so the one asked for is unknown.
func TestAddListings_IDInAnotherForm(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := tracked(t, f, user, 1, "Hades II")
	f.steam.alias = map[string]string{"app/10": "10"}
	f.steam.put(priced("10", "Hades II", 1, 2))
	tr, err := f.AddListings(ctx, user, ug, "steam", []string{"app/10"})
	if err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	if l := sellerOf(t, tr, "steam").Listings; len(l) != 0 {
		t.Errorf("listings = %+v, want none", l)
	}
}

// TestAdding_WhileTheRegionChanges: a price of the old region is not kept,
// and the first one of the new region is not notified.
func TestAdding_WhileTheRegionChanges(t *testing.T) {
	for name, add := range map[string]func(f *fixture, user, ug string) error{
		"track": func(f *fixture, user, ug string) error {
			f.igdb.ids[sourceSteam] = []string{"1"}
			_, err := f.Track(ctx, user, ug)
			return err
		},
		"add": func(f *fixture, user, ug string) error {
			if _, err := f.Track(ctx, user, ug); err != nil {
				return err
			}
			_, err := f.AddListings(ctx, user, ug, "steam", []string{"1"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			ug := seedWish(t, user, 1, "Hades II")
			f.steam.put(priced("1", "Hades II", 40, 100))
			f.steam.during = func() {
				setRegion(t, user, "dk")
				if err := ForgetPrices(ctx, testDB, user); err != nil {
					t.Errorf("ForgetPrices: %v", err)
				}
			}
			if name == "add" {
				during := f.steam.during
				f.steam.during = nil
				if _, err := f.Track(ctx, user, ug); err != nil {
					t.Fatalf("Track: %v", err)
				}
				// The search kept a price; only an old one asks again.
				f.later(2 * quoteTTL)
				f.steam.during = during
			}
			if err := add(f, user, ug); err != nil {
				t.Fatalf("add: %v", err)
			}
			if l := f.listing(t, user, ug); l.Price != nil || l.CheckedAt != nil || l.Title != "Hades II" {
				t.Errorf("listing = %+v, want it without the old region's price", l)
			}
			if got := f.check(t, user, false); len(got) != 0 {
				t.Errorf("notices = %+v, want none", got)
			}
		})
	}
}
