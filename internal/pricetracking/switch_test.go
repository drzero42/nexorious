package pricetracking

import (
	"slices"
	"testing"
)

// TestSetEnabled: off, nobody has anything to check, and what was tracked is
// there again when it is switched back on.
func TestSetEnabled(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	f.igdb.ids[sourceSteam] = []string{"1"}
	f.steam.put(priced("1", "Hades II", 1739, 2899))
	ug := tracked(t, f, user, 1, "Hades II")

	for i, want := range []bool{true, false, true} {
		if i > 0 { // the first is a server where nobody touched the switch
			if err := SetEnabled(ctx, testDB, want); err != nil {
				t.Fatalf("SetEnabled(%v): %v", want, err)
			}
		}
		if got, err := Enabled(ctx, testDB); err != nil || got != want {
			t.Fatalf("Enabled = %v, %v, want %v", got, err, want)
		}
		schedules, err := Schedules(ctx, testDB)
		if err != nil {
			t.Fatalf("Schedules: %v", err)
		}
		sellers, err := SellersToCheck(ctx, testDB, user)
		if err != nil {
			t.Fatalf("SellersToCheck: %v", err)
		}
		if (len(schedules) == 1) != want || slices.Contains(sellers, "steam") != want {
			t.Errorf("enabled %v: schedules %v and sellers %v", want, schedules, sellers)
		}
	}
	tr, err := f.Get(ctx, user, ug)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if n := len(sellerOf(t, tr, "steam").Listings); n != 1 {
		t.Errorf("%d listings after switching off and on, want 1", n)
	}
}
