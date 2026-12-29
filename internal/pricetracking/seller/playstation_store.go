package seller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/drzero42/nexorious/internal/enum"
)

const (
	playStationURL = "https://web.np.playstation.com/api/graphql/v1/op"
	// playStationStoreURL is followed by the locale and the product.
	playStationStoreURL = "https://store.playstation.com/"

	// playStationLocaleHeader names the country and language asked for.
	playStationLocaleHeader = "X-Psn-Store-Locale-Override"

	// playStationSearchLimit is how many products a search asks for, add-ons
	// included.
	playStationSearchLimit = 24
	// playStationLookUps is how many of the products found with every word of the
	// search in their title are looked up, at two requests each, and
	// playStationGuesses how many when there is none. The best come first.
	playStationLookUps = 8
	playStationGuesses = 3
	// playStationAddOnLookUps is of how many games the DLC found is looked up, at
	// mostly one request each.
	playStationAddOnLookUps = 3
	// playStationAddOnPage is how many add-ons of a game one request asks for.
	playStationAddOnPage = 100

	// playStationAddOn stands for the concept in the product ID of a DLC.
	playStationAddOn = "addon"
)

// playStationQuery is a request the store's own pages make. The API answers no
// others, and knows them by hash (ADR 0023). When Sony retires one, its answer
// is HTTP 400, "not whitelisted".
type playStationQuery struct{ name, hash string }

var (
	playStationPricing = playStationQuery{"metGetPricingDataByConceptId", "abcb311ea830e679fe2b697a27f755764535d825b24510ab1239a4ca3092bd09"}
	playStationProduct = playStationQuery{"metGetProductById", "a128042177bd93dd831164103d53b73ef790d56f51dae647064cb8f9d9fc9d1a"}
	playStationAddOns  = playStationQuery{"metGetAddOnsByTitleId", "e98d01ff5c1854409a405a5f79b5a9bcd36a5c0679fb33f4e18113c157d4d916"}
	playStationSearch  = playStationQuery{"getSearchResults", "4df6284f982e57bec70f23c77e2c219dc792eb19af7fb3d3a81767aa3f1958aa"}
)

// playStationLanguages has a language of each country's store, by deal region:
// English where there is one. A region is absent when it has no store. Russia's
// sells nothing since 2022, though the API still quotes its old prices.
var playStationLanguages = func() map[string]string {
	languages := map[string]string{
		"at": "de", "be": "nl", "br": "pt", "ch": "de", "de": "de", "es": "es", "fr": "fr", "it": "it",
		"jp": "ja", "kr": "ko", "lu": "fr", "nl": "nl", "pt": "pt", "ua": "uk",
	}
	for language, regions := range map[string]string{
		"es": "ar bo cl co cr ec gt hn mx ni pa pe py sv uy",
		"en": "ae au bg bh ca cy cz dk fi gb gr hk hr hu id ie il in is kw lb mt my no nz om pl qa ro sa se sg si sk th tr tw us za",
	} {
		for region := range strings.FieldsSeq(regions) {
			languages[region] = language
		}
	}
	return languages
}()

// playStationAreas are the UK, the rest of Europe, the Americas, Japan, the rest
// of Asia, the Middle East, and Turkey with Ukraine.
var playStationAreas = []area{{"gb", ""}, {"de", "fr"}, {"us", "ca"}, {"jp", ""}, {"hk", ""}, {"sa", ""}, {"tr", "ua"}}

// playStationPlatforms are the Platforms by the store's names for them.
var playStationPlatforms = []struct{ store, name string }{{"PS4", "playstation-4"}, {"PS5", "playstation-5"}}

// playStationGames are the store's classes of games and their editions. Those of
// DLC are many: MAP, LEVEL, SEASON_PASS, OTHER.
var playStationGames = []string{"FULL_GAME", "GAME_BUNDLE", "PREMIUM_EDITION"}

// playStationUnwanted are the classes of what is neither a game nor DLC.
var playStationUnwanted = []string{"", "DEMO", "SOUNDTRACK", "VIRTUAL_CURRENCY"}

