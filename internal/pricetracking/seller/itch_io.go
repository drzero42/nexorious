package seller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/sync/errgroup"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	itchIOSearchURL = "https://itch.io/autocomplete"
	itchIOHost      = ".itch.io"

	// itchIOPlatformURL starts the address of each platform on a game's page.
	itchIOPlatformURL = "https://itch.io/games/"
	itchIOWebBrowser  = "web-browser"

	// itchIOLookUps is how many of the products a search finds are looked up,
	// each with two requests.
	itchIOLookUps = 5
	// itchIOParallel is how many products are asked for at once.
	itchIOParallel = 4
)

var (
	itchIODownloads = []string{"platform-windows", "platform-osx", "platform-linux"}

	// itchIOID is a creator and a game, as in https://<creator>.itch.io/<game>.
	itchIOID = regexp.MustCompile(`^[a-z0-9_-]+/[a-z0-9_-]+$`)
	// itchIOPrice is a price with its symbol before or after it: "$4.39",
	// "9,999.99€", "¥1000".
	itchIOPrice = regexp.MustCompile(`^[^0-9.,]*([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.([0-9]{2}))?[^0-9.,]*$`)
)

// ItchIO is itch.io as a Seller. A product ID is the creator and the game in its
// page's address, "adamgryu/a-short-hike".
//
// A price comes from the game's data.json, which itch.io offers for that, but
// neither its currency nor the platforms are in it: those are read from the
// game's page (ADR 0023). A game costs the same everywhere, in the currency its
// creator chose, so the deal region changes nothing. A pre-order answers as a
// released game does, and a game taken down as one that never was. Nothing marks a
// DLC, so none is reported as one.
type ItchIO struct{}

// NewItchIO returns the itch.io Seller.
func NewItchIO() *ItchIO { return &ItchIO{} }

// Facts implements Seller. itch.io publishes no rate limit; the rate is a
// modest one of our own, at most 600 requests in any hour, with room for a few
// searches of up to 11 requests in a row. IGDB has itch.io's numeric game IDs, but nothing
// public leads from one to a page.
func (i *ItchIO) Facts() Facts {
	return Facts{
		Name: "itch-io", Storefront: "itch-io", Platforms: append([]string{itchIOWebBrowser}, pcPlatforms...),
		BatchSize: 20, Rate: Rate{PerHour: 540, Burst: 60},
	}
}

