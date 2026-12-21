package microsoftstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// maxPlayedTitles is how many played titles one play history request
	// asks for.
	maxPlayedTitles = 5000
	// maxXbox360Checks bounds the products one fetch asks xbox.com about.
	// It is above the number of Xbox 360 games the Store carries, so it
	// only stops an answer that is not a play history.
	maxXbox360Checks = 1000
	// deviceXbox360 is play history's name for the Xbox 360.
	deviceXbox360 = "Xbox360"
)

// xbox360CheckPause is the wait between two questions to xbox.com.
var xbox360CheckPause = 250 * time.Millisecond

// storeProductID is the shape of a Store product id.
var storeProductID = regexp.MustCompile(`^[0-9A-Z]{12}$`)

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
			games = append(games, owned{productID: id, ownership: enum.OwnershipOwned})
		}
	}
	return games, nil
}

// achievementCount is how many of a title's achievements the account has
// unlocked, out of how many there are.
type achievementCount struct{ unlocked, total int }

// playHistory is what one read of the account's play history gives a sync.
type playHistory struct {
	// xbox360 holds the Store product ids of the Xbox 360 games played. An
	// Xbox 360 game the Store does not carry has no product id and is left
	// out.
	xbox360 []string
	// achievements holds each played title's achievement counts under every
	// Store product id of the title. A title without a total above 0, or
	// whose counts cannot be read, has none.
	achievements map[string]achievementCount
}

// playHistory reads the account's play history, with each title's Store
// product ids and achievement counts. The request failing is an error; a
// title's achievement block that cannot be read only costs that title its
// counts.
func (c *Client) playHistory(ctx context.Context, s session) (playHistory, error) {
	target := fmt.Sprintf("%s/users/xuid(%s)/titles/titlehistory/decoration/detail,achievement?maxItems=%d", c.endpoints.TitleHub, s.account.XUID, maxPlayedTitles)
	var answer struct {
		Titles *[]struct {
			Devices []string `json:"devices"`
			Detail  struct {
				Availabilities []struct {
					ProductID string `json:"ProductId"`
				} `json:"availabilities"`
			} `json:"detail"`
			// Achievement is decoded per title, so an unexpected shape
			// never fails the read.
			Achievement json.RawMessage `json:"achievement"`
		} `json:"titles"`
	}
	status, err := c.getJSON(ctx, target, http.Header{
		"Authorization":          {s.xboxAuthorization},
		"X-Xbl-Contract-Version": {"2"},
		"Accept-Language":        {language},
	}, &answer)
	if err != nil {
		return playHistory{}, fmt.Errorf("microsoft store: play history: %w", err)
	}
	if status == http.StatusTooManyRequests {
		return playHistory{}, fmt.Errorf("%w: microsoft store: play history", storefrontadapter.ErrRateLimited)
	}
	if status != http.StatusOK {
		return playHistory{}, fmt.Errorf("microsoft store: play history: status %d", status)
	}
	if answer.Titles == nil {
		return playHistory{}, &storefrontadapter.IncompleteLibraryError{Message: "Xbox sent no play history, so Xbox 360 purchases could not be found; sync again later"}
	}
	h := playHistory{achievements: map[string]achievementCount{}}
	for _, title := range *answer.Titles {
		var ids []string
		for _, a := range title.Detail.Availabilities {
			id := strings.ToUpper(a.ProductID)
			if storeProductID.MatchString(id) && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if count, ok := titleAchievements(title.Achievement); ok {
			for _, id := range ids {
				if _, seen := h.achievements[id]; !seen {
					h.achievements[id] = count
				}
			}
		}
		if !slices.Contains(title.Devices, deviceXbox360) {
			continue
		}
		for _, id := range ids {
			if !slices.Contains(h.xbox360, id) {
				h.xbox360 = append(h.xbox360, id)
			}
		}
	}
	if len(h.xbox360) > maxXbox360Checks {
		return playHistory{}, &storefrontadapter.IncompleteLibraryError{Message: fmt.Sprintf("Xbox listed more than %d Xbox 360 games in the play history; sync again later", maxXbox360Checks)}
	}
	return h, nil
}

// titleAchievements reads a played title's achievement block. It has counts
// only when it reads as a total above 0 and an unlocked count from 0 to that
// total.
func titleAchievements(raw json.RawMessage) (achievementCount, bool) {
	var block struct {
		Current *int `json:"currentAchievements"`
		Total   *int `json:"totalAchievements"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &block) != nil {
		return achievementCount{}, false
	}
	if block.Current == nil || block.Total == nil || *block.Total <= 0 || *block.Current < 0 || *block.Current > *block.Total {
		return achievementCount{}, false
	}
	return achievementCount{unlocked: *block.Current, total: *block.Total}, true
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
