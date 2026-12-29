package seller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/html"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	humbleURL       = "https://www.humblebundle.com"
	humbleStorePath = "/store"
	humbleSearchURL = humbleURL + "/search"

	// humbleDownload is the delivery method of what redeems on Humble Bundle
	// itself; the others are keys for other stores.
	humbleDownload = "download"
	humblePreorder = "preorder"

	// humbleSearchLimit is how many products a search by title asks for.
	humbleSearchLimit = 40
	// humbleNameLimit is how many are asked for to find one by its name. A name
	// of one word is a word search, which finds many.
	humbleNameLimit = 1000
)

var (
	humbleSystems = []string{"windows", "mac", "linux"}

	// humbleID is the name in the address of a product's page.
	humbleID     = regexp.MustCompile(`^[a-z0-9-]+$`)
	humbleScript = regexp.MustCompile(`^/_next/static/chunks/[A-Za-z0-9_.~-]+\.js$`)
	// humbleSearchAction finds the ID of the site's search among its scripts, as
	// library sync finds the one of the library.
	humbleSearchAction = regexp.MustCompile(`createServerReference\)\("([0-9a-f]+)",[^"]*"searchProducts"`)
	humbleCountry      = regexp.MustCompile(`^[A-Z]{2}$`)
)

// HumbleBundle is Humble Bundle as a Seller of the products it delivers as a
// download. A product ID is the name in its page's address,
// "legends-of-eisenwald".
//
// Humble prices a request for the country it comes from, which its pages name,
// so only a deal region that is the server's own country has prices; nothing is
// sold in any other. A product is priced from its page, or by the site's search
// when the page is behind the age check, which is never requested (ADR 0023).
// Humble marks few of its DLC, and only on their pages, so none is reported as
// DLC. Nor is a soundtrack reported as an extra: its title doesn't tell it from
// a set with the game.
type HumbleBundle struct {
	mu sync.Mutex
	// action is the ID of the site's search, empty until it is found.
	action string
}

// NewHumbleBundle returns the Humble Bundle Seller.
func NewHumbleBundle() *HumbleBundle { return &HumbleBundle{} }

// Facts implements Seller. Humble publishes no rate limit; the rate is a modest
// one of our own, at most 600 requests in any hour, with room for the search
// that has to look through the site's scripts, some 35 requests. IGDB has no IDs
// of Humble's products.
func (h *HumbleBundle) Facts() Facts {
	return Facts{
		Name: "humble-bundle", Storefront: "humble-bundle", Platforms: pcPlatforms,
		BatchSize: 1, Rate: Rate{PerHour: 540, Burst: 60},
	}
}

// Prices implements Seller.
func (h *HumbleBundle) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	products := make([]Product, 0, len(ids))
	for _, id := range ids {
		p, err := h.product(ctx, c, id, region)
		if err != nil {
			return nil, fmt.Errorf("humble bundle: product %s: %w", id, err)
		}
		products = append(products, p)
	}
	return products, nil
}

// Search implements Seller. Humble's search names no country a product isn't
// sold in, so one of those shows its price until it is followed.
func (h *HumbleBundle) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	country, found, err := h.search(ctx, c, title, humbleSearchLimit)
	if err != nil {
		return nil, fmt.Errorf("humble bundle: search: %w", err)
	}
	var products []Product
	for _, f := range found {
		p, err := f.offer().product(f.Slug, country, region)
		if err != nil {
			return nil, fmt.Errorf("humble bundle: search: product %s: %w", f.Slug, err)
		}
		// One without a price can't be bought, whatever the region.
		if f.URL == humbleStorePath+"/"+f.Slug && humbleHasPrice(f.Price) && p.State != enum.ListingGone && !p.Extra {
			products = append(products, p)
		}
	}
	return products, nil
}

