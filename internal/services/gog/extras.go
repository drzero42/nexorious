package gog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// productLookupBatch is the most IDs products?ids= takes in one call.
const productLookupBatch = 50

// The game_type values of products?ids= that matter here; the third, "pack",
// is a bundle and never an Owned extra or a parent.
const (
	gameTypeGame = "game"
	gameTypeDLC  = "dlc"
)

type ownedProductsResponse struct {
	Owned []int64 `json:"owned"`
}

// catalogueProduct is a product as products?ids= describes it.
type catalogueProduct struct {
	ID       int64       `json:"id"`
	Title    string      `json:"title"`
	GameType string      `json:"game_type"`
	DLCs     productDLCs `json:"dlcs"`
	Compat   struct {
		Windows bool `json:"windows"`
		OSX     bool `json:"osx"`
		Linux   bool `json:"linux"`
	} `json:"content_system_compatibility"`
}

// productDLCs is the IDs of a product's DLC. GOG sends an empty array when
// there are none and {"products": [{"id": …}, …]} otherwise.
type productDLCs []int64

func (d *productDLCs) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		*d = nil
		return nil
	}
	var v struct {
		Products []struct {
			ID int64 `json:"id"`
		} `json:"products"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	ids := make(productDLCs, 0, len(v.Products))
	for _, p := range v.Products {
		ids = append(ids, p.ID)
	}
	*d = ids
	return nil
}

// GetOwnedExtras returns the account's owned DLC as Owned extras, each under
// the owned game that lists it (docs/research/gog-owned-dlc.md). It reads the
// owned product IDs, then looks every one of them up, productLookupBatch at a
// time. A DLC no owned game lists is left out; packs, games and products GOG
// no longer knows are never extras. Any failed call fails the whole list.
func (c *Client) GetOwnedExtras(ctx context.Context, accessToken string) ([]storefrontadapter.OwnedExtra, error) {
	var owned ownedProductsResponse
	if err := c.getJSON(ctx, c.embedBase+"/user/data/games", accessToken, &owned); err != nil {
		return nil, fmt.Errorf("gog: owned products: %w", err)
	}

	var products []catalogueProduct
	for batch := range slices.Chunk(owned.Owned, productLookupBatch) {
		ids := make([]string, len(batch))
		for i, id := range batch {
			ids[i] = strconv.FormatInt(id, 10)
		}
		var page []catalogueProduct
		if err := c.getJSON(ctx, c.apiBase+"/products?ids="+strings.Join(ids, ","), "", &page); err != nil {
			return nil, fmt.Errorf("gog: product lookup: %w", err)
		}
		products = append(products, page...)
	}

	// A DLC's parent is the owned game listing it; of several, the lowest ID,
	// so every sync picks the same one. A pack is never a parent.
	parents := map[int64]catalogueProduct{}
	for _, p := range products {
		if p.GameType != gameTypeGame {
			continue
		}
		for _, dlc := range p.DLCs {
			if cur, ok := parents[dlc]; !ok || p.ID < cur.ID {
				parents[dlc] = p
			}
		}
	}

	slices.SortFunc(products, func(a, b catalogueProduct) int { return cmp.Compare(a.ID, b.ID) })
	var extras []storefrontadapter.OwnedExtra
	for _, p := range products {
		if p.GameType != gameTypeDLC {
			continue
		}
		parent, ok := parents[p.ID]
		if !ok {
			continue
		}
		extras = append(extras, storefrontadapter.OwnedExtra{
			ExternalID:       strconv.FormatInt(p.ID, 10),
			Title:            p.Title,
			Platforms:        platformSlugs(p.Compat.Windows, p.Compat.OSX, p.Compat.Linux),
			ParentExternalID: strconv.FormatInt(parent.ID, 10),
			ParentTitle:      parent.Title,
		})
	}
	return extras, nil
}

// getJSON decodes a GET's JSON body into out, sending accessToken when it is
// not empty. A 401 to a request with a token is ErrGOGAuthExpired; one
// without a token is an ordinary failure, as no sign-in was refused.
func (c *Client) getJSON(ctx context.Context, url, accessToken string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized && accessToken != "" {
		return ErrGOGAuthExpired
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
