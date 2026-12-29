package microsoftstore_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/microsoftstore"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeMicrosoft stands in for every Microsoft service on one server.
type fakeMicrosoft struct {
	t *testing.T

	mu sync.Mutex
	// tokenAnswer is the status and body of the next token request.
	tokenStatus int
	tokenBody   string
	tokenForms  []map[string]string
	// xstsRefusal, when set, is the XErr every XSTS request is refused with.
	xstsRefusal int64
	// pages are the Collections pages, in order.
	pages []string
	// pageStatus overrides the status of a Collections page, by index.
	pageStatus map[int]int
	// collectionsRequests are the bodies and Authorization headers received.
	collectionsBodies []map[string]any
	collectionsAuth   []string
	// catalog holds the catalog's products by id, as raw JSON.
	catalog map[string]string
	// catalogRequests are the bigIds of each catalog request.
	catalogRequests []string
	userTickets     []string
	relyingParties  []string
	// history is the play history answer; empty means no titles played.
	history       string
	historyStatus int
	historyAuth   []string
	// actions holds xbox.com's answer per product id; actionStatus
	// overrides the status for one.
	actions        map[string]string
	actionStatus   map[string]int
	actionRequests []string
	actionAuth     []string
}

func (f *fakeMicrosoft) client() *microsoftstore.Client {
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	f.t.Cleanup(srv.Close)
	return microsoftstore.NewClientWithEndpoints(microsoftstore.Endpoints{
		Login: srv.URL, UserAuth: srv.URL, XSTS: srv.URL, Collections: srv.URL, Catalog: srv.URL,
		TitleHub: srv.URL, XboxWeb: srv.URL,
	})
}

