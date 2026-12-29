package seller

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	humblePriced    = "legends-of-eisenwald"
	humbleGated     = "ronin" // behind the age check
	humbleNoPrice   = "pivvot"
	humbleKeyOnly   = "project-zomboid"
	humbleNoVariant = "hollow-knight-silksong" // a download listed only under its Steam key
)

var humbleBulky = []string{
	"thumbnail", "titleImageUrl", "heroImageUrl", "carousel", "systemRequirements", "criticReviews", "meta",
	"otherLinks", "legalDisclaimer", "storefrontProduct",
}

// trimHumbleBundle keeps of an answer what the Seller reads: of a page its
// scripts' addresses, its country and its product; of a script the search
// action; of the action's answer the products.
func trimHumbleBundle(t *testing.T, e exchange, b []byte) json.RawMessage {
	t.Helper()
	encode := func(v any) []byte {
		out, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("encode answer: %v", err)
		}
		return out
	}
	object := func(text string) string {
		var raw json.RawMessage
		if err := json.NewDecoder(strings.NewReader(text)).Decode(&raw); err != nil {
			t.Fatalf("read answer: %v", err)
		}
		var v map[string]any
		if err := json.Unmarshal(trim(t, raw, []string{"operatingSystems"}), &v); err != nil {
			t.Fatalf("read answer: %v", err)
		}
		if page, ok := v["storePage"].(map[string]any); ok {
			maps.DeleteFunc(page, func(k string, _ any) bool { return slices.Contains(humbleBulky, k) })
		}
		if products, ok := v["products"].([]any); ok {
			for _, p := range products {
				maps.DeleteFunc(p.(map[string]any), func(k string, _ any) bool { return slices.Contains(humbleBulky, k) })
			}
		}
		return string(encode(v))
	}
	switch {
	case e.Status != http.StatusOK:
		return json.RawMessage("null")
	case strings.HasSuffix(e.URL, ".js"):
		return encode(string(regexp.MustCompile(`\(0,t\.createServerReference\)\("[^"]*",[^"]*"searchProducts"\)`).Find(b)))
	case e.Asked != "":
		_, products, ok := strings.Cut(string(b), "\n1:")
		if !ok {
			t.Fatalf("no products in the answer: %s", b)
		}
		return encode("0:{}\n1:" + object(products) + "\n")
	}
	page := strings.Join(regexp.MustCompile(`<script src="/_next/static/chunks/[^>]*></script>`).FindAllString(string(b), -1), "")
	var text strings.Builder
	for _, m := range regexp.MustCompile(`(?s)<script[^>]*>self\.__next_f\.push\((\[.*?\])\)</script>`).FindAllSubmatch(b, -1) {
		var push []any
		if err := json.Unmarshal(m[1], &push); err != nil {
			t.Fatalf("read page: %v", err)
		}
		if len(push) == 2 {
			if s, ok := push[1].(string); ok {
				text.WriteString(s)
			}
		}
	}
	var kept strings.Builder
	for marker, start := range map[string]string{`"page":`: `"page":{"locale"`, `"data":`: `"data":{"storePage"`} {
		if i := strings.Index(text.String(), start); i >= 0 {
			kept.WriteString(marker + object(text.String()[i+len(marker):]) + "\n")
		}
	}
	return encode(page + "<script>self.__next_f.push(" + string(encode([]any{1, kept.String()})) + ")</script>")
}

// humbleRecorded returns a Client that answers as recorded, and the recording.
func humbleRecorded(t *testing.T) (*Client, *recording) {
	t.Helper()
	rec := replay(t, "humble-bundle")
	return NewClient(Rate{}, noLimit{}, rec), rec
}

// humbleChanged answers as recorded, with old replaced by new in every answer
// that has it, as JSON or within a page's script. It fails a test whose answers
// never have it.
func humbleChanged(t *testing.T, old, new string) *Client {
	t.Helper()
	rec := replay(t, "humble-bundle")
	escape := func(s string) string { return strings.ReplaceAll(s, `"`, `\"`) }
	var mu sync.Mutex
	changed := false
	t.Cleanup(func() {
		if !changed {
			t.Errorf("no answer has %s", old)
		}
	})
	return NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := rec.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		body := strings.NewReplacer(old, new, escape(old), escape(new)).Replace(string(b))
		mu.Lock()
		changed = changed || body != string(b)
		mu.Unlock()
		resp.Body = io.NopCloser(strings.NewReader(body))
		return resp, nil
	}))
}

