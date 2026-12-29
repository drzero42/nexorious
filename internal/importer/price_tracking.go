package importer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"slices"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// NewExportPriceTracking returns a wishlisted game's price tracking as an
// export holds it, nil when it has none.
func NewExportPriceTracking(s *pricetracking.Saved) *importmodel.PriceTracking {
	if s == nil {
		return nil
	}
	out := &importmodel.PriceTracking{WantedPlatforms: s.Platforms, WantedStorefronts: s.Storefronts}
	if s.Target == nil {
		return out
	}
	t := &importmodel.PriceTarget{
		MinDiscount: s.Target.MinDiscount, Platforms: s.Target.Platforms, Storefronts: s.Target.Storefronts,
		Sellers: []importmodel.PriceSeller{}, Listings: []importmodel.PriceListing{},
	}
	for _, f := range s.Target.Sellers {
		t.Sellers = append(t.Sellers, importmodel.PriceSeller{
			Seller: f.Seller, Outcome: string(f.Outcome), IGDBProductIDs: append([]string{}, f.Products...),
		})
	}
	for _, l := range s.Target.Listings {
		e := importmodel.PriceListing{Seller: l.Seller, ProductID: l.ProductID, Title: l.Title, URL: l.URL, Platforms: l.Platforms}
		if l.MaxPrice != nil {
			e.MaxPrice = &importmodel.MaxPrice{Amount: *l.MaxPrice, Currency: l.MaxPriceCurrency}
		}
		t.Listings = append(t.Listings, e)
	}
	out.Target = t
	return out
}

// readPriceTracking reads the price tracking of an export's game record, nil
// when it has none. A value of the wrong type is read as a missing one, so it
// doesn't cost the game.
func readPriceTracking(ctx context.Context, raw json.RawMessage) *importmodel.PriceTracking {
	if len(raw) == 0 {
		return nil
	}
	var p *importmodel.PriceTracking
	if err := json.Unmarshal(raw, &p); err != nil {
		slog.WarnContext(ctx, "import: price tracking has a value of the wrong type", logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
		// Unmarshal reads the rest all the same.
		if _, ok := errors.AsType[*json.UnmarshalTypeError](err); !ok {
			return nil
		}
	}
	return p
}

// PriceTracking returns the price tracking to restore for a game imported for
// userID, nil when g carries none. A value that is not valid is left out with a
// warning:
//
//   - an unknown Platform, or a Storefront without a Seller;
//   - what was found at an unknown Seller, or an unknown outcome of it;
//   - a Listing at an unknown Seller, without a product, title or known
//     Platform, or whose link isn't https;
//   - a maximum price below 0 or without a currency.
//
// An invalid minimum discount is the user's default, and so are the Platforms
// or Storefronts a game is tracked for when none is left.
func PriceTracking(ctx context.Context, idb bun.IDB, prices *pricetracking.Module, userID string, g importmodel.Game) (*pricetracking.Saved, error) {
	p := g.PriceTracking
	if p == nil {
		return nil, nil
	}
	platforms := func(names []string) ([]string, error) {
		var out []string
		for _, name := range names {
			if slices.Contains(out, name) {
				continue
			}
			if _, ok, err := seeded(ctx, idb, "platforms", name); err != nil {
				return nil, err
			} else if !ok {
				leaveOut(ctx, "unknown platform", name)
				continue
			}
			out = append(out, name)
		}
		return out, nil
	}
	storefronts := func(slugs []string) []string {
		var out []string
		for _, slug := range slugs {
			if !slices.Contains(prices.Storefronts(), slug) {
				leaveOut(ctx, "storefront has no prices to track", slug)
			} else if !slices.Contains(out, slug) {
				out = append(out, slug)
			}
		}
		return out
	}

	var out pricetracking.Saved
	var err error
	if out.Platforms, err = platforms(p.WantedPlatforms); err != nil {
		return nil, err
	}
	out.Storefronts = storefronts(p.WantedStorefronts)
	if p.Target == nil {
		return &out, nil
	}

	defaults, err := prices.Defaults(ctx, userID)
	if err != nil {
		return nil, err
	}
	t := &pricetracking.SavedTarget{MinDiscount: p.Target.MinDiscount}
	if !pricetracking.ValidMinDiscount(t.MinDiscount) {
		useDefault(ctx, "invalid minimum discount", t.MinDiscount)
		t.MinDiscount = defaults.MinDiscount
	}
	if t.Platforms, err = platforms(p.Target.Platforms); err != nil {
		return nil, err
	}
	if t.Platforms == nil {
		useDefault(ctx, "no known platform", p.Target.Platforms)
		t.Platforms = defaults.Platforms
	}
	if t.Storefronts = storefronts(p.Target.Storefronts); t.Storefronts == nil {
		useDefault(ctx, "no known storefront", p.Target.Storefronts)
		t.Storefronts = defaults.Storefronts
	}
	for _, f := range p.Target.Sellers {
		outcome := pricetracking.Outcome(f.Outcome)
		if !slices.Contains(prices.Sellers(), f.Seller) {
			leaveOut(ctx, "unknown seller", f.Seller)
			continue
		}
		if !outcome.Valid() {
			leaveOut(ctx, "unknown outcome at a seller", f.Outcome)
			outcome = ""
		}
		t.Sellers = append(t.Sellers, pricetracking.SavedSeller{Seller: f.Seller, Products: f.IGDBProductIDs, Outcome: outcome})
	}
	for _, l := range p.Target.Listings {
		if !slices.Contains(prices.Sellers(), l.Seller) {
			leaveOut(ctx, "listing at an unknown seller", l.Seller)
			continue
		}
		if l.ProductID == "" || l.Title == "" {
			leaveOut(ctx, "listing without a product or title", l.ProductID)
			continue
		}
		if u, err := url.Parse(l.URL); err != nil || u.Scheme != "https" || u.Host == "" {
			leaveOut(ctx, "listing whose link isn't https", l.URL)
			continue
		}
		s := pricetracking.SavedListing{Seller: l.Seller, ProductID: l.ProductID, Title: l.Title, URL: l.URL}
		if s.Platforms, err = platforms(l.Platforms); err != nil {
			return nil, err
		}
		if s.Platforms == nil {
			leaveOut(ctx, "listing without a known platform", l.ProductID)
			continue
		}
		if m := l.MaxPrice; m != nil {
			if m.Amount < 0 || !currencyCode.MatchString(m.Currency) {
				leaveOut(ctx, "invalid maximum price", l.ProductID)
			} else {
				s.MaxPrice, s.MaxPriceCurrency = &m.Amount, m.Currency
			}
		}
		t.Listings = append(t.Listings, s)
	}
	out.Target = t
	return &out, nil
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// useDefault warns that the user's default takes the place of a value of a game's
// price tracking.
func useDefault(ctx context.Context, why string, value any) {
	slog.WarnContext(ctx, "import: price tracking: "+why+", using the default", "value", value, logging.Cat(logging.CategoryValidation))
}

// leaveOut warns that a value of a game's price tracking is not restored.
func leaveOut(ctx context.Context, why string, value any) {
	slog.WarnContext(ctx, "import: price tracking: "+why+", left out", "value", value, logging.Cat(logging.CategoryValidation))
}