func (f *fakeMicrosoft) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if id, ok := strings.CutPrefix(r.URL.Path, "/xboxcomfd/productActions/"); ok {
		f.actionRequests = append(f.actionRequests, id)
		f.actionAuth = append(f.actionAuth, r.Header.Get("Authorization"))
		if r.Header.Get("Ms-Cv") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if status, ok := f.actionStatus[id]; ok {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(f.actions[id]))
		return
	}
	switch r.URL.Path {
	case "/users/xuid(2533274800000000)/titles/titlehistory/decoration/detail,achievement":
		f.historyAuth = append(f.historyAuth, r.Header.Get("Authorization"))
		if f.historyStatus != 0 {
			w.WriteHeader(f.historyStatus)
			return
		}
		if f.history == "" {
			_, _ = w.Write([]byte(`{"titles":[]}`))
			return
		}
		_, _ = w.Write([]byte(f.history))
	case "/consumers/oauth2/v2.0/devicecode":
		_, _ = w.Write([]byte(`{"device_code":"dev-1","user_code":"ABCD1234","verification_uri":"https://www.microsoft.com/link","expires_in":900,"interval":5}`))
	case "/consumers/oauth2/v2.0/token":
		_ = r.ParseForm()
		form := map[string]string{}
		for k := range r.Form {
			form[k] = r.Form.Get(k)
		}
		// r.Body was read above; parse it by hand.
		for pair := range strings.SplitSeq(string(body), "&") {
			if k, v, ok := strings.Cut(pair, "="); ok {
				form[k] = v
			}
		}
		f.tokenForms = append(f.tokenForms, form)
		w.WriteHeader(f.tokenStatus)
		_, _ = w.Write([]byte(f.tokenBody))
	case "/user/authenticate":
		var req struct {
			Properties struct{ RpsTicket string }
		}
		_ = json.Unmarshal(body, &req)
		f.userTickets = append(f.userTickets, req.Properties.RpsTicket)
		_, _ = w.Write([]byte(`{"Token":"user-token","DisplayClaims":{"xui":[{"uhs":"hash-1"}]}}`))
	case "/xsts/authorize":
		var req struct{ RelyingParty string }
		_ = json.Unmarshal(body, &req)
		f.relyingParties = append(f.relyingParties, req.RelyingParty)
		if f.xstsRefusal != 0 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprintf(w, `{"XErr":%d}`, f.xstsRefusal)
			return
		}
		if req.RelyingParty == "http://xboxlive.com" {
			_, _ = w.Write([]byte(`{"Token":"xbox-token","DisplayClaims":{"xui":[{"uhs":"hash-1","xid":"2533274800000000","gtg":"Player One"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"Token":"store-token","DisplayClaims":{"xui":[{"uhs":"hash-1"}]}}`))
	case "/v7.0/collections/query":
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		n := len(f.collectionsBodies)
		f.collectionsBodies = append(f.collectionsBodies, req)
		f.collectionsAuth = append(f.collectionsAuth, r.Header.Get("Authorization"))
		if status, ok := f.pageStatus[n]; ok {
			w.WriteHeader(status)
			return
		}
		if n >= len(f.pages) {
			f.t.Errorf("unexpected Collections page %d", n+1)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(f.pages[n]))
	case "/v7.0/products":
		ids := r.URL.Query().Get("bigIds")
		f.catalogRequests = append(f.catalogRequests, ids)
		var products []string
		for id := range strings.SplitSeq(ids, ",") {
			if p, ok := f.catalog[id]; ok {
				products = append(products, p)
			}
		}
		_, _ = fmt.Fprintf(w, `{"Products":[%s]}`, strings.Join(products, ","))
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

// catalogProduct is a catalog entry with one SKU.
func catalogProduct(id, title string, gens []string, deps ...string) string {
	type dep struct{ PlatformName string }
	var d []dep
	for _, name := range deps {
		d = append(d, dep{name})
	}
	p := map[string]any{
		"ProductId":           id,
		"ProductKind":         "Game",
		"LocalizedProperties": []map[string]any{{"ProductTitle": title}},
		"Properties":          map[string]any{"IsDemo": false, "XboxConsoleGenCompatible": gens},
		"DisplaySkuAvailabilities": []map[string]any{{"Sku": map[string]any{"Properties": map[string]any{
			"XboxXPA":  nil,
			"Packages": []map[string]any{{"PlatformDependencies": d}},
		}}}},
	}
	raw, _ := json.Marshal(p)
	return string(raw)
}

// xbox360Product is the catalog entry of an Xbox 360 game the newer consoles
// can run.
func xbox360Product(id, title string) string {
	var p map[string]any
	_ = json.Unmarshal([]byte(catalogProduct(id, title, []string{"ConsoleGen8", "ConsoleGen9"}, "Windows.Xbox")), &p)
	p["Properties"].(map[string]any)["PackageFamilyName"] = "Xbox360BackwardCompatibil.PrimaryExample_abc"
	raw, _ := json.Marshal(p)
	return string(raw)
}

// playedTitle is one play history title.
func playedTitle(devices []string, productIDs ...string) string {
	return playedTitleJSON(devices, "", productIDs)
}

// playedTitleWithAchievements is a played title whose achievement block is
// the raw JSON achievement.
func playedTitleWithAchievements(devices []string, achievement string, productIDs ...string) string {
	return playedTitleJSON(devices, achievement, productIDs)
}

// playedTitleJSON is a played title; an empty achievement leaves the
// achievement block out.
func playedTitleJSON(devices []string, achievement string, productIDs []string) string {
	var av []map[string]string
	for _, id := range productIDs {
		av = append(av, map[string]string{"ProductId": id})
	}
	title := map[string]any{"devices": devices, "detail": map[string]any{"availabilities": av}}
	if achievement != "" {
		title["achievement"] = json.RawMessage(achievement)
	}
	raw, err := json.Marshal(title)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// offers is xbox.com's answer for a product: what it offers for the product
// and for its one SKU.
func offers(product []string, sku ...string) string {
	types := func(names []string) []map[string]string {
		out := []map[string]string{}
		for _, n := range names {
			out = append(out, map[string]string{"actionType": n})
		}
		return out
	}
	raw, _ := json.Marshal(map[string]any{"productActions": []map[string]any{{
		"productActions":    types(product),
		"skuActionsBySkuId": map[string]any{"0001": types(sku)},
	}}})
	return string(raw)
}

func collect(t *testing.T, c *microsoftstore.Client) ([]storefrontadapter.ExternalGameEntry, error) {
	t.Helper()
	got, _, err := collectAll(t, c)
	return got, err
}

// collectAll is the games and the Owned extras of one GetLibrary.
func collectAll(t *testing.T, c *microsoftstore.Client) ([]storefrontadapter.ExternalGameEntry, []storefrontadapter.OwnedExtra, error) {
	t.Helper()
	var got []storefrontadapter.ExternalGameEntry
	extras, err := c.GetLibrary(context.Background(), "access-1", func(batch []storefrontadapter.ExternalGameEntry) error {
		got = append(got, batch...)
		return nil
	})
	return got, extras, err
}

func TestGetLibrary(t *testing.T) {
	f := &fakeMicrosoft{t: t}
	f.pages = []string{
		`{"items":[
			{"productId":"OWNEDGAME001","productKind":"Game","status":"Active","skuType":"Full","isTrial":false,"licensingRequired":false,"acquisitionType":null},
			{"productId":"GOLDGAME0001","productKind":"Game","status":"Active","skuType":"Full","licensingRequired":true},
			{"productId":"CFQ7TTC0KHS0","productKind":"Pass","status":"Active"},
			{"productId":"REVOKED00001","productKind":"Game","status":"Revoked"},
			{"productId":"TRIALGAME001","productKind":"Game","status":"Active","isTrial":true},
			{"productId":"TRIALSKU0001","productKind":"Game","status":"Active","skuType":"Trial"},
			{"productId":"DURABLE00001","productKind":"Durable","status":"Active"}
		],"continuationToken":"next-1"}`,
		`{"items":[
			{"productId":"BUNDLE000001","productKind":"Game","status":"Active"},
			{"productId":"ADDONGAME001","productKind":"Game","status":"Active"},
			{"productId":"DEMOGAME0001","productKind":"Game","status":"Active"},
			{"productId":"DELISTED0001","productKind":"Game","status":"Active"},
			{"productId":"OWNEDGAME001","productKind":"Game","status":"Active"}
		]}`,
	}
	bundle := `{"ProductId":"BUNDLE000001","ProductKind":"Game","LocalizedProperties":[{"ProductTitle":"Racer Standard Edition"}],
		"Properties":{"IsDemo":false,"XboxConsoleGenCompatible":null},
		"DisplaySkuAvailabilities":[{"Sku":{"Properties":{"Packages":[],"BundledSkus":[{"BigId":"BUNDLEPART01"}]}}}]}`
	demo := `{"ProductId":"DEMOGAME0001","ProductKind":"Game","LocalizedProperties":[{"ProductTitle":"Some Game"}],
		"Properties":{"IsDemo":true},"DisplaySkuAvailabilities":[]}`
	f.catalog = map[string]string{
		"OWNEDGAME001": catalogProduct("OWNEDGAME001", "Demon's Quest", []string{"ConsoleGen8", "ConsoleGen9"}, "Windows.Xbox", "Windows.Desktop"),
		"GOLDGAME0001": catalogProduct("GOLDGAME0001", "Old Gold", nil, "Windows.Xbox"),
		"BUNDLE000001": bundle,
		"BUNDLEPART01": catalogProduct("BUNDLEPART01", "Racer", []string{"ConsoleGen9"}, "Windows.Desktop"),
		"ADDONGAME001": catalogProduct("ADDONGAME001", "Racer - Season Pass", []string{"ConsoleGen9"}, "Windows.Xbox"),
		"DEMOGAME0001": demo,
	}

	got, err := collect(t, f.client())
	if err != nil {
		t.Fatal(err)
	}

	want := []storefrontadapter.ExternalGameEntry{
		{ExternalID: "OWNEDGAME001", Title: "Demon's Quest", Platforms: []string{"pc-windows", "xbox-one", "xbox-series"}, OwnershipStatus: enum.OwnershipOwned, StoreLink: "OWNEDGAME001"},
		{ExternalID: "GOLDGAME0001", Title: "Old Gold", Platforms: []string{"xbox-one"}, OwnershipStatus: enum.OwnershipSubscription, StoreLink: "GOLDGAME0001"},
		{ExternalID: "BUNDLE000001", Title: "Racer Standard Edition", Platforms: []string{"pc-windows", "xbox-series"}, OwnershipStatus: enum.OwnershipOwned, StoreLink: "BUNDLE000001"},
		// An add-on's name marks it, and the sync skips it if IGDB has no
		// match (#2100); a demo the catalog says is one is left out.
		{ExternalID: "ADDONGAME001", Title: "Racer - Season Pass", Platforms: []string{"xbox-series"}, OwnershipStatus: enum.OwnershipOwned, StoreLink: "ADDONGAME001", NotAGame: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d games, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.ExternalID != w.ExternalID || g.Title != w.Title || g.OwnershipStatus != w.OwnershipStatus ||
			g.StoreLink != w.StoreLink || !slices.Equal(g.Platforms, w.Platforms) || g.NotAGame != w.NotAGame {
			t.Errorf("game %d = %+v, want %+v", i, g, w)
		}
	}

	if !slices.Equal(f.userTickets, []string{"d=access-1"}) {
		t.Errorf("user tickets = %v", f.userTickets)
	}
	if !slices.Equal(f.relyingParties, []string{"http://xboxlive.com", "http://mp.microsoft.com/"}) {
		t.Errorf("relying parties = %v", f.relyingParties)
	}
	for i, auth := range f.collectionsAuth {
		if auth != "XBL3.0 x=hash-1;store-token" {
			t.Errorf("Collections request %d: Authorization = %q", i, auth)
		}
	}
	if len(f.collectionsBodies) != 2 {
		t.Fatalf("Collections requests = %d, want 2", len(f.collectionsBodies))
	}
	first := f.collectionsBodies[0]
	beneficiaries, _ := json.Marshal(first["beneficiaries"])
	if !strings.Contains(string(beneficiaries), `"identityType":"xuid"`) || !strings.Contains(string(beneficiaries), `"identityValue":"2533274800000000"`) {
		t.Errorf("beneficiaries = %s", beneficiaries)
	}
	if first["validityType"] != "All" {
		t.Errorf("validityType = %v", first["validityType"])
	}
	if _, has := first["continuationToken"]; has {
		t.Error("the first page was asked for with a continuation token")
	}
	if f.collectionsBodies[1]["continuationToken"] != "next-1" {
		t.Errorf("second page continuation token = %v", f.collectionsBodies[1]["continuationToken"])
	}
	// The delisted product is asked for again alone before it is left out.
	if !slices.Contains(f.catalogRequests, "DELISTED0001") {
		t.Errorf("catalog requests = %v, want one for DELISTED0001 alone", f.catalogRequests)
	}
}

// A list that stops before its last page hands on nothing: a short list
// would be taken for games the account no longer has.
func TestGetLibraryFailsOnAnUnreadablePage(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		page   string
		check  func(error) bool
	}{
		"server error": {status: http.StatusInternalServerError, check: func(err error) bool { return err != nil }},
		"rate limited": {status: http.StatusTooManyRequests, check: func(err error) bool { return errors.Is(err, storefrontadapter.ErrRateLimited) }},
		"no item list": {page: `{}`, check: func(err error) bool { return errors.As(err, new(*storefrontadapter.IncompleteLibraryError)) }},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMicrosoft{t: t}
			f.pages = []string{
				`{"items":[{"productId":"OWNEDGAME001","productKind":"Game","status":"Active"}],"continuationToken":"next-1"}`,
				tc.page,
			}
			if tc.status != 0 {
				f.pageStatus = map[int]int{1: tc.status}
			}
			f.catalog = map[string]string{"OWNEDGAME001": catalogProduct("OWNEDGAME001", "A Game", nil, "Windows.Desktop")}

			got, err := collect(t, f.client())
			if !tc.check(err) {
				t.Errorf("err = %v", err)
			}
			if len(got) != 0 {
				t.Errorf("handed on %d games from a list that was not read to its end", len(got))
			}
		})
	}
}

