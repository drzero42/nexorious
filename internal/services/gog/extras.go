package gog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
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
// its base game (docs/research/gog-owned-dlc.md). It reads the owned product
// IDs and looks every one of them up, productLookupBatch at a time. A DLC's
// parent is the owned game that lists it; a DLC no owned game lists (its game
// is owned elsewhere, or not at all) gets the game v2/games/<id> says it
// requires, one call per such DLC, and a DLC whose game GOG does not know is
// left out. Packs, games and products GOG no longer knows are never extras.
// Any failed call fails the whole list.
func (c *Client) GetOwnedExtras(ctx context.Context, accessToken string) ([]storefrontadapter.OwnedExtra, error) {
	var owned ownedProductsResponse
	if err := c.getJSON(ctx, c.embedBase+"/user/data/games", accessToken, &owned); err != nil {
		return nil, fmt.Errorf("gog: owned products: %w", err)
	}
	products, err := c.lookupProducts(ctx, owned.Owned)
	if err != nil {
		return nil, err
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
	if err := c.addRequiredGames(ctx, products, parents); err != nil {
		return nil, err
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
		id := strconv.FormatInt(p.ID, 10)
		extras = append(extras, storefrontadapter.OwnedExtra{
			ExternalID:       id,
			IGDBStoreID:      id,
			Title:            p.Title,
			Platforms:        platformSlugs(p.Compat.Windows, p.Compat.OSX, p.Compat.Linux),
			ParentExternalID: strconv.FormatInt(parent.ID, 10),
			ParentTitle:      parent.Title,
		})
	}
	return extras, nil
}

// lookupProducts looks ids up on products?ids=, productLookupBatch at a time.
// A product GOG does not know is missing from the result.
func (c *Client) lookupProducts(ctx context.Context, ids []int64) ([]catalogueProduct, error) {
	var products []catalogueProduct
	for batch := range slices.Chunk(ids, productLookupBatch) {
		strs := make([]string, len(batch))
		for i, id := range batch {
			strs[i] = strconv.FormatInt(id, 10)
		}
		var page []catalogueProduct
		if err := c.getJSON(ctx, c.apiBase+"/products?ids="+strings.Join(strs, ","), "", &page); err != nil {
			return nil, fmt.Errorf("gog: product lookup: %w", err)
		}
		products = append(products, page...)
	}
	return products, nil
}

// addRequiredGames gives each DLC in products that parents has no parent for
// the game v2/games/<id> says it requires, when the lookup knows that game.
func (c *Client) addRequiredGames(ctx context.Context, products []catalogueProduct, parents map[int64]catalogueProduct) error {
	required := map[int64]int64{} // DLC ID → its required game's ID
	var gameIDs []int64
	for _, p := range products {
		if p.GameType != gameTypeDLC {
			continue
		}
		if _, ok := parents[p.ID]; ok {
			continue
		}
		gameID, ok, err := c.requiredGame(ctx, p.ID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		required[p.ID] = gameID
		if !slices.Contains(gameIDs, gameID) {
			gameIDs = append(gameIDs, gameID)
		}
	}
	if len(gameIDs) == 0 {
		return nil
	}
	games, err := c.lookupProducts(ctx, gameIDs)
	if err != nil {
		return err
	}
	byID := map[int64]catalogueProduct{}
	for _, g := range games {
		if g.GameType == gameTypeGame {
			byID[g.ID] = g
		}
	}
	for dlc, gameID := range required {
		if g, ok := byID[gameID]; ok {
			parents[dlc] = g
		}
	}
	return nil
}

type v2GameResponse struct {
	Links struct {
		RequiresGames []struct {
			Href string `json:"href"`
		} `json:"requiresGames"`
	} `json:"_links"`
}

// requiredGame returns the ID of the game v2/games/<dlcID> says the DLC
// requires; of several, the lowest. ok is false when v2 does not know the DLC
// or names no game.
func (c *Client) requiredGame(ctx context.Context, dlcID int64) (gameID int64, ok bool, err error) {
	var resp v2GameResponse
	err = c.getJSON(ctx, c.apiBase+"/v2/games/"+strconv.FormatInt(dlcID, 10), "", &resp)
	if errors.Is(err, errNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("gog: required game of %d: %w", dlcID, err)
	}
	for _, link := range resp.Links.RequiresGames {
		u, perr := url.Parse(link.Href)
		if perr != nil {
			continue
		}
		id, perr := strconv.ParseInt(path.Base(u.Path), 10, 64)
		if perr != nil {
			continue
		}
		if !ok || id < gameID {
			gameID, ok = id, true
		}
	}
	return gameID, ok, nil
}

// errNotFound is getJSON's error for a 404.
var errNotFound = errors.New("HTTP 404")

// getJSON decodes a GET's JSON body into out, sending accessToken when it is
// not empty. A 401 to a request with a token is ErrGOGAuthExpired; one
// without a token is an ordinary failure, as no sign-in was refused. A 404 is
// errNotFound.
func (c *Client) getJSON(ctx context.Context, endpoint, accessToken string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
