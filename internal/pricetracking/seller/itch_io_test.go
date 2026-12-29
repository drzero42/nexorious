package seller

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

func TestItchIO_Platforms(t *testing.T) {
	browser := []string{"web-browser"}
	want := map[string][]string{
		"adamgryu/a-short-hike":           pcPlatforms,                                     // Windows, macOS and Linux
		"limsodgames/limsod":              pcPlatforms,                                     // Windows only
		"southlondonsilicon/multi-modal":  append([]string{"web-browser"}, pcPlatforms...), // Windows, and played in the browser
		"2think/glory-hunters":            browser,
		"keip-juicey/all-papers-must-die": nil, // Android only
		"studio8502/gridlocker":           nil, // a Commodore 64 game
	}
	s := NewItchIO()
	c := NewClient(Rate{}, noLimit{}, replay(t, "itch-io"))
	got := pricesByID(t, s, c, slices.Collect(maps.Keys(want)), "dk")
	for id, platforms := range want {
		p := got[id]
		if p.State != enum.ListingPriced || !slices.Equal(slices.Sorted(slices.Values(p.Platforms)), slices.Sorted(slices.Values(platforms))) {
			t.Errorf("%s = %+v, want it priced for %v", id, p, platforms)
		}
	}
	found, err := s.Search(context.Background(), c, "All Papers Must DIE!", "dk")
	if err != nil || len(found) != 0 {
		t.Errorf("search for an Android-only game = %+v, %v, want nothing", found, err)
	}
	found, err = s.Search(context.Background(), c, "Kingdom Of Marionettes", "dk")
	if err != nil || len(found) != 0 {
		t.Errorf("search for a demo = %+v, %v, want nothing", found, err)
	}
}

func TestItchIO_Free(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, replay(t, "itch-io"))
	ids := []string{
		"hempuli/baba-is-you",               // payments switched off
		"ncase/wbwwb",                       // name your own price, with a suggested one
		"alexander-wiseman/fear-assessment", // 100% off
	}
	for id, p := range pricesByID(t, NewItchIO(), c, ids, "dk") {
		if p.State != enum.ListingFree || p.Price != nil {
			t.Errorf("%s = %+v, want it free", id, p)
		}
	}
}

// TestItchIO_Renamed: the product keeps the ID it was followed by, and its link
// leads to the new address.
func TestItchIO_Renamed(t *testing.T) {
	const old = "stronkie/wostower"
	c := NewClient(Rate{}, noLimit{}, replay(t, "itch-io"))
	p := pricesByID(t, NewItchIO(), c, []string{old}, "dk")[old]
	if p.Title == "" || p.URL != "https://stronkie.itch.io/wos4inone" || p.State == enum.ListingGone {
		t.Errorf("renamed game = %+v, want it at its new address", p)
	}
}

// itchIO answers for any game as "Game", with page as its page's content.
func itchIO(data, page string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/data.json") {
			return answer(http.StatusOK, data)(r)
		}
		return answer(http.StatusOK, page)(r)
	}
}

const (
	itchData  = `{"id":7,"title":"Game","price":"$3.00","links":{"self":"https://dev.itch.io/game"}}`
	itchMeta  = `<meta name="itch:path" content="games/7"/>`
	itchOffer = `<script type="application/ld+json">{"@type":"Product","offers":{"priceCurrency":"CAD","price":"3.00"}}</script>`
	itchPanel = `<div class="game_info_panel_widget base_widget"><a href="https://itch.io/games/platform-windows">Windows</a></div>`
)

