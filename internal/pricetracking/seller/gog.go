package seller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

const (
	gogProductURL = "https://api.gog.com/v2/games/"
	gogPricesURL  = "https://api.gog.com/products/prices"
	gogCatalogURL = "https://catalog.gog.com/v1/catalog"

	// gogSearchLimit is how many products a search returns.
	gogSearchLimit = 20
	// gogParallel is how many products are asked for at once.
	gogParallel = 4

	// What GOG calls a product that is DLC, and one that is several others.
	gogDLC  = "DLC"
	gogPack = "PACK"
)

// gogExtra reports whether the product titled title is a demo, a soundtrack or
// an artbook. GOG files a demo as a game, and the others as DLC.
func gogExtra(title string, dlc bool) bool {
	return demoTitle.MatchString(title) || (dlc && extraTitle.MatchString(title))
}

// GOG is GOG as a Seller. A product ID is GOG's numeric one.
//
// Its prices come many at a time and leave out a product without one; each
// product's own answer says why. GOG also quotes a price for a product its
// catalogue hides in a region, and nothing it answers by product ID says so:
// such a product is reported as priced.
type GOG struct{}

// NewGOG returns the GOG Seller.
func NewGOG() *GOG { return &GOG{} }

// Facts implements Seller. GOG allows 200 requests an hour per IP address to
// its products API; its games and catalogue APIs have no limit.
func (g *GOG) Facts() Facts {
	return Facts{
		Name: "gog", Storefront: "gog", Platforms: pcPlatforms, IGDBSource: igdb.SourceGOG,
		BatchSize: 100, Rate: Rate{PerHour: 150, Burst: 50, PathPrefix: "/products/"},
	}
}