// playStationWholeUnits are the currencies whose amounts are not in hundredths.
var playStationWholeUnits = []string{"IDR", "INR", "JPY", "KRW"}

const playStationItemID = `[A-Z0-9]{6}-[A-Z0-9]{9}_[0-9]{2}-[A-Z0-9]{16}`

var (
	// playStationProductID matches a product ID: a concept, or playStationAddOn,
	// and an item.
	playStationProductID = regexp.MustCompile(`^([0-9]+|` + playStationAddOn + `)/` + playStationItemID + `$`)
	playStationOnlyItem  = regexp.MustCompile(`^` + playStationItemID + `$`)
)

// playStationSuffix matches the consoles at the end of a title, or before the
// languages there: "PS4 & PS5", "(PS4™ & PS5™)", "(PlayStation®5)", "for PS5®".
var playStationSuffix = regexp.MustCompile(`(?i)\s+(?:for\s+)?\(?(?:PS|PlayStation)[™®]?\s?[45][™®]?(?:\s*[&＆]\s*(?:PS|PlayStation)[™®]?\s?[45][™®]?)?\)?\s*($|\()`)

// PlayStationStore is the PlayStation Store as a Seller. A product ID is the
// store's concept and product, "10000333/EP0700-PPSA04609_00-ELDENRING0000000":
// the store has prices only by concept, which is a game with all its editions.
// A DLC is in no concept's prices. It is priced with the other add-ons of its
// game's title ID, which is in its own ID, so its product ID has no concept:
// "addon/EP0700-PPSA04609_00-ELDENRINGDLC0000".
//
// It lists all of a product's offers, those for subscribers and for a trial
// included. Only the one anybody can buy counts. The same game often has other
// products in other areas of the world, in one concept.
type PlayStationStore struct{}

// NewPlayStationStore returns the PlayStation Store Seller.
func NewPlayStationStore() *PlayStationStore { return &PlayStationStore{} }

// Facts implements Seller. IGDB has the store's concepts, not its products.
// Sony publishes no limit; the rate is a modest one of our own, with room for a
// few searches of about 20 requests in a row.
func (s *PlayStationStore) Facts() Facts {
	platforms := make([]string, len(playStationPlatforms))
	for i, p := range playStationPlatforms {
		platforms[i] = p.name
	}
	return Facts{
		Name: "playstation-store", Storefront: "playstation-store", Platforms: platforms,
		BatchSize: 20, Rate: Rate{PerHour: 600, Burst: 60},
	}
}

// playStationItem is a product of a concept, or an add-on, as sold in one
// country.
type playStationItem struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Class     string   `json:"storeDisplayClassification"`
	Platforms []string `json:"platforms"`
	Offers    []struct {
		Type  string `json:"type"`
		Price struct {
			Regular    *int64 `json:"basePriceValue"`
			Current    *int64 `json:"discountedValue"`
			Currency   string `json:"currencyCode"`
			Subscriber bool   `json:"isTiedToSubscription"`
		} `json:"price"`
	} `json:"mobilectas"`
}

func (i playStationItem) platforms() []string {
	var out []string
	for _, p := range playStationPlatforms {
		if slices.Contains(i.Platforms, p.store) {
			out = append(out, p.name)
		}
	}
	return out
}

// product returns i as a Product of concept, playStationAddOn for a DLC, in
// region, Gone when nobody can buy it there without a subscription.
func (i playStationItem) product(concept, region string) (Product, error) {
	out := Product{
		ID: concept + "/" + i.ID, Title: playStationTitle(i.Name), Platforms: i.platforms(), DLC: concept == playStationAddOn, State: enum.ListingGone,
		URL: playStationStoreURL + strings.ToLower(playStationLocale(region)) + "/product/" + i.ID,
	}
	for _, offer := range i.Offers {
		if offer.Price.Subscriber || !slices.Contains([]string{"ADD_TO_CART", "PREORDER", "DOWNLOAD"}, offer.Type) {
			continue
		}
		if offer.Price.Regular == nil || offer.Price.Current == nil {
			return Product{}, fmt.Errorf("%s is for sale without a price", i.ID)
		}
		current, regular := *offer.Price.Current, *offer.Price.Regular
		if slices.Contains(playStationWholeUnits, offer.Price.Currency) {
			current, regular = current*100, regular*100
		}
		out.Price = &Price{Current: current, Regular: max(current, regular), Currency: offer.Price.Currency}
		switch {
		case offer.Type == "PREORDER":
			out.State = enum.ListingNotReleased
		case current == 0:
			out.State = enum.ListingFree
		default:
			out.State = enum.ListingPriced
		}
		break
	}
	return out, nil
}

