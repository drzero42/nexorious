package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
)

// shelf is a Seller, Steam, that sells what it holds for PC.
type shelf struct {
	products []seller.Product
	down     bool
}

func (s *shelf) Facts() seller.Facts {
	return seller.Facts{Name: "steam", Storefront: "steam", Platforms: []string{"pc-windows"}, IGDBSource: 1, BatchSize: 10,
		Rate: seller.Rate{PerHour: 1, Burst: 1}}
}

func (s *shelf) Search(context.Context, *seller.Client, string, string) ([]seller.Product, error) {
	if s.down {
		return nil, errors.New("HTTP 503")
	}
	return s.products, nil
}

func (s *shelf) Prices(_ context.Context, _ *seller.Client, ids []string, _ string) ([]seller.Product, error) {
	if s.down {
		return nil, errors.New("HTTP 503")
	}
	var out []seller.Product
	for _, p := range s.products {
		if slices.Contains(ids, p.ID) {
			out = append(out, p)
		}
	}
	return out, nil
}

// namesFirst is an IGDB that names the product 1 of every game on Steam.
type namesFirst struct{}

func (namesFirst) GameStoreIDs(context.Context, int, []int) (map[int][]string, error) {
	return map[int][]string{1: {"1"}}, nil
}

type priceAPI struct {
	t     *testing.T
	e     http.Handler
	steam *shelf
	// sessions by username: owner, with the wishlisted game "ug" and the
	// library game "lib"; other; and admin.
	sessions map[string]string
}

func newPriceAPI(t *testing.T) *priceAPI {
	t.Helper()
	truncateAllTables(t)
	p := &priceAPI{t: t, sessions: map[string]string{}, steam: &shelf{}}
	for _, title := range []string{"1 Hades", "2 Hades Deluxe"} {
		id, name, _ := strings.Cut(title, " ")
		p.steam.products = append(p.steam.products, seller.Product{ID: id, Title: name, URL: "https://store.example/" + id,
			Platforms: []string{"pc-windows"}, State: enum.ListingPriced, Price: &seller.Price{Current: 1000, Regular: 2500, Currency: "EUR"}})
	}
	prices := pricetracking.New(testDB, namesFirst{}, []seller.Seller{p.steam},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	p.e = api.New(testEncrypter, testCfg(), migrate.NewMigratorForTest(migrate.AppStateReady), testDB, "", nil, nil, "dev", "unknown", nil,
		api.WithPriceTracking(prices))
	for _, name := range []string{"owner", "other", "admin"} {
		insertAuthTestUser(t, testDB, "u-"+name, name, "pass123", true, name == "admin")
		p.sessions[name] = insertAuthTestSession(t, testDB, "u-"+name)
	}
	for _, q := range []string{
		`INSERT INTO games (id, title, last_updated, created_at) VALUES (1, 'Hades', now(), now()), (2, 'Celeste', now(), now())`,
		`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at)
			VALUES ('ug', 'u-owner', 1, true, now(), now()), ('lib', 'u-owner', 2, false, now(), now())`,
	} {
		if _, err := testDB.ExecContext(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// do sends the request as user and decodes the JSON answer.
func (p *priceAPI) do(user, method, path, body string) (int, map[string]any) {
	p.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: p.sessions[user]})
	}
	rec := httptest.NewRecorder()
	p.e.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		p.t.Fatalf("%s %s: %d, not JSON: %s", method, path, rec.Code, rec.Body)
	}
	return rec.Code, out
}

// ok is do as the owner, for a request that must succeed.
func (p *priceAPI) ok(method, path, body string) map[string]any {
	p.t.Helper()
	status, out := p.do("owner", method, path, body)
	if status >= 300 {
		p.t.Fatalf("%s %s %s: %d %v", method, path, body, status, out)
	}
	return out
}

func steamListings(t *testing.T, game map[string]any) []map[string]any {
	t.Helper()
	sellers, _ := game["sellers"].([]any)
	if len(sellers) != 1 {
		t.Fatalf("sellers = %v, want one", game["sellers"])
	}
	var out []map[string]any
	for _, l := range sellers[0].(map[string]any)["listings"].([]any) {
		out = append(out, l.(map[string]any))
	}
	return out
}

