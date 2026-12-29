package seller

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	epicStoreURL = "https://store.epicgames.com/en-US/"
	// epicSearchLimit is how many offers a search reads: what one request gives.
	epicSearchLimit = 40
)

// epicWanted are the categories searched: games with their editions, bundles of
// games, and DLC. An offer's type doesn't tell: Fortnite's is OTHERS.
var epicWanted = append([]string{"addons/durable"}, epicGames...)

// epicGames are those of epicWanted that are not DLC.
var epicGames = []string{"games/edition", "bundles/games"}

// epicUnwanted are the categories, with those below them, of what is not a
// product though it can be in one of epicWanted too: soundtracks and artbooks,
// subscriptions, currency, demos, and what the store hides.
var epicUnwanted = []string{"digitalextras", "subscription", "addons/consumable", "games/demo", "spthidden"}

// epicWholeUnits are the currencies whose amounts are not in hundredths.
var epicWholeUnits = []string{"JPY", "KRW", "VND"}

var (
	// epicProductID matches a product ID: an offer's namespace and its id.
	epicProductID = regexp.MustCompile(`^[0-9A-Za-z]+/[0-9a-f]{32}$`)
	epicCountry   = regexp.MustCompile(`\b[A-Z]{2}\b`)
)

// EpicGamesStore is the Epic Games Store as a Seller, through go-epicgames
// and without a sign-in. A product ID is an offer's namespace and id,
// "min/2ae6edb2223c4f8c97e9839b5b6497bb": the store finds an offer by both.
//
// The store answers only its own launcher, so the requests name that (ADR
// 0023).
type EpicGamesStore struct {
	now func() time.Time
}

// NewEpicGamesStore returns the Epic Games Store Seller.
func NewEpicGamesStore() *EpicGamesStore { return &EpicGamesStore{now: time.Now} }

// Facts implements Seller. IGDB has an offer's id without its namespace, which
// is not enough to look it up. Epic publishes no limit; the rate is a modest one
// of our own. A full batch takes two requests.
func (s *EpicGamesStore) Facts() Facts {
	return Facts{
		Name: "epic-games-store", Storefront: "epic-games-store", Platforms: pcPlatforms,
		BatchSize: 50, Rate: Rate{PerHour: 600, Burst: 20},
	}
}

// epicClient returns go-epicgames making its requests through c, whose rate
// limit is the only wait.
func epicClient(c *Client) (*epicgames.Client, error) {
	return epicgames.New(c.libraryHTTP(),
		epicgames.WithPace(epicgames.ServiceStore, 0), epicgames.WithRateLimitPatience(0))
}

// askEpic returns what ask does, asked once more after a partial answer: Epic
// now and then fails for one field of one offer.
func askEpic[T any](ask func() (T, error)) (T, error) {
	got, err := ask()
	if errors.Is(err, epicgames.ErrPartial) {
		return ask()
	}
	return got, err
}

// Search implements Seller.
func (s *EpicGamesStore) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	epic, err := epicClient(c)
	if err != nil {
		return nil, fmt.Errorf("epic games store: %w", err)
	}
	offers, err := askEpic(func() ([]epicgames.StoreOffer, error) {
		return epic.StoreSearch(ctx, epicgames.SignIn{}, epicgames.StoreSearchParams{
			Keywords: title, Country: strings.ToUpper(region), Category: strings.Join(epicWanted, "|"), Details: true,
		}, epicSearchLimit)
	})
	if err != nil {
		return nil, fmt.Errorf("epic games store: search: %w", err)
	}
	var out []Product
	for _, o := range offers {
		// What has no page is not offered to the public.
		if !epicSells(o) || epicPage(o) == "" {
			continue
		}
		p, err := s.product(o, region)
		if err != nil {
			return nil, fmt.Errorf("epic games store: search: %w", err)
		}
		if p.State != enum.ListingGone {
			out = append(out, p)
		}
	}
	return out, nil
}