// product asks for one product.
func (h *HumbleBundle) product(ctx context.Context, c *Client, id, region string) (Product, error) {
	gone := Product{ID: id, State: enum.ListingGone}
	if !humbleID.MatchString(id) {
		return gone, nil
	}
	path := humbleStorePath + "/" + id
	document, err := c.withoutRedirects().getPage(ctx, humblePageURL(id))
	var status *statusError
	switch {
	case errors.Is(err, errNotFound):
		return gone, nil
	case errors.As(err, &status) && status.location != "":
		to, parseErr := url.Parse(status.location)
		switch {
		case parseErr == nil && to.Path == humbleStorePath:
			return gone, nil
		case parseErr == nil && to.Path == path+"/age-gate":
			return h.gated(ctx, c, id, region)
		}
		return Product{}, fmt.Errorf("a redirect to %s", status.location)
	case err != nil:
		return Product{}, err
	}

	text := humbleText(document)
	country, err := humblePageCountry(text)
	if err != nil {
		return Product{}, err
	}
	data, ok := humbleObject(text, "data", func(d humblePage) bool { return d.Product != nil })
	if !ok {
		return Product{}, errors.New("no product on its page")
	}
	if data.Product.Available == nil || data.Product.Inventory == "" {
		return Product{}, errors.New("the page doesn't say whether the product is sold")
	}
	if !data.pricesDownload() {
		return Product{}, errors.New("the page doesn't show the price of the download")
	}
	return data.offer().product(id, country, region)
}

// gated asks the search for the product id, whose page is behind the age check.
func (h *HumbleBundle) gated(ctx context.Context, c *Client, id, region string) (Product, error) {
	country, found, err := h.search(ctx, c, id, humbleNameLimit)
	if err != nil {
		return Product{}, fmt.Errorf("search: %w", err)
	}
	i := slices.IndexFunc(found, func(f humbleFound) bool { return f.Slug == id })
	if i < 0 {
		return Product{}, errors.New("behind the age check, and not in the search")
	}
	return found[i].offer().product(id, country, region)
}

// search returns the downloads the site's search finds for query, at most limit,
// and the country Humble prices them for.
func (h *HumbleBundle) search(ctx context.Context, c *Client, query string, limit int) (string, []humbleFound, error) {
	c = c.withoutRedirects()
	page, err := c.getPage(ctx, humbleSearchURL)
	if err != nil {
		return "", nil, err
	}
	// The search's own answer names another country than its prices are for.
	country, err := humblePageCountry(humbleText(page))
	if err != nil {
		return "", nil, err
	}
	h.mu.Lock()
	action := h.action
	h.mu.Unlock()
	if action != "" {
		found, err := h.runSearch(ctx, c, action, query, limit)
		var status *statusError
		if !errors.Is(err, errNotFound) && (!errors.As(err, &status) || status.status != http.StatusConflict) {
			return country, found, err
		}
		// Humble has deployed, and no longer knows the ID.
	}
	if action, err = findHumbleSearch(ctx, c, page); err != nil {
		return "", nil, err
	}
	h.mu.Lock()
	h.action = action
	h.mu.Unlock()
	found, err := h.runSearch(ctx, c, action, query, limit)
	return country, found, err
}

// findHumbleSearch returns the ID of the site's search, which changes when
// Humble deploys. It is in one of the scripts of the search page, mostly near the
// end.
func findHumbleSearch(ctx context.Context, c *Client, page *html.Node) (string, error) {
	var scripts []string
	for n := range page.Descendants() {
		if n.Type == html.ElementNode && n.Data == "script" {
			if src := htmlAttr(n, "src"); humbleScript.MatchString(src) && !slices.Contains(scripts, src) {
				scripts = append(scripts, src)
			}
		}
	}
	for _, src := range slices.Backward(scripts) {
		var id string
		err := c.get(ctx, nil, "*/*", humbleURL+src, nil, func(_ string, body io.Reader) error {
			script, err := io.ReadAll(body)
			if m := humbleSearchAction.FindSubmatch(script); m != nil {
				id = string(m[1])
			}
			return err
		})
		if err != nil {
			return "", fmt.Errorf("script %s: %w", src, err)
		}
		if id != "" {
			return id, nil
		}
	}
	return "", errors.New("no script of the site names its search")
}

