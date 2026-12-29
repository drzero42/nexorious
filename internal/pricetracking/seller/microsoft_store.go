package seller

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

const (
	microsoftProductsURL = "https://displaycatalog.mp.microsoft.com/v7.0/products"
	microsoftSearchURL   = "https://displaycatalog.mp.microsoft.com/v7.0/productFamilies/Games/products"
	// microsoftStoreURL redirects to the product's page in the visitor's locale.
	microsoftStoreURL = "https://www.microsoft.com/store/productId/"
	microsoftLanguage = "en-us"

	// microsoftSearchLimit is how many products a search asks for, add-ons
	// included.
	microsoftSearchLimit = 25
	// microsoftBatch is how many products one request asks for.
	microsoftBatch = 50

	// The kinds of products that are searched for: games with their editions, and
	// DLC. Currency has another.
	microsoftGame = "Game"
	microsoftDLC  = "Durable"
)

// microsoftPlatforms are the Platforms the Microsoft Store sells for, in the
// order a product's are reported, with the catalogue's names for them.
var microsoftPlatforms = []struct{ name, system, generation string }{
	{name: "pc-windows", system: "Windows.Desktop"},
	{name: "xbox-one", system: "Windows.Xbox", generation: "ConsoleGen8"},
	{name: "xbox-series", system: "Windows.Xbox", generation: "ConsoleGen9"},
}

// microsoftProductID matches a product ID. IGDB also has IDs of another form
// for the Microsoft Store, which its catalogue doesn't know.
var microsoftProductID = regexp.MustCompile(`^[0-9A-Za-z]{12}$`)

// MicrosoftStore is the Microsoft Store as a Seller. A product ID is the
// Store's own, 12 letters and digits.
//
// Its public catalogue lists all of a product's offers, those for members and
// for a trial included. Only the one anybody can buy counts, and its platforms
// are the product's: some games are sold as separate PC and Xbox products.
type MicrosoftStore struct{}

// NewMicrosoftStore returns the Microsoft Store Seller.
func NewMicrosoftStore() *MicrosoftStore { return &MicrosoftStore{} }

// Facts implements Seller. Microsoft publishes no limit for its catalogue; the
// rate is a modest one of our own. A batch of 50 is an answer of about 3 MB.
func (m *MicrosoftStore) Facts() Facts {
	platforms := make([]string, len(microsoftPlatforms))
	for i, p := range microsoftPlatforms {
		platforms[i] = p.name
	}
	return Facts{
		Name: "microsoft-store", Storefront: "microsoft-store", Platforms: platforms, IGDBSource: igdb.SourceMicrosoftStore,
		BatchSize: microsoftBatch, Rate: Rate{PerHour: 600, Burst: 20},
	}
}

type microsoftAvailability struct {
	Actions []string `json:"Actions"`
	// MembersOnly is set on an offer that needs a subscription.
	MembersOnly bool `json:"RemediationRequired"`
	Order       struct {
		Price struct {
			Currency string  `json:"CurrencyCode"`
			List     float64 `json:"ListPrice"`
			MSRP     float64 `json:"MSRP"`
		} `json:"Price"`
	} `json:"OrderManagementData"`
	Conditions struct {
		Client struct {
			Platforms []struct {
				Name string `json:"PlatformName"`
			} `json:"AllowedPlatforms"`
		} `json:"ClientConditions"`
	} `json:"Conditions"`
}

type microsoftProduct struct {
	ID        string `json:"ProductId"`
	Kind      string `json:"ProductKind"`
	Localized []struct {
		Title string `json:"ProductTitle"`
	} `json:"LocalizedProperties"`
	Market []struct {
		Released time.Time `json:"OriginalReleaseDate"`
		Usage    []struct {
			Ratings int `json:"RatingCount"`
		} `json:"UsageData"`
	} `json:"MarketProperties"`
	Properties struct {
		Demo        bool     `json:"IsDemo"`
		Generations []string `json:"XboxConsoleGenCompatible"`
	} `json:"Properties"`
	SKUs []struct {
		// SKU is absent from some entries.
		SKU *struct {
			Properties struct {
				Trial    bool `json:"IsTrial"`
				PreOrder bool `json:"IsPreOrder"`
				// Bundled are the products of a bundle.
				Bundled []struct {
					ID string `json:"BigId"`
				} `json:"BundledSkus"`
			} `json:"Properties"`
		} `json:"Sku"`
		Availabilities []microsoftAvailability `json:"Availabilities"`
	} `json:"DisplaySkuAvailabilities"`
}

