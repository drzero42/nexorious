package pricetracking

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
)

// quoteTTL is how long a fetched price is reused for other users.
const quoteTTL = time.Hour

// quote is a product as a Seller reported it at FetchedAt, in the deal region
// it was asked for.
type quote struct {
	seller.Product
	FetchedAt time.Time
}

type quoteRow struct {
	ProductID string            `bun:"product_id"`
	Title     string            `bun:"title"`
	URL       string            `bun:"url"`
	State     enum.ListingState `bun:"state"`
	Price     *int64            `bun:"price"`
	Regular   *int64            `bun:"regular_price"`
	Currency  *string           `bun:"currency"`
	Platforms []string          `bun:"platforms,array"`
	DLC       bool              `bun:"dlc"`
	Extra     bool              `bun:"extra"`
	FetchedAt time.Time         `bun:"fetched_at"`
}

// quotes returns the products ids of s in region, by ID. A price fetched
// within the hour is reused, unless it is no newer than what seen says the
// user already has of that product: a check always tells them something new.
func (m *Module) quotes(ctx context.Context, s registered, ids []string, region string, seen map[string]time.Time) (map[string]quote, error) {
	out := make(map[string]quote, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []quoteRow
	if err := m.db.NewRaw(
		`SELECT product_id, title, url, state, price, regular_price, currency, platforms, dlc, extra, fetched_at FROM price_quotes
		 WHERE seller = ? AND region = ? AND product_id IN (?) AND fetched_at > ?`,
		s.facts.Name, region, bun.List(ids), m.now().Add(-quoteTTL),
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load fetched prices: %w", err)
	}
	for _, r := range rows {
		if last, ok := seen[r.ProductID]; ok && !r.FetchedAt.After(last) {
			continue
		}
		q := quote{Product: seller.Product{ID: r.ProductID, Title: r.Title, URL: r.URL, Platforms: r.Platforms, DLC: r.DLC, Extra: r.Extra, State: r.State}, FetchedAt: r.FetchedAt}
		q.Price = priceOf(r.Price, r.Regular, r.Currency)
		out[r.ProductID] = q
	}

	var ask []string
	asked := map[string]bool{}
	for _, id := range ids {
		if _, ok := out[id]; !ok && !asked[id] {
			asked[id] = true
			ask = append(ask, id)
		}
	}
	for start := 0; start < len(ask); start += s.facts.BatchSize {
		products, err := s.Prices(ctx, s.client, ask[start:min(start+s.facts.BatchSize, len(ask))], region)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNoAnswer, err)
		}
		fetched, err := m.keep(ctx, s, products, region)
		if err != nil {
			return nil, err
		}
		for _, q := range fetched {
			out[q.ID] = q
		}
	}
	return out, nil
}

// keep stores products fetched just now, so other users' lookups reuse them,
// and drops the prices too old to be reused.
func (m *Module) keep(ctx context.Context, s registered, products []seller.Product, region string) ([]quote, error) {
	now := m.now()
	if _, err := m.db.NewRaw(`DELETE FROM price_quotes WHERE fetched_at <= ?`, now.Add(-quoteTTL)).Exec(ctx); err != nil {
		return nil, fmt.Errorf("drop old prices: %w", err)
	}
	out := make([]quote, 0, len(products))
	for _, p := range products {
		price, regular, currency := columns(p.Price)
		if _, err := m.db.NewRaw(
			`INSERT INTO price_quotes (seller, product_id, region, title, url, state, price, regular_price, currency, platforms, dlc, extra, fetched_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (seller, product_id, region) DO UPDATE SET title = EXCLUDED.title, url = EXCLUDED.url,
			   state = EXCLUDED.state, price = EXCLUDED.price, regular_price = EXCLUDED.regular_price,
			   currency = EXCLUDED.currency, platforms = EXCLUDED.platforms, dlc = EXCLUDED.dlc, extra = EXCLUDED.extra, fetched_at = EXCLUDED.fetched_at`,
			s.facts.Name, p.ID, region, p.Title, p.URL, p.State, price, regular, currency, pgdialect.Array(append([]string{}, p.Platforms...)), p.DLC, p.Extra, now,
		).Exec(ctx); err != nil {
			return nil, fmt.Errorf("store fetched price: %w", err)
		}
		out = append(out, quote{Product: p, FetchedAt: now})
	}
	return out, nil
}

// priceOf is the price in a row's columns, nil when it has none.
func priceOf(price, regular *int64, currency *string) *seller.Price {
	if price == nil || regular == nil || currency == nil {
		return nil
	}
	return &seller.Price{Current: *price, Regular: *regular, Currency: *currency}
}

// columns is priceOf the other way around.
func columns(p *seller.Price) (price, regular *int64, currency *string) {
	if p == nil {
		return nil, nil, nil
	}
	return &p.Current, &p.Regular, &p.Currency
}
