package pricetracking

import (
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

const (
	igdbDLC       = 1
	igdbExpansion = 2
)

// dlc is p as a product its Seller says is DLC.
func dlc(p seller.Product) seller.Product {
	p.DLC = true
	return p
}

// seedDLC is seedWish for a game IGDB types as gameType.
func seedDLC(t *testing.T, user string, gameID int32, title string, gameType int) string {
	t.Helper()
	ug := seedWish(t, user, gameID, title)
	execT(t, `UPDATE games SET igdb_game_type = ? WHERE id = ?`, gameType, gameID)
	return ug
}

// The products of Elden Ring a Seller finds for the game and for its DLC.
var (
	ring     = on(priced("game", "ELDEN RING", 30, 60), switch2)
	erdtree  = on(dlc(priced("dlc", "ELDEN RING Shadow of the Erdtree", 20, 40)), switch2)
	cosmetic = on(dlc(priced("pack", "ELDEN RING Tarnished Pack", 5, 5)), switch2)
	artbook  = on(dlc(priced("art", "ELDEN RING Shadow of the Erdtree Artbook", 5, 5)), switch2)
	set      = on(priced("set", "ELDEN RING Shadow of the Erdtree Edition", 40, 80), switch2)
)

const erdtreeTitle = "Elden Ring: Shadow of the Erdtree"

// TestTrack_DLC: which product is followed without asking, where that goes by
// the title.
func TestTrack_DLC(t *testing.T) {
	for _, tc := range []struct {
		name     string
		title    string
		gameType int
		shelf    []seller.Product
		outcome  Outcome
		listed   []string
	}{
		{"a game beside its DLC", "Elden Ring", 0, []seller.Product{ring, erdtree, cosmetic}, OutcomeFound, []string{"game"}},
		{"a game beside a set", "Elden Ring", 0, []seller.Product{ring, erdtree, set}, OutcomeFound, nil},
		{"a game only its DLC is sold of", "Elden Ring", 0, []seller.Product{erdtree}, OutcomeNotFound, nil},
		{"a game titled as the DLC", erdtreeTitle, 0, []seller.Product{erdtree}, OutcomeNotFound, nil},
		{"a DLC beside its game", erdtreeTitle, igdbDLC, []seller.Product{ring, erdtree, cosmetic}, OutcomeFound, []string{"dlc"}},
		{"a DLC beside a set and its artbook", erdtreeTitle, igdbExpansion, []seller.Product{ring, erdtree, set, artbook}, OutcomeFound, []string{"dlc"}},
		{"a DLC sold twice", erdtreeTitle, igdbDLC, []seller.Product{erdtree, on(dlc(priced("dlc2", "ELDEN RING Shadow of the Erdtree", 20, 40)), switch2)}, OutcomeFound, nil},
		{"a DLC sold only in a set", erdtreeTitle, igdbDLC, []seller.Product{ring, set}, OutcomeFound, nil},
		{"a DLC sold as a product that isn't one", erdtreeTitle, igdbDLC, []seller.Product{on(priced("x", erdtreeTitle, 1, 2), switch2)}, OutcomeFound, nil},
		{"a DLC not sold", erdtreeTitle, igdbDLC, []seller.Product{ring, cosmetic, artbook}, OutcomeNotFound, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupEShop(t)
			user := seedUser(t)
			f.gog.shelf = tc.shelf
			f.wantDefault(t, user, switch2)
			ug := seedDLC(t, user, 1, tc.title, tc.gameType)
			found, err := f.FindStorefronts(ctx, user, ug)
			if err != nil {
				t.Fatalf("FindStorefronts: %v", err)
			}
			if len(found) != 1 || found[0].Outcome != tc.outcome {
				t.Errorf("FindStorefronts = %+v, want %s", found, tc.outcome)
			}
			if _, err := f.Track(ctx, user, ug); err != nil {
				t.Fatalf("Track: %v", err)
			}
			f.checkAt(t, "tracked", user, ug, "gog", tc.outcome, tc.listed...)
		})
	}
}