// available returns the first availability with action that is neither for
// members nor of a trial, and whether it is a pre-order; nil without one.
func (p microsoftProduct) available(action string) (*microsoftAvailability, bool) {
	for _, s := range p.SKUs {
		if s.SKU == nil || s.SKU.Properties.Trial {
			continue
		}
		for i, a := range s.Availabilities {
			if !a.MembersOnly && slices.Contains(a.Actions, action) {
				return &s.Availabilities[i], s.SKU.Properties.PreOrder
			}
		}
	}
	return nil, false
}

// offer returns the offer anybody can buy the product by.
func (p microsoftProduct) offer() (*microsoftAvailability, bool) { return p.available("Purchase") }

// announced reports whether a product without an offer is still to come. The
// release date alone doesn't say: a game that is out but sold only through its
// editions can have the year 9998 as well. Such a game has been rated.
func (p microsoftProduct) announced() bool {
	future := false
	for _, m := range p.Market {
		future = future || m.Released.After(time.Now())
		for _, u := range m.Usage {
			if u.Ratings > 0 {
				return false
			}
		}
	}
	return future
}

// parts returns the IDs of the products that p is a bundle of, none when it
// isn't one.
func (p microsoftProduct) parts() []string {
	var out []string
	for _, s := range p.SKUs {
		if s.SKU == nil || s.SKU.Properties.Trial {
			continue
		}
		for _, part := range s.SKU.Properties.Bundled {
			if part.ID != "" && !slices.Contains(out, part.ID) {
				out = append(out, part.ID)
			}
		}
	}
	return out
}

// platforms returns the Platforms of a, one of the product's availabilities.
// An Xbox product that names no console generation is for both.
func (p microsoftProduct) platforms(a *microsoftAvailability) []string {
	if a == nil {
		return nil
	}
	allowed := map[string]bool{}
	for _, system := range a.Conditions.Client.Platforms {
		allowed[system.Name] = true
	}
	generations := p.Properties.Generations
	var out []string
	for _, platform := range microsoftPlatforms {
		if allowed[platform.system] && (platform.generation == "" || len(generations) == 0 || slices.Contains(generations, platform.generation)) {
			out = append(out, platform.name)
		}
	}
	return out
}

// dlc returns which of found, products by ID, are DLC. A bundle is a game to the
// catalogue, also one of add-ons only, so what it is a bundle of decides.
func (m *MicrosoftStore) dlc(ctx context.Context, c *Client, found map[string]microsoftProduct, region string) (map[string]bool, error) {
	kinds := make(map[string]string, len(found))
	for id, p := range found {
		kinds[id] = p.Kind
	}
	hasGame := func(parts []string) bool {
		return slices.ContainsFunc(parts, func(id string) bool { return kinds[id] == microsoftGame })
	}
	var ask []string
	for _, id := range slices.Sorted(maps.Keys(found)) {
		parts := found[id].parts()
		if hasGame(parts) {
			continue
		}
		for _, part := range parts {
			if _, known := kinds[part]; !known && !slices.Contains(ask, part) {
				ask = append(ask, part)
			}
		}
	}
	for batch := range slices.Chunk(ask, microsoftBatch) {
		parts, err := m.products(ctx, c, batch, region)
		if err != nil {
			return nil, err
		}
		for id, p := range parts {
			kinds[id] = p.Kind
		}
	}
	out := make(map[string]bool, len(found))
	for id, p := range found {
		parts := p.parts()
		// A part the catalogue doesn't have may be the game.
		unknown := slices.ContainsFunc(parts, func(id string) bool { return kinds[id] == "" })
		out[id] = p.Kind == microsoftDLC || (len(parts) > 0 && !unknown && !hasGame(parts))
	}
	return out, nil
}

// products asks the catalogue for ids in region. One it doesn't know is absent.
func (m *MicrosoftStore) products(ctx context.Context, c *Client, ids []string, region string) (map[string]microsoftProduct, error) {
	var answer struct {
		Products *[]microsoftProduct `json:"Products"`
	}
	q := url.Values{"bigIds": {strings.Join(ids, ",")}, "market": {strings.ToUpper(region)}, "languages": {microsoftLanguage}}
	if err := c.getJSON(ctx, microsoftProductsURL, q, &answer); err != nil {
		return nil, fmt.Errorf("microsoft store: products: %w", err)
	}
	if answer.Products == nil {
		return nil, errors.New("microsoft store: products: no products in the answer")
	}
	out := make(map[string]microsoftProduct, len(*answer.Products))
	for _, p := range *answer.Products {
		out[p.ID] = p
	}
	return out, nil
}

