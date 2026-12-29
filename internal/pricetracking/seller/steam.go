package seller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

const (
	steamItemsURL   = "https://api.steampowered.com/IStoreBrowseService/GetItems/v1/"
	steamSearchURL  = "https://store.steampowered.com/api/storesearch/"
	steamDetailsURL = "https://store.steampowered.com/api/appdetails"
	steamStoreURL   = "https://store.steampowered.com/"

	// steamCurrencyApp is an app priced in every deal region (Left 4 Dead 2),
	// asked for the currency Steam uses there.
	steamCurrencyApp = "550"
	steamCurrencyTTL = 24 * time.Hour

	// steamOK is the success code of an item Steam knows and shows.
	steamOK = 1

	// Kinds of items, of a package or bundle too. A set with a game is a game, and
	// one of DLC and software is software.
	steamGame       = 0
	steamDemo       = 1
	steamDLC        = 4
	steamSoundtrack = 11

	// steamBatch is how many items one request asks for.
	steamBatch = 100
)

// Steam is Steam as a Seller. A product ID is an appid ("1145350"), or, for an
// edition sold as a package or a bundle, "sub/<id>" or "bundle/<id>", as in
// its store page's address.
//
// Its answer has prices but no currency, so the currency of a deal
// region is asked for apart, once a day.
type Steam struct {
	mu         sync.Mutex
	currencies map[string]steamCurrency
}

type steamCurrency struct {
	code  string
	until time.Time
}

// NewSteam returns the Steam Seller.
func NewSteam() *Steam { return &Steam{currencies: map[string]steamCurrency{}} }

// Facts implements Seller. Steam publishes no limit for these requests; the
// rate is a modest one of our own.
func (s *Steam) Facts() Facts {
	return Facts{
		Name: "steam", Storefront: "steam", Platforms: pcPlatforms, IGDBSource: igdb.SourceSteam,
		BatchSize: steamBatch, Rate: Rate{PerHour: 1200, Burst: 20},
	}
}

type steamItemID struct {
	App     int `json:"appid,omitempty"`
	Package int `json:"packageid,omitempty"`
	Bundle  int `json:"bundleid,omitempty"`
}

// parseSteamID reads a product ID, and reports whether it is one.
func parseSteamID(id string) (steamItemID, bool) {
	kind, number, found := strings.Cut(id, "/")
	if !found {
		kind, number = "app", id
	}
	n, err := strconv.Atoi(number)
	if err != nil || n <= 0 {
		return steamItemID{}, false
	}
	switch kind {
	case "app":
		return steamItemID{App: n}, true
	case "sub":
		return steamItemID{Package: n}, true
	case "bundle":
		return steamItemID{Bundle: n}, true
	default:
		return steamItemID{}, false
	}
}

// product is the item's product ID.
func (i steamItemID) product() string {
	switch {
	case i.Package != 0:
		return "sub/" + strconv.Itoa(i.Package)
	case i.Bundle != 0:
		return "bundle/" + strconv.Itoa(i.Bundle)
	default:
		return strconv.Itoa(i.App)
	}
}

func (i steamItemID) url() string {
	if i.App != 0 {
		return steamStoreURL + "app/" + i.product()
	}
	return steamStoreURL + i.product()
}

type steamOption struct {
	Package int    `json:"packageid"`
	Bundle  int    `json:"bundleid"`
	Name    string `json:"purchase_option_name"`
	Final   int64  `json:"final_price_in_cents,string"`
	// Original is absent when the option is not discounted.
	Original int64 `json:"original_price_in_cents,string"`
}

func (o steamOption) id() steamItemID { return steamItemID{Package: o.Package, Bundle: o.Bundle} }

type steamItem struct {
	Type       int    `json:"item_type"`
	ID         int    `json:"id"`
	Kind       int    `json:"type"`
	Success    int    `json:"success"`
	Name       string `json:"name"`
	Free       bool   `json:"is_free"`
	ComingSoon bool   `json:"is_coming_soon"`
	// Restricted is spelled as Steam spells it.
	Restricted bool          `json:"unvailable_for_country_restriction"`
	Best       *steamOption  `json:"best_purchase_option"`
	Options    []steamOption `json:"purchase_options"`
	// Included is what a package or bundle is a set of. An app has some too: its
	// DLC, say.
	Included struct {
		Apps []struct {
			Kind int `json:"type"`
		} `json:"included_apps"`
	} `json:"included_items"`
}

