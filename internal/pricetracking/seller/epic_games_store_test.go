package seller

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/enum"
)

// TestEpicGamesStore_Search: DLC and editions are products; soundtracks, the
// store's code-only copies of an offer and offers without a page are not.
func TestEpicGamesStore_Search(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "epic-games-store"))
	search := func(title string) map[string]Product {
		t.Helper()
		found, err := NewEpicGamesStore().Search(context.Background(), c, title, "dk")
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		out := map[string]Product{}
		for _, p := range found {
			if other, twice := out[p.Title]; twice && strings.HasPrefix(p.ID, "epic/") {
				t.Errorf("%q is found as %s and %s", p.Title, other.ID, p.ID)
			}
			out[p.Title] = p
		}
		return out
	}
	found := search("Borderlands 3")
	for title, slug := range map[string]string{
		"Borderlands 3":                      "borderlands-3",
		"Borderlands 3: Ultimate Edition":    "borderlands-3--ultimate-edition",
		"Borderlands 3: Season Pass 2":       "borderlands-3--season-pass-2",
		"Borderlands 3: Designer's Cut":      "borderlands-3--designers-cut",
		"Borderlands 3 Super Deluxe Edition": "borderlands-3--super-deluxe-edition",
	} {
		dlc := title == "Borderlands 3: Season Pass 2" || title == "Borderlands 3: Designer's Cut"
		if p := found[title]; p.State != enum.ListingPriced || p.DLC != dlc || p.URL != "https://store.epicgames.com/en-US/p/"+slug {
			t.Errorf("%s = %+v, want it priced with its page %s, DLC: %v", title, p, slug, dlc)
		}
	}
	found = search("Hades II")
	if p, ok := found["Hades II Original Soundtrack"]; ok {
		t.Errorf("found the soundtrack as %+v", p)
	}
	// Filed as DLC alone.
	found = search("Disco Elysium")
	if p := found["Disco Elysium - The Final Cut"]; p.State != enum.ListingPriced {
		t.Errorf("Disco Elysium = %+v, want it priced", p)
	}
	if p, ok := found["Disco Elysium - Soundtrack + Artbook"]; ok {
		t.Errorf("found the soundtrack as %+v", p)
	}
	found = search("Dying Light Franchise Bundle")
	if p := found["Dying Light Franchise Bundle"]; p.State != enum.ListingPriced || p.URL != "https://store.epicgames.com/en-US/p/dying-light-franchise-bundle" {
		t.Errorf("the bundle = %+v, want it priced with its page", p)
	}
	// Its type is OTHERS, and its subscription is in a DLC's category.
	found = search("Fortnite")
	if p := found["Fortnite"]; p.State != enum.ListingFree {
		t.Errorf("Fortnite = %+v, want it free", p)
	}
	if p, ok := found["Fortnite Crew"]; ok {
		t.Errorf("found the subscription as %+v", p)
	}
}

// TestEpicGamesStore_State: Epic quotes a price for every offer, so what can't
// be bought must be told from the rest of it.
func TestEpicGamesStore_State(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	past, future := now.AddDate(0, -1, 0), now.AddDate(0, 1, 0)
	s := &EpicGamesStore{now: func() time.Time { return now }}
	limit := func(key, value string) []epicgames.StoreAttribute {
		return []epicgames.StoreAttribute{{Key: "com.epicgames.app." + key, Value: value}}
	}
	for name, tc := range map[string]struct {
		offer  func(*epicgames.StoreOffer)
		want   enum.ListingState
		priced bool
	}{
		"for sale":              {func(*epicgames.StoreOffer) {}, enum.ListingPriced, true},
		"given away":            {func(o *epicgames.StoreOffer) { o.Price.TotalPrice.DiscountPrice = 0 }, enum.ListingFree, true},
		"pre-purchase":          {func(o *epicgames.StoreOffer) { o.ReleaseDate = &future }, enum.ListingNotReleased, true},
		"pre-purchase unpriced": {func(o *epicgames.StoreOffer) { o.ReleaseDate, o.Price.TotalPrice = &future, epicgames.TotalPrice{} }, enum.ListingNotReleased, false},
		"coming soon":           {func(o *epicgames.StoreOffer) { o.EffectiveDate, o.ReleaseDate = &future, &future }, enum.ListingNotReleased, false},
		"launch slipped":        {func(o *epicgames.StoreOffer) { o.EffectiveDate = &future }, enum.ListingNotReleased, false},
		"withdrawn":             {func(o *epicgames.StoreOffer) { o.Status = "SUNSET" }, enum.ListingGone, false},
		"expired":               {func(o *epicgames.StoreOffer) { o.ExpiryDate = &past }, enum.ListingGone, false},
		"expires later":         {func(o *epicgames.StoreOffer) { o.ExpiryDate = &future }, enum.ListingPriced, true},
		"codes only":            {func(o *epicgames.StoreOffer) { o.IsCodeRedemptionOnly = true }, enum.ListingGone, false},
		"barred here":           {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("blacklist", "AR, DK, RU") }, enum.ListingNotInRegion, false},
		"barred elsewhere":      {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("blacklist", "KR,CN") }, enum.ListingPriced, true},
		"barred nowhere":        {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("blacklist", "{}") }, enum.ListingPriced, true},
		"only elsewhere":        {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("whitelist", "SA") }, enum.ListingNotInRegion, false},
		"only here":             {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("whitelist", "DK,SE") }, enum.ListingPriced, true},
		"an empty whitelist":    {func(o *epicgames.StoreOffer) { o.CustomAttributes = limit("whitelist", "[]") }, enum.ListingPriced, true},
	} {
		o := epicgames.StoreOffer{
			ID: "1", Namespace: "n", Title: "A Game", Status: "ACTIVE", EffectiveDate: &past, ReleaseDate: &past,
			Price: &epicgames.StorePrice{TotalPrice: epicgames.TotalPrice{OriginalPrice: 2000, DiscountPrice: 1000, CurrencyCode: "DKK"}},
		}
		tc.offer(&o)
		p, err := s.product(o, "dk")
		if err != nil || p.State != tc.want || (p.Price != nil) != tc.priced {
			t.Errorf("%s = %+v, %v, want %s, priced %v", name, p, err, tc.want, tc.priced)
		}
		if p.URL != "https://store.epicgames.com/en-US/browse?q=A%20Game" {
			t.Errorf("%s: URL = %q, want a search for one without a page", name, p.URL)
		}
	}
}