// playStationTitle is a product's name without the consoles it is for, which
// are its Platforms. Its languages stay: they can be all that tells two apart.
func playStationTitle(name string) string {
	return strings.TrimSpace(playStationSuffix.ReplaceAllString(name, " $1"))
}

func playStationLocale(region string) string {
	return playStationLanguages[region] + "-" + strings.ToUpper(region)
}

// playStationError is an error in an answer. A concept or product the country's
// store doesn't have is one with status 404.
type playStationError struct {
	Message string `json:"message"`
	Status  int    `json:"statusCode"`
}

// ask decodes the answer to query into data. It is errNotFound when the store
// of region doesn't have what is asked for.
func (q playStationQuery) ask(ctx context.Context, c *Client, region string, variables map[string]any, data any) error {
	vars, err := json.Marshal(variables)
	if err != nil {
		return fmt.Errorf("encode variables: %w", err)
	}
	var answer struct {
		Data   json.RawMessage    `json:"data"`
		Errors []playStationError `json:"errors"`
	}
	header := http.Header{"Content-Type": {"application/json"}, playStationLocaleHeader: {playStationLocale(region)}}
	query := url.Values{
		"operationName": {q.name}, "variables": {string(vars)},
		"extensions": {`{"persistedQuery":{"version":1,"sha256Hash":"` + q.hash + `"}}`},
	}
	if err := c.getJSONWith(ctx, header, playStationURL, query, &answer); errors.Is(err, errNotFound) {
		return errors.New("the API is gone: HTTP 404")
	} else if err != nil {
		return err
	}
	for _, e := range answer.Errors {
		if e.Status != http.StatusNotFound {
			return fmt.Errorf("the store answered with an error: %s", e.Message)
		}
	}
	if len(answer.Errors) > 0 {
		return errNotFound
	}
	if len(answer.Data) == 0 {
		return errors.New("no data in the answer")
	}
	if err := json.Unmarshal(answer.Data, data); err != nil {
		return fmt.Errorf("decode data: %w", err)
	}
	return nil
}

// items returns the products of a concept in region, none when it has none
// there.
func (s *PlayStationStore) items(ctx context.Context, c *Client, concept, region string) ([]playStationItem, error) {
	var data struct {
		Concept *struct {
			Selectable *struct {
				Items []playStationItem `json:"purchasableProducts"`
			} `json:"selectableProducts"`
		} `json:"conceptRetrieve"`
	}
	err := playStationPricing.ask(ctx, c, region, map[string]any{"conceptId": concept}, &data)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("playstation store: prices: %w", err)
	}
	if data.Concept == nil {
		return nil, errors.New("playstation store: prices: no concept in the answer")
	}
	if data.Concept.Selectable == nil {
		return nil, nil
	}
	return data.Concept.Selectable.Items, nil
}

