package pricetracking

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	})
}

func execT(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	execT(t, `INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		VALUES (?, ?, 'x', false, now(), now())`, id, "u_"+id[:8])
	return id
}

func setRegion(t *testing.T, userID, region string) {
	t.Helper()
	execT(t, `INSERT INTO user_settings (user_id, deal_region) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET deal_region = EXCLUDED.deal_region`, userID, region)
}

// seedWish puts the IGDB game gameID, titled title, on the user's wishlist.
func seedWish(t *testing.T, userID string, gameID int32, title string) string {
	t.Helper()
	execT(t, `INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())
		ON CONFLICT (id) DO NOTHING`, gameID, title)
	id := uuid.NewString()
	execT(t, `INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at)
		VALUES (?, ?, ?, true, now(), now())`, id, userID, gameID)
	return id
}

// fakeSeller sells what its shelf holds, the same in every region unless
// regional says otherwise. Its search finds what contains the first word.
type fakeSeller struct {
	facts    seller.Facts
	shelf    []seller.Product
	regional map[string][]seller.Product
	// alias are product IDs the Seller answers with another one.
	alias map[string]string
	down  bool
	// hangs: the Seller's rate limit is used up, so a request waits until its
	// caller gives up.
	hangs bool
	// wait is how long the rate limit holds up each request.
	wait time.Duration
	// asked are the product IDs of each Prices call, searches the titles of
	// each Search.
	asked    [][]string
	searches []string
	// during, when set, runs once while the Seller is being asked for prices.
	during func()
}

func (f *fakeSeller) Facts() seller.Facts { return f.facts }

func (f *fakeSeller) in(region string) []seller.Product {
	if p, ok := f.regional[region]; ok {
		return p
	}
	return f.shelf
}

func (f *fakeSeller) Search(ctx context.Context, _ *seller.Client, title, region string) ([]seller.Product, error) {
	f.searches = append(f.searches, title)
	if f.hangs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(f.wait):
	}
	if f.down {
		return nil, errors.New("down")
	}
	word, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(title, ".", "")), " ")
	var out []seller.Product
	for _, p := range f.in(region) {
		if strings.Contains(strings.ToLower(p.Title), word) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeSeller) Prices(ctx context.Context, _ *seller.Client, ids []string, region string) ([]seller.Product, error) {
	f.asked = append(f.asked, ids)
	if f.hangs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(f.wait):
	}
	products, err := f.answer(ids, region)
	if during := f.during; during != nil {
		f.during = nil
		during()
	}
	return products, err
}

func (f *fakeSeller) answer(ids []string, region string) ([]seller.Product, error) {
	if f.down {
		return nil, errors.New("down")
	}
	var out []seller.Product
	for _, id := range ids {
		if own, ok := f.alias[id]; ok {
			id = own
		}
		i := slices.IndexFunc(f.in(region), func(p seller.Product) bool { return p.ID == id })
		if i < 0 {
			out = append(out, seller.Product{ID: id, State: enum.ListingGone})
			continue
		}
		out = append(out, f.in(region)[i])
	}
	return out, nil
}

// put replaces the product with p's ID, or adds p.
func (f *fakeSeller) put(p seller.Product) {
	f.shelf = append(slices.DeleteFunc(f.shelf, func(o seller.Product) bool { return o.ID == p.ID }), p)
}

// pcs are the Platforms the fake Sellers' products are for unless told
// otherwise.
var pcs = []string{"pc-windows", "mac", "pc-linux"}

// on is p, but for platforms.
func on(p seller.Product, platforms ...string) seller.Product {
	p.Platforms = platforms
	return p
}

func product(id, title string, state enum.ListingState, current, regular int64) seller.Product {
	p := seller.Product{ID: id, Title: title, URL: "https://store.example/" + id, Platforms: pcs, State: state}
	if regular > 0 {
		p.Price = &seller.Price{Current: current, Regular: regular, Currency: "EUR"}
	}
	return p
}

func priced(id, title string, current, regular int64) seller.Product {
	return product(id, title, enum.ListingPriced, current, regular)
}

// fakeIGDB names the store IDs of games by IGDB source.
type fakeIGDB struct {
	ids map[int][]string
	err error
}

func (f *fakeIGDB) GameStoreIDs(context.Context, int, []int) (map[int][]string, error) {
	return f.ids, f.err
}

const (
	sourceSteam = 1
	sourceGOG   = 5
)

type fixture struct {
	*Module
	igdb       *fakeIGDB
	steam, gog *fakeSeller
	clock      time.Time
}

// later moves the clock on.
func (f *fixture) later(d time.Duration) { f.clock = f.clock.Add(d) }

// setup empties the tables and returns a Module with two fake Sellers.
func setup(t *testing.T) *fixture {
	t.Helper()
	if err := testdb.Empty(context.Background(), testDB, "users", "games", "price_quotes", "price_tracking_switch"); err != nil {
		t.Fatalf("empty tables: %v", err)
	}
	facts := func(name string, source int) seller.Facts {
		return seller.Facts{Name: name, Storefront: name, Platforms: pcs, IGDBSource: source, BatchSize: 2, Rate: seller.Rate{PerHour: 1, Burst: 1}}
	}
	f := &fixture{
		igdb:  &fakeIGDB{ids: map[int][]string{}},
		steam: &fakeSeller{facts: facts("steam", sourceSteam)},
		gog:   &fakeSeller{facts: facts("gog", sourceGOG)},
		clock: time.Now().UTC().Truncate(time.Second),
	}
	f.Module = New(testDB, f.igdb, []seller.Seller{f.steam, f.gog},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	f.now = func() time.Time { return f.clock }
	return f
}

// wantsHalfOff makes 50% the user's minimum discount for the games they track.
func (f *fixture) wantsHalfOff(t *testing.T, user string) {
	t.Helper()
	if err := f.SaveDefaults(ctx, user, Defaults{MinDiscount: 50, Frequency: enum.SyncDaily}); err != nil {
		t.Fatalf("SaveDefaults: %v", err)
	}
}

func sellerOf(t *testing.T, tr Tracking, name string) SellerTracking {
	t.Helper()
	i := slices.IndexFunc(tr.Sellers, func(s SellerTracking) bool { return s.Seller == name })
	if i < 0 {
		t.Fatalf("no seller %s in %+v", name, tr)
	}
	return tr.Sellers[i]
}

// put returns the step that stocks a Seller with products.
func put(products ...seller.Product) []func(*fakeSeller) {
	return []func(*fakeSeller){func(s *fakeSeller) {
		for _, p := range products {
			s.put(p)
		}
	}}
}