// TestEpicGamesStore_PartialAnswer: an offer Epic failed to give is not Gone.
func TestEpicGamesStore_PartialAnswer(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, answer(http.StatusOK,
		`{"data":{"Catalog":{"n0":null}},"errors":[{"message":"upstream","status":503,"path":["Catalog","n0"]}]}`))
	got, err := NewEpicGamesStore().Prices(context.Background(), c, []string{"min/2ae6edb2223c4f8c97e9839b5b6497bb"}, "dk")
	if err == nil {
		t.Errorf("Prices = %+v, want an error", got)
	}
}

// TestEpicGamesStore_AsksAgain: a failure for one offer, seen to pass, fails
// neither a search nor a price request of 50.
func TestEpicGamesStore_AsksAgain(t *testing.T) {
	const other = "min/9fe7a1f261d845b28c6d067b5fccc951"
	ids := []string{"min/2ae6edb2223c4f8c97e9839b5b6497bb", other}
	const offer = `{"namespace":"min","title":"Hades","status":"ACTIVE","categories":[{"path":"games/edition/base"}],
		"offerMappings":[{"pageSlug":"hades"}],"price":{"totalPrice":{"originalPrice":2,"discountPrice":1,"currencyCode":"DKK"}},"id":`
	first, second := offer+`"2ae6edb2223c4f8c97e9839b5b6497bb"}`, offer+`"9fe7a1f261d845b28c6d067b5fccc951"}`
	flaky := func(path, data string) *Client {
		asked := 0
		return NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
			asked++
			failed := ""
			if asked == 1 {
				failed = `,"errors":[{"message":"upstream","status":502,"path":["Catalog",` + path + `,"offerMappings"]}]`
			}
			return answer(http.StatusOK, `{"data":{"Catalog":`+data+`}`+failed+`}`)(r)
		}))
	}
	s := NewEpicGamesStore()
	c := flaky(`"n1"`, `{"n0":`+first+`,"n1":`+second+`}`)
	if got, err := s.Prices(context.Background(), c, ids, "dk"); err != nil || len(got) != 2 || got[1].ID != other || got[1].State != enum.ListingPriced {
		t.Errorf("Prices = %+v, %v, want both priced", got, err)
	}
	c = flaky(`"searchStore","elements",1`, `{"searchStore":{"elements":[`+first+`,`+second+`],"paging":{"count":40,"total":2}}}`)
	if got, err := s.Search(context.Background(), c, "Hades", "dk"); err != nil || len(got) != 2 {
		t.Errorf("Search = %+v, %v, want both", got, err)
	}
}

type refusingLimit struct{ err error }

func (l refusingLimit) Wait(context.Context) error { return l.err }

// TestEpicGamesStore_WaitsForTheRateLimit: the requests are the library's, but
// the server's rate limit holds for them.
func TestEpicGamesStore_WaitsForTheRateLimit(t *testing.T) {
	limit := &countingLimit{}
	c := NewClient(Rate{}, limit, replay(t, "epic-games-store"))
	if _, err := NewEpicGamesStore().Search(context.Background(), c, "Hades II", "dk"); err != nil || limit.n != 1 {
		t.Errorf("a search waited %d times, %v, want once", limit.n, err)
	}
	refused := errors.New("no more")
	c = NewClient(Rate{}, refusingLimit{refused}, roundTrip(func(*http.Request) (*http.Response, error) {
		t.Error("asked Epic past the limit")
		return nil, refused
	}))
	if _, err := NewEpicGamesStore().Search(context.Background(), c, "Hades II", "dk"); !errors.Is(err, refused) {
		t.Errorf("Search = %v, want the limit's error", err)
	}
}