func TestGetLibraryWithoutAnXboxProfile(t *testing.T) {
	f := &fakeMicrosoft{t: t, xstsRefusal: 2148916233}
	_, err := collect(t, f.client())
	if !errors.Is(err, microsoftstore.ErrNoXboxProfile) {
		t.Errorf("err = %v, want ErrNoXboxProfile", err)
	}
}

func TestPollDeviceCode(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"pending":   {http.StatusBadRequest, `{"error":"authorization_pending","error_description":"AADSTS70016: for user someone@example.com"}`, microsoftstore.ErrAuthorizationPending},
		"slow down": {http.StatusBadRequest, `{"error":"slow_down"}`, microsoftstore.ErrAuthorizationPending},
		"expired":   {http.StatusBadRequest, `{"error":"expired_token"}`, microsoftstore.ErrCodeExpired},
		"declined":  {http.StatusBadRequest, `{"error":"authorization_declined"}`, microsoftstore.ErrCodeDeclined},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMicrosoft{t: t, tokenStatus: tc.status, tokenBody: tc.body}
			_, err := f.client().PollDeviceCode(context.Background(), "dev-1")
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "example.com") {
				t.Errorf("the error repeats Microsoft's description: %v", err)
			}
		})
	}

	f := &fakeMicrosoft{t: t, tokenStatus: http.StatusOK, tokenBody: `{"access_token":"access-1","refresh_token":"refresh-1"}`}
	tok, err := f.client().PollDeviceCode(context.Background(), "dev-1")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh-1" {
		t.Errorf("tokens = %+v", tok)
	}
	if form := f.tokenForms[0]; form["device_code"] != "dev-1" || form["client_id"] != microsoftstore.ClientID {
		t.Errorf("token form = %v", form)
	}
}