// addOns returns the add-ons ids in region, all of the game with title ID title:
// those its store has there. It asks for pages until it has them all.
func (s *PlayStationStore) addOns(ctx context.Context, c *Client, title string, ids []string, region string) ([]Product, error) {
	var out []Product
	for offset := 0; ; offset += playStationAddOnPage {
		var data struct {
			AddOns *struct {
				Items []playStationItem `json:"addOnProducts"`
				Page  struct {
					Total int `json:"totalCount"`
				} `json:"pageInfo"`
			} `json:"addOnProductsByTitleIdRetrieve"`
		}
		err := playStationAddOns.ask(ctx, c, region, map[string]any{
			"npTitleId": title, "pageArgs": map[string]int{"size": playStationAddOnPage, "offset": offset},
		}, &data)
		if errors.Is(err, errNotFound) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("playstation store: add-ons: %w", err)
		}
		if data.AddOns == nil {
			return nil, errors.New("playstation store: add-ons: none in the answer")
		}
		for _, item := range data.AddOns.Items {
			if !slices.Contains(ids, item.ID) {
				continue
			}
			p, err := item.product(playStationAddOn, region)
			if err != nil {
				return nil, fmt.Errorf("playstation store: add-ons: %w", err)
			}
			out = append(out, p)
		}
		if len(out) >= len(ids) || len(data.AddOns.Items) == 0 || offset+playStationAddOnPage >= data.AddOns.Page.Total {
			return out, nil
		}
	}
}

// playStationTitleID is the title ID in an item's ID, "PPSA04609_00": a game's own, which
// its add-ons have too.
func playStationTitleID(item string) string {
	_, rest, _ := strings.Cut(item, "-")
	title, _, _ := strings.Cut(rest, "-")
	return title
}

// Prices implements Seller.
func (s *PlayStationStore) Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error) {
	found := make(map[string]Product, len(ids))
	var unsold []string
	for _, id := range ids {
		found[id] = Product{ID: id, State: enum.ListingGone}
		if playStationProductID.MatchString(id) {
			unsold = append(unsold, id)
		}
	}
	var regions []string
	if playStationLanguages[region] != "" {
		regions = append(regions, region)
	}
	for _, asked := range append(regions, elsewhere(playStationAreas, region)...) {
		sold, err := s.concepts(ctx, c, unsold, asked)
		if err != nil {
			return nil, err
		}
		var left []string
		for _, id := range unsold {
			p, listed := sold[id]
			buyable := listed && p.State != enum.ListingGone
			if buyable && asked != region {
				p.State, p.Price = enum.ListingNotInRegion, nil
			}
			if !buyable {
				left = append(left, id)
			}
			// One sold nowhere keeps the title of the first store that lists it.
			if buyable || (listed && found[id].Title == "") {
				found[id] = p
			}
		}
		unsold = left
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		out = append(out, found[id])
	}
	return out, nil
}

// concepts returns the products of the concepts of ids in region, and the DLC
// among ids, by ID.
func (s *PlayStationStore) concepts(ctx context.Context, c *Client, ids []string, region string) (map[string]Product, error) {
	out := map[string]Product{}
	asked := map[string]bool{}
	var addOns []string
	for _, id := range ids {
		concept, item, _ := strings.Cut(id, "/")
		if concept == playStationAddOn {
			addOns = append(addOns, item)
			continue
		}
		if asked[concept] {
			continue
		}
		asked[concept] = true
		items, err := s.items(ctx, c, concept, region)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			p, err := item.product(concept, region)
			if err != nil {
				return nil, fmt.Errorf("playstation store: prices: %w", err)
			}
			out[p.ID] = p
		}
	}
	titles, byTitle := playStationByTitle(addOns)
	for _, title := range titles {
		items, err := s.addOns(ctx, c, title, byTitle[title], region)
		if err != nil {
			return nil, err
		}
		for _, p := range items {
			out[p.ID] = p
		}
	}
	return out, nil
}

// playStationByTitle groups the IDs of add-ons, each once, by title ID, and
// returns the title IDs in the order they come in.
func playStationByTitle(items []string) (titles []string, byTitle map[string][]string) {
	byTitle = map[string][]string{}
	for _, item := range items {
		title := playStationTitleID(item)
		if byTitle[title] == nil {
			titles = append(titles, title)
		}
		if !slices.Contains(byTitle[title], item) {
			byTitle[title] = append(byTitle[title], item)
		}
	}
	return titles, byTitle
}