// TestTrack_DLCNamedByIGDB: the rule holds for the products IGDB names too, and
// where it could name some but doesn't.
func TestTrack_DLCNamedByIGDB(t *testing.T) {
	pc := func(p seller.Product) seller.Product { return on(p, pcs...) }
	for _, tc := range []struct {
		name     string
		title    string
		gameType int
		named    []string
		listed   []string
	}{
		{"a DLC product for a game", "Elden Ring", 0, []string{"dlc"}, nil},
		{"a game and its DLC", "Elden Ring", 0, []string{"game", "dlc"}, []string{"game"}},
		{"a DLC", erdtreeTitle, igdbDLC, []string{"dlc"}, []string{"dlc"}},
		{"a DLC and a set", erdtreeTitle, igdbDLC, []string{"dlc", "set"}, []string{"dlc"}},
		{"only a set", erdtreeTitle, igdbDLC, []string{"set"}, nil},
		{"the game for its DLC", erdtreeTitle, igdbDLC, []string{"game"}, nil},
		{"none for a DLC", erdtreeTitle, igdbDLC, nil, []string{"dlc"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			user := seedUser(t)
			f.steam.shelf = []seller.Product{pc(ring), pc(erdtree), pc(set), pc(cosmetic)}
			f.igdb.ids[sourceSteam] = tc.named
			ug := seedDLC(t, user, 1, tc.title, tc.gameType)
			if _, err := f.Track(ctx, user, ug); err != nil {
				t.Fatalf("Track: %v", err)
			}
			f.checkAt(t, "tracked", user, ug, "steam", OutcomeFound, tc.listed...)
		})
	}
}

// TestChoices_DLC: a game is never offered DLC. A DLC is offered the one with
// its title and sets that start with it, or with what the user searched for.
func TestChoices_DLC(t *testing.T) {
	f := setupEShop(t)
	user := seedUser(t)
	f.gog.shelf = []seller.Product{ring, erdtree, cosmetic, artbook, set}
	f.wantDefault(t, user, switch2)
	game := tracked(t, f, user, 1, "Elden Ring")
	expansion := seedDLC(t, user, 2, erdtreeTitle, igdbExpansion)
	if _, err := f.Track(ctx, user, expansion); err != nil {
		t.Fatalf("Track: %v", err)
	}
	for _, tc := range []struct {
		name, ug, query string
		want            []string
	}{
		{"the game", game, "", []string{"game", "set"}},
		{"the game, searched as its DLC", game, erdtreeTitle, []string{"set", "game"}},
		{"the DLC", expansion, "", []string{"dlc", "set"}},
		{"the DLC, searched by another title", expansion, "Elden Ring Tarnished Pack", []string{"pack"}},
		{"the DLC, searched as its game", expansion, "Elden Ring", []string{"game", "set"}},
	} {
		got, err := f.Choices(ctx, user, tc.ug, "gog", tc.query)
		if err != nil {
			t.Fatalf("%s: Choices: %v", tc.name, err)
		}
		if !slices.Equal(choiceIDs(got), tc.want) {
			t.Errorf("%s: choices = %v, want %v", tc.name, choiceIDs(got), tc.want)
		}
	}
}

