package playstationstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// extraPlatforms maps the package type of an entitlement that is an Owned
// extra to its platform: add-on content (AC) and an add-on licence (AL), on
// PS4 or PS5. Every other package type is not one: a game (GD), a theme or
// avatar (MISC), a consumable such as a season pass (CONS), a tracking
// record (TRACK), the PS Plus membership (SUBS) and media apps (MEDIA). PS3,
// PSP and Vita entitlements have no package type.
var extraPlatforms = map[string]string{
	"PS4AC": "playstation-4",
	"PS4AL": "playstation-4",
	"PSAC":  "playstation-5",
	"PSAL":  "playstation-5",
}

// rewardPSPlus is the rewardMeta.rewardServiceType of an entitlement that
// came with PS Plus.
const rewardPSPlus = 2

type entitlementsResponse struct {
	TotalResults int `json:"totalResults"`
	Entitlements []struct {
		ID         string `json:"id"`
		ActiveFlag bool   `json:"activeFlag"`
		// IsGame is set on PS5 game entitlements only: false on a content
		// viewer, absent on a few games (#2100).
		IsGame   *bool `json:"isGame"`
		GameMeta struct {
			Name        string `json:"name"`
			PackageType string `json:"packageType"`
		} `json:"gameMeta"`
		TitleMeta struct {
			TitleID string `json:"titleId"`
			Name    string `json:"name"`
		} `json:"titleMeta"`
		// ProductMeta names the product that granted the entitlement: an
		// edition, a bundle or a PS Plus version.
		ProductMeta struct {
			Name string `json:"name"`
		} `json:"productMeta"`
		RewardMeta struct {
			RewardServiceType int `json:"rewardServiceType"`
		} `json:"rewardMeta"`
	} `json:"entitlements"`
}

// GetOwnedExtras signs in with npssoToken and returns the account's Owned
// extras: its active add-on entitlements on PS4 and PS5, read from the
// entitlements API. One that came with PS Plus is a subscription. It returns
// every page or an error.
func (c *Client) GetOwnedExtras(ctx context.Context, npssoToken string) ([]storefrontadapter.OwnedExtra, error) {
	accessToken, err := c.Authenticate(ctx, npssoToken)
	if err != nil {
		return nil, err
	}
	size := c.entitlementPageSize
	var extras []storefrontadapter.OwnedExtra
	for offset := 0; ; offset += size {
		body, err := c.fetchEntitlements(ctx, accessToken, "", offset, size)
		if err != nil {
			return nil, err
		}
		for _, e := range body.Entitlements {
			platform, ok := extraPlatforms[e.GameMeta.PackageType]
			if !ok || !e.ActiveFlag {
				continue
			}
			ownership := enum.OwnershipOwned
			if e.RewardMeta.RewardServiceType == rewardPSPlus {
				ownership = enum.OwnershipSubscription
			}
			extras = append(extras, storefrontadapter.OwnedExtra{
				ExternalID:       e.ID,
				Title:            e.GameMeta.Name,
				Platforms:        []string{platform},
				OwnershipStatus:  ownership,
				ParentExternalID: e.TitleMeta.TitleID,
				ParentTitle:      e.TitleMeta.Name,
			})
		}
		if len(body.Entitlements) == 0 || offset+size >= body.TotalResults {
			return extras, nil
		}
	}
}

// fetchEntitlements reads one page of the entitlements API: with
// packageType set, only the entitlements of that package type.
func (c *Client) fetchEntitlements(ctx context.Context, accessToken, packageType string, offset, limit int) (*entitlementsResponse, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	u := fmt.Sprintf("%s/api/entitlement/v2/users/me/internal/entitlements?fields=titleMeta,gameMeta,rewardMeta,productMeta&limit=%d&offset=%d",
		c.gamelistURL, limit, offset)
	if packageType != "" {
		u += "&gameMetaPackageType=" + url.QueryEscape(packageType)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("psn: entitlements request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("psn: entitlements fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("psn: entitlements HTTP %d", resp.StatusCode)
	}
	var body entitlementsResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("psn: entitlements decode: %w", err)
	}
	return &body, nil
}

// The package types of a game entitlement, on PS4 and on PS5.
const (
	packagePS4Game = "PS4GD"
	packagePS5Game = "PSGD"
)

// copyNames are the names the store gives a copy besides its library name.
type copyNames struct {
	// title is the name of the title, the build for one platform.
	title string
	// product is the name of the product that granted the copy.
	product string
}

// gameEntitlements is what the account's game entitlements say of its titles.
type gameEntitlements struct {
	// notGames holds the title IDs of the PS5 titles the store says are not
	// games: every one of a title's game entitlements says isGame false. A
	// title with an entitlement that says true, or that has no isGame, is
	// not one of them, so a title ID two entitlements share is only left out
	// when both agree. A PS4 entitlement has no isGame.
	notGames map[string]bool
	// names holds each game entitlement's names, by entitlement ID.
	names map[string]copyNames
}

// fetchGameEntitlements reads the account's PS4 and PS5 game entitlements,
// each platform's apart. It returns what the platforms it read whole say, and
// an error naming each platform whose read failed: a failed PS4 read keeps
// the PS5 answer, and the other way round.
func (c *Client) fetchGameEntitlements(ctx context.Context, accessToken string) (*gameEntitlements, error) {
	out := &gameEntitlements{notGames: map[string]bool{}, names: map[string]copyNames{}}
	var errs []error
	for _, packageType := range []string{packagePS4Game, packagePS5Game} {
		if err := c.addGameEntitlements(ctx, accessToken, packageType, out); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", packageType, err))
		}
	}
	for id, isNot := range out.notGames {
		if !isNot {
			delete(out.notGames, id)
		}
	}
	return out, errors.Join(errs...)
}

// addGameEntitlements reads every page of the game entitlements of
// packageType and adds what they say to out. It adds nothing unless it read
// every page.
func (c *Client) addGameEntitlements(ctx context.Context, accessToken, packageType string, out *gameEntitlements) error {
	size := c.entitlementPageSize
	notGames, names := map[string]bool{}, map[string]copyNames{}
	for offset := 0; ; offset += size {
		body, err := c.fetchEntitlements(ctx, accessToken, packageType, offset, size)
		if err != nil {
			return err
		}
		for _, e := range body.Entitlements {
			if e.GameMeta.PackageType != packageType {
				continue
			}
			names[e.ID] = copyNames{title: e.TitleMeta.Name, product: e.ProductMeta.Name}
			if packageType != packagePS5Game {
				continue
			}
			id := e.TitleMeta.TitleID
			isNot := e.IsGame != nil && !*e.IsGame
			if prev, seen := notGames[id]; seen {
				isNot = isNot && prev
			}
			notGames[id] = isNot
		}
		if len(body.Entitlements) == 0 || offset+size >= body.TotalResults {
			break
		}
	}
	maps.Copy(out.notGames, notGames)
	maps.Copy(out.names, names)
	return nil
}
