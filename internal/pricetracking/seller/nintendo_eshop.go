package seller

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	nintendoPriceURL = "https://api.ec.nintendo.com/v1/price"
	// nintendoStoreURL redirects to the product's page in the store of a
	// country.
	nintendoStoreURL = "https://ec.nintendo.com/"

	nintendoEuropeURL   = "https://searching.nintendo-europe.com/en/select"
	nintendoAmericasURL = "https://u3b6gr4ua3-dsn.algolia.net/1/indexes/store_game_"
	nintendoJapanURL    = "https://search.nintendo.jp/nintendo_soft/search.json"

	// What Nintendo's American store page gives every visitor to search with
	// (ADR 0023). When the key changes, the answer is an error.
	nintendoAmericasApp = "U3B6GR4UA3"
	nintendoAmericasKey = "a29c6927638bfd8cee23993e51e721c9"

	// nintendoBatch is the most products the price API takes at once.
	nintendoBatch = 50
	// nintendoSearchLimit is how many entries of a catalogue a search asks for.
	nintendoSearchLimit = 25

	nintendoGame   = "7001"
	nintendoDLC    = "7005"
	nintendoBundle = "7007"
)

const (
	nintendoSwitch  = "nintendo-switch"
	nintendoSwitch2 = "nintendo-switch-2"
)

// nintendoProductID matches the ID of a game, a DLC or a bundle. That of an
// upgrade pack looks like a DLC's.
var nintendoProductID = regexp.MustCompile(`^700[157][0-9]{10}$`)

// nintendoUpgrade matches the title of an upgrade pack in Japan, where nothing
// else tells it from DLC.
var nintendoUpgrade = regexp.MustCompile(`アップグレード(パス|パック)$`)

// nintendoShop is the eShop of one country.
type nintendoShop struct {
	country, language string
	catalogue         nintendoCatalogue
}

// nintendoShops are the eShops by deal region. A region is absent when it has
// none, or one whose catalogue isn't supported. Russia's sells nothing since
// 2022, though the price API still quotes its old prices.
var nintendoShops = func() map[string]nintendoShop {
	shops := map[string]nintendoShop{"jp": {"JP", "ja", nintendoJapan{}}}
	for _, region := range []string{
		"at", "au", "be", "bg", "ch", "cy", "cz", "de", "dk", "es", "fi", "fr", "gb", "gr", "hr", "hu", "ie", "il",
		"it", "lu", "mt", "nl", "no", "nz", "pl", "pt", "ro", "se", "si", "sk", "za",
	} {
		shops[region] = nintendoShop{strings.ToUpper(region), "en", nintendoEurope{}}
	}
	for region, language := range map[string]string{
		"us": "en", "ca": "en", "mx": "es", "br": "pt", "ar": "es", "cl": "es", "co": "es", "pe": "es",
	} {
		shops[region] = nintendoShop{strings.ToUpper(region), language, nintendoAmericas{index: language + "_" + region}}
	}
	return shops
}()

// nintendoAreas are the areas of the catalogues. Japan is an area of one, with
// no other region to ask.
var nintendoAreas = []area{{"gb", "de"}, {"us", "ca"}, {"jp", ""}}

// nintendoEntry is a catalogue's entry for a game or DLC.
type nintendoEntry struct {
	// ids are the products it is sold as.
	ids       []string
	title     string
	platforms []string
	dlc       bool
}

// nintendoCatalogue lists products of one area, whose IDs no other area has.
// Values that are equal are the same catalogue; in the Americas each country
// has its own.
type nintendoCatalogue interface {
	// search returns the entries for games, editions, bundles and DLC found
	// by title.
	search(ctx context.Context, c *Client, title string) ([]nintendoEntry, error)
	// byID returns the entries of those of ids it has.
	byID(ctx context.Context, c *Client, ids []string) ([]nintendoEntry, error)
}

// NintendoEShop is the Nintendo eShop as a Seller. A product ID is Nintendo's
// 14 digits, the "nsuid".
//
// Its prices come from one API for every country, which knows neither titles
// nor platforms. Those come from the catalogues of three areas: Europe with
// the countries served from there, the Americas and Japan. The same game has
// another ID in each.
type NintendoEShop struct{}