// TestItchIO_Unreadable: an answer that can't be read is an error, never a
// product that looks Gone, free or priced in a guessed currency.
func TestItchIO_Unreadable(t *testing.T) {
	const id = "dev/game"
	prices := func(rt roundTrip) ([]Product, error) {
		return NewItchIO().Prices(context.Background(), NewClient(Rate{}, noLimit{}, rt), []string{id}, "dk")
	}
	if got, err := prices(itchIO(itchData, itchMeta+itchOffer+itchPanel)); err != nil || got[0].Price == nil || got[0].Price.Currency != "CAD" {
		t.Fatalf("Prices = %+v, %v, want a price in CAD", got, err)
	}
	cases := map[string]roundTrip{
		"bot check instead of the page": itchIO(itchData, "<html>are you a robot?</html>"),
		"page of another game":          itchIO(itchData, strings.Replace(itchMeta, "7", "8", 1)+itchOffer+itchPanel),
		"no currency":                   itchIO(itchData, itchMeta+itchPanel),
		"unreadable price":              itchIO(strings.Replace(itchData, "$3.00", "3,00 kr", 1), itchMeta+itchOffer+itchPanel),
		"unreadable regular price":      itchIO(strings.Replace(itchData, `"price"`, `"original_price":"?","price"`, 1), itchMeta+itchOffer+itchPanel),
		"page fails": func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/data.json") {
				return answer(http.StatusOK, itchData)(r)
			}
			return answer(http.StatusBadGateway, "")(r)
		},
	}
	for name, rt := range cases {
		if got, err := prices(rt); err == nil {
			t.Errorf("%s: Prices = %+v, want an error", name, got)
		}
	}
}

// TestItchIO_PlatformsOnlyFromTheInfoPanel: a creator's description may link to
// itch.io's lists of games too.
func TestItchIO_PlatformsOnlyFromTheInfoPanel(t *testing.T) {
	const description = `<div class="formatted_description"><a href="https://itch.io/games/html5">more</a></div>`
	c := NewClient(Rate{}, noLimit{}, itchIO(itchData, itchMeta+itchOffer+description+itchPanel))
	p := pricesByID(t, NewItchIO(), c, []string{"dev/game"}, "dk")["dev/game"]
	if !slices.Equal(p.Platforms, pcPlatforms) {
		t.Errorf("platforms = %v, want %v", p.Platforms, pcPlatforms)
	}
}

// TestItchIO_ForeignID: an ID becomes a host name, so one that isn't a creator
// and a game is asked nobody.
func TestItchIO_ForeignID(t *testing.T) {
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked %s", r.URL)
		return answer(http.StatusNotFound, "")(r)
	}))
	for _, id := range []string{"", "game", "evil.example/x/game", "evil.example#/game", "dev/game/more", "dev/..", "a@b/game"} {
		if p := pricesByID(t, NewItchIO(), c, []string{id}, "dk")[id]; p.State != enum.ListingGone {
			t.Errorf("%q = %+v, want it Gone", id, p)
		}
	}
}

// TestItchIO_RateLeavesRoomForSearches: a user waits on screen for a search of
// up to 11 requests, so a few in a row must not have to wait for the limit.
func TestItchIO_RateLeavesRoomForSearches(t *testing.T) {
	r := NewItchIO().Facts().Rate
	if r.Burst < 5*11 {
		t.Errorf("rate = %+v, want room for five searches in a row", r)
	}
	if r.PerHour+r.Burst > 600 {
		t.Errorf("rate = %+v, over 600 requests an hour", r)
	}
}

// TestItchIO_SearchLooksUpFew: only hits with every word of the search are
// looked up, and at most five of them.
func TestItchIO_SearchLooksUpFew(t *testing.T) {
	hits := []string{`{"name":"Gamely","url":"https://dev.itch.io/unrelated"}`}
	for i := range 8 {
		hits = append(hits, fmt.Sprintf(`{"name":"The Game %d","url":"https://dev.itch.io/game-%d"}`, i, i))
	}
	var requests atomic.Int32
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		if r.URL.Path == "/autocomplete" {
			return answer(http.StatusOK, `{"games":[`+strings.Join(hits, ",")+`]}`)(r)
		}
		return itchIO(itchData, itchMeta+itchOffer+itchPanel)(r)
	}))
	found, err := NewItchIO().Search(context.Background(), c, "the game", "dk")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found) != 5 || slices.ContainsFunc(found, func(p Product) bool { return p.ID == "dev/unrelated" }) {
		t.Errorf("found %+v, want five products titled so", found)
	}
	if n := requests.Load(); n > 11 {
		t.Errorf("made %d requests, want at most 11", n)
	}
}
