package microsoftstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// maxXbox360Checks bounds the products one fetch asks xbox.com about.
	// It is above the number of Xbox 360 games the Store carries, so it
	// only stops an answer that is not a play history.
	maxXbox360Checks = 1000
)

// xbox360CheckPause is the wait between two questions to xbox.com.
var xbox360CheckPause = 250 * time.Millisecond

// addXbox360Purchases adds the Xbox 360 games the account bought digitally
// to games. Collections does not list them. Play history names the Xbox 360
// games the account has played, bought or not (played), and xbox.com says of
// each whether the account owns it. A purchase never played on the account is
// not found. A step that cannot be read is an error: a list without these
// games would be taken for games the account no longer has.
func (c *Client) addXbox360Purchases(ctx context.Context, s session, games []owned, played []string) ([]owned, error) {
	known := make(map[string]struct{}, len(games))
	for _, g := range games {
		known[strings.ToUpper(g.productID)] = struct{}{}
	}
	checked := false
	for _, id := range played {
		if _, ok := known[id]; ok {
			continue
		}
		if checked {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(xbox360CheckPause):
			}
		}
		checked = true
		has, err := c.ownsProduct(ctx, s, id)
		if err != nil {
			return nil, err
		}
		if has {
			games = append(games, owned{productID: id, ownership: enum.OwnershipOwned, listedAsGame: true})
		}
	}
	return games, nil
}

// productActions is what xbox.com offers the signed-in account for a
// product: for the product as a whole and for each of its SKUs.
type productActions struct {
	ProductActions []struct {
		ProductActions    []productAction            `json:"productActions"`
		SkuActionsBySkuID map[string][]productAction `json:"skuActionsBySkuId"`
	} `json:"productActions"`
}

type productAction struct {
	ActionType string `json:"actionType"`
}

// owned says whether the offers are those of a product the account owns: it
// may install it, and is offered neither a purchase to keep it (a game it
// has through Game Pass) nor told it is not sold alone (a game that comes
// with a subscription).
func (a productActions) owned() bool {
	if len(a.ProductActions) == 0 {
		return false
	}
	offers := a.ProductActions[0]
	all := slices.Clone(offers.ProductActions)
	for _, sku := range offers.SkuActionsBySkuID {
		all = append(all, sku...)
	}
	install := false
	for _, action := range all {
		switch action.ActionType {
		case "BuyToOwn", "NotSoldSeparately":
			return false
		case "Install":
			install = true
		}
	}
	return install
}

// ownsProduct asks xbox.com whether the account owns one product.
func (c *Client) ownsProduct(ctx context.Context, s session, id string) (bool, error) {
	var answer productActions
	status, err := c.getJSON(ctx, c.endpoints.XboxWeb+"/xboxcomfd/productActions/"+id+"?locale="+language, http.Header{
		"Authorization":    {s.authorization},
		"X-Ms-Api-Version": {"1.0"},
		"Ms-Cv":            {correlationVector()},
	}, &answer)
	if err != nil {
		return false, fmt.Errorf("microsoft store: ownership of %s: %w", id, err)
	}
	switch status {
	case http.StatusOK:
		return answer.owned(), nil
	case http.StatusNotFound:
		// xbox.com no longer knows the product.
		return false, nil
	case http.StatusTooManyRequests:
		return false, fmt.Errorf("%w: microsoft store: ownership of %s", storefrontadapter.ErrRateLimited, id)
	}
	return false, fmt.Errorf("microsoft store: ownership of %s: status %d", id, status)
}

// getJSON sends a GET and decodes a 200 answer into out.
func (c *Client) getJSON(ctx context.Context, target string, header http.Header, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header = header
	req.Header.Set("Accept", "application/json")
	status, body, err := c.do(req)
	if err != nil {
		return 0, err
	}
	if status == http.StatusOK {
		if err := json.Unmarshal(body, out); err != nil {
			return status, fmt.Errorf("unreadable answer: %w", err)
		}
	}
	return status, nil
}
