package seller

import (
	"cmp"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

// known are products of one Seller whose state was known when its answers
// were recorded.
type known struct {
	region string
	// search finds title among the products of a title search.
	search, title string
	priced        string
	// free is empty for a Seller that had no free product to record.
	free string
	// unreleased and gone are empty for a Seller that can't tell: one that
	// doesn't mark a pre-order, or answers for a withdrawn product as for one
	// it never had.
	unreleased string
	gone       string
	unknown    string
	// restricted isn't sold in restrictedIn; empty for a Seller that can't
	// tell.
	restricted, restrictedIn string
	// dlcSearch finds the DLC dlc and its game; empty for a Seller that can't
	// tell DLC.
	dlcSearch, dlc, game string
	// userAgent is what its requests' User-Agent starts with; empty for
	// Nexorious.
	userAgent string
}

// contract lists what every registered Seller is tested with.
var contract = map[string]known{
	"steam": {
		region: "dk", search: "Hades II", title: "Hades II",
		priced: "1145350", free: "570", unreleased: "5850630", gone: "12120", unknown: "999999999",
		restricted: "213670", restrictedIn: "jp",
		dlcSearch: "ELDEN RING", dlc: "2778580", game: "1245620",
	},
	"gog": {
		region: "dk", search: "The Witcher 3", title: "The Witcher 3 REDkit",
		priced: "1207658924", free: "1441199941", unreleased: "1179418179", gone: "1", unknown: "99999999999",
		dlcSearch: "Cyberpunk 2077", dlc: "1256837418", game: "2093619782",
	},
	"microsoft-store": {
		region: "dk", search: "Resident Evil Village", title: "Resident Evil Village Gold Edition",
		priced: "9N2S04LGXXH4", free: "9MWBFDRGH1SW", unreleased: "9P4P8HDVHH2J", gone: "9P60KL3MHCNH", unknown: "ZZZZZZZZZZZZ",
		restricted: "9NGN7D8GJN02", restrictedIn: "dk",
		dlcSearch: "Resident Evil Village", dlc: "9MVVXX20B1N7", game: "9N2S04LGXXH4",
	},
	"nintendo-eshop": {
		region: "dk", search: "Hades II", title: "Hades II",
		priced: "70010000036786", free: "70010000000458", unreleased: "70010000126832", gone: "70010000035704", unknown: "70019999999999",
		restricted: "70010000063714", restrictedIn: "dk",
		dlcSearch: "Dead Cells", dlc: "70050000036095", game: "70010000007705",
	},
	"playstation-store": {
		region: "dk", search: "Elden Ring", title: "ELDEN RING",
		priced:     "10000237/EP0001-PPSA01490_00-GAME000000000000",
		free:       "228748/EP1464-PPSA01923_00-FNBNDL0000000000",
		unreleased: "10018084/EP0082-PPSA37334_00-0230363907481835",
		gone:       "234567/EP4497-CUSA18278_00-00000000000000N2",
		unknown:    "99999999/EP0000-CUSA00000_00-0000000000000000",
		restricted: "10002684/EP9000-PPSA21567_00-0000000000000000", restrictedIn: "us",
		dlcSearch: "Elden Ring", dlc: "addon/EP0700-PPSA04609_00-ELDENRINGDLC0000", game: "10000333/EP0700-PPSA04609_00-ELDENRING0000000",
	},
	"epic-games-store": {
		region: "dk", search: "Hades II", title: "Hades II",
		priced:     "min/2ae6edb2223c4f8c97e9839b5b6497bb",
		free:       "fn/09176f4ff7564bbbb499bbe20bd6348f",
		unreleased: "a5b2e2249c8f4d059785a9adf91fc479/87085ffb434c46afa60463396b1a4794",
		gone:       "3208641686484e5cae750ab29727127d/0791d6a1f29946e2b14da1410ec098cc",
		unknown:    "min/ffffffffffffffffffffffffffffffff",
		restricted: "catnip/0542c7901aaf4841b75f0446af309feb", restrictedIn: "sa",
		dlcSearch: "Borderlands 3", dlc: "catnip/ed52fde47c0e4b198cbf388c8a1807b3", game: "catnip/dd845909e1504c048c14499eab60ec62",
		userAgent: "EpicGamesLauncher/",
	},
	"itch-io": {
		region: "dk", search: "A Short Hike", title: "A Short Hike",
		priced: "adamgryu/a-short-hike", free: "hempuli/baba-is-you", unknown: "hempuli/nope-not-here",
	},
	// Humble has no free product and no pre-order of a download with a price.
	"humble-bundle": {
		region: "dk", search: "Legends of Eisenwald", title: "Legends of Eisenwald",
		priced: "legends-of-eisenwald", gone: "pivvot", unknown: "nope-not-here-xyz",
		restricted: "legends-of-eisenwald", restrictedIn: "us",
	},
	// Its search for the title was not recorded, as Humble answered that one with a
	// bot check: the answer is the Steam keys of the recorded search for downloads.
	"humble-bundle-steam": {
		region: "dk", search: "Legends of Eisenwald", title: "Legends of Eisenwald",
		priced: "legends-of-eisenwald", free: "back-then", gone: "pivvot", unknown: "nope-not-here-xyz",
		restricted: "legends-of-eisenwald", restrictedIn: "us",
	},
}

type noLimit struct{}

func (noLimit) Wait(context.Context) error { return nil }

// TestSellerContract is what internal/pricetracking relies on from every
// Seller, whatever its API looks like.
func TestSellerContract(t *testing.T) {
	for _, s := range All() {
		facts := s.Facts()
		t.Run(facts.Name, func(t *testing.T) {
			k, ok := contract[facts.Name]
			if !ok {
				t.Fatal("the Seller has no recorded products in contract")
			}
			if facts.Storefront == "" || facts.BatchSize < 1 || facts.Rate.PerHour < 1 || facts.Rate.Burst < 1 {
				t.Errorf("facts = %+v, want a storefront, a batch size and a rate", facts)
			}
			if own := facts.Name == facts.Storefront; own != (facts.DisplayName == "") {
				t.Errorf("facts = %+v, want a display name for a key seller only", facts)
			}
			if facts.RateOf != "" && !slices.ContainsFunc(All(), func(o Seller) bool {
				return o.Facts().Name == facts.RateOf && o.Facts().RateOf == "" && o.Facts().Rate == facts.Rate
			}) {
				t.Errorf("facts = %+v, want the rate of the Seller it shares it with", facts)
			}
			if len(facts.Platforms) == 0 {
				t.Error("the Seller sells for no Platform")
			}
			rec := replay(t, facts.Name)
			c := NewClient(facts.Rate, noLimit{}, rec)

			states := map[string]enum.ListingState{
				k.priced: enum.ListingPriced, k.free: enum.ListingFree, k.unreleased: enum.ListingNotReleased,
				k.gone: enum.ListingGone, k.unknown: enum.ListingGone,
			}
			delete(states, "")
			ids := []string{k.priced, k.free, k.unreleased, k.gone, k.unknown}
			ids = slices.DeleteFunc(ids, func(id string) bool { return id == "" })
			got := pricesByID(t, s, c, ids, k.region)
			for id, want := range states {
				p, ok := got[id]
				if !ok {
					t.Errorf("%s: no answer", id)
					continue
				}
				if p.State != want {
					t.Errorf("%s: state = %q, want %q", id, p.State, want)
				}
				checkProduct(t, facts, p, id == k.unknown)
				// GOG answers for one product otherwise than for several.
				if alone := pricesByID(t, s, c, []string{id}, k.region)[id]; alone.State != want {
					t.Errorf("%s asked for alone: state = %q, want %q", id, alone.State, want)
				}
			}

			if k.restricted != "" {
				p := pricesByID(t, s, c, []string{k.restricted}, k.restrictedIn)[k.restricted]
				if p.State != enum.ListingNotInRegion {
					t.Errorf("%s in %s: state = %q, want %q", k.restricted, k.restrictedIn, p.State, enum.ListingNotInRegion)
				}
			}

			found, err := s.Search(context.Background(), c, k.search, k.region)
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			seen := map[string]bool{}
			hit := false
			for _, p := range found {
				if seen[p.ID] {
					t.Errorf("search lists %s twice", p.ID)
				}
				seen[p.ID] = true
				hit = hit || p.Title == k.title
				checkProduct(t, facts, p, false)
			}
			if !hit {
				t.Errorf("search for %q does not find %q in %+v", k.search, k.title, found)
			}

			if k.dlcSearch != "" {
				checkDLC(t, s, c, k)
			}

			for _, ua := range rec.userAgent {
				if !strings.HasPrefix(ua, cmp.Or(k.userAgent, "Nexorious")) {
					t.Errorf("a request identified itself as %q", ua)
				}
			}
		})
	}
}

// checkDLC checks that s tells k's DLC from its game, by its ID and in a search.
func checkDLC(t *testing.T, s Seller, c *Client, k known) {
	t.Helper()
	got := pricesByID(t, s, c, []string{k.dlc, k.game}, k.region)
	for id, isDLC := range map[string]bool{k.dlc: true, k.game: false} {
		if p := got[id]; p.State != enum.ListingPriced || p.DLC != isDLC {
			t.Errorf("%s = %+v, want it priced, DLC: %v", id, p, isDLC)
		}
		checkProduct(t, s.Facts(), got[id], false)
	}
	found, err := s.Search(context.Background(), c, k.dlcSearch, k.region)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	for _, id := range []string{k.dlc, k.game} {
		i := slices.IndexFunc(found, func(p Product) bool { return p.ID == id })
		if i < 0 {
			t.Errorf("search for %q does not find %s in %+v", k.dlcSearch, id, found)
		} else if found[i].DLC != got[id].DLC || found[i].Title != got[id].Title {
			t.Errorf("search found %+v, but its price is of %+v", found[i], got[id])
		}
	}
}

// TestSellerContract_NoAnswer: a Seller that fails is an error, never a
// product that looks Gone.
func TestSellerContract_NoAnswer(t *testing.T) {
	answers := map[string]roundTrip{
		"server error":  answer(http.StatusInternalServerError, "{}"),
		"rate limited":  answer(http.StatusTooManyRequests, "{}"),
		"bot check":     answer(http.StatusOK, "<html>are you a robot?</html>"),
		"empty object":  answer(http.StatusOK, "{}"),
		"network error": func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF },
	}
	for _, s := range All() {
		facts := s.Facts()
		for name, rt := range answers {
			t.Run(facts.Name+"/"+name, func(t *testing.T) {
				c := NewClient(facts.Rate, noLimit{}, rt)
				got, err := s.Prices(context.Background(), c, []string{contract[facts.Name].priced}, "dk")
				if err == nil {
					t.Errorf("Prices = %+v, want an error", got)
				}
				if name == "empty object" {
					return // a search may find nothing
				}
				if found, err := s.Search(context.Background(), c, "Hades", "dk"); err == nil {
					t.Errorf("Search = %+v, want an error", found)
				}
			})
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
}

func pricesByID(t *testing.T, s Seller, c *Client, ids []string, region string) map[string]Product {
	t.Helper()
	products, err := s.Prices(context.Background(), c, ids, region)
	if err != nil {
		t.Fatalf("Prices: %v", err)
	}
	out := map[string]Product{}
	for _, p := range products {
		out[p.ID] = p
	}
	return out
}

// checkProduct checks that a product's price fits its state, and its Platforms
// what its Seller sells for.
func checkProduct(t *testing.T, facts Facts, p Product, unknown bool) {
	t.Helper()
	if p.State != enum.ListingGone && len(p.Platforms) == 0 {
		t.Errorf("%s: can be bought, but for no Platform", p.ID)
	}
	for _, platform := range p.Platforms {
		if !slices.Contains(facts.Platforms, platform) {
			t.Errorf("%s: for %s, which the Seller says it doesn't sell for", p.ID, platform)
		}
	}
	if !unknown && (p.Title == "" || !strings.HasPrefix(p.URL, "https://")) {
		t.Errorf("%s: title %q, URL %q, want both", p.ID, p.Title, p.URL)
	}
	switch p.State {
	case enum.ListingPriced:
		if p.Price == nil || p.Price.Current <= 0 || p.Price.Regular < p.Price.Current || len(p.Price.Currency) != 3 {
			t.Errorf("%s: price = %+v, want a price no higher than the regular one, with its currency", p.ID, p.Price)
		}
	case enum.ListingFree:
		if p.Price != nil && p.Price.Current != 0 {
			t.Errorf("%s: a free product costs %+v", p.ID, p.Price)
		}
	case enum.ListingNotReleased:
	case enum.ListingNotInRegion, enum.ListingGone:
		if p.Price != nil {
			t.Errorf("%s: %s with a price %+v", p.ID, p.State, p.Price)
		}
	default:
		t.Errorf("%s: unknown state %q", p.ID, p.State)
	}
}