// Prices implements Seller.
func (s *EpicGamesStore) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	epic, err := epicClient(c)
	if err != nil {
		return nil, fmt.Errorf("epic games store: %w", err)
	}
	refs := map[string]epicgames.OfferRef{}
	var asked []epicgames.OfferRef
	for _, id := range ids {
		if _, twice := refs[id]; twice || !epicProductID.MatchString(id) {
			continue
		}
		namespace, offer, _ := strings.Cut(id, "/")
		refs[id] = epicgames.OfferRef{Namespace: namespace, ID: offer}
		asked = append(asked, refs[id])
	}
	offers, err := askEpic(func() (map[epicgames.OfferRef]*epicgames.StoreOffer, error) {
		return epic.StoreOffers(ctx, epicgames.SignIn{}, strings.ToUpper(region), asked)
	})
	if err != nil {
		return nil, fmt.Errorf("epic games store: prices: %w", err)
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		ref, readable := refs[id]
		if !readable {
			out = append(out, Product{ID: id, State: enum.ListingGone})
			continue
		}
		o, answered := offers[ref]
		if !answered {
			return nil, fmt.Errorf("epic games store: prices: no answer for %s", id)
		}
		p := Product{ID: id, State: enum.ListingGone}
		if o != nil {
			if p, err = s.product(*o, region); err != nil {
				return nil, fmt.Errorf("epic games store: prices: %w", err)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// product returns o as a Product in region. Epic quotes a price for whatever
// it knows, also for what can't be bought, so the state comes first.
func (s *EpicGamesStore) product(o epicgames.StoreOffer, region string) (Product, error) {
	out := Product{ID: o.Namespace + "/" + o.ID, Title: o.Title, Platforms: pcPlatforms, DLC: !epicIn(o, epicGames)}
	if slug := epicPage(o); slug != "" {
		out.URL = epicStoreURL + "p/" + url.PathEscape(slug)
	} else {
		out.URL = epicStoreURL + "browse?q=" + strings.ReplaceAll(url.QueryEscape(o.Title), "+", "%20")
	}
	now := s.now()
	future := func(t *time.Time) bool { return t != nil && t.After(now) }
	switch {
	case o.Status != "ACTIVE" || o.IsCodeRedemptionOnly || (o.ExpiryDate != nil && !future(o.ExpiryDate)):
		out.State = enum.ListingGone
		return out, nil
	case !epicSoldIn(o, region):
		out.State = enum.ListingNotInRegion
		return out, nil
	case future(o.EffectiveDate):
		// Not for sale yet: its price is a placeholder.
		out.State = enum.ListingNotReleased
		return out, nil
	}
	if o.Price == nil {
		return Product{}, errors.New(out.ID + " is for sale without a price")
	}
	total := o.Price.TotalPrice
	price := Price{Current: total.DiscountPrice, Regular: max(total.OriginalPrice, total.DiscountPrice), Currency: total.CurrencyCode}
	if slices.Contains(epicWholeUnits, price.Currency) {
		price.Current, price.Regular = price.Current*100, price.Regular*100
	}
	switch {
	case future(o.ReleaseDate):
		out.State = enum.ListingNotReleased
		if price.Regular == 0 {
			return out, nil
		}
	case price.Current == 0:
		out.State = enum.ListingFree
	default:
		out.State = enum.ListingPriced
	}
	out.Price = &price
	return out, nil
}

// epicSells reports whether o is a game, an edition or bundle of games, or a
// DLC. A soundtrack or artbook can be filed as DLC alone.
func epicSells(o epicgames.StoreOffer) bool {
	return epicIn(o, epicWanted) && !epicIn(o, epicUnwanted) && (epicIn(o, epicGames) || !extraTitle.MatchString(o.Title))
}

// epicIn reports whether o is in one of categories, or in one below them.
func epicIn(o epicgames.StoreOffer, categories []string) bool {
	return slices.ContainsFunc(o.Categories, func(c epicgames.Category) bool {
		return slices.ContainsFunc(categories, func(category string) bool {
			return c.Path == category || strings.HasPrefix(c.Path, category+"/")
		})
	})
}

// epicPage returns the slug of o's page in the store, empty when it has none.
func epicPage(o epicgames.StoreOffer) string {
	for _, page := range o.OfferMappings {
		if page.PageSlug != "" {
			return page.PageSlug
		}
	}
	return ""
}

// epicSoldIn reports whether o may be sold in region. Epic names the countries
// it may not be sold in, or the only ones it may, in free text such as "KR,CN",
// "AR, BY, RU", "[]" and "{}".
func epicSoldIn(o epicgames.StoreOffer, region string) bool {
	country := strings.ToUpper(region)
	for _, a := range o.CustomAttributes {
		countries := epicCountry.FindAllString(a.Value, -1)
		switch a.Key {
		case "com.epicgames.app.blacklist":
			if slices.Contains(countries, country) {
				return false
			}
		case "com.epicgames.app.whitelist":
			if len(countries) > 0 && !slices.Contains(countries, country) {
				return false
			}
		}
	}
	return true
}
