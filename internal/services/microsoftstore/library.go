package microsoftstore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// Slug is the storefront's slug.
	Slug = "microsoft-store"

	// Market and language the Store is asked in. Titles in English match
	// IGDB best.
	market   = "US"
	language = "en-US"

	// collectionsPageSize is how many items one Collections page asks for.
	collectionsPageSize = 100
	// maxCollectionsPages bounds a list that never ends. Microsoft allows
	// about 100 Collections queries per user in five minutes.
	maxCollectionsPages = 90
	// catalogBatch is how many products one catalog request names.
	catalogBatch = 20

	// subscriptionIDPrefix starts the product id of every Game Pass and
	// Gold subscription.
	subscriptionIDPrefix = "CFQ7TTC0"

	platformWindows    = "pc-windows"
	platformXboxOne    = "xbox-one"
	platformXboxSeries = "xbox-series"
	platformXbox360    = "xbox-360"

	// xbox360PackagePrefix starts the package family name of every Xbox 360
	// game the Store carries as a backward-compatible product.
	xbox360PackagePrefix = "Xbox360BackwardCompatibil."
)

// item is one product in an account's Collections list.
type item struct {
	ProductID         string `json:"productId"`
	ProductKind       string `json:"productKind"`
	Status            string `json:"status"`
	SkuType           string `json:"skuType"`
	IsTrial           bool   `json:"isTrial"`
	LicensingRequired bool   `json:"licensingRequired"`
}

// listedKinds are the Collections product kinds a sync reads: games, and the
// add-ons a game's DLC is sold as. Microsoft sells some DLC (season passes,
// add-on bundles) as consumables; in-game currency is an UnmanagedConsumable,
// and IGDB, not the kind, decides which add-ons are DLC (internal/dlcimport).
var listedKinds = []string{kindGame, "Durable", "Consumable"}

// kindGame is the Collections product kind of a game.
const kindGame = "Game"

// classify says whether a Collections item is a product the account has that
// a sync reads, and how: owned, or through a subscription for a Games with
// Gold grant, which is playable only while subscribed.
func classify(it item) (enum.OwnershipStatus, bool) {
	switch {
	case it.ProductID == "",
		strings.HasPrefix(strings.ToUpper(it.ProductID), subscriptionIDPrefix),
		!slices.Contains(listedKinds, it.ProductKind),
		it.Status != "Active",
		it.IsTrial, it.SkuType == "Trial":
		return "", false
	case it.LicensingRequired:
		return enum.OwnershipSubscription, true
	}
	return enum.OwnershipOwned, true
}

// owned is a product the account has, before the catalog names it.
type owned struct {
	productID string
	ownership enum.OwnershipStatus
	// listedAsGame is whether it is listed as a game: Collections labels it
	// one, or it is an Xbox 360 purchase. Only such a product can be a game
	// in the library; any product can be an add-on.
	listedAsGame bool
}

// ownedProducts reads the account's whole Collections list and returns the
// games and add-ons in it. A list that cannot be read to its end is an
// error: a short list would be taken for games the account no longer has.
func (c *Client) ownedProducts(ctx context.Context, s session) ([]owned, error) {
	body := map[string]any{
		"maxPageSize":       collectionsPageSize,
		"excludeDuplicates": true,
		"market":            market,
		"validityType":      "All",
		"beneficiaries": []map[string]string{{
			"identityType":         "xuid",
			"identityValue":        s.account.XUID,
			"localTicketReference": "nexorious",
		}},
	}
	header := http.Header{
		"Authorization": {s.authorization},
		"Ms-Cv":         {correlationVector()},
	}
	var products []owned
	seen := make(map[string]struct{})
	for page := 1; page <= maxCollectionsPages; page++ {
		var answer struct {
			Items             *[]item `json:"items"`
			ContinuationToken string  `json:"continuationToken"`
		}
		status, _, err := c.postJSON(ctx, c.endpoints.Collections+"/v7.0/collections/query", header, body, &answer)
		if err != nil {
			return nil, fmt.Errorf("microsoft store: owned games page %d: %w", page, err)
		}
		if status == http.StatusTooManyRequests {
			return nil, fmt.Errorf("%w: microsoft store: owned games page %d", storefrontadapter.ErrRateLimited, page)
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("microsoft store: owned games page %d: status %d", page, status)
		}
		if answer.Items == nil {
			return nil, &storefrontadapter.IncompleteLibraryError{Message: fmt.Sprintf("Microsoft sent no list of owned games on page %d; sync again later", page)}
		}
		for _, it := range *answer.Items {
			ownership, ok := classify(it)
			if !ok {
				continue
			}
			if _, dup := seen[it.ProductID]; dup {
				continue
			}
			seen[it.ProductID] = struct{}{}
			products = append(products, owned{productID: it.ProductID, ownership: ownership, listedAsGame: it.ProductKind == kindGame})
		}
		if answer.ContinuationToken == "" {
			return products, nil
		}
		body["continuationToken"] = answer.ContinuationToken
	}
	return nil, &storefrontadapter.IncompleteLibraryError{Message: fmt.Sprintf("Microsoft listed more than %d pages of owned products; sync again later", maxCollectionsPages)}
}

