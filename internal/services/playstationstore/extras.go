package playstationstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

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
		GameMeta   struct {
			Name        string `json:"name"`
			PackageType string `json:"packageType"`
		} `json:"gameMeta"`
		TitleMeta struct {
			TitleID string `json:"titleId"`
			Name    string `json:"name"`
		} `json:"titleMeta"`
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
		body, err := c.fetchEntitlements(ctx, accessToken, offset, size)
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

// fetchEntitlements reads one page of the entitlements API.
func (c *Client) fetchEntitlements(ctx context.Context, accessToken string, offset, limit int) (*entitlementsResponse, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	u := fmt.Sprintf("%s/api/entitlement/v2/users/me/internal/entitlements?fields=titleMeta,gameMeta,rewardMeta&limit=%d&offset=%d",
		c.gamelistURL, limit, offset)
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