func (h *HumbleBundle) runSearch(ctx context.Context, c *Client, action, query string, limit int) ([]humbleFound, error) {
	var answer []byte
	// The fields of the action's form are named "_1_<name>", and come before "0",
	// its arguments.
	err := c.postForm(ctx, http.Header{"Next-Action": {action}}, "text/x-component", humbleSearchURL, [][2]string{
		{"_1_query", query},
		{"_1_page", "1"},
		{"_1_hitsPerPage", strconv.Itoa(limit)},
		{"_1_filters", `{"refinementList":{"deliveryMethods":["` + humbleDownload + `"]}}`},
		{"0", `[null,"$K1"]`},
	}, func(_ string, body io.Reader) (err error) {
		answer, err = io.ReadAll(body)
		return err
	})
	if err != nil {
		return nil, err
	}
	for row := range bytes.SplitSeq(answer, []byte("\n")) {
		_, payload, _ := bytes.Cut(row, []byte(":"))
		var result struct {
			Success  bool           `json:"success"`
			Products *[]humbleFound `json:"products"`
		}
		if json.Unmarshal(payload, &result) == nil && result.Success && result.Products != nil {
			return *result.Products, nil
		}
	}
	return nil, errors.New("no products in the answer")
}

// humblePageURL returns the address of a product's page, with the download
// chosen: without that the page shows the price of the Steam key, where there is
// one, and it may be another.
func humblePageURL(id string) string {
	return humbleURL + humbleStorePath + "/" + id + "?via=" + humbleDownload
}

// humbleText returns the data in a page's scripts. Each has a part of it, in
//
//	self.__next_f.push([1,"<part>"])
func humbleText(page *html.Node) string {
	var text strings.Builder
	for n := range page.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || n.FirstChild == nil {
			continue
		}
		push, ok := strings.CutPrefix(n.FirstChild.Data, "self.__next_f.push(")
		if !ok {
			continue
		}
		var parts []json.RawMessage
		var part string
		if json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimSpace(push), ")")), &parts) == nil &&
			len(parts) == 2 && json.Unmarshal(parts[1], &part) == nil {
			text.WriteString(part)
		}
	}
	return text.String()
}

// humbleObject returns the first object named name in a page's data that is what
// accept wants.
func humbleObject[T any](text, name string, accept func(T) bool) (T, bool) {
	marker := `"` + name + `":`
	for {
		_, after, ok := strings.Cut(text, marker)
		if !ok {
			var none T
			return none, false
		}
		text = after
		var v T
		if strings.HasPrefix(text, "{") && json.NewDecoder(strings.NewReader(text)).Decode(&v) == nil && accept(v) {
			return v, true
		}
	}
}

// humblePageCountry returns the country a page's request came from, as a deal
// region.
func humblePageCountry(text string) (string, error) {
	type page struct {
		Country string `json:"country"`
	}
	p, ok := humbleObject(text, "page", func(p page) bool { return humbleCountry.MatchString(p.Country) })
	if !ok {
		return "", errors.New("the page doesn't say which country it is for")
	}
	return strings.ToLower(p.Country), nil
}

// humblePage is what a product's page says of it.
type humblePage struct {
	Product *struct {
		Title    string   `json:"title"`
		Delivery []string `json:"platforms"`
		Systems  []struct {
			Code string `json:"code"`
		} `json:"operatingSystems"`
		Variants []struct {
			SKU string `json:"sku"`
			Via string `json:"via"`
		} `json:"distributions"`
		Inventory string `json:"inventoryState"`
		Available *bool  `json:"isAvailableInThisCountry"`
		Tag       string `json:"releaseTag"`
	} `json:"storePage"`
	Price json.RawMessage `json:"displayPrice"`
}

// pricesDownload reports whether the page's price, if any, is that of the
// download. Some products have no variant for it and come with it all the same;
// their one price is the download's too.
func (d humblePage) pricesDownload() bool {
	var price struct {
		SKU string `json:"sku"`
	}
	if !humbleHasPrice(d.Price) || json.Unmarshal(d.Price, &price) != nil {
		return true // offer.product says what is wrong with it
	}
	listed := false
	for _, v := range d.Product.Variants {
		if v.Via == humbleDownload {
			if v.SKU == price.SKU {
				return true
			}
			listed = true
		}
	}
	return !listed
}

func (d humblePage) offer() humbleOffer {
	o := humbleOffer{
		title: d.Product.Title, tag: d.Product.Tag, delivery: d.Product.Delivery, price: d.Price,
		restricted: !*d.Product.Available, withdrawn: d.Product.Inventory == "permanentlyOutOfStock",
	}
	for _, s := range d.Product.Systems {
		o.systems = append(o.systems, s.Code)
	}
	return o
}