func TestHumbleBundle_States(t *testing.T) {
	const available = `"inventoryState":"available"`
	cases := []struct {
		name, id, region string
		old, new         string // changes the recorded answers; nothing when empty
		want             enum.ListingState
		price            bool
	}{
		{name: "download", id: humblePriced, want: enum.ListingPriced, price: true},
		{name: "download without a variant of its own", id: humbleNoVariant, want: enum.ListingPriced, price: true},
		{name: "behind the age check", id: humbleGated, want: enum.ListingPriced, price: true},
		{name: "other region", id: humblePriced, region: "us", want: enum.ListingNotInRegion},
		{name: "behind the age check, other region", id: humbleGated, region: "us", want: enum.ListingNotInRegion},
		{name: "without a price, other region", id: humbleNoPrice, region: "us", want: enum.ListingNotInRegion},
		{name: "not sold in the server's country", id: humblePriced, old: `"isAvailableInThisCountry":true`, new: `"isAvailableInThisCountry":false`, want: enum.ListingNotInRegion},
		{name: "without a price", id: humbleNoPrice, want: enum.ListingGone},
		{name: "behind the age check without a price", id: humbleGated, old: `"displayPrice":{`, new: `"displayPrice":null,"was":{`, want: enum.ListingGone},
		{name: "redirect to the store", id: "nope-not-here-xyz", want: enum.ListingGone},
		{name: "page not found", id: "the-witcher-3-wild-hunt", want: enum.ListingGone},
		{name: "unknown, other region", id: "nope-not-here-xyz", region: "us", want: enum.ListingGone},
		{name: "permanently out of stock", id: humblePriced, old: available, new: `"inventoryState":"permanentlyOutOfStock"`, want: enum.ListingGone},
		{name: "permanently out of stock and not sold in the server's country", id: humblePriced, old: `"inventoryState":"available","isAvailableInThisCountry":true`, new: `"inventoryState":"permanentlyOutOfStock","isAvailableInThisCountry":false`, want: enum.ListingGone},
		{name: "out of stock for now", id: humblePriced, old: available, new: `"inventoryState":"delayedDelivery"`, want: enum.ListingPriced, price: true},
		{name: "only a Steam key", id: humbleKeyOnly, want: enum.ListingGone},
		{name: "pre-order", id: humblePriced, old: `"releaseTag":null`, new: `"releaseTag":"preorder"`, want: enum.ListingNotReleased, price: true},
		{name: "pre-order behind the age check", id: humbleGated, old: `"tag":"$undefined"`, new: `"tag":"preorder"`, want: enum.ListingNotReleased, price: true},
		{name: "priced at 0", id: humblePriced, old: `"centAmount":300`, new: `"centAmount":0`, want: enum.ListingFree},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := humbleRecorded(t)
			if tc.old != "" {
				c = humbleChanged(t, tc.old, tc.new)
			}
			region := tc.region
			if region == "" {
				region = "dk"
			}
			p := pricesByID(t, NewHumbleBundle(), c, []string{tc.id}, region)[tc.id]
			if p.State != tc.want || (p.Price != nil) != tc.price {
				t.Errorf("product = %+v, want it %s, with a price: %v", p, tc.want, tc.price)
			}
		})
	}
}

// TestHumbleBundle_Unreadable: what can't be read is an error, never a product
// that looks Gone or not sold in the region.
func TestHumbleBundle_Unreadable(t *testing.T) {
	cases := []struct{ name, id, old, new string }{
		{"no country on the page", humblePriced, `"country":"DK"`, `"country":"$undefined"`},
		{"no country behind the age check", humbleGated, `"country":"DK"`, `"country":"$undefined"`},
		{"no search action", humbleGated, `"searchProducts"`, `"findProducts"`},
		{"missing from the search", humbleGated, `"slug":"ronin"`, `"slug":"ronin-2"`},
		{"no product on the page", humblePriced, `"storePage":`, `"page2":`},
		{"no price field", humblePriced, `"displayPrice":`, `"cost":`},
		{"no stock state", humblePriced, `"inventoryState":`, `"stock":`},
		{"no word on the country", humblePriced, `"isAvailableInThisCountry":`, `"sold":`},
		{"the price of the Steam key", humblePriced, `"sku":"legendsofeisenwald_storefront_download","taxIncluded"`, `"sku":"legendsofeisenwald_storefront_steam_variant","taxIncluded"`},
		{"unreadable regular price", humblePriced, `"basePrice":{`, `"basePrice":"$a:1","was":{`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewHumbleBundle().Prices(context.Background(), humbleChanged(t, tc.old, tc.new), []string{tc.id}, "us")
			if err == nil {
				got, err = NewHumbleBundle().Prices(context.Background(), humbleChanged(t, tc.old, tc.new), []string{tc.id}, "dk")
			}
			if err == nil {
				t.Errorf("Prices = %+v, want an error", got)
			}
		})
	}
	t.Run("search without a country", func(t *testing.T) {
		c := humbleChanged(t, `"country":"DK"`, `"country":"$undefined"`)
		if got, err := NewHumbleBundle().Search(context.Background(), c, "Legends of Eisenwald", "dk"); err == nil {
			t.Errorf("Search = %+v, want an error", got)
		}
	})
}

