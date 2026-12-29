// Package seller asks the Sellers of price tracking for their products and
// prices. All lists them; each is one implementation of Seller.
//
// Prices come only from the seller itself, never from an aggregator, and a
// request says it is Nexorious wherever the seller answers one that does (ADR
// 0023). A Seller makes every request through the Client it is given, which
// says so and waits for the Seller's rate limit. The Epic Games Store's go
// through go-epicgames, which names Epic's launcher instead.
//
// A Seller only reports what it sells: internal/pricetracking computes
// discounts, decides whether a Price target is met, and stores everything.
// Every Seller passes TestSellerContract against recorded responses; adding
// one is an entry in All, its implementation and its recordings.
package seller

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/matching"
)

// Facts are what internal/pricetracking needs to know about a Seller.
type Facts struct {
	// Name identifies the Seller in the database. A Storefront's own Seller
	// has the Storefront's slug.
	Name string
	// DisplayName is what the user knows a key seller by, in every language.
	// Empty for a Storefront's own Seller, which goes by the Storefront's name.
	DisplayName string
	// Storefront is the slug of the Storefront its products redeem on.
	Storefront string
	// Platforms are the names of the Platforms it sells products for.
	Platforms []string
	// IGDBSource is IGDB's external game source for the Seller's product IDs;
	// 0 when IGDB has none.
	IGDBSource int
	// BatchSize is the most product IDs one Prices call takes.
	BatchSize int
	Rate      Rate
	// RateOf names the Seller whose rate limit this one shares, as both ask the
	// same site; empty for a limit of its own. The two have the same Rate.
	RateOf string
	// OptIn: it is asked only while the admin allows that, as asking it is a risk
	// for the server.
	OptIn bool
}

// pcPlatforms is what every product of Steam, GOG and the Epic Games Store
// counts for, and every download for one of them at itch.io and every product for
// one of them at Humble Bundle, whatever systems its store page names: a Windows
// game also runs on Linux through Proton (#2189).
var pcPlatforms = []string{"pc-windows", "mac", "pc-linux"}

// Rate is a Seller's rate limit, shared by every user on the server. At most
// Burst + PerHour requests are made in any hour.
type Rate struct {
	PerHour int
	Burst   int
	// PathPrefix limits only the requests whose URL path starts with it, for a
	// Seller that limits only a part of its API. Empty limits every request.
	PathPrefix string
}

// Product is one thing a Seller sells, as it sells it in one deal region.
type Product struct {
	// ID is the Seller's own ID, in the form its Prices takes.
	ID string
	// Title and URL are empty for a product the Seller doesn't know.
	Title string
	URL   string
	// Platforms are the names of the Platforms the product is for, all of them
	// in Facts.Platforms. Empty for a product the Seller doesn't know, or sells
	// for none of them.
	Platforms []string
	// DLC: the product adds to a game and doesn't include it, such as a DLC, a
	// season pass or a cosmetic pack, which Sellers don't tell apart. False for a
	// set with the game.
	DLC bool
	// Extra: the product is a demo, a soundtrack or an artbook.
	Extra bool
	State enum.ListingState
	// Price is nil unless the product is priced, free, or not yet released
	// with a pre-order price.
	Price *Price
}

// Price is what a product costs. Amounts are hundredths of the currency, also
// for a currency without decimals: 2040 JPY is 204000.
type Price struct {
	Current  int64
	Regular  int64
	Currency string
}

// Seller is one place products are bought from.
//
// An error means only that the Seller didn't answer. Everything it does
// answer, including that it doesn't know a product, is a Product's State.
type Seller interface {
	Facts() Facts
	// Search returns the products the Seller finds by title in a deal region,
	// editions and DLC included, with their prices. It may return unrelated
	// products, but leaves out the soundtracks, demos, currency and upgrades it
	// can tell apart.
	Search(ctx context.Context, c *Client, title, region string) ([]Product, error)
	// Prices returns one Product for each of ids, which are at most
	// Facts.BatchSize, in any order. A product the Seller doesn't know is Gone.
	Prices(ctx context.Context, c *Client, ids []string, region string) ([]Product, error)
}

// extraTitle matches the title of a soundtrack or artbook, for a Seller that
// files those as DLC.
var extraTitle = regexp.MustCompile(`(?i)\b(soundtrack|ost|art ?book)\b`)

// demoTitle matches the title of a demo, for a Seller that files one as a game.
var demoTitle = regexp.MustCompile(`(?i)\bdemo[)\]]?$`)

// otherRegion returns the country asked about a product that can't be bought in
// region, to tell "not sold there" from Gone.
func otherRegion(region string) string {
	if region == "us" {
		return "de"
	}
	return "us"
}

// area is a part of the world with product IDs of its own: the deal region
// asked about its products, and one to ask instead when that is the user's own,
// empty when there is none.
type area struct{ region, instead string }

// elsewhere returns the deal regions asked about a product of one of areas that
// can't be bought in region.
func elsewhere(areas []area, region string) []string {
	var out []string
	for _, a := range areas {
		if a.region == region {
			a.region = a.instead
		}
		if a.region != "" {
			out = append(out, a.region)
		}
	}
	return out
}

// hasWords reports whether name has every word of title.
func hasWords(name, title string) bool {
	words := func(s string) []string {
		return strings.FieldsFunc(matching.NormalizeTitle(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	has := words(name)
	return !slices.ContainsFunc(words(title), func(w string) bool { return !slices.Contains(has, w) })
}

// All returns every registered Seller, in the order they are shown.
func All() []Seller {
	humble := NewHumbleBundle()
	return []Seller{NewSteam(), humble.SteamKeys(), NewGOG(), NewMicrosoftStore(), NewNintendoEShop(), NewPlayStationStore(), NewEpicGamesStore(), NewItchIO(), humble}
}