const gamePath = "/api/user-games/ug/price-tracking"

// TestPriceTracking_Game takes a game through everything its owner can do.
func TestPriceTracking_Game(t *testing.T) {
	p := newPriceAPI(t)

	game := p.ok(http.MethodGet, gamePath, "")
	if game["tracked"] != false || game["platforms_chosen"] != false || len(game["platforms"].([]any)) != 1 {
		t.Fatalf("before tracking = %v, want untracked on the default platform", game)
	}
	game = p.ok(http.MethodPost, gamePath, "")
	l := steamListings(t, game)
	if game["tracked"] != true || game["min_discount"] != 25.0 || len(l) != 1 || l[0]["title"] != "Hades" ||
		l[0]["discount"] != 60.0 || l[0]["on_target"] != true || l[0]["price"].(map[string]any)["current"] != 1000.0 {
		t.Fatalf("after tracking = %v", game)
	}

	if s := game["sellers"].([]any)[0].(map[string]any); s["seller_name"] != "Steam" || s["never_asked"] != false {
		t.Errorf("seller = %v, want it named Steam and asked", s)
	}

	products := p.ok(http.MethodGet, gamePath+"/sellers/steam/products?q=hades", "")["products"].([]any)
	if len(products) != 2 || products[0].(map[string]any)["listed"] != true || products[1].(map[string]any)["listed"] != false {
		t.Fatalf("products = %v, want Hades listed and Deluxe not", products)
	}
	if l = steamListings(t, p.ok(http.MethodPost, gamePath+"/sellers/steam/listings", `{"product_ids":["2"]}`)); len(l) != 2 {
		t.Fatalf("listings after adding = %v, want 2", l)
	}
	game = p.ok(http.MethodPatch, gamePath, `{"min_discount":75}`)
	if l = steamListings(t, game); game["min_discount"] != 75.0 || l[0]["on_target"] != false {
		t.Fatalf("at 75%% = %v, want off target", game)
	}
	one := gamePath + "/listings/" + l[0]["id"].(string)
	if l = steamListings(t, p.ok(http.MethodPatch, one, `{"max_price":1100}`)); l[0]["max_price"] != 1100.0 || l[0]["on_target"] != true {
		t.Fatalf("with a maximum of 11.00 = %v, want on target", l[0])
	}
	if l = steamListings(t, p.ok(http.MethodPatch, one, `{"max_price":null}`)); l[0]["max_price"] != nil {
		t.Fatalf("maximum price removed = %v", l[0])
	}
	if l = steamListings(t, p.ok(http.MethodDelete, one, "")); len(l) != 1 || l[0]["title"] != "Hades Deluxe" {
		t.Fatalf("listings after removing = %v, want Deluxe", l)
	}

	game = p.ok(http.MethodPut, gamePath+"/platforms", `{"platforms":["nintendo-switch"]}`)
	if game["platforms_chosen"] != true || len(steamListings(t, game)) != 0 {
		t.Fatalf("wanted on Switch = %v, want no steam listing", game)
	}
	if game = p.ok(http.MethodDelete, gamePath+"/platforms", ""); game["platforms_chosen"] != false || len(steamListings(t, game)) != 1 {
		t.Fatalf("back to the default = %v, want the steam listing again", game)
	}
	found := p.ok(http.MethodGet, gamePath+"/storefronts", "")["storefronts"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["storefront"] != "steam" || found[0].(map[string]any)["outcome"] != "found" {
		t.Fatalf("storefronts with the game = %v, want steam", found)
	}
	if game = p.ok(http.MethodPut, gamePath+"/storefronts", `{"storefronts":["steam"]}`); game["storefronts_chosen"] != true ||
		game["storefronts"].([]any)[0] != "steam" {
		t.Fatalf("wanted from Steam = %v", game)
	}
	if game = p.ok(http.MethodDelete, gamePath+"/storefronts", ""); game["storefronts_chosen"] != false || len(steamListings(t, game)) != 1 {
		t.Fatalf("back to the default storefronts = %v, want the listing kept", game)
	}
	if got := p.ok(http.MethodGet, "/api/price-tracking", ""); got["tracks_any"] != true {
		t.Errorf("tracks_any = %v while tracking", got["tracks_any"])
	}
	if game = p.ok(http.MethodDelete, gamePath, ""); game["tracked"] != false {
		t.Fatalf("after stopping = %v", game)
	}
}

func TestPriceTracking_Refusals(t *testing.T) {
	p := newPriceAPI(t)
	listing := steamListings(t, p.ok(http.MethodPost, gamePath, ""))[0]["id"].(string)
	for _, tc := range []struct {
		name, user, method, path, body string
		status                         int
		code                           any // nil: none
	}{
		{"signed out", "", http.MethodGet, gamePath, "", 401, nil},
		{"another user's game", "other", http.MethodGet, gamePath, "", 404, "not_found"},
		{"another user stops it", "other", http.MethodDelete, gamePath, "", 409, "game_not_tracked"},
		{"another user's listing", "other", http.MethodDelete, gamePath + "/listings/" + listing, "", 404, "not_found"},
		{"library game", "owner", http.MethodPost, "/api/user-games/lib/price-tracking", "", 422, "not_on_wishlist"},
		{"unknown seller", "owner", http.MethodGet, gamePath + "/sellers/nope/products", "", 404, "not_found"},
		{"discount out of range", "owner", http.MethodPatch, gamePath, `{"min_discount":101}`, 422, nil},
		{"no platforms", "owner", http.MethodPut, gamePath + "/platforms", `{"platforms":[]}`, 422, nil},
		{"no storefronts", "owner", http.MethodPut, gamePath + "/storefronts", `{"storefronts":[]}`, 422, nil},
		{"storefronts for another user's game", "other", http.MethodGet, gamePath + "/storefronts", "", 404, "not_found"},
		{"unknown frequency", "owner", http.MethodPut, "/api/price-tracking/defaults",
			`{"storefronts":["steam"],"platforms":["pc-windows"],"min_discount":50,"frequency":"yearly"}`, 422, nil},
		{"not an admin", "owner", http.MethodPut, "/api/admin/price-tracking", `{"enabled":false}`, 403, "forbidden"},
		{"no value for the switch", "admin", http.MethodPut, "/api/admin/price-tracking", `{}`, 400, "invalid_body"},
	} {
		status, out := p.do(tc.user, tc.method, tc.path, tc.body)
		if status != tc.status || out["code"] != tc.code {
			t.Errorf("%s: %d %v, want %d with code %v", tc.name, status, out, tc.status, tc.code)
		}
	}
	p.steam.down = true
	if status, out := p.do("owner", http.MethodGet, gamePath+"/sellers/steam/products", ""); status != 502 || out["code"] != "seller_unavailable" {
		t.Errorf("seller down: %d %v, want 502 seller_unavailable", status, out)
	}
	if got := len(steamListings(t, p.ok(http.MethodGet, gamePath, ""))); got != 1 {
		t.Errorf("%d listings after the refusals, want 1", got)
	}
}

func TestPriceTracking_Defaults(t *testing.T) {
	p := newPriceAPI(t)
	got := p.ok(http.MethodGet, "/api/price-tracking", "")
	d := got["defaults"].(map[string]any)
	if got["enabled"] != true || got["tracks_any"] != false || d["confirmed"] != false || d["min_discount"] != 25.0 || d["frequency"] != "daily" {
		t.Fatalf("for a new user = %v", got)
	}
	d = p.ok(http.MethodPut, "/api/price-tracking/defaults", `{"min_discount":40,"frequency":"daily"}`)["defaults"].(map[string]any)
	if d["confirmed"] != true || d["min_discount"] != 40.0 || len(d["storefronts"].([]any)) == 0 || d["platforms"].([]any)[0] != "pc-windows" {
		t.Errorf("saved without storefronts and platforms = %v", d)
	}
	d = p.ok(http.MethodPut, "/api/price-tracking/defaults",
		`{"storefronts":["steam"],"platforms":["pc-linux"],"min_discount":30,"frequency":"weekly"}`)["defaults"].(map[string]any)
	if d["confirmed"] != true || d["min_discount"] != 30.0 || d["frequency"] != "weekly" || d["platforms"].([]any)[0] != "pc-linux" {
		t.Errorf("saved defaults = %v", d)
	}
	_, other := p.do("other", http.MethodGet, "/api/price-tracking", "")
	if other["defaults"].(map[string]any)["confirmed"] != false {
		t.Errorf("another user's defaults = %v, want unconfirmed", other)
	}
}

// TestPriceTracking_Switch: switched off, the feature refuses everything and
// ends the check under way; on again, the Listing is still there.
func TestPriceTracking_Switch(t *testing.T) {
	p := newPriceAPI(t)
	if got := p.ok(http.MethodPost, "/api/price-tracking/check", ""); got["job_id"] != nil {
		t.Errorf("check with nothing tracked = %v, want no job", got)
	}
	p.ok(http.MethodPost, gamePath, "")
	jobID, _ := p.ok(http.MethodPost, "/api/price-tracking/check", "")["job_id"].(string)
	jobStatus := func() (status string) {
		t.Helper()
		if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(context.Background(), &status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	if got := jobStatus(); got == "cancelled" {
		t.Fatalf("the check is %s before switching off", got)
	}

	if status, out := p.do("admin", http.MethodPut, "/api/admin/price-tracking", `{"enabled":false}`); status != 200 || out["enabled"] != false {
		t.Fatalf("switch off: %d %v", status, out)
	}
	if got := jobStatus(); got != "cancelled" {
		t.Errorf("the check under way is %s, want cancelled", got)
	}
	if got := p.ok(http.MethodGet, "/api/price-tracking", ""); got["enabled"] != false {
		t.Errorf("enabled = %v, want false", got["enabled"])
	}
	if status, out := p.do("admin", http.MethodPut, "/api/admin/price-tracking", `{"humble_bundle":true}`); status != 200 ||
		out["humble_bundle"] != true || out["enabled"] != false {
		t.Errorf("switch Humble Bundle on: %d %v, want it on and price tracking still off", status, out)
	}
	if status, _ := p.do("admin", http.MethodPut, "/api/admin/price-tracking", `{}`); status != 400 {
		t.Errorf("switch nothing: %d, want 400", status)
	}
	if status, _ := p.do("owner", http.MethodPut, "/api/admin/price-tracking", `{"humble_bundle":true}`); status != 403 {
		t.Errorf("a user switches Humble Bundle on: %d, want 403", status)
	}
	var itemID string
	if err := testDB.NewRaw(`SELECT id FROM job_items WHERE job_id = ?`, jobID).Scan(context.Background(), &itemID); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][2]string{
		{http.MethodPost, "/api/jobs/" + jobID + "/retry-failed"}, {http.MethodPost, "/api/job-items/" + itemID + "/retry"},
		{http.MethodGet, gamePath}, {http.MethodPost, gamePath}, {http.MethodPost, "/api/price-tracking/check"}, {http.MethodPut, "/api/price-tracking/defaults"},
	} {
		if status, out := p.do("owner", r[0], r[1], "{}"); status != 409 || out["code"] != "price_tracking_off" {
			t.Errorf("%s %s while off: %d %v, want 409 price_tracking_off", r[0], r[1], status, out)
		}
	}
	if status, _ := p.do("admin", http.MethodPut, "/api/admin/price-tracking", `{"enabled":true}`); status != 200 {
		t.Fatalf("switch on: %d", status)
	}
	if got := len(steamListings(t, p.ok(http.MethodGet, gamePath, ""))); got != 1 {
		t.Errorf("%d listings after switching off and on, want 1", got)
	}
}

// TestPriceTracking_Wishlist: the Wishlist list carries each tracked game's
// prices and can be filtered to those on target.
func TestPriceTracking_Wishlist(t *testing.T) {
	p := newPriceAPI(t)
	if _, err := testDB.ExecContext(context.Background(), `UPDATE user_games SET is_wishlisted = true WHERE id = 'lib'`); err != nil {
		t.Fatal(err)
	}
	list := func(query string) map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		body := p.ok("GET", "/api/user-games?"+query, "")
		for _, g := range body["user_games"].([]any) {
			game := g.(map[string]any)
			summary, _ := game["price_summary"].(map[string]any)
			out[game["id"].(string)] = summary
		}
		if n := int(body["total"].(float64)); n != len(out) {
			t.Errorf("%s: total = %d with %d games", query, n, len(out))
		}
		return out
	}
	p.ok("POST", gamePath, "")

	got := list("wishlist=true")
	if len(got) != 2 || got["lib"] != nil {
		t.Fatalf("wishlist = %v, want both games and no prices for the untracked one", got)
	}
	best, _ := got["ug"]["best"].(map[string]any)
	price, _ := best["price"].(map[string]any)
	if best["on_target"] != true || best["discount"] != 60.0 || best["storefront"] != "steam" || best["seller_name"] != "Steam" || best["edition"] != "" || price["current"] != 1000.0 || price["currency"] != "EUR" {
		t.Errorf("best = %v, want 10.00 EUR, 60%% off, on target", best)
	}

	if got := list("wishlist=true&on_target=true"); len(got) != 1 || got["ug"] == nil {
		t.Errorf("on target = %v, want ug alone", got)
	}
	p.ok("PATCH", gamePath, `{"min_discount": 61}`)
	if got := list("wishlist=true&on_target=true"); len(got) != 0 {
		t.Errorf("on target at 61%% = %v, want none", got)
	}

	if status, _ := p.do("admin", "PUT", "/api/admin/price-tracking", `{"enabled": false}`); status != http.StatusOK {
		t.Fatalf("switch off: %d", status)
	}
	if got := list("wishlist=true"); len(got) != 2 || got["ug"] != nil {
		t.Errorf("switched off: wishlist = %v, want both games without prices", got)
	}
}

// TestPriceTracking_TrackAll is offered while a wishlisted game isn't tracked.
func TestPriceTracking_TrackAll(t *testing.T) {
	p := newPriceAPI(t)
	const path = "/api/price-tracking/track-all"
	if got := p.ok("GET", "/api/price-tracking", ""); got["has_untracked"] != true {
		t.Errorf("has_untracked = %v, want true", got["has_untracked"])
	}
	job, _ := p.ok("POST", path, "")["job_id"].(string)
	if job == "" {
		t.Fatal("no job was started")
	}
	if got := p.ok("GET", "/api/jobs/status/track_all_prices", ""); got["active_job_id"] != job {
		t.Errorf("status = %v, want job %s active", got, job)
	}
	if status, _ := p.do("other", "POST", path, ""); status != http.StatusAccepted {
		t.Errorf("another user: %d", status)
	}

	if status, _ := p.do("admin", "PUT", "/api/admin/price-tracking", `{"enabled": false}`); status != http.StatusOK {
		t.Fatalf("switch off: %d", status)
	}
	for _, refused := range []string{path, "/api/jobs/" + job + "/retry-failed"} {
		if status, body := p.do("owner", "POST", refused, ""); status != http.StatusConflict {
			t.Errorf("switched off: POST %s = %d %v, want 409", refused, status, body)
		}
	}
	if status, _ := p.do("admin", "PUT", "/api/admin/price-tracking", `{"enabled": true}`); status != http.StatusOK {
		t.Fatalf("switch on: %d", status)
	}

	p.ok("POST", gamePath, "")
	if got := p.ok("GET", "/api/price-tracking", ""); got["has_untracked"] != false {
		t.Errorf("has_untracked = %v with every game tracked", got["has_untracked"])
	}
	if got := p.ok("POST", path, ""); got["job_id"] != nil {
		t.Errorf("with nothing to track: %v", got)
	}
}
