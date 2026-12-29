package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// SellerNames are the names users know the Sellers by. Build it with
// LoadSellerNames.
type SellerNames map[string]string

// LoadSellerNames returns the names of the Sellers: a key seller has one of its
// own, the others go by their Storefront's.
func LoadSellerNames(ctx context.Context, db bun.IDB) (SellerNames, error) {
	var storefronts []struct {
		Name        string `bun:"name"`
		DisplayName string `bun:"display_name"`
	}
	if err := db.NewRaw(`SELECT name, display_name FROM storefronts`).Scan(ctx, &storefronts); err != nil {
		return nil, fmt.Errorf("load the names of storefronts: %w", err)
	}
	names := SellerNames{}
	for _, s := range storefronts {
		names[s.Name] = s.DisplayName
	}
	for _, s := range seller.All() {
		if f := s.Facts(); f.DisplayName != "" {
			names[f.Name] = f.DisplayName
		}
	}
	return names, nil
}

// Of returns the name of the Seller called sellerName in the database, which is
// what an unknown one is named.
func (n SellerNames) Of(sellerName string) string {
	if name := n[sellerName]; name != "" {
		return name
	}
	return sellerName
}