func TestRefreshRefusedIsACredentialsFailure(t *testing.T) {
	f := &fakeMicrosoft{t: t, tokenStatus: http.StatusBadRequest, tokenBody: `{"error":"invalid_grant"}`}
	_, err := f.client().Refresh(context.Background(), "old")
	if !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("err = %v, want a credentials failure", err)
	}

	// Microsoft being down is not the user's sign-in being refused.
	f = &fakeMicrosoft{t: t, tokenStatus: http.StatusServiceUnavailable, tokenBody: `{}`}
	_, err = f.client().Refresh(context.Background(), "old")
	if err == nil || errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("err = %v, want a failure that is not a credentials failure", err)
	}
}

// fakeLibrary is a LibraryClient that records what the Adapter does.
type fakeLibrary struct {
	tokens     microsoftstore.Tokens
	refreshErr error
	extras     []storefrontadapter.OwnedExtra
	libraryErr error
	calls      []string
}

func (f *fakeLibrary) Refresh(_ context.Context, refreshToken string) (microsoftstore.Tokens, error) {
	f.calls = append(f.calls, "refresh:"+refreshToken)
	return f.tokens, f.refreshErr
}

func (f *fakeLibrary) GetLibrary(_ context.Context, accessToken string, _ func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error) {
	f.calls = append(f.calls, "library:"+accessToken)
	return f.extras, f.libraryErr
}