// NewNintendoEShop returns the Nintendo eShop Seller.
func NewNintendoEShop() *NintendoEShop { return &NintendoEShop{} }

// Facts implements Seller. IGDB doesn't have its product IDs. Nintendo
// publishes no limit; the rate is a modest one of our own.
func (n *NintendoEShop) Facts() Facts {
	return Facts{
		Name: "nintendo-eshop", Storefront: "nintendo-eshop", Platforms: []string{nintendoSwitch, nintendoSwitch2},
		BatchSize: nintendoBatch, Rate: Rate{PerHour: 600, Burst: 20},
	}
}

// Search implements Seller. In a deal region without an eShop it finds nothing.
func (n *NintendoEShop) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	shop, ok := nintendoShops[region]
	if !ok {
		return nil, nil
	}
	entries, err := shop.catalogue.search(ctx, c, title)
	if err != nil {
		return nil, fmt.Errorf("nintendo eshop: search: %w", err)
	}
	var ids []string
	for _, e := range entries {
		for _, id := range e.ids {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	found, err := n.lookUp(ctx, c, ids, region, entries)
	if err != nil {
		return nil, err
	}
	// Europe lists a free Friend's Pass in the entry of its game and under the
	// same title, where it would pass for the game.
	givenAway := func(id string) bool {
		p := found[id].Price
		return p != nil && p.Regular == 0
	}
	var out []Product
	seen := map[string]bool{}
	for _, e := range entries {
		allFree := !slices.ContainsFunc(e.ids, func(id string) bool { return !givenAway(id) })
		for _, id := range e.ids {
			if seen[id] || (givenAway(id) && !allFree) {
				continue
			}
			seen[id] = true
			out = append(out, found[id])
		}
	}
	return out, nil
}

// Prices implements Seller.
func (n *NintendoEShop) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	var ask []string
	for _, id := range ids {
		if nintendoProductID.MatchString(id) {
			ask = append(ask, id)
		}
	}
	found, err := n.lookUp(ctx, c, ask, region, nil)
	if err != nil {
		return nil, err
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		p, ok := found[id]
		if !ok {
			p = Product{ID: id, State: enum.ListingGone}
		}
		out = append(out, p)
	}
	return out, nil
}

// lookUp returns the product of each of ids, as sold in region. known are the
// catalogue entries already at hand.
func (n *NintendoEShop) lookUp(ctx context.Context, c *Client, ids []string, region string, known []nintendoEntry) (map[string]Product, error) {
	home, hasHome := nintendoShops[region]
	var shops []nintendoShop
	if hasHome {
		shops = append(shops, home)
	}
	for _, other := range elsewhere(nintendoAreas, region) {
		if shop, ok := nintendoShops[other]; ok {
			shops = append(shops, shop)
		}
	}

	out := make(map[string]Product, len(ids))
	soldBy := map[string]nintendoShop{}
	unsold := ids
	for _, shop := range shops {
		offers, err := nintendoPrices(ctx, c, unsold, shop.country)
		if err != nil {
			return nil, fmt.Errorf("nintendo eshop: prices: %w", err)
		}
		var left []string
		for _, id := range unsold {
			p, ok := offers[id]
			if !ok {
				left = append(left, id)
				continue
			}
			if shop.country != home.country {
				p = Product{ID: id, State: enum.ListingNotInRegion}
			}
			out[id], soldBy[id] = p, shop
		}
		unsold = left
	}
	for _, id := range unsold {
		out[id] = Product{ID: id, State: enum.ListingGone}
	}

	entries, listedBy := map[string]nintendoEntry{}, map[string]nintendoShop{}
	keep := func(found []nintendoEntry, shop nintendoShop) {
		for _, e := range found {
			for _, id := range e.ids {
				// A game's entry can name the DLC sold for it.
				if !entries[id].dlc {
					entries[id], listedBy[id] = e, shop
				}
			}
		}
	}
	keep(known, home)
	asked := map[nintendoCatalogue]bool{}
	for _, shop := range shops {
		if asked[shop.catalogue] {
			continue
		}
		asked[shop.catalogue] = true
		var ask []string
		for _, id := range ids {
			by, sold := soldBy[id]
			if _, listed := entries[id]; !listed && (!sold || by.catalogue == shop.catalogue) {
				ask = append(ask, id)
			}
		}
		if len(ask) == 0 {
			continue
		}
		found, err := shop.catalogue.byID(ctx, c, ask)
		if err != nil {
			return nil, fmt.Errorf("nintendo eshop: products: %w", err)
		}
		keep(found, shop)
	}
	for id, p := range out {
		if shop, ok := soldBy[id]; ok {
			p.URL = shop.page(id)
		} else if shop, ok := listedBy[id]; ok {
			p.URL = shop.page(id)
		}
		p.Title, p.Platforms, p.DLC = entries[id].title, entries[id].platforms, entries[id].dlc
		out[id] = p
	}
	return out, nil
}