// TestAddListings_DLC: a game can't be given a DLC product, whether its Seller
// was just asked or its price is reused. A DLC can be given what the user found
// with other words.
func TestAddListings_DLC(t *testing.T) {
	f := setupEShop(t)
	user := seedUser(t)
	f.gog.shelf = []seller.Product{ring, erdtree, cosmetic}
	f.wantDefault(t, user, switch2)
	game := tracked(t, f, user, 1, "Elden Ring")
	expansion := seedDLC(t, user, 2, erdtreeTitle, igdbDLC)
	if _, err := f.Track(ctx, user, expansion); err != nil {
		t.Fatalf("Track: %v", err)
	}
	for range 2 {
		if _, err := f.AddListings(ctx, user, game, "gog", []string{"dlc", "pack"}); err != nil {
			t.Fatalf("AddListings: %v", err)
		}
		f.checkAt(t, "DLC added to the game", user, game, "gog", OutcomeFound, "game")
		f.later(2 * quoteTTL)
	}
	if _, err := f.AddListings(ctx, user, expansion, "gog", []string{"pack"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	f.checkAt(t, "another DLC product added", user, expansion, "gog", OutcomeFound, "dlc", "pack")
}

// TestListedDLC_Stays: a game followed on a DLC product before that was ruled
// out keeps it, and it is still checked.
func TestListedDLC_Stays(t *testing.T) {
	f := setupEShop(t)
	user := seedUser(t)
	was := erdtree
	was.DLC = false
	f.gog.put(was)
	f.wantDefault(t, user, switch2)
	ug := tracked(t, f, user, 1, "Elden Ring")
	if _, err := f.AddListings(ctx, user, ug, "gog", []string{"dlc"}); err != nil {
		t.Fatalf("AddListings: %v", err)
	}
	f.gog.put(on(dlc(product("dlc", erdtree.Title, enum.ListingPriced, 10, 40)), switch2))
	f.later(2 * quoteTTL)
	if err := f.Check(ctx, user, "gog", false); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if s, _ := f.at(t, user, ug, "gog"); len(s.Listings) != 1 || s.Listings[0].Price == nil || s.Listings[0].Price.Current != 10 {
		t.Errorf("after a check: %+v, want the new price", s.Listings)
	}
	f.want(t, user, ug, "pc-windows", switch1, switch2)
	f.checkAt(t, "a Platform added", user, ug, "gog", OutcomeFound, "dlc")
}

// TestDLC_TitledWithLanguages: some stores put a product's languages in its
// title. The user chooses those, as they do for a game.
func TestDLC_TitledWithLanguages(t *testing.T) {
	for _, languages := range []string{
		" (English/Chinese/Korean/Japanese Ver.)", " (Simplified Chinese, English, Korean, Thai, Traditional Chinese)",
		" (중국어(간체자), 한국어, 태국어, 중국어(번체자))", " (한국어판)",
	} {
		f := setupEShop(t)
		user := seedUser(t)
		f.gog.shelf = []seller.Product{on(dlc(priced("dlc", "ELDEN RING Shadow of the Erdtree"+languages, 20, 40)), switch2), cosmetic, artbook}
		f.wantDefault(t, user, switch2)
		ug := seedDLC(t, user, 1, erdtreeTitle, igdbDLC)
		if _, err := f.Track(ctx, user, ug); err != nil {
			t.Fatalf("Track: %v", err)
		}
		f.checkAt(t, "tracked", user, ug, "gog", OutcomeFound)
		got, err := f.Choices(ctx, user, ug, "gog", "")
		if err != nil {
			t.Fatalf("Choices: %v", err)
		}
		if want := []string{"dlc"}; !slices.Equal(choiceIDs(got), want) {
			t.Errorf("choices with%s = %v, want %v", languages, choiceIDs(got), want)
		}
	}
}

// TestExtras: IGDB can name a game's demo or soundtrack among its products.
func TestExtras(t *testing.T) {
	f := setup(t)
	user := seedUser(t)
	demo := priced("demo", "Hades II Demo", 1, 2)
	demo.Extra = true
	f.steam.shelf = []seller.Product{demo, priced("game", "Hades II", 10, 20)}
	f.igdb.ids[sourceSteam] = []string{"demo", "game"}
	ug := tracked(t, f, user, 1, "Hades II")
	f.checkAt(t, "tracked", user, ug, "steam", OutcomeFound, "game")
	// The second time the price is reused.
	for range 2 {
		got, err := f.Choices(ctx, user, ug, "steam", "")
		if err != nil {
			t.Fatalf("Choices: %v", err)
		}
		if want := []string{"game"}; !slices.Equal(choiceIDs(got), want) {
			t.Errorf("choices = %v, want %v", choiceIDs(got), want)
		}
	}
}