// correlationVector is a fresh MS-CV header value.
func correlationVector() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) //nolint:errcheck // crypto/rand.Read never fails
	return strings.ToUpper(hex.EncodeToString(b[:])) + ".0"
}

// product is one catalog entry, as far as a sync reads it.
type product struct {
	ProductID           string `json:"ProductId"`
	ProductKind         string `json:"ProductKind"`
	LocalizedProperties []struct {
		ProductTitle string `json:"ProductTitle"`
	} `json:"LocalizedProperties"`
	Properties struct {
		IsDemo                   bool     `json:"IsDemo"`
		PackageFamilyName        string   `json:"PackageFamilyName"`
		XboxConsoleGenCompatible []string `json:"XboxConsoleGenCompatible"`
	} `json:"Properties"`
	MarketProperties []struct {
		RelatedProducts []struct {
			RelatedProductID string `json:"RelatedProductId"`
			RelationshipType string `json:"RelationshipType"`
		} `json:"RelatedProducts"`
	} `json:"MarketProperties"`
	DisplaySkuAvailabilities []struct {
		Sku struct {
			Properties struct {
				XboxXPA  bool `json:"XboxXPA"`
				Packages []struct {
					PlatformDependencies []struct {
						PlatformName string `json:"PlatformName"`
					} `json:"PlatformDependencies"`
				} `json:"Packages"`
				BundledSkus []struct {
					BigID string `json:"BigId"`
				} `json:"BundledSkus"`
			} `json:"Properties"`
		} `json:"Sku"`
	} `json:"DisplaySkuAvailabilities"`
}

func (p product) title() string {
	if len(p.LocalizedProperties) == 0 {
		return ""
	}
	return strings.TrimSpace(p.LocalizedProperties[0].ProductTitle)
}

// addOnParent is the product id of the game the product is an add-on of, or
// empty when the catalog names none: the product is no add-on.
func (p product) addOnParent() string {
	for _, m := range p.MarketProperties {
		for _, r := range m.RelatedProducts {
			if r.RelationshipType == "addOnParent" && r.RelatedProductID != "" {
				return r.RelatedProductID
			}
		}
	}
	return ""
}

// bundledAddOns is the add-ons among the products the product is made of,
// looked up in parts, and whether it is made of add-ons only: a DLC bundle,
// which is no game. A part parts does not hold is taken for no add-on.
func (p product) bundledAddOns(parts map[string]product) (addOns []product, onlyAddOns bool) {
	ids := p.bundled()
	for _, id := range ids {
		if part, ok := parts[id]; ok && part.addOnParent() != "" {
			addOns = append(addOns, part)
		}
	}
	return addOns, len(ids) > 0 && len(addOns) == len(ids)
}

// bundled is the products a bundle is made of. A bundle has no packages of
// its own.
func (p product) bundled() []string {
	var ids []string
	for _, a := range p.DisplaySkuAvailabilities {
		for _, b := range a.Sku.Properties.BundledSkus {
			if b.BigID != "" && !slices.Contains(ids, b.BigID) {
				ids = append(ids, b.BigID)
			}
		}
	}
	return ids
}