// page is the address of a product in the shop.
func (s nintendoShop) page(id string) string {
	kind := "titles"
	switch {
	case strings.HasPrefix(id, nintendoBundle):
		kind = "bundles"
	case strings.HasPrefix(id, nintendoDLC):
		kind = "aocs"
	}
	return nintendoStoreURL + s.country + "/" + s.language + "/" + kind + "/" + id
}

type nintendoAmount struct {
	Value    string `json:"raw_value"`
	Currency string `json:"currency"`
}

func (a nintendoAmount) hundredths() (int64, error) {
	v, err := strconv.ParseFloat(a.Value, 64)
	if err != nil {
		return 0, fmt.Errorf("read amount: %w", err)
	}
	return hundredths(v), nil
}

// nintendoPrices returns those of ids that are for sale or announced in
// country, with their price and state.
func nintendoPrices(ctx context.Context, c *Client, ids []string, country string) (map[string]Product, error) {
	out := make(map[string]Product, len(ids))
	for batch := range slices.Chunk(ids, nintendoBatch) {
		var answer struct {
			Prices *[]struct {
				ID       int64           `json:"title_id"`
				Status   string          `json:"sales_status"`
				Regular  *nintendoAmount `json:"regular_price"`
				Discount *nintendoAmount `json:"discount_price"`
			} `json:"prices"`
		}
		q := url.Values{"country": {country}, "lang": {"en"}, "ids": {strings.Join(batch, ",")}}
		if err := c.getJSON(ctx, nintendoPriceURL, q, &answer); err != nil {
			return nil, err
		}
		if answer.Prices == nil {
			return nil, errors.New("no prices in the answer")
		}
		for _, a := range *answer.Prices {
			p := Product{ID: strconv.FormatInt(a.ID, 10)}
			switch a.Status {
			case "onsale", "preorder":
				if a.Regular == nil {
					return nil, fmt.Errorf("%s is for sale without a price", p.ID)
				}
				regular, err := a.Regular.hundredths()
				if err != nil {
					return nil, err
				}
				current := regular
				if a.Discount != nil {
					if current, err = a.Discount.hundredths(); err != nil {
						return nil, err
					}
				}
				p.Price = &Price{Current: current, Regular: max(current, regular), Currency: a.Regular.Currency}
				switch {
				case a.Status == "preorder":
					p.State = enum.ListingNotReleased
				case current == 0:
					p.State = enum.ListingFree
				default:
					p.State = enum.ListingPriced
				}
			case "unreleased":
				p.State = enum.ListingNotReleased
			default: // withdrawn, or not known in this country
				continue
			}
			out[p.ID] = p
		}
	}
	return out, nil
}

// nintendoPlatforms returns the Platforms of a product made for Switch or only
// for Switch 2, which plays Switch games too.
func nintendoPlatforms(forSwitch, forSwitch2 bool) []string {
	switch {
	case forSwitch:
		return []string{nintendoSwitch, nintendoSwitch2}
	case forSwitch2:
		return []string{nintendoSwitch2}
	}
	return nil
}