// Prices implements Seller.
func (i *ItchIO) Prices(ctx context.Context, c *Client, ids []string, _ string) ([]Product, error) {
	products := make([]Product, len(ids))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(itchIOParallel)
	for n, id := range ids {
		group.Go(func() error {
			p, err := i.product(groupCtx, c, id)
			if errors.Is(err, errNotFound) {
				p, err = Product{ID: id, State: enum.ListingGone}, nil
			}
			products[n] = p
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return products, nil
}

// Search implements Seller. It asks what the search box of itch.io's own site
// asks, which answers without prices. It returns no demo, and no product that is
// for none of the Seller's Platforms, as a soundtrack is.
func (i *ItchIO) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	var answer struct {
		Games *[]struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"games"`
	}
	if err := c.getJSON(ctx, itchIOSearchURL, url.Values{"query": {title}}, &answer); err != nil {
		return nil, fmt.Errorf("itch.io: search: %w", err)
	}
	if answer.Games == nil {
		return nil, errors.New("itch.io: search: no games in the answer")
	}
	var ids []string
	for _, game := range *answer.Games {
		id, ok := parseItchIOPage(game.URL)
		if ok && len(ids) < itchIOLookUps && hasWords(game.Name, title) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	found, err := i.Prices(ctx, c, ids, region)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(p Product) bool {
		return p.State == enum.ListingGone || p.Extra || len(p.Platforms) == 0
	}), nil
}

// parseItchIOPage returns the product ID of the game's page at address, and
// reports whether it is one.
func parseItchIOPage(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	creator, ok := strings.CutSuffix(u.Host, itchIOHost)
	id := creator + u.Path
	return id, ok && itchIOID.MatchString(id)
}

// itchIOPageURL returns the address of a product's page.
func itchIOPageURL(id string) string {
	creator, game, _ := strings.Cut(id, "/")
	return "https://" + creator + itchIOHost + "/" + game
}

// product asks for one product. One itch.io doesn't have is errNotFound.
func (i *ItchIO) product(ctx context.Context, c *Client, id string) (Product, error) {
	if !itchIOID.MatchString(id) {
		return Product{}, errNotFound
	}
	var data struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Price    string `json:"price"`
		Original string `json:"original_price"`
		Links    struct {
			Self string `json:"self"`
		} `json:"links"`
	}
	fail := func(err error) (Product, error) { return Product{}, fmt.Errorf("itch.io: product %s: %w", id, err) }
	if err := c.getJSON(ctx, itchIOPageURL(id)+"/data.json", nil, &data); err != nil {
		return fail(err)
	}
	// The address of a renamed game leads to its new one, which it names here.
	current, ok := parseItchIOPage(data.Links.Self)
	if data.ID == 0 || data.Title == "" || !ok {
		return fail(errors.New("no game in the answer"))
	}
	p := Product{ID: id, Title: data.Title, URL: itchIOPageURL(current), Extra: demoTitle.MatchString(data.Title), State: enum.ListingFree}
	document, err := c.getPage(ctx, p.URL)
	if err != nil {
		return fail(err)
	}
	page := readItchIOPage(document)
	if page.path != "games/"+strconv.FormatInt(data.ID, 10) {
		return fail(errors.New("the page is not the game's"))
	}
	p.Platforms = page.platforms()
	// Without a price, the creator takes no payments for the game.
	if data.Price == "" {
		return p, nil
	}
	price, err := parseItchIOPrice(data.Price)
	if err != nil {
		return fail(err)
	}
	if price == 0 {
		return p, nil
	}
	regular := price
	if data.Original != "" {
		if regular, err = parseItchIOPrice(data.Original); err != nil {
			return fail(err)
		}
	}
	if len(page.currency) != 3 {
		return fail(errors.New("no currency on the page"))
	}
	p.State = enum.ListingPriced
	p.Price = &Price{Current: price, Regular: max(price, regular), Currency: page.currency}
	return p, nil
}

// parseItchIOPrice reads a price in hundredths. Its symbol doesn't tell the
// currency: "$" is also CAD and AUD.
func parseItchIOPrice(s string) (int64, error) {
	m := itchIOPrice.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("unreadable price %q", s)
	}
	decimals := m[2]
	if decimals == "" {
		decimals = "00"
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", "")+decimals, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("unreadable price %q", s)
	}
	return n, nil
}

// itchIOPage is what is read from a game's page.
type itchIOPage struct {
	// path names the game, as "games/<numeric ID>".
	path     string
	currency string
	// platformLinks are the lists of games by platform its information panel links to,
	// as "platform-windows", or "html5" for a game played in the browser.
	platformLinks []string
}

func readItchIOPage(document *html.Node) itchIOPage {
	var page itchIOPage
	for n := range document.Descendants() {
		switch {
		case n.Type != html.ElementNode:
		case n.Data == "meta" && htmlAttr(n, "name") == "itch:path":
			page.path = htmlAttr(n, "content")
		case n.Data == "script" && htmlAttr(n, "type") == "application/ld+json" && n.FirstChild != nil:
			var product struct {
				Type   string `json:"@type"`
				Offers struct {
					Currency string `json:"priceCurrency"`
				} `json:"offers"`
			}
			if json.Unmarshal([]byte(n.FirstChild.Data), &product) == nil && product.Type == "Product" {
				page.currency = product.Offers.Currency
			}
		// The creator's own text on the page may link to the same lists.
		case slices.Contains(strings.Fields(htmlAttr(n, "class")), "game_info_panel_widget"):
			for link := range n.Descendants() {
				if list, ok := strings.CutPrefix(htmlAttr(link, "href"), itchIOPlatformURL); ok {
					page.platformLinks = append(page.platformLinks, list)
				}
			}
		}
	}
	return page
}

// platforms returns the Platforms the game counts for, none for one that is
// neither a download for a computer nor played in the browser.
func (p itchIOPage) platforms() []string {
	var out []string
	if slices.Contains(p.platformLinks, "html5") {
		out = append(out, itchIOWebBrowser)
	}
	if slices.ContainsFunc(itchIODownloads, func(list string) bool { return slices.Contains(p.platformLinks, list) }) {
		out = append(out, pcPlatforms...)
	}
	return out
}

func htmlAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