// The refresh token Microsoft hands back replaces the stored one before the
// library is read: the old one must not be the only copy if the fetch fails.
func TestAdapterStoresTheNewRefreshTokenFirst(t *testing.T) {
	lib := &fakeLibrary{tokens: microsoftstore.Tokens{AccessToken: "access-2", RefreshToken: "refresh-2"}}
	a := microsoftstore.NewAdapter(lib, "refresh-1", func(tok string) error {
		lib.calls = append(lib.calls, "store:"+tok)
		return nil
	})
	if err := a.GetLibrary(context.Background(), 0, nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"refresh:refresh-1", "store:refresh-2", "library:access-2"}
	if !slices.Equal(lib.calls, want) {
		t.Errorf("calls = %v, want %v", lib.calls, want)
	}
}

func TestAdapterStopsWhenTheRefreshIsRefused(t *testing.T) {
	lib := &fakeLibrary{refreshErr: storefrontadapter.ErrCredentials}
	a := microsoftstore.NewAdapter(lib, "refresh-1", func(string) error {
		t.Error("stored a refresh token after a refused refresh")
		return nil
	})
	if err := a.GetLibrary(context.Background(), 0, nil); !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Errorf("err = %v, want a credentials failure", err)
	}
	if !slices.Equal(lib.calls, []string{"refresh:refresh-1"}) {
		t.Errorf("calls = %v", lib.calls)
	}
}