// humbleFound is a product as the search answers it, which says nothing of its
// stock or the countries it isn't sold in.
type humbleFound struct {
	Slug     string          `json:"slug"`
	URL      string          `json:"url"`
	Title    string          `json:"title"`
	Delivery []string        `json:"deliveryMethods"`
	Systems  []string        `json:"platforms"`
	Tag      string          `json:"tag"`
	Price    json.RawMessage `json:"displayPrice"`
}

func (f humbleFound) offer() humbleOffer {
	return humbleOffer{title: f.Title, tag: f.Tag, delivery: f.Delivery, systems: f.Systems, price: f.Price}
}

// humbleOffer is what a page or the search says of a product.
type humbleOffer struct {
	title, tag        string
	delivery, systems []string
	price             json.RawMessage
	// restricted: not sold in the country the request came from.
	restricted bool
	// withdrawn: permanently out of stock.
	withdrawn bool
}

// product returns the offer as the product id in region, where Humble answered
// for country.
func (o humbleOffer) product(id, country, region string) (Product, error) {
	if o.title == "" {
		return Product{}, errors.New("no title")
	}
	p := Product{ID: id, Title: o.title, URL: humblePageURL(id), Extra: demoTitle.MatchString(o.title), State: enum.ListingGone}
	if !slices.Contains(o.delivery, humbleDownload) ||
		!slices.ContainsFunc(humbleSystems, func(s string) bool { return slices.Contains(o.systems, s) }) {
		return p, nil
	}
	p.Platforms = pcPlatforms
	switch {
	case country != region || o.restricted && !o.withdrawn:
		p.State = enum.ListingNotInRegion
		return p, nil
	case len(o.price) == 0:
		return Product{}, errors.New("nothing about a price")
	case o.withdrawn || !humbleHasPrice(o.price):
		return p, nil
	}
	price, err := parseHumblePrice(o.price)
	if err != nil {
		return Product{}, err
	}
	p.Price = &price
	switch {
	case o.tag == humblePreorder:
		p.State = enum.ListingNotReleased
	case price.Current == 0:
		p.State, p.Price = enum.ListingFree, nil
	default:
		p.State = enum.ListingPriced
	}
	return p, nil
}

// humbleHasPrice reports whether Humble has a price for a product.
func humbleHasPrice(price json.RawMessage) bool {
	return len(price) > 0 && string(price) != "null" && string(price) != `"$undefined"`
}

type humbleAmount struct {
	Amount   *int64 `json:"centAmount"`
	Currency string `json:"currencyCode"`
	Digits   int    `json:"fractionDigits"`
}

// hundredths returns the amount in hundredths of its currency.
func (a humbleAmount) hundredths() (int64, error) {
	if a.Amount == nil || *a.Amount < 0 || len(a.Currency) != 3 {
		return 0, errors.New("unreadable price")
	}
	switch a.Digits {
	case 0:
		return *a.Amount * 100, nil
	case 2:
		return *a.Amount, nil
	}
	return 0, fmt.Errorf("a price in %s with %d decimals", a.Currency, a.Digits)
}

func parseHumblePrice(raw json.RawMessage) (Price, error) {
	var price struct {
		Current humbleAmount    `json:"currentPrice"`
		Base    json.RawMessage `json:"basePrice"`
	}
	if err := json.Unmarshal(raw, &price); err != nil {
		return Price{}, fmt.Errorf("unreadable price: %w", err)
	}
	current, err := price.Current.hundredths()
	if err != nil {
		return Price{}, err
	}
	// Without a sale the regular price is a reference to the current one.
	base := price.Current
	var reference string
	if json.Unmarshal(price.Base, &reference) != nil || !strings.HasSuffix(reference, ":currentPrice") {
		base = humbleAmount{}
		if err := json.Unmarshal(price.Base, &base); err != nil {
			return Price{}, fmt.Errorf("unreadable regular price: %w", err)
		}
	}
	regular, err := base.hundredths()
	if err != nil {
		return Price{}, fmt.Errorf("regular price: %w", err)
	}
	return Price{Current: current, Regular: max(current, regular), Currency: price.Current.Currency}, nil
}
