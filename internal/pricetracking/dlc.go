package pricetracking

import (
	"slices"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// isDLC reports whether IGDB types the game as DLC. One without a type counts
// as a game.
func (g wishlistedGame) isDLC() bool { return g.Type != nil && enum.IsDLCGameType(*g.Type) }

// canHave reports whether p may become a Listing of the game: only a DLC has
// DLC products.
func (g wishlistedGame) canHave(p seller.Product) bool { return g.isDLC() || !p.DLC }

// offers reports whether p is a product for the game when looked for as title,
// the game's own or what the user searched for. A DLC has the DLC products with
// just that title, as stores don't tell cosmetics from other DLC, and the sets
// whose title starts with it.
func (g wishlistedGame) offers(p seller.Product, title string) bool {
	switch {
	case !g.isDLC():
		return g.canHave(p)
	case p.DLC:
		return plainTitle(p.Title) == plainTitle(title)
	default:
		return titleMatches(p.Title, title)
	}
}

// followable returns those of products that may be listed without asking the
// user: for a DLC, the DLC products.
func (g wishlistedGame) followable(products []quote) []quote {
	if !g.isDLC() {
		return products
	}
	return slices.DeleteFunc(slices.Clone(products), func(q quote) bool { return !q.DLC })
}
