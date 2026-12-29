package pricetracking

import (
	"regexp"
	"slices"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// isDLC reports whether IGDB types the game as DLC. One without a type counts
// as a game.
func (g wishlistedGame) isDLC() bool { return g.Type != nil && enum.IsDLCGameType(*g.Type) }

// canHave reports whether p may become a Listing of the game: only a DLC has
// DLC products, and nothing has extras, which IGDB can name too.
func (g wishlistedGame) canHave(p seller.Product) bool { return !p.Extra && (g.isDLC() || !p.DLC) }

// offers reports whether p is a product for the game when looked for as title,
// the game's own or what the user searched for. A DLC has the DLC products with
// just that title, as stores don't tell cosmetics from other DLC, and the sets
// whose title starts with it.
func (g wishlistedGame) offers(p seller.Product, title string) bool {
	switch {
	case !g.canHave(p):
		return false
	case !g.isDLC():
		return true
	case p.DLC:
		return titleWithoutLanguages(p.Title) == titleWithoutLanguages(title)
	default:
		return titleMatches(p.Title, title)
	}
}

// languages matches the languages that some stores put at the end of a title:
// "(English/Chinese Ver.)", "(중국어(간체자), 영어)".
var languages = regexp.MustCompile(`\((?:[^()]|\([^()]*\))*(?:English|Chinese|Korean|Japanese|Thai|영어|중국어|한국어|일본어|일어)(?:[^()]|\([^()]*\))*\)\s*$`)

// titleWithoutLanguages is plainTitle without the languages at its end.
func titleWithoutLanguages(title string) string {
	return plainTitle(languages.ReplaceAllString(title, ""))
}

// followable returns those of products that may be listed without asking the
// user: for a DLC, the DLC products.
func (g wishlistedGame) followable(products []quote) []quote {
	if !g.isDLC() {
		return products
	}
	return slices.DeleteFunc(slices.Clone(products), func(q quote) bool { return !q.DLC })
}
