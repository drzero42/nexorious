package microsoftstore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// maxPlayedTitles is how many played titles one play history request
	// asks for.
	maxPlayedTitles = 5000
	// deviceXbox360 is play history's name for the Xbox 360.
	deviceXbox360 = "Xbox360"
)

// storeProductID is the shape of a Store product id.
var storeProductID = regexp.MustCompile(`^[0-9A-Z]{12}$`)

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
	// whose counts cannot be read, has none. A product id two titles list
	// keeps the counts of the first.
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