// platformSet is which platforms a product runs on.
type platformSet struct{ windows, xbox360, xboxOne, xboxSeries bool }

func (s platformSet) union(o platformSet) platformSet {
	return platformSet{s.windows || o.windows, s.xbox360 || o.xbox360, s.xboxOne || o.xboxOne, s.xboxSeries || o.xboxSeries}
}

func (s platformSet) slugs() []string {
	var out []string
	if s.xbox360 {
		out = append(out, platformXbox360)
	}
	if s.windows {
		out = append(out, platformWindows)
	}
	if s.xboxOne {
		out = append(out, platformXboxOne)
	}
	if s.xboxSeries {
		out = append(out, platformXboxSeries)
	}
	return out
}

// platforms reads a product's own platforms: Windows from a Windows package
// or the Play Anywhere mark, and the Xbox generations the catalog says it
// runs on. A console package with no generation named is taken as Xbox One.
// An Xbox 360 game is an Xbox 360 game only, though the catalog lists the
// newer consoles that can run it.
func (p product) platforms() platformSet {
	var s platformSet
	if strings.HasPrefix(p.Properties.PackageFamilyName, xbox360PackagePrefix) {
		return platformSet{xbox360: true}
	}
	console := false
	for _, a := range p.DisplaySkuAvailabilities {
		if a.Sku.Properties.XboxXPA {
			s.windows = true
		}
		for _, pkg := range a.Sku.Properties.Packages {
			for _, dep := range pkg.PlatformDependencies {
				switch dep.PlatformName {
				case "Windows.Desktop", "Windows.Universal":
					s.windows = true
				case "Windows.Xbox":
					console = true
				}
			}
		}
	}
	for _, gen := range p.Properties.XboxConsoleGenCompatible {
		switch gen {
		case "ConsoleGen8":
			s.xboxOne = true
		case "ConsoleGen9":
			s.xboxSeries = true
		}
	}
	if console && !s.xboxOne && !s.xboxSeries {
		s.xboxOne = true
	}
	return s
}