// Prices implements Seller.
func (m *MicrosoftStore) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	var ask []string
	for _, id := range ids {
		if microsoftProductID.MatchString(id) {
			ask = append(ask, strings.ToUpper(id))
		}
	}
	found, err := m.lookUp(ctx, c, ask, region)
	if err != nil {
		return nil, err
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		p, ok := found[strings.ToUpper(id)]
		if !ok {
			p.State = enum.ListingGone
		}
		p.ID = id
		out = append(out, p.Product)
	}
	return out, nil
}

// microsoftResult is a product as looked up, and whether it is a demo.
type microsoftResult struct {
	Product
	demo bool
}

// lookUp returns the products of ids, as sold in region, by ID. One the Store
// doesn't know is absent.
func (m *MicrosoftStore) lookUp(ctx context.Context, c *Client, ids []string, region string) (map[string]microsoftResult, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	found, err := m.products(ctx, c, ids, region)
	if err != nil {
		return nil, err
	}
	elsewhere, err := m.elsewhere(ctx, c, ids, found, region)
	if err != nil {
		return nil, err
	}
	dlc, err := m.dlc(ctx, c, found, region)
	if err != nil {
		return nil, err
	}
	out := make(map[string]microsoftResult, len(found))
	for id, p := range found {
		result := microsoftResult{Product: p.product(elsewhere[id]), demo: p.Properties.Demo}
		result.DLC = dlc[id]
		out[id] = result
	}
	return out, nil
}

// elsewhere asks another country for the released products that have no offer
// in region.
func (m *MicrosoftStore) elsewhere(ctx context.Context, c *Client, ids []string, found map[string]microsoftProduct, region string) (map[string]microsoftProduct, error) {
	var ask []string
	for _, id := range ids {
		p, ok := found[id]
		if !ok {
			continue
		}
		if offer, _ := p.offer(); offer == nil && !p.announced() {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return nil, nil
	}
	return m.products(ctx, c, ask, otherRegion(region))
}

// product turns p into a Product. other is the product in another
// country, where it was asked for there.
func (p microsoftProduct) product(other microsoftProduct) Product {
	out := Product{ID: p.ID, URL: microsoftStoreURL + p.ID}
	if len(p.Localized) > 0 {
		out.Title = strings.TrimSpace(p.Localized[0].Title)
	}
	offer, preOrder := p.offer()
	if offer == nil {
		otherOffer, _ := other.offer()
		switch {
		case p.announced():
			// Its page is shown on the platforms it is announced for.
			shown, _ := p.available("Browse")
			out.State, out.Platforms = enum.ListingNotReleased, p.platforms(shown)
		case otherOffer != nil:
			out.State, out.Platforms = enum.ListingNotInRegion, other.platforms(otherOffer)
		default:
			out.State = enum.ListingGone
		}
		return out
	}
	price := offer.Order.Price
	current, regular := hundredths(price.List), hundredths(price.MSRP)
	out.Platforms = p.platforms(offer)
	out.Price = &Price{Current: current, Regular: max(current, regular), Currency: price.Currency}
	switch {
	case preOrder:
		out.State = enum.ListingNotReleased
	case current == 0:
		out.State = enum.ListingFree
	default:
		out.State = enum.ListingPriced
	}
	return out
}

func hundredths(amount float64) int64 { return int64(math.Round(amount * 100)) }

// Search implements Seller. The search answers without prices, so what it
// finds is then asked for by ID. A demo is a game to the search, and left out
// here: it would pass for the game itself at no cost.
func (m *MicrosoftStore) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	var answer struct {
		Products []struct {
			ID   string `json:"ProductId"`
			Kind string `json:"ProductKind"`
		} `json:"Products"`
	}
	q := url.Values{
		"query": {title}, "market": {strings.ToUpper(region)}, "languages": {microsoftLanguage},
		"$top": {strconv.Itoa(microsoftSearchLimit)},
	}
	if err := c.getJSON(ctx, microsoftSearchURL, q, &answer); err != nil {
		return nil, fmt.Errorf("microsoft store: search: %w", err)
	}
	var ids []string
	for _, p := range answer.Products {
		if (p.Kind == microsoftGame || p.Kind == microsoftDLC) && !slices.Contains(ids, p.ID) {
			ids = append(ids, p.ID)
		}
	}
	found, err := m.lookUp(ctx, c, ids, region)
	if err != nil {
		return nil, err
	}
	var out []Product
	for _, id := range ids {
		if p, ok := found[id]; ok && !p.demo {
			out = append(out, p.Product)
		}
	}
	return out, nil
}