// Prices implements Seller.
func (g *GOG) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	products := make([]Product, len(ids))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(gogParallel)
	for i, id := range ids {
		group.Go(func() error {
			p, err := g.product(groupCtx, c, id)
			products[i] = p
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if err := g.setPrices(ctx, c, products, region); err != nil {
		return nil, err
	}
	return products, nil
}

type gogLink struct {
	Href string `json:"href"`
}

// gogProduct is GOG's own answer for a product.
type gogProduct struct {
	ReleaseStatus string `json:"releaseStatus"`
	Links         struct {
		Store gogLink `json:"store"`
		// Includes are the products of a pack, Requires those needed to play it.
		Includes []gogLink `json:"includesGames"`
		Requires []gogLink `json:"requiresGames"`
	} `json:"_links"`
	Embedded struct {
		Type    string `json:"productType"`
		Product struct {
			ID       uint64 `json:"id"`
			Title    string `json:"title"`
			Preorder bool   `json:"isPreorder"`
		} `json:"product"`
	} `json:"_embedded"`
}

// ask asks for one product. It is errNotFound when GOG doesn't have it.
func (g *GOG) ask(ctx context.Context, c *Client, id string) (gogProduct, error) {
	var answer gogProduct
	if err := c.getJSON(ctx, gogProductURL+id, nil, &answer); err != nil {
		return gogProduct{}, fmt.Errorf("gog: product %s: %w", id, err)
	}
	if answer.Embedded.Product.ID == 0 {
		return gogProduct{}, fmt.Errorf("gog: product %s: no product in the answer", id)
	}
	return answer, nil
}

// isDLC reports whether p is DLC. GOG files an expansion pass as a pack, as it
// does a set with the game: it is DLC when it needs another product, or when all
// it includes is DLC.
func (g *GOG) isDLC(ctx context.Context, c *Client, p gogProduct) (bool, error) {
	if p.Embedded.Type != gogPack {
		return p.Embedded.Type == gogDLC, nil
	}
	if len(p.Links.Requires) > 0 {
		return true, nil
	}
	for _, link := range p.Links.Includes {
		u, err := url.Parse(link.Href)
		if err != nil {
			return false, fmt.Errorf("gog: read a product of a pack: %w", err)
		}
		part, err := g.ask(ctx, c, path.Base(u.Path))
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if part.Embedded.Type != gogDLC {
			return false, nil
		}
	}
	return len(p.Links.Includes) > 0, nil
}

// product asks for one product. Its state is ListingPriced when it is for
// sale; whether it is in a region, its price says.
func (g *GOG) product(ctx context.Context, c *Client, id string) (Product, error) {
	gone := Product{ID: id, State: enum.ListingGone}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return gone, nil
	}
	answer, err := g.ask(ctx, c, id)
	if errors.Is(err, errNotFound) {
		return gone, nil
	}
	if err != nil {
		return Product{}, err
	}
	dlc, err := g.isDLC(ctx, c, answer)
	if err != nil {
		return Product{}, err
	}
	title := answer.Embedded.Product.Title
	p := Product{
		ID: id, Title: title, URL: answer.Links.Store.Href, Platforms: pcPlatforms,
		DLC: dlc, Extra: gogExtra(title, dlc), State: enum.ListingPriced,
	}
	switch {
	case answer.ReleaseStatus == "unavailable":
		p.State = enum.ListingGone
	case answer.ReleaseStatus == "coming-soon", answer.Embedded.Product.Preorder:
		p.State = enum.ListingNotReleased
	}
	return p, nil
}

// setPrices adds the prices in region to the products that aren't Gone. One
// that is out and has no price isn't sold there.
func (g *GOG) setPrices(ctx context.Context, c *Client, products []Product, region string) error {
	var ids []string
	for _, p := range products {
		if p.State != enum.ListingGone {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	prices, err := g.prices(ctx, c, ids, region)
	if err != nil {
		return err
	}
	for i := range products {
		p := &products[i]
		if p.State == enum.ListingGone {
			continue
		}
		price, ok := prices[p.ID]
		switch {
		case ok:
			p.Price = &price
			if p.State == enum.ListingPriced && price.Current == 0 {
				p.State = enum.ListingFree
			}
		case p.State != enum.ListingNotReleased:
			p.State = enum.ListingNotInRegion
		}
	}
	return nil
}

// prices returns the price of each of ids that has one in region, in the
// region's own currency, which GOG lists first.
func (g *GOG) prices(ctx context.Context, c *Client, ids []string, region string) (map[string]Price, error) {
	var answer struct {
		Embedded *struct {
			Items []struct {
				Embedded struct {
					Prices []struct {
						Base  string `json:"basePrice"`
						Final string `json:"finalPrice"`
					} `json:"prices"`
					Product struct {
						ID uint64 `json:"id"`
					} `json:"product"`
				} `json:"_embedded"`
			} `json:"items"`
		} `json:"_embedded"`
	}
	q := url.Values{"ids": {strings.Join(ids, ",")}, "countryCode": {strings.ToUpper(region)}}
	err := c.getJSON(ctx, gogPricesURL, q, &answer)
	if noGOGPrice(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gog: prices: %w", err)
	}
	if answer.Embedded == nil {
		return nil, errors.New("gog: prices: no prices in the answer")
	}
	out := map[string]Price{}
	for _, item := range answer.Embedded.Items {
		if len(item.Embedded.Prices) == 0 {
			continue
		}
		own := item.Embedded.Prices[0]
		final, currency, err := parseGOGPrice(own.Final)
		if err != nil {
			return nil, err
		}
		base, _, err := parseGOGPrice(own.Base)
		if err != nil {
			return nil, err
		}
		out[strconv.FormatUint(item.Embedded.Product.ID, 10)] = Price{Current: final, Regular: max(final, base), Currency: currency}
	}
	return out, nil
}

// noGOGPrice reports whether err is GOG's answer to a request for the price of
// one product that has none. Among several, it leaves the product out.
func noGOGPrice(err error) bool {
	var status *statusError
	if !errors.As(err, &status) || status.status != http.StatusBadRequest {
		return false
	}
	var answer struct {
		Reason string `json:"reason"`
	}
	return json.Unmarshal(status.body, &answer) == nil && answer.Reason == "PRICES_NOT_FOUND"
}

// parseGOGPrice reads a price such as "5950 DKK": hundredths and a currency.
func parseGOGPrice(s string) (int64, string, error) {
	amount, currency, _ := strings.Cut(s, " ")
	n, err := strconv.ParseInt(amount, 10, 64)
	if err != nil || len(currency) != 3 {
		return 0, "", fmt.Errorf("gog: prices: unreadable price %q", s)
	}
	return n, currency, nil
}

// Search implements Seller. The catalogue lists editions as products of their
// own. It doesn't say what a pack includes, so each pack is asked for apart.
func (g *GOG) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	var answer struct {
		Products []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Type  string `json:"productType"`
			State string `json:"productState"`
			URL   string `json:"storeLink"`
		} `json:"products"`
	}
	q := url.Values{
		"query": {"like:" + title}, "countryCode": {strings.ToUpper(region)},
		"locale": {"en-US"}, "limit": {strconv.Itoa(gogSearchLimit)},
	}
	if err := c.getJSON(ctx, gogCatalogURL, q, &answer); err != nil {
		return nil, fmt.Errorf("gog: search: %w", err)
	}
	var out []Product
	var packs []int
	for _, found := range answer.Products {
		dlc := strings.EqualFold(found.Type, gogDLC)
		if gogExtra(found.Title, dlc) {
			continue
		}
		p := Product{ID: found.ID, Title: found.Title, URL: found.URL, Platforms: pcPlatforms, DLC: dlc, State: enum.ListingPriced}
		if found.State == "coming-soon" || found.State == "preorder" {
			p.State = enum.ListingNotReleased
		}
		if strings.EqualFold(found.Type, gogPack) {
			packs = append(packs, len(out))
		}
		out = append(out, p)
	}
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(gogParallel)
	for _, i := range packs {
		group.Go(func() error {
			pack, err := g.ask(groupCtx, c, out[i].ID)
			if errors.Is(err, errNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			out[i].DLC, err = g.isDLC(groupCtx, c, pack)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if err := g.setPrices(ctx, c, out, region); err != nil {
		return nil, err
	}
	return out, nil
}