// catalog looks products up in the Store's public catalog, catalogBatch at a
// time. A product the catalog leaves out of a batch is asked for once more
// alone: one bad id can shorten a whole batch.
func (c *Client) catalog(ctx context.Context, ids []string) (map[string]product, error) {
	found := make(map[string]product, len(ids))
	for batch := range slices.Chunk(ids, catalogBatch) {
		products, err := c.catalogRequest(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, p := range products {
			found[p.ProductID] = p
		}
		if len(batch) == 1 {
			continue
		}
		for _, id := range batch {
			if _, ok := found[id]; ok {
				continue
			}
			products, err := c.catalogRequest(ctx, []string{id})
			if err != nil {
				return nil, err
			}
			for _, p := range products {
				found[p.ProductID] = p
			}
		}
	}
	return found, nil
}

func (c *Client) catalogRequest(ctx context.Context, ids []string) ([]product, error) {
	q := url.Values{
		"bigIds":    {strings.Join(ids, ",")},
		"market":    {market},
		"languages": {language + ",neutral"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoints.Catalog+"/v7.0/products?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("microsoft store: catalog: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req) //nolint:gosec // the host is one of the Client's fixed endpoints
	if err != nil {
		return nil, fmt.Errorf("microsoft store: catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w: microsoft store: catalog", storefrontadapter.ErrRateLimited)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("microsoft store: catalog: status %d", resp.StatusCode)
	}
	var answer struct {
		Products []product `json:"Products"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("microsoft store: catalog: decode answer: %w", err)
	}
	return answer.Products, nil
}

// GetLibrary lists the games the account accessToken belongs to has, a
// catalog batch at a time, and returns its Owned extras: the add-ons it has
// that the catalog names a game for. A DLC bundle (a product Collections
// lists as a game, made of add-ons only) is its add-ons, and an edition's
// add-ons are Owned extras too. Nothing is handed to onBatch until the whole
// list of owned products has been read, and no extras are returned unless
// the whole library was.
func (c *Client) GetLibrary(ctx context.Context, accessToken string, onBatch func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error) {
	s, err := c.signIn(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	products, err := c.ownedProducts(ctx, s)
	if err != nil {
		return nil, err
	}
	history, err := c.playHistory(ctx, s)
	if err != nil {
		return nil, err
	}
	if products, err = c.addXbox360Purchases(ctx, s, products, history.xbox360); err != nil {
		return nil, err
	}
	var extras ownedExtras
	unknown := 0
	for batch := range slices.Chunk(products, catalogBatch) {
		ids := make([]string, len(batch))
		for i, g := range batch {
			ids[i] = g.productID
		}
		found, err := c.catalog(ctx, ids)
		if err != nil {
			return nil, err
		}
		// A bundle's platforms are those of the products in it, and its
		// add-ons are Owned extras.
		var parts []string
		for _, p := range found {
			parts = append(parts, p.bundled()...)
		}
		var partProducts map[string]product
		if len(parts) > 0 {
			if partProducts, err = c.catalog(ctx, parts); err != nil {
				return nil, err
			}
		}
		var entries []storefrontadapter.ExternalGameEntry
		for _, g := range batch {
			p, ok := found[g.productID]
			if !ok || p.title() == "" {
				unknown++
				continue
			}
			if p.Properties.IsDemo {
				continue
			}
			if p.addOnParent() != "" {
				extras.add(p, g.ownership)
				continue
			}
			if !g.listedAsGame {
				continue
			}
			addOns, onlyAddOns := p.bundledAddOns(partProducts)
			for _, part := range addOns {
				extras.add(part, g.ownership)
			}
			if onlyAddOns {
				continue
			}
			platforms := p.platforms()
			if len(platforms.slugs()) == 0 {
				for _, id := range p.bundled() {
					platforms = platforms.union(partProducts[id].platforms())
				}
			}
			entry := storefrontadapter.ExternalGameEntry{
				ExternalID: g.productID,
				// IGDB keeps Microsoft Store product IDs in upper case and
				// matches them exactly; Microsoft's own answers do not agree on
				// the case.
				IGDBStoreID:     strings.ToUpper(g.productID),
				Title:           p.title(),
				Platforms:       platforms.slugs(),
				OwnershipStatus: g.ownership,
				StoreLink:       g.productID,
				// Collections labels some add-ons as games, and not every
				// one is named so in the catalog: the name marks them, and
				// the sync skips one IGDB has no match for.
				NotAGame: storefrontadapter.NotAGameByName(p.title()),
			}
			if count, ok := history.achievements[strings.ToUpper(g.productID)]; ok {
				entry.AchievementsUnlocked = &count.unlocked
				entry.AchievementsTotal = &count.total
			}
			entries = append(entries, entry)
		}
		if len(entries) > 0 {
			if err := onBatch(entries); err != nil {
				return nil, err
			}
		}
	}
	if unknown > 0 {
		slog.WarnContext(ctx, "microsoft store: owned products the catalog does not know were left out",
			"count", unknown, logging.KeySource, Slug, logging.Cat(logging.CategoryExternalAPI))
	}
	return c.extrasWithParents(ctx, extras)
}

// ownedExtras are the add-ons a library holds, each once, in the order
// found.
type ownedExtras struct {
	list  []ownedAddOn
	index map[string]int
}

// ownedAddOn is an add-on the account has, before its game is named.
type ownedAddOn struct {
	product   product
	ownership enum.OwnershipStatus
}

// add adds an add-on. One the account has both owned and through a
// subscription is owned.
func (e *ownedExtras) add(p product, ownership enum.OwnershipStatus) {
	if i, ok := e.index[p.ProductID]; ok {
		if ownership == enum.OwnershipOwned {
			e.list[i].ownership = ownership
		}
		return
	}
	if e.index == nil {
		e.index = make(map[string]int)
	}
	e.index[p.ProductID] = len(e.list)
	e.list = append(e.list, ownedAddOn{product: p, ownership: ownership})
}

// extrasWithParents looks up the game of each add-on in the catalog and
// returns the add-ons as Owned extras. An add-on whose game the catalog does not know is left out: nothing
// names its game.
func (c *Client) extrasWithParents(ctx context.Context, extras ownedExtras) ([]storefrontadapter.OwnedExtra, error) {
	out := []storefrontadapter.OwnedExtra{}
	if len(extras.list) == 0 {
		return out, nil
	}
	var parentIDs []string
	seen := make(map[string]struct{})
	for _, a := range extras.list {
		id := a.product.addOnParent()
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			parentIDs = append(parentIDs, id)
		}
	}
	parents, err := c.catalog(ctx, parentIDs)
	if err != nil {
		return nil, err
	}
	unknown := 0
	for _, a := range extras.list {
		parent, ok := parents[a.product.addOnParent()]
		if !ok || parent.title() == "" {
			unknown++
			continue
		}
		// An add-on with no platforms of its own runs where its game does.
		platforms := a.product.platforms().slugs()
		if len(platforms) == 0 {
			platforms = parent.platforms().slugs()
		}
		out = append(out, storefrontadapter.OwnedExtra{
			ExternalID: a.product.ProductID,
			// In upper case, as a game's (GetLibrary).
			IGDBStoreID:      strings.ToUpper(a.product.ProductID),
			Title:            a.product.title(),
			Platforms:        platforms,
			OwnershipStatus:  a.ownership,
			ParentExternalID: parent.ProductID,
			ParentTitle:      parent.title(),
		})
	}
	if unknown > 0 {
		slog.WarnContext(ctx, "microsoft store: add-ons whose game the catalog does not know were left out",
			"count", unknown, logging.KeySource, Slug, logging.Cat(logging.CategoryExternalAPI))
	}
	return out, nil
}

// LibraryClient is the Microsoft calls a sync needs; *Client implements it.
type LibraryClient interface {
	Refresh(ctx context.Context, refreshToken string) (Tokens, error)
	GetLibrary(ctx context.Context, accessToken string, onBatch func([]storefrontadapter.ExternalGameEntry) error) ([]storefrontadapter.OwnedExtra, error)
}

// Adapter is the Microsoft Store library adapter for one stored refresh
// token.
type Adapter struct {
	client            LibraryClient
	refreshToken      string
	onNewRefreshToken func(refreshToken string) error
	// extras are the Owned extras of the last GetLibrary, set only when it
	// completed; extrasListed says it did.
	extras       []storefrontadapter.OwnedExtra
	extrasListed bool
}

var _ storefrontadapter.ExtraLister = (*Adapter)(nil)

// errExtrasNotFetched is GetOwnedExtras' error when no GetLibrary completed.
var errExtrasNotFetched = errors.New("microsoft store: owned extras not listed: the library was not fetched")

// NewAdapter returns the library adapter for refreshToken.
// onNewRefreshToken is given the refresh token that replaces it.
func NewAdapter(client LibraryClient, refreshToken string, onNewRefreshToken func(string) error) storefrontadapter.Adapter {
	return &Adapter{client: client, refreshToken: refreshToken, onNewRefreshToken: onNewRefreshToken}
}

// GetLibrary implements storefrontadapter.Adapter. It refreshes the sign-in,
// has the new refresh token stored, and then lists the library.
func (a *Adapter) GetLibrary(ctx context.Context, _ int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	a.extras, a.extrasListed = nil, false
	if a.refreshToken == "" {
		return storefrontadapter.ErrCredentials
	}
	tokens, err := a.client.Refresh(ctx, a.refreshToken)
	if err != nil {
		return err
	}
	if tokens.RefreshToken != a.refreshToken {
		if err := a.onNewRefreshToken(tokens.RefreshToken); err != nil {
			return err
		}
		a.refreshToken = tokens.RefreshToken
	}
	extras, err := a.client.GetLibrary(ctx, tokens.AccessToken, onBatch)
	if err != nil {
		return err
	}
	a.extras, a.extrasListed = extras, true
	return nil
}

// GetOwnedExtras implements storefrontadapter.ExtraLister: the Owned extras
// the last GetLibrary read from the same Collections list as the games, or an
// error when it did not complete.
func (a *Adapter) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	if !a.extrasListed {
		return nil, errExtrasNotFetched
	}
	return a.extras, nil
}