func TestHumbleBundle_Search(t *testing.T) {
	const title = "Legends of Eisenwald"
	search := func(c *Client, region string) map[string]Product {
		t.Helper()
		found, err := NewHumbleBundle().Search(context.Background(), c, title, region)
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		out := map[string]Product{}
		for _, p := range found {
			if p.DLC || !slices.Equal(p.Platforms, pcPlatforms) {
				t.Errorf("found %+v, want a game for the PC platforms", p)
			}
			out[p.ID] = p
		}
		return out
	}
	recorded, _ := humbleRecorded(t)
	p := search(recorded, "dk")[humblePriced]
	if p.Title != title || p.Price == nil || *p.Price != (Price{Current: 300, Regular: 1999, Currency: "EUR"}) {
		t.Errorf("found %+v, want it at the price of the download", p)
	}
	for id, p := range search(recorded, "us") {
		if p.State != enum.ListingNotInRegion || p.Price != nil {
			t.Errorf("%s in another region = %+v, want it not sold there", id, p)
		}
	}
	for name, change := range map[string][2]string{
		"a book":           {`"platforms":["windows"]`, `"platforms":["pdf","epub"]`},
		"without a price":  {`"displayPrice":{`, `"displayPrice":null,"was":{`},
		"a demo":           {`"title":"Legends of Eisenwald"`, `"title":"Legends of Eisenwald Demo"`},
		"not a store page": {`"url":"/store/legends-of-eisenwald"`, `"url":"/software/legends-of-eisenwald"`},
		"only a Steam key": {`"deliveryMethods":["download","steam"]`, `"deliveryMethods":["steam"]`},
	} {
		if p, ok := search(humbleChanged(t, change[0], change[1]), "dk")[humblePriced]; ok {
			t.Errorf("%s: found %+v", name, p)
		}
	}
	if p := search(humbleChanged(t, `"platforms":["windows"]`, `"platforms":["linux"]`), "dk")[humblePriced]; p.ID == "" {
		t.Error("a download for Linux alone is not found")
	}
}

// TestHumbleBundle_Requests: no request goes to an age check or to the store
// API, which answers with a bot check, and none carries a sign-in.
func TestHumbleBundle_Requests(t *testing.T) {
	rec := replay(t, "humble-bundle")
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "age-gate") || strings.HasPrefix(r.URL.Path, "/store/api") {
			t.Errorf("asked %s", r.URL)
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("a sign-in in the request to %s", r.URL)
		}
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Nexorious") {
			t.Errorf("a request identified itself as %q", ua)
		}
		return rec.RoundTrip(r)
	}))
	pricesByID(t, NewHumbleBundle(), c, []string{humblePriced}, "dk")
	pricesByID(t, NewHumbleBundle(), c, []string{humbleGated}, "dk")
	for _, id := range []string{"", "..", "api/lookup", "ronin/age-gate", "Ronin", "a?b"} {
		if p := pricesByID(t, NewHumbleBundle(), NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
			t.Errorf("asked %s for %q", r.URL, id)
			return answer(http.StatusNotFound, "")(r)
		})), []string{id}, "dk")[id]; p.State != enum.ListingGone {
			t.Errorf("%q = %+v, want it Gone", id, p)
		}
	}
}

// TestHumbleBundle_SearchAction: finding the search action's ID takes up to one
// request per script of the page, so it is kept until Humble no longer knows it.
func TestHumbleBundle_SearchAction(t *testing.T) {
	const page = `<script src="/_next/static/chunks/a.js"></script><script src="/_next/static/chunks/b.js"></script>` +
		`<script>self.__next_f.push([1,"\"page\":{\"country\":\"DK\"}"])</script>`
	current, scripts := "0a", 0
	c := NewClient(Rate{}, noLimit{}, roundTrip(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/_next/static/chunks/a.js":
			scripts++
			return answer(http.StatusOK, `(0,t.createServerReference)("`+current+`",t.callServer,void 0,t.findSourceMapURL,"searchProducts")`)(r)
		case r.URL.Path == "/_next/static/chunks/b.js":
			scripts++
			return answer(http.StatusOK, `(0,t.createServerReference)("ff",t.callServer,void 0,t.findSourceMapURL,"other")`)(r)
		case r.Method == http.MethodGet:
			return answer(http.StatusOK, page)(r)
		case r.Header.Get("Next-Action") != current:
			return answer(http.StatusConflict, "Server Action unavailable.")(r)
		}
		return answer(http.StatusOK, "0:{}\n1:{\"products\":[],\"success\":true}\n")(r)
	}))
	s := NewHumbleBundle()
	search := func(wantScripts int) {
		t.Helper()
		if _, err := s.Search(context.Background(), c, "Hades", "dk"); err != nil {
			t.Fatalf("Search: %v", err)
		}
		if scripts != wantScripts {
			t.Errorf("read %d scripts so far, want %d", scripts, wantScripts)
		}
	}
	search(2)
	search(2)
	current = "0b" // Humble deploys
	search(4)
}