// itemID is the item's ID: item types are app, package and bundle.
func (i steamItem) itemID() steamItemID {
	switch i.Type {
	case 1:
		return steamItemID{Package: i.ID}
	case 2:
		return steamItemID{Bundle: i.ID}
	default:
		return steamItemID{App: i.ID}
	}
}

// buyable reports whether the item can be had in the region it was asked for.
func (i steamItem) buyable() bool {
	return i.Success == steamOK && (i.Free || i.ComingSoon || i.Best != nil)
}

// extra reports whether the item is a demo or a soundtrack.
func (i steamItem) extra() bool { return i.Kind == steamDemo || i.Kind == steamSoundtrack }

// dlc reports whether the item is DLC, or a set with DLC and no game.
func (i steamItem) dlc() bool {
	if i.Kind == steamDLC || i.itemID().App != 0 {
		return i.Kind == steamDLC
	}
	kinds := make([]int, len(i.Included.Apps))
	for n, app := range i.Included.Apps {
		kinds[n] = app.Kind
	}
	return slices.Contains(kinds, steamDLC) && !slices.Contains(kinds, steamGame)
}

// items asks Steam for ids in region. The answer has every one of them.
func (s *Steam) items(ctx context.Context, c *Client, ids []steamItemID, region string) (map[string]steamItem, error) {
	input, err := json.Marshal(map[string]any{
		"ids":          ids,
		"context":      map[string]string{"country_code": strings.ToUpper(region), "language": "english"},
		"data_request": map[string]bool{"include_all_purchase_options": true, "include_release": true, "include_included_items": true},
	})
	if err != nil {
		return nil, fmt.Errorf("steam: encode request: %w", err)
	}
	var answer struct {
		Response struct {
			Items []steamItem `json:"store_items"`
		} `json:"response"`
	}
	if err := c.getJSON(ctx, steamItemsURL, url.Values{"input_json": {string(input)}}, &answer); err != nil {
		return nil, fmt.Errorf("steam: products: %w", err)
	}
	out := make(map[string]steamItem, len(ids))
	for _, item := range answer.Response.Items {
		out[item.itemID().product()] = item
	}
	for _, id := range ids {
		if _, ok := out[id.product()]; !ok {
			return nil, fmt.Errorf("steam: products: no answer for %s", id.product())
		}
	}
	return out, nil
}

// Prices implements Seller.
func (s *Steam) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	var out []Product
	var asked []steamItemID
	for _, id := range ids {
		parsed, ok := parseSteamID(id)
		if !ok {
			out = append(out, Product{ID: id, State: enum.ListingGone})
			continue
		}
		asked = append(asked, parsed)
	}
	if len(asked) == 0 {
		return out, nil
	}
	items, err := s.items(ctx, c, asked, region)
	if err != nil {
		return nil, err
	}
	products, err := s.products(ctx, c, asked, items, region)
	if err != nil {
		return nil, err
	}
	return append(out, products...), nil
}