func TestGetLibraryAddsXbox360Purchases(t *testing.T) {
	microsoftstore.SetXbox360CheckPauseForTest(t, 0)
	console := []string{"Xbox360", "XboxOne", "XboxSeries"}
	newFake := func(t *testing.T) *fakeMicrosoft {
		return &fakeMicrosoft{
			t:     t,
			pages: []string{`{"items":[{"productId":"9AAAAAAAAAA1","productKind":"Game","status":"Active"}]}`},
			catalog: map[string]string{
				"9AAAAAAAAAA1": catalogProduct("9AAAAAAAAAA1", "Modern Game", []string{"ConsoleGen9"}, "Windows.Xbox"),
				"BAAAAAAAAAA1": xbox360Product("BAAAAAAAAAA1", "Arcade Game"),
				"BAAAAAAAAAA2": xbox360Product("BAAAAAAAAAA2", "Disc Game"),
				"BAAAAAAAAAA3": xbox360Product("BAAAAAAAAAA3", "Game Pass Game"),
				"BAAAAAAAAAA4": xbox360Product("BAAAAAAAAAA4", "Bundled Game"),
			},
			history: `{"titles":[` + strings.Join([]string{
				playedTitle(console, "baaaaaaaaaa1"),
				playedTitle(console, "BAAAAAAAAAA2"),
				playedTitle(console, "BAAAAAAAAAA3", "BAAAAAAAAAA4"),
				playedTitle([]string{"Xbox360"}),                    // not in the Store
				playedTitle([]string{"XboxSeries"}, "9AAAAAAAAAA9"), // never an Xbox 360 game
				playedTitle(console, "9AAAAAAAAAA1"),                // already in Collections
				playedTitle(console, "../../other", "BAAAAAAAAAA1"), // not a product id; a repeat
			}, ",") + `]}`,
			actions: map[string]string{
				"BAAAAAAAAAA1": offers([]string{"Install", "RedeemACode"}, "Wishlist"),
				"BAAAAAAAAAA2": offers([]string{"RedeemACode"}, "Acquisition", "Cart"),
				"BAAAAAAAAAA3": offers([]string{"Install"}, "BuyToOwn"),
				"BAAAAAAAAAA4": offers([]string{"NotSoldSeparately", "Install"}),
			},
		}
	}

	t.Run("only the games xbox.com says are owned are added, as Xbox 360 games", func(t *testing.T) {
		f := newFake(t)
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		want := []storefrontadapter.ExternalGameEntry{
			{ExternalID: "9AAAAAAAAAA1", IGDBStoreID: "9AAAAAAAAAA1", Title: "Modern Game", Platforms: []string{"xbox-series"}, OwnershipStatus: enum.OwnershipOwned, StoreLink: "9AAAAAAAAAA1"},
			{ExternalID: "BAAAAAAAAAA1", IGDBStoreID: "BAAAAAAAAAA1", Title: "Arcade Game", Platforms: []string{"xbox-360"}, OwnershipStatus: enum.OwnershipOwned, StoreLink: "BAAAAAAAAAA1"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("library:\n got %+v\nwant %+v", got, want)
		}
		if want := []string{"BAAAAAAAAAA1", "BAAAAAAAAAA2", "BAAAAAAAAAA3", "BAAAAAAAAAA4"}; !reflect.DeepEqual(f.actionRequests, want) {
			t.Errorf("products asked about: got %v, want %v", f.actionRequests, want)
		}
		if f.historyAuth[0] != "XBL3.0 x=hash-1;xbox-token" {
			t.Errorf("play history was asked with %q", f.historyAuth[0])
		}
		if f.actionAuth[0] != "XBL3.0 x=hash-1;store-token" {
			t.Errorf("xbox.com was asked with %q", f.actionAuth[0])
		}
	})

	t.Run("an unreadable achievement block still lists the Xbox 360 purchase, without counts", func(t *testing.T) {
		f := newFake(t)
		f.history = `{"titles":[` + playedTitleWithAchievements(console, `{"totalAchievements":"many"}`, "BAAAAAAAAAA1") + `]}`
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[1].ExternalID != "BAAAAAAAAAA1" {
			t.Fatalf("library = %+v, want the modern game and the Xbox 360 purchase", got)
		}
		if got[1].AchievementsUnlocked != nil || got[1].AchievementsTotal != nil {
			t.Errorf("the Xbox 360 purchase got counts %v/%v, want none", got[1].AchievementsUnlocked, got[1].AchievementsTotal)
		}
	})

	t.Run("a product xbox.com no longer knows is not owned", func(t *testing.T) {
		f := newFake(t)
		f.actionStatus = map[string]int{"BAAAAAAAAAA1": http.StatusNotFound}
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Errorf("got %d games, want the modern one only", len(got))
		}
	})

	for name, break_ := range map[string]func(*fakeMicrosoft){
		"play history refused":      func(f *fakeMicrosoft) { f.historyStatus = http.StatusInternalServerError },
		"play history without list": func(f *fakeMicrosoft) { f.history = `{}` },
		"an ownership answer fails": func(f *fakeMicrosoft) { f.actionStatus = map[string]int{"BAAAAAAAAAA2": http.StatusBadRequest} },
	} {
		t.Run(name+" fails the fetch instead of shortening the library", func(t *testing.T) {
			f := newFake(t)
			break_(f)
			got, err := collect(t, f.client())
			if err == nil {
				t.Fatal("want an error")
			}
			if len(got) != 0 {
				t.Errorf("%d games were handed on before the failure", len(got))
			}
		})
	}
}

