package tasks_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// The price tracking a Nexorious export carries (#2200).

// igdbNames is the products IGDB names, by game and source.
type igdbNames map[int]map[int][]string

func (n igdbNames) GameStoreIDs(_ context.Context, gameID int, _ []int) (map[int][]string, error) {
	return n[gameID], nil
}

// moveRig is a server where one user's library moves to another's. IGDB names
// Hades and Celeste on Steam, each one product, and two products of Inside.
type moveRig struct {
	t          *testing.T
	lc         *joblifecycle.Module
	prices     *pricetracking.Module
	steam      *shelfSeller
	from, to   string
	importedIn string // the last import's Job
}

const (
	hades = iota + 1
	celeste
	braid
	inside
)

func newMoveRig(t *testing.T) *moveRig {
	t.Helper()
	truncateAllTables(t)
	r := &moveRig{t: t, lc: newTestLC(t), from: uuid.NewString(), to: uuid.NewString()}
	r.steam = &shelfSeller{name: "steam", source: 1, price: map[string]int64{"Hades": 10000, "Celeste": 10000, "Inside": 10000, "Inside Deluxe": 10000}}
	names := igdbNames{hades: {1: {"Hades"}}, celeste: {1: {"Celeste"}}, inside: {1: {"Inside", "Inside Deluxe"}}}
	r.prices = pricetracking.New(testDB, names, []seller.Seller{r.steam, &shelfSeller{name: "gog", source: 5}},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	insertTestUser(t, testDB, r.from)
	insertTestUser(t, testDB, r.to)
	for id, title := range map[int32]string{hades: "Hades", celeste: "Celeste", braid: "Braid", inside: "Inside"} {
		insertGame(t, id, title)
	}
	return r
}

func (r *moveRig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

// wish puts a game on a user's Wishlist and returns its user game ID.
func (r *moveRig) wish(user string, gameID int) string {
	r.t.Helper()
	id := uuid.NewString()
	execSQL(r.t, `INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at) VALUES (?, ?, ?, true, now(), now())`, id, user, gameID)
	return id
}

// track wishes a game for a user and tracks it.
func (r *moveRig) track(user string, gameID int) string {
	r.t.Helper()
	ug := r.wish(user, gameID)
	_, err := r.prices.Track(context.Background(), user, ug)
	r.must(err)
	return ug
}

// importFile imports a file for the user the library moves to.
func (r *moveRig) importFile(file []byte) {
	r.t.Helper()
	r.importedIn = uploadNexoriousExport(r.t, r.lc, r.to, file)
	var ids []string
	r.must(importer.GameItemsOnly(testDB.NewSelect().TableExpr("job_items").Column("id").
		Where("job_id = ?", r.importedIn)).OrderExpr("created_at").Scan(context.Background(), &ids))
	for _, id := range ids {
		r.must(workImportItem(r.t, r.lc, id))
	}
	r.must(runEffects(r.t, r.lc))
}

// shown is what a game's page shows of its price tracking, but for the prices.
type shown struct {
	Platforms, Storefronts             []string
	PlatformsChosen, StorefrontsChosen bool
	Tracked                            bool
	Tracking                           pricetracking.Tracking
	// Choices are the products IGDB names on Steam.
	Choices []string
}

// shows returns what the user sees of a game, with the prices left out.
func (r *moveRig) shows(user string, gameID int) shown {
	r.t.Helper()
	ctx := context.Background()
	var ug string
	r.must(testDB.NewRaw(`SELECT id FROM user_games WHERE user_id = ? AND game_id = ?`, user, gameID).Scan(ctx, &ug))
	var s shown
	platforms, err := r.prices.WantedPlatforms(ctx, user, ug)
	r.must(err)
	s.Platforms, s.PlatformsChosen = platforms.Platforms, platforms.Chosen
	s.Storefronts, s.StorefrontsChosen, err = r.prices.WantedStorefronts(ctx, user, ug)
	r.must(err)
	s.Tracking, err = r.prices.Get(ctx, user, ug)
	if err != nil {
		return s
	}
	s.Tracked, s.Tracking.UserGameID = true, ""
	for i := range s.Tracking.Sellers {
		for j := range s.Tracking.Sellers[i].Listings {
			l := &s.Tracking.Sellers[i].Listings[j]
			l.ID, l.State, l.Price, l.Discount, l.CheckedAt, l.OnTarget = "", "", nil, 0, nil, false
		}
	}
	choices, err := r.prices.Choices(ctx, user, ug, "steam", "")
	r.must(err)
	for _, c := range choices {
		s.Choices = append(s.Choices, c.Product.ID)
	}
	return s
}

func (r *moveRig) steamListing(user string, gameID int) pricetracking.Listing {
	r.t.Helper()
	ctx := context.Background()
	var ug string
	r.must(testDB.NewRaw(`SELECT id FROM user_games WHERE user_id = ? AND game_id = ?`, user, gameID).Scan(ctx, &ug))
	tr, err := r.prices.Get(ctx, user, ug)
	r.must(err)
	if len(tr.Sellers[0].Listings) != 1 {
		r.t.Fatalf("listings on Steam = %+v, want one", tr.Sellers[0].Listings)
	}
	return tr.Sellers[0].Listings[0]
}

func TestImport_PriceTrackingRoundTrip(t *testing.T) {
	r := newMoveRig(t)
	ctx := context.Background()

	r.must(r.prices.SetWantedPlatforms(ctx, r.from, r.wish(r.from, braid), []string{"mac"}))
	own := r.track(r.from, hades)
	r.must(r.prices.SetWantedPlatforms(ctx, r.from, own, []string{"mac", "pc-windows"}))
	r.must(r.prices.SetMinDiscount(ctx, r.from, own, 40))
	maxPrice := int64(5000)
	r.must(r.prices.SetMaxPrice(ctx, r.from, r.steamListing(r.from, hades).ID, &maxPrice))
	r.track(r.from, celeste) // on the defaults
	r.track(r.from, inside)  // to choose a product of

	r.must(r.prices.SaveDefaults(ctx, r.to, pricetracking.Defaults{
		Storefronts: []string{"gog"}, Platforms: []string{"mac"}, MinDiscount: 90, Frequency: enum.SyncManual,
	}))
	r.importFile(exportLibrary(t, r.lc, r.from))

	for game, title := range map[int]string{hades: "Hades", celeste: "Celeste", braid: "Braid", inside: "Inside"} {
		want, got := r.shows(r.from, game), r.shows(r.to, game)
		if game == braid { // follows the new user's default Storefronts
			want.Storefronts = []string{"gog"}
		}
		if want.Tracked != (game != braid) || (game == inside) != (len(want.Choices) == 2) {
			t.Fatalf("%s before the move: %+v", title, want)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s after the move:\n got %+v\nwant %+v", title, got, want)
		}
	}
	if got := r.steamListing(r.to, hades); got.MaxPrice == nil || *got.MaxPrice != 5000 || got.MaxPriceCurrency != "EUR" {
		t.Errorf("maximum price = %v %s, want 50.00 EUR", got.MaxPrice, got.MaxPriceCurrency)
	}
	if got := r.steamListing(r.to, hades); got.CheckedAt != nil || got.State != "" {
		t.Errorf("restored listing has state %q checked at %v, want neither", got.State, got.CheckedAt)
	}
}

// checks returns the user's Price check Jobs.
func (r *moveRig) checks(user string) []models.Job {
	r.t.Helper()
	var jobs []models.Job
	r.must(testDB.NewSelect().Model(&jobs).Where("job_type = ? AND user_id = ?", models.JobTypePriceCheck, user).Scan(context.Background()))
	return jobs
}

func TestImport_ChecksRestoredPrices(t *testing.T) {
	r := newMoveRig(t)
	ctx := context.Background()
	r.track(r.from, hades)
	r.must(r.prices.SaveDefaults(ctx, r.to, pricetracking.Defaults{MinDiscount: 25, Frequency: enum.SyncManual}))
	// The user follows Celeste already, at full price.
	r.track(r.to, celeste)
	file := exportLibrary(t, r.lc, r.from)

	// Both on sale by now, and nobody else's lookup to reuse.
	r.steam.price["Hades"], r.steam.price["Celeste"] = 2500, 2500
	execSQL(t, `DELETE FROM price_quotes`)
	r.importFile(file)

	jobs := r.checks(r.to)
	if len(jobs) != 1 || jobs[0].Source != models.JobSourceSystem {
		t.Fatalf("price checks after the import = %+v, want one with source system", jobs)
	}
	check := &priceCheckRig{t: t, lc: r.lc, user: r.to, worker: &tasks.PriceCheckItemWorker{DB: testDB, LC: r.lc, Prices: r.prices}}
	before := check.events()
	check.work(jobs[0].ID)
	if got := r.steamListing(r.to, hades); !got.OnTarget {
		t.Errorf("restored listing after the check = %+v, want on target", got)
	}
	sent := check.events()[len(before):]
	wantSent(t, "the check", sent, notify.TypeWishlistTargetMet)
	if games := gamesIn(t, sent[0]); !slices.Equal(games, []string{"Celeste"}) {
		t.Errorf("told of %v, want only Celeste, which was not restored", games)
	}
}

func TestImport_NoPriceCheck(t *testing.T) {
	t.Run("nothing restored", func(t *testing.T) {
		r := newMoveRig(t)
		r.track(r.from, hades)
		r.track(r.to, hades)
		r.importFile(exportLibrary(t, r.lc, r.from))
		if jobs := r.checks(r.to); len(jobs) != 0 {
			t.Errorf("price checks = %+v, want none", jobs)
		}
	})
	t.Run("switched off", func(t *testing.T) {
		r := newMoveRig(t)
		r.track(r.from, hades)
		file := exportLibrary(t, r.lc, r.from)
		r.must(pricetracking.SetEnabled(context.Background(), testDB, false))
		t.Cleanup(func() { r.must(pricetracking.SetEnabled(context.Background(), testDB, true)) })
		r.importFile(file)
		if jobs := r.checks(r.to); len(jobs) != 0 {
			t.Errorf("price checks = %+v, want none", jobs)
		}
		r.steamListing(r.to, hades) // restored all the same
	})
}

func TestImport_PriceTrackingLeavesWhatIsThere(t *testing.T) {
	r := newMoveRig(t)
	ctx := context.Background()
	for _, game := range []int{hades, celeste, braid} {
		r.must(r.prices.SetMinDiscount(ctx, r.from, r.track(r.from, game), 80))
	}
	own := r.track(r.to, hades)
	r.must(r.prices.SetMinDiscount(ctx, r.to, own, 30))
	r.must(r.prices.SetWantedPlatforms(ctx, r.to, r.wish(r.to, celeste), []string{"mac"}))
	r.must(r.prices.SetWantedStorefronts(ctx, r.to, r.wish(r.to, braid), []string{"gog"}))
	games := []int{hades, celeste, braid}
	var before []shown
	for _, game := range games {
		before = append(before, r.shows(r.to, game))
	}

	r.importFile(exportLibrary(t, r.lc, r.from))

	for i, game := range games {
		if got := r.shows(r.to, game); !reflect.DeepEqual(got, before[i]) {
			t.Errorf("game %d after the import:\n got %+v\nwant %+v", game, got, before[i])
		}
	}
}

func TestImport_NoPriceTrackingInTheLibrary(t *testing.T) {
	const tracked = `"price_tracking":{"wanted_platforms":["mac"],"target":{"min_discount":50,"platforms":["mac"],"storefronts":["steam"],
		"listings":[{"seller":"steam","product_id":"1","title":"G","url":"https://s.example/1","platforms":["mac"]}]}}`
	r := newMoveRig(t)
	// In the library here, and with a Copy in the file.
	execSQL(t, `INSERT INTO user_games (id, user_id, game_id, created_at, updated_at) VALUES (?, ?, ?, now(), now())`, uuid.NewString(), r.to, hades)
	r.importFile([]byte(exportFile(`{"igdb_id":1,"title":"Hades","is_wishlisted":true,` + tracked + `},
		{"igdb_id":2,"title":"Celeste","is_wishlisted":true,"platforms":[{"platform":"pc-windows"}],` + tracked + `}`)))
	var kept int
	r.must(testDB.NewRaw(`SELECT (SELECT count(*) FROM price_targets) + (SELECT count(*) FROM price_wanted_platforms)`).Scan(context.Background(), &kept))
	if kept != 0 || countUserGames(t, r.to) != 2 {
		t.Errorf("%d rows of price tracking for %d games, want none for 2", kept, countUserGames(t, r.to))
	}
}

func TestImport_PriceTrackingRules(t *testing.T) {
	const listing = `{"seller":"steam","product_id":"1","title":"Hades","url":"https://s.example/1","platforms":["pc-windows"]}`
	target := func(rest string) string {
		return `{"target":{"min_discount":50,"platforms":["pc-windows"],"storefronts":["steam"],` + rest + `}}`
	}
	for _, tc := range []struct {
		name, tracking string
		check          func(t *testing.T, s shown)
	}{
		{"none, as in an older file", `null`, func(t *testing.T, s shown) {
			if s.Tracked || s.PlatformsChosen {
				t.Errorf("got %+v", s)
			}
		}},
		{"not an object", `"yes"`, func(t *testing.T, s shown) {
			if s.Tracked || s.PlatformsChosen {
				t.Errorf("got %+v", s)
			}
		}},
		{"unknown Platforms and Storefronts", `{"wanted_platforms":["nope","mac","mac"],"wanted_storefronts":["nope","gog","humble-bundle"]}`, func(t *testing.T, s shown) {
			if !slices.Equal(s.Platforms, []string{"mac"}) || !slices.Equal(s.Storefronts, []string{"gog"}) || !s.PlatformsChosen || !s.StorefrontsChosen {
				t.Errorf("got %+v", s)
			}
		}},
		{"none of them known", `{"wanted_platforms":["nope"],"target":{"min_discount":50,"platforms":["nope"],"storefronts":[]}}`, func(t *testing.T, s shown) {
			if !s.Tracked || s.PlatformsChosen || !slices.Equal(s.Platforms, []string{"mac"}) || !slices.Equal(s.Storefronts, []string{"gog"}) {
				t.Errorf("got %+v, want tracked on the defaults", s)
			}
		}},
		{"minimum discount out of range", `{"target":{"min_discount":101,"platforms":["pc-windows"],"storefronts":["steam"]}}`, wantDiscount(70)},
		{"minimum discount of another type", `{"target":{"min_discount":"half","platforms":["pc-windows"],"storefronts":["steam"]}}`, wantDiscount(70)},
		{"valid minimum discount", target(`"listings":[]`), wantDiscount(50)},
		{"unknown Seller", target(`"sellers":[{"seller":"nope","outcome":"found"},{"seller":"gog","outcome":"not_found"},{"seller":"steam","outcome":"huh"}],
			"listings":[{"seller":"nope","product_id":"1","title":"Hades","url":"https://s.example/1","platforms":["pc-windows"]},` + listing + `]`), func(t *testing.T, s shown) {
			steam, gog := s.Tracking.Sellers[0], s.Tracking.Sellers[1]
			if len(steam.Listings) != 1 || steam.Outcome != "" || len(gog.Listings) != 0 || gog.Outcome != pricetracking.OutcomeNotFound {
				t.Errorf("got %+v", s.Tracking)
			}
		}},
		{"Listings left out", target(`"listings":[
			{"seller":"steam","product_id":"2","title":"Hades","url":"http://s.example/2","platforms":["pc-windows"]},
			{"seller":"steam","product_id":"3","title":"Hades","url":"javascript:alert(1)","platforms":["pc-windows"]},
			{"seller":"steam","product_id":"4","title":"Hades","url":"https://s.example/4","platforms":["nope"]},
			{"seller":"steam","title":"Hades","url":"https://s.example/5","platforms":["pc-windows"]},` + listing + `]`), wantMaxPrice(nil)},
		{"valid maximum price", target(`"listings":[` + withMaxPrice(listing, `{"amount":1999,"currency":"EUR"}`) + `]`), wantMaxPrice(new(int64(1999)))},
		{"negative maximum price", target(`"listings":[` + withMaxPrice(listing, `{"amount":-5,"currency":"EUR"}`) + `]`), wantMaxPrice(nil)},
		{"maximum price without a currency", target(`"listings":[` + withMaxPrice(listing, `{"amount":1999}`) + `]`), wantMaxPrice(nil)},
		{"maximum price without an amount", target(`"listings":[` + withMaxPrice(listing, `{"currency":"EUR"}`) + `]`), wantMaxPrice(nil)},
		{"maximum price of another type", target(`"listings":[` + withMaxPrice(listing, `{"amount":"19.99","currency":"EUR"}`) + `]`), wantMaxPrice(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newMoveRig(t)
			r.must(r.prices.SaveDefaults(context.Background(), r.to, pricetracking.Defaults{
				Storefronts: []string{"gog"}, Platforms: []string{"mac"}, MinDiscount: 70, Frequency: enum.SyncDaily,
			}))
			r.importFile([]byte(exportFile(`{"igdb_id":1,"title":"Hades","is_wishlisted":true,"price_tracking":` + tc.tracking + `}`)))
			tc.check(t, r.shows(r.to, hades))
		})
	}
}

func withMaxPrice(listing, price string) string {
	return strings.TrimSuffix(listing, "}") + `,"max_price":` + price + `}`
}

func wantDiscount(percent int) func(*testing.T, shown) {
	return func(t *testing.T, s shown) {
		t.Helper()
		if !s.Tracked || s.Tracking.MinDiscount != percent {
			t.Errorf("tracked %v for %d%%, want %d%%", s.Tracked, s.Tracking.MinDiscount, percent)
		}
	}
}

// wantMaxPrice wants the one valid Listing, with maximum price want.
func wantMaxPrice(want *int64) func(*testing.T, shown) {
	return func(t *testing.T, s shown) {
		t.Helper()
		if !s.Tracked || len(s.Tracking.Sellers[0].Listings) != 1 {
			t.Fatalf("got %+v, want one listing on Steam", s.Tracking)
		}
		l := s.Tracking.Sellers[0].Listings[0]
		if l.ProductID != "1" || !reflect.DeepEqual(l.MaxPrice, want) {
			t.Errorf("listing = %+v, want product 1 with maximum price %v", l, want)
		}
	}
}

func TestImport_RepeatedGameKeepsTheFirstPriceTracking(t *testing.T) {
	r := newMoveRig(t)
	entry := func(discount string) string {
		return `{"igdb_id":1,"title":"Hades","is_wishlisted":true,"price_tracking":{"target":{"min_discount":` + discount + `,"platforms":["pc-windows"],"storefronts":["steam"]}}}`
	}
	r.importFile([]byte(exportFile(entry("40") + "," + entry("60"))))
	wantDiscount(40)(t, r.shows(r.to, hades))
}
