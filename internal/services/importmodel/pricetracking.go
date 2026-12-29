package importmodel

import "encoding/json"

// PriceTracking is the price tracking of a wishlisted game. A Nexorious export
// holds it in this shape too, so its keys are the file's.
type PriceTracking struct {
	// WantedPlatforms and WantedStorefronts are those the user chose for the
	// game, empty for their defaults.
	WantedPlatforms   []string `json:"wanted_platforms,omitempty"`
	WantedStorefronts []string `json:"wanted_storefronts,omitempty"`
	// Target is nil for a game that isn't tracked.
	Target *PriceTarget `json:"target,omitempty"`
}

// PriceTarget is a tracked game's Price target and Listings.
type PriceTarget struct {
	MinDiscount int `json:"min_discount"`
	// Platforms and Storefronts are those the game is tracked for, chosen or
	// not.
	Platforms   []string       `json:"platforms"`
	Storefronts []string       `json:"storefronts"`
	Sellers     []PriceSeller  `json:"sellers"`
	Listings    []PriceListing `json:"listings"`
}

// PriceSeller is what was found of a tracked game at a Seller. Outcome is empty
// where it was not looked for.
type PriceSeller struct {
	Seller         string   `json:"seller"`
	Outcome        string   `json:"outcome,omitempty"`
	IGDBProductIDs []string `json:"igdb_product_ids"`
}

// PriceListing is a product a tracked game's price is followed on.
type PriceListing struct {
	Seller    string    `json:"seller"`
	ProductID string    `json:"product_id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Platforms []string  `json:"platforms"`
	MaxPrice  *MaxPrice `json:"max_price,omitempty"`
}

// MaxPrice is a maximum price, in hundredths of its currency.
type MaxPrice struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// UnmarshalJSON reads a maximum price of another shape, or without an amount, as
// an invalid one, so it is not taken for a price of 0.
func (p *MaxPrice) UnmarshalJSON(b []byte) error {
	type plain MaxPrice
	v := plain{Amount: -1}
	if err := json.Unmarshal(b, &v); err != nil {
		v = plain{Amount: -1}
	}
	*p = MaxPrice(v)
	return nil
}