func TestGetLibraryAddsAchievementCountsFromPlayHistory(t *testing.T) {
	modern := []string{"XboxSeries"}
	newFake := func(t *testing.T, history ...string) *fakeMicrosoft {
		return &fakeMicrosoft{
			t: t,
			pages: []string{`{"items":[` + strings.Join([]string{
				`{"productId":"9AAAAAAAAAA1","productKind":"Game","status":"Active"}`,
				`{"productId":"9AAAAAAAAAA2","productKind":"Game","status":"Active"}`,
				`{"productId":"9AAAAAAAAAA3","productKind":"Game","status":"Active"}`,
			}, ",") + `]}`},
			catalog: map[string]string{
				"9AAAAAAAAAA1": catalogProduct("9AAAAAAAAAA1", "First Game", []string{"ConsoleGen9"}, "Windows.Xbox"),
				"9AAAAAAAAAA2": catalogProduct("9AAAAAAAAAA2", "Second Game", []string{"ConsoleGen9"}, "Windows.Xbox"),
				"9AAAAAAAAAA3": catalogProduct("9AAAAAAAAAA3", "Third Game", []string{"ConsoleGen9"}, "Windows.Xbox"),
			},
			history: `{"titles":[` + strings.Join(history, ",") + `]}`,
		}
	}
	counts := func(got []storefrontadapter.ExternalGameEntry) map[string]string {
		out := map[string]string{}
		for _, g := range got {
			c := "none"
			if g.AchievementsUnlocked != nil || g.AchievementsTotal != nil {
				u, tot := "nil", "nil"
				if g.AchievementsUnlocked != nil {
					u = fmt.Sprint(*g.AchievementsUnlocked)
				}
				if g.AchievementsTotal != nil {
					tot = fmt.Sprint(*g.AchievementsTotal)
				}
				c = u + "/" + tot
			}
			out[g.ExternalID] = c
		}
		return out
	}

	t.Run("an owned game in a played title gets the title's counts", func(t *testing.T) {
		f := newFake(t,
			playedTitleWithAchievements(modern, `{"currentAchievements":12,"totalAchievements":50}`, "9aaaaaaaaaa1"),
		)
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"9AAAAAAAAAA1": "12/50", "9AAAAAAAAAA2": "none", "9AAAAAAAAAA3": "none"}
		if c := counts(got); !reflect.DeepEqual(c, want) {
			t.Errorf("counts = %v, want %v", c, want)
		}
		if len(f.historyAuth) != 1 {
			t.Errorf("play history was asked %d times, want once", len(f.historyAuth))
		}
	})

	t.Run("a title with two owned product ids gives its counts to both", func(t *testing.T) {
		f := newFake(t,
			playedTitleWithAchievements(modern, `{"currentAchievements":3,"totalAchievements":10}`, "9AAAAAAAAAA1", "9AAAAAAAAAA2"),
		)
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"9AAAAAAAAAA1": "3/10", "9AAAAAAAAAA2": "3/10", "9AAAAAAAAAA3": "none"}
		if c := counts(got); !reflect.DeepEqual(c, want) {
			t.Errorf("counts = %v, want %v", c, want)
		}
	})

	t.Run("a product id two titles list gets the counts of the first", func(t *testing.T) {
		f := newFake(t,
			playedTitleWithAchievements(modern, `{"currentAchievements":5,"totalAchievements":20}`, "9AAAAAAAAAA1"),
			playedTitleWithAchievements(modern, `{"currentAchievements":1,"totalAchievements":40}`, "9AAAAAAAAAA1"),
		)
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		if c := counts(got)["9AAAAAAAAAA1"]; c != "5/20" {
			t.Errorf("counts = %s, want 5/20", c)
		}
	})

	t.Run("a title without a total above 0, or without a readable block, gives no counts", func(t *testing.T) {
		f := newFake(t,
			playedTitleWithAchievements(modern, `{"currentAchievements":0,"totalAchievements":0}`, "9AAAAAAAAAA1"),
			playedTitleWithAchievements(modern, `{"currentAchievements":4}`, "9AAAAAAAAAA2"),
			playedTitleWithAchievements(modern, `"unexpected"`, "9AAAAAAAAAA3"),
		)
		got, err := collect(t, f.client())
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"9AAAAAAAAAA1": "none", "9AAAAAAAAAA2": "none", "9AAAAAAAAAA3": "none"}
		if c := counts(got); !reflect.DeepEqual(c, want) {
			t.Errorf("counts = %v, want %v", c, want)
		}
	})
}