// Search implements Seller. The search answers with prices only as text and
// without concepts, so the concept of each game titled so is looked up, and then
// priced with all its editions. The DLC titled so is priced by title ID. In a
// deal region without a store it finds nothing.
func (s *PlayStationStore) Search(ctx context.Context, c *Client, title, region string) ([]Product, error) {
	language := playStationLanguages[region]
	if language == "" {
		return nil, nil
	}
	var data struct {
		Search *struct {
			Results []playStationItem `json:"results"`
		} `json:"universalSearch"`
	}
	if err := playStationSearch.ask(ctx, c, region, map[string]any{
		"countryCode": strings.ToUpper(region), "languageCode": language, "nextCursor": "", "pageOffset": 0,
		"pageSize": playStationSearchLimit, "searchTerm": title,
	}, &data); err != nil {
		return nil, fmt.Errorf("playstation store: search: %w", err)
	}
	if data.Search == nil {
		return nil, errors.New("playstation store: search: no results in the answer")
	}
	results, most := playStationTitled(data.Search.Results, title, playStationItem.game), playStationLookUps
	if len(results) == 0 {
		results, most = data.Search.Results, playStationGuesses
	}
	var out []Product
	lookUps := 0
	priced, asked := map[string]bool{}, map[string]bool{}
	for _, result := range results {
		if !result.game() || priced[result.ID] {
			continue
		}
		if lookUps == most {
			break
		}
		lookUps++
		concept, err := s.concept(ctx, c, result.ID, region)
		if err != nil {
			return nil, err
		}
		if concept == "" || asked[concept] {
			continue
		}
		asked[concept] = true
		items, err := s.items(ctx, c, concept, region)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			priced[item.ID] = true
			p, err := item.product(concept, region)
			if err != nil {
				return nil, fmt.Errorf("playstation store: search: %w", err)
			}
			if item.game() && p.State != enum.ListingGone {
				out = append(out, p)
			}
		}
	}
	var ids []string
	for _, item := range playStationTitled(data.Search.Results, title, playStationItem.dlc) {
		ids = append(ids, item.ID)
	}
	titles, byTitle := playStationByTitle(ids)
	for _, titleID := range titles[:min(len(titles), playStationAddOnLookUps)] {
		items, err := s.addOns(ctx, c, titleID, byTitle[titleID], region)
		if err != nil {
			return nil, err
		}
		for _, p := range items {
			if p.State != enum.ListingGone {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// playStationTitled returns those of found that kind holds for, with every word
// of title in theirs. The store pads its answer with games that have nothing to do with it.
func playStationTitled(found []playStationItem, title string, kind func(playStationItem) bool) []playStationItem {
	var out []playStationItem
	for _, item := range found {
		if kind(item) && hasWords(item.Name, title) {
			out = append(out, item)
		}
	}
	return out
}

// game reports whether i is a game or an edition of one, for a Platform the
// Seller sells for, with an ID that Prices takes.
func (i playStationItem) game() bool {
	return slices.Contains(playStationGames, i.Class) && i.priceable()
}

// dlc reports whether i is DLC, for a Platform the Seller sells for, with an ID
// that Prices takes.
func (i playStationItem) dlc() bool {
	return !slices.Contains(playStationGames, i.Class) && !slices.Contains(playStationUnwanted, i.Class) && i.priceable()
}

func (i playStationItem) priceable() bool {
	return len(i.platforms()) > 0 && playStationOnlyItem.MatchString(i.ID)
}

// concept returns the concept of a product, empty when the store of region
// doesn't have it.
func (s *PlayStationStore) concept(ctx context.Context, c *Client, product, region string) (string, error) {
	var data struct {
		Product *struct {
			Concept *struct {
				ID string `json:"id"`
			} `json:"concept"`
		} `json:"productRetrieve"`
	}
	err := playStationProduct.ask(ctx, c, region, map[string]any{"productId": product}, &data)
	if errors.Is(err, errNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("playstation store: product: %w", err)
	}
	if data.Product == nil {
		return "", errors.New("playstation store: product: no product in the answer")
	}
	if data.Product.Concept == nil {
		return "", nil
	}
	return data.Product.Concept.ID, nil
}