// products turns the items of ids, as sold in region, into Products.
func (s *Steam) products(ctx context.Context, c *Client, ids []steamItemID, items map[string]steamItem, region string) ([]Product, error) {
	elsewhere, err := s.buyableElsewhere(ctx, c, ids, items, region)
	if err != nil {
		return nil, err
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		item := items[id.product()]
		p := Product{ID: id.product(), Title: item.Name, DLC: item.dlc(), Extra: item.extra()}
		if item.Name != "" {
			p.URL, p.Platforms = id.url(), pcPlatforms
		}
		switch {
		case !item.buyable() && (item.Restricted || elsewhere[p.ID]):
			p.State = enum.ListingNotInRegion
		case !item.buyable():
			p.State = enum.ListingGone
		case item.ComingSoon:
			p.State = enum.ListingNotReleased
		case item.Free:
			p.State = enum.ListingFree
		}
		if item.buyable() && item.Best != nil {
			if err := s.setPrice(ctx, c, &p, *item.Best, region); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// buyableElsewhere asks another country for the items that can't be had in
// region and that Steam gives no reason for: a page can be shown where none of
// its packages are sold.
func (s *Steam) buyableElsewhere(ctx context.Context, c *Client, ids []steamItemID, items map[string]steamItem, region string) (map[string]bool, error) {
	var ask []steamItemID
	for _, id := range ids {
		if item := items[id.product()]; item.Success == steamOK && !item.buyable() && !item.Restricted {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return nil, nil
	}
	found, err := s.items(ctx, c, ask, otherRegion(region))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for id, item := range found {
		out[id] = item.buyable()
	}
	return out, nil
}

// setPrice sets the price of p, and its state unless it is not released yet.
func (s *Steam) setPrice(ctx context.Context, c *Client, p *Product, o steamOption, region string) error {
	currency, err := s.currency(ctx, c, region)
	if err != nil {
		return err
	}
	p.Price = &Price{Current: o.Final, Regular: max(o.Final, o.Original), Currency: currency}
	switch {
	case p.State == enum.ListingNotReleased:
	case o.Final == 0:
		p.State = enum.ListingFree
	default:
		p.State = enum.ListingPriced
	}
	return nil
}

// currency returns the currency Steam prices region in.
func (s *Steam) currency(ctx context.Context, c *Client, region string) (string, error) {
	s.mu.Lock()
	known, ok := s.currencies[region]
	s.mu.Unlock()
	if ok && time.Now().Before(known.until) {
		return known.code, nil
	}
	var answer map[string]struct {
		Data struct {
			Price struct {
				Currency string `json:"currency"`
			} `json:"price_overview"`
		} `json:"data"`
	}
	q := url.Values{"appids": {steamCurrencyApp}, "cc": {region}, "filters": {"price_overview"}}
	if err := c.getJSON(ctx, steamDetailsURL, q, &answer); err != nil {
		return "", fmt.Errorf("steam: currency of %s: %w", region, err)
	}
	code := answer[steamCurrencyApp].Data.Price.Currency
	if code == "" {
		return "", fmt.Errorf("steam: currency of %s: %w", region, errors.New("no price in the answer"))
	}
	s.mu.Lock()
	s.currencies[region] = steamCurrency{code: code, until: time.Now().Add(steamCurrencyTTL)}
	s.mu.Unlock()
	return code, nil
}

// Search implements Seller. Steam's search finds apps; the editions of
// each, sold as packages and bundles, follow it. What those are is asked for
// apart.
func (s *Steam) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	var answer struct {
		Items []struct {
			ID   int    `json:"id"`
			Type string `json:"type"`
		} `json:"items"`
	}
	q := url.Values{"term": {title}, "cc": {region}, "l": {"english"}}
	if err := c.getJSON(ctx, steamSearchURL, q, &answer); err != nil {
		return nil, fmt.Errorf("steam: search: %w", err)
	}
	var ids []steamItemID
	for _, item := range answer.Items {
		if item.Type == "app" {
			ids = append(ids, steamItemID{App: item.ID})
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	items, err := s.items(ctx, c, ids, region)
	if err != nil {
		return nil, err
	}
	ids = slices.DeleteFunc(ids, func(id steamItemID) bool { return items[id.product()].extra() })
	apps, err := s.products(ctx, c, ids, items, region)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		// The app's own price is that of its best option.
		if best := items[id.product()].Best; best != nil {
			seen[best.id().product()] = true
		}
	}
	editions, err := s.editions(ctx, c, ids, items, seen, region)
	if err != nil {
		return nil, err
	}
	var out []Product
	for _, app := range apps {
		out = append(out, app)
		item := items[app.ID]
		for _, o := range item.Options {
			id := o.id()
			edition := editions[id.product()]
			if edition.Success != steamOK || edition.extra() || seen[id.product()] {
				continue
			}
			seen[id.product()] = true
			p := Product{ID: id.product(), Title: o.Name, URL: id.url(), Platforms: pcPlatforms, DLC: edition.dlc()}
			if item.ComingSoon {
				p.State = enum.ListingNotReleased
			}
			if err := s.setPrice(ctx, c, &p, o, region); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// editions asks for the packages and bundles that apps are sold in, but for
// those in seen.
func (s *Steam) editions(ctx context.Context, c *Client, apps []steamItemID, items map[string]steamItem, seen map[string]bool, region string) (map[string]steamItem, error) {
	var ask []steamItemID
	for _, app := range apps {
		for _, o := range items[app.product()].Options {
			if id := o.id(); !seen[id.product()] && !slices.Contains(ask, id) {
				ask = append(ask, id)
			}
		}
	}
	out := map[string]steamItem{}
	for batch := range slices.Chunk(ask, steamBatch) {
		found, err := s.items(ctx, c, batch, region)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, found)
	}
	return out, nil
}
