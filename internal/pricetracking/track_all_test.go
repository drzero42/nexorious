package pricetracking

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

func (f *fixture) started(t *testing.T, user string, userGameIDs ...string) []Notice {
	t.Helper()
	var out []Notice
	if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		out, err = TakeStarted(ctx, tx, user, userGameIDs)
		return err
	}); err != nil {
		t.Fatalf("TakeStarted: %v", err)
	}
	return out
}

func TestUntracked(t *testing.T) {
	f := setup(t)
	user, other := seedUser(t), seedUser(t)
	tracked(t, f, user, 1, "Hades")
	want := []Untracked{{seedWish(t, user, 2, "Braid"), "Braid"}, {seedWish(t, user, 3, "Celeste"), "Celeste"}}
	seedWish(t, other, 4, "Tunic")
	execT(t, `UPDATE user_games SET is_wishlisted = false WHERE id = ?`, seedWish(t, user, 5, "Owned"))

	check := func(what string, want []Untracked) {
		t.Helper()
		got, err := UntrackedGames(ctx, testDB, user)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: untracked = %v, %v; want %v", what, got, err, want)
		}
		if any, err := HasUntracked(ctx, testDB, user); err != nil || any != (len(want) > 0) {
			t.Errorf("%s: has untracked = %v, %v", what, any, err)
		}
	}
	check("switched on", want)
	if err := SetEnabled(ctx, testDB, false); err != nil {
		t.Fatal(err)
	}
	check("switched off", nil)
}

// TestTrackUnattended_WaitsForTheRateLimit: what a user on screen gives up on
// is waited for, and a Seller that is down is still one that didn't answer.
func TestTrackUnattended_WaitsForTheRateLimit(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.patience = 10 * time.Millisecond
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades", 100, 100))
	f.steam.wait = 100 * time.Millisecond
	f.gog.down = true

	onScreen := tracked(t, f, user, 1, "Hades")
	tr, err := f.Get(ctx, user, onScreen)
	if err != nil || sellerOf(t, tr, "steam").Outcome != OutcomeUnanswered {
		t.Fatalf("on screen = %+v, %v; want Steam unanswered", tr, err)
	}

	ug := seedWish(t, user, 2, "Hades Too")
	if err := f.TrackUnattended(ctx, user, ug); err != nil {
		t.Fatalf("TrackUnattended: %v", err)
	}
	if tr, err = f.Get(ctx, user, ug); err != nil {
		t.Fatal(err)
	}
	if s := sellerOf(t, tr, "steam"); s.Outcome != OutcomeFound || len(s.Listings) != 1 {
		t.Errorf("steam = %+v, want its product listed", s)
	}
	if s := sellerOf(t, tr, "gog"); s.Outcome != OutcomeUnanswered {
		t.Errorf("gog = %+v, want unanswered", s)
	}
}

// TestTrackUnattended_Notices: a game already on target when it is tracked so is
// told of once, by TakeStarted alone, unless the user has seen it since or it is
// no longer so.
func TestTrackUnattended_Notices(t *testing.T) {
	cases := []struct {
		name string
		then func(t *testing.T, f *fixture, user, ug string)
		want int
	}{
		{name: "at once", want: 1},
		{name: "a check finds the same price", want: 1, then: func(t *testing.T, f *fixture, user, _ string) {
			if got := f.check(t, user, false); len(got) != 0 {
				t.Errorf("the check told of %+v", got)
			}
		}},
		{name: "a check tells of a lower price", want: 0, then: func(t *testing.T, f *fixture, user, _ string) {
			f.steam.put(priced("1", "Hades", 20, 100))
			if got := f.check(t, user, false); len(got) != 1 {
				t.Errorf("the check told of %+v, want the lower price", got)
			}
		}},
		{name: "the user checks", want: 0, then: func(t *testing.T, f *fixture, user, _ string) { f.check(t, user, true) }},
		{name: "the sale ends", want: 0, then: func(t *testing.T, f *fixture, user, _ string) {
			f.steam.put(priced("1", "Hades", 100, 100))
			f.check(t, user, false)
		}},
		{name: "tracking stops", want: 0, then: func(t *testing.T, f *fixture, user, ug string) {
			if err := f.Stop(ctx, user, ug); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			f.igdb.ids[sourceSteam] = []string{"1"}
			f.steam.put(priced("1", "Hades", 40, 100))
			byHand := tracked(t, f, user, 1, "Hades")
			if err := f.TrackUnattended(ctx, user, byHand); err != nil {
				t.Fatalf("a game already tracked: %v", err)
			}
			if got := f.started(t, user, byHand); len(got) != 0 {
				t.Errorf("a game already tracked is told of: %+v", got)
			}
			if err := f.Stop(ctx, user, byHand); err != nil {
				t.Fatal(err)
			}

			ug := seedWish(t, user, 2, "Hades Too")
			if err := f.TrackUnattended(ctx, user, ug); err != nil {
				t.Fatalf("TrackUnattended: %v", err)
			}
			if tc.then != nil {
				tc.then(t, f, user, ug)
			}
			if got := f.started(t, user, byHand); len(got) != 0 {
				t.Errorf("another game's notices = %+v, want none", got)
			}
			got := f.started(t, user, ug)
			if len(got) != tc.want || (tc.want == 1 && (got[0].Kind != NoticeOnTarget || got[0].UserGameID != ug || got[0].Listing.Discount != 60)) {
				t.Errorf("notices = %+v, want %d on target", got, tc.want)
			}
			if got := f.started(t, user, ug); len(got) != 0 {
				t.Errorf("told of twice: %+v", got)
			}
			if tc.want == 1 {
				if got := f.check(t, user, false); len(got) != 0 {
					t.Errorf("a later check told of %+v again", got)
				}
			}
		})
	}
}

func TestTrackUnattended_NotOnTheWishlist(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	ug := seedWish(t, user, 1, "Hades")
	execT(t, `UPDATE user_games SET is_wishlisted = false WHERE id = ?`, ug)
	if err := f.TrackUnattended(ctx, user, ug); !errors.Is(err, ErrNotWishlisted) {
		t.Errorf("err = %v, want ErrNotWishlisted", err)
	}
}

// TestTrackUnattended_NewDealRegion: the wait for the rate limit can be long, so
// the deal region can change in it. The prices are then those of the new one.
func TestTrackUnattended_NewDealRegion(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	setRegion(t, user, "us")
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades", 100, 100))
	f.steam.regional = map[string][]seller.Product{"dk": {priced("1", "Hades", 40, 100)}}
	f.steam.during = func() { setRegion(t, user, "dk") }
	ug := seedWish(t, user, 1, "Hades")
	if err := f.TrackUnattended(ctx, user, ug); err != nil {
		t.Fatalf("TrackUnattended: %v", err)
	}
	if got := f.started(t, user, ug); len(got) != 1 || got[0].Listing.Discount != 60 {
		t.Errorf("notices = %+v, want the new region's price", got)
	}
}