// nintendoEurope is the catalogue of Europe, Australia, New Zealand, South
// Africa and Israel.
type nintendoEurope struct{}

// search strips what its search reads as a command: "{!" is refused, and "!"
// excludes the word after it.
func (e nintendoEurope) search(ctx context.Context, c *Client, title string) ([]nintendoEntry, error) {
	title = strings.NewReplacer("{", " ", "}", " ", "!", " ").Replace(title)
	// DLC takes up entries too.
	found, err := e.ask(ctx, c, title, "nsuid_txt:[* TO *]", 2*nintendoSearchLimit)
	if err != nil {
		return nil, err
	}
	for i, entry := range found {
		if !entry.dlc {
			found[i].ids = nintendoOffered(entry.ids)
		}
	}
	return found, nil
}

// nintendoOffered picks from an entry's IDs, in no order, those of the game.
// The others are its upgrade packs, DLC and bundles, but a bundle in an entry
// without a game is a product of its own.
func nintendoOffered(ids []string) []string {
	for _, prefix := range []string{nintendoGame, nintendoBundle} {
		var out []string
		for _, id := range ids {
			if strings.HasPrefix(id, prefix) && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// byID asks for more entries than IDs, as one can be in several.
func (e nintendoEurope) byID(ctx context.Context, c *Client, ids []string) ([]nintendoEntry, error) {
	return e.ask(ctx, c, "*", "nsuid_txt:("+strings.Join(ids, " OR ")+")", 4*len(ids))
}

// nintendoEuropeWanted are the entries for Switch games and for their DLC but
// upgrade packs. A DLC names the consoles it was made for, a game those it can
// be played on.
const nintendoEuropeWanted = "(type:GAME AND playable_on_txt:(HAC OR BEE)) OR " +
	"(type:DLC AND originally_for_t:(HAC OR BEE) AND NOT dlc_type_s:upgrade)"

func (nintendoEurope) ask(ctx context.Context, c *Client, query, filter string, limit int) ([]nintendoEntry, error) {
	var answer struct {
		Response struct {
			Docs *[]struct {
				Title     string   `json:"title"`
				IDs       []string `json:"nsuid_txt"`
				Platforms []string `json:"playable_on_txt"`
				Type      string   `json:"type"`
				// MadeFor is "HAC", "BEE" or "BEE,HAC".
				MadeFor string `json:"originally_for_t"`
			} `json:"docs"`
		} `json:"response"`
	}
	q := url.Values{
		"q": {query}, "fq": {nintendoEuropeWanted, filter}, "rows": {strconv.Itoa(limit)},
		"fl": {"title,nsuid_txt,playable_on_txt,type,originally_for_t"}, "wt": {"json"},
	}
	if err := c.getJSON(ctx, nintendoEuropeURL, q, &answer); err != nil {
		return nil, err
	}
	if answer.Response.Docs == nil {
		return nil, errors.New("no products in the answer for Europe")
	}
	var out []nintendoEntry
	for _, d := range *answer.Response.Docs {
		dlc, platforms := d.Type == "DLC", d.Platforms
		if dlc {
			platforms = strings.Split(d.MadeFor, ",")
		}
		out = append(out, nintendoEntry{
			ids: d.IDs, title: strings.TrimSpace(d.Title), dlc: dlc,
			platforms: nintendoPlatforms(slices.Contains(platforms, "HAC"), slices.Contains(platforms, "BEE")),
		})
	}
	return out, nil
}

// nintendoAmericas is the catalogue of one American country.
type nintendoAmericas struct{ index string }

func (a nintendoAmericas) search(ctx context.Context, c *Client, title string) ([]nintendoEntry, error) {
	return a.ask(ctx, c, url.Values{"query": {title}, "hitsPerPage": {strconv.Itoa(nintendoSearchLimit)}})
}

// byID asks by the catalogue's own IDs, as it can't be filtered on Nintendo's:
// 70010000105526 is 7100105526 there.
func (a nintendoAmericas) byID(ctx context.Context, c *Client, ids []string) ([]nintendoEntry, error) {
	filters := make([]string, len(ids))
	for i, id := range ids {
		filters[i] = "objectID:" + id[:1] + id[3:4] + id[6:]
	}
	return a.ask(ctx, c, url.Values{"filters": {strings.Join(filters, " OR ")}, "hitsPerPage": {strconv.Itoa(len(ids))}})
}

func (a nintendoAmericas) ask(ctx context.Context, c *Client, q url.Values) ([]nintendoEntry, error) {
	var answer struct {
		Hits *[]struct {
			ID       string `json:"nsuid"`
			Title    string `json:"title"`
			Platform string `json:"platformCode"`
			// OnlyDLC is set on DLC, and on a bundle without a game, but not on an
			// upgrade pack.
			OnlyDLC bool `json:"isOnlyDlc"`
		} `json:"hits"`
	}
	q.Set("x-algolia-application-id", nintendoAmericasApp)
	q.Set("x-algolia-api-key", nintendoAmericasKey)
	q.Set("attributesToRetrieve", "nsuid,title,platformCode,isOnlyDlc")
	q.Set("attributesToHighlight", "")
	if err := c.getJSON(ctx, nintendoAmericasURL+a.index, q, &answer); err != nil {
		return nil, err
	}
	if answer.Hits == nil {
		return nil, errors.New("no products in the answer for the Americas")
	}
	var out []nintendoEntry
	for _, h := range *answer.Hits {
		platforms := nintendoPlatforms(h.Platform == "NINTENDO_SWITCH", h.Platform == "NINTENDO_SWITCH_2")
		upgrade := strings.HasPrefix(h.ID, nintendoDLC) && !h.OnlyDLC
		if upgrade || platforms == nil || !nintendoProductID.MatchString(h.ID) {
			continue
		}
		out = append(out, nintendoEntry{ids: []string{h.ID}, title: strings.TrimSpace(h.Title), platforms: platforms, dlc: h.OnlyDLC})
	}
	return out, nil
}

// nintendoJapan is the catalogue of Japan.
type nintendoJapan struct{}

// search leaves out bundles: many are season passes, and nothing in the
// catalogue tells those from a game sold with its DLC.
func (j nintendoJapan) search(ctx context.Context, c *Client, title string) ([]nintendoEntry, error) {
	// A game sold on card and as a download is listed twice.
	found, err := j.ask(ctx, c, url.Values{"q": {title}, "limit": {strconv.Itoa(2 * nintendoSearchLimit)}})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(e nintendoEntry) bool { return strings.HasPrefix(e.ids[0], nintendoBundle) }), nil
}

func (j nintendoJapan) byID(ctx context.Context, c *Client, ids []string) ([]nintendoEntry, error) {
	return j.ask(ctx, c, url.Values{"fq": {"id:(" + strings.Join(ids, " OR ") + ")"}, "limit": {strconv.Itoa(len(ids))}})
}

func (nintendoJapan) ask(ctx context.Context, c *Client, q url.Values) ([]nintendoEntry, error) {
	var answer struct {
		Result struct {
			Items *[]struct {
				ID       string `json:"nsuid"`
				Title    string `json:"title"`
				Platform string `json:"hard"`
			} `json:"items"`
		} `json:"result"`
	}
	if err := c.getJSON(ctx, nintendoJapanURL, q, &answer); err != nil {
		return nil, err
	}
	if answer.Result.Items == nil {
		return nil, errors.New("no products in the answer for Japan")
	}
	var out []nintendoEntry
	for _, i := range *answer.Result.Items {
		platforms := nintendoPlatforms(i.Platform == "1_HAC", i.Platform == "05_BEE")
		title, dlc := strings.TrimSpace(i.Title), strings.HasPrefix(i.ID, nintendoDLC)
		if platforms == nil || !nintendoProductID.MatchString(i.ID) || (dlc && nintendoUpgrade.MatchString(title)) {
			continue
		}
		out = append(out, nintendoEntry{ids: []string{i.ID}, title: title, platforms: platforms, dlc: dlc})
	}
	return out, nil
}
