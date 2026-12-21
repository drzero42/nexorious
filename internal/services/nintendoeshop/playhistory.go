package nintendoeshop

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// gentryLocale is the play history's required gentry-locale header (without
// it the API answers 400). It only sets the language of titles, which the
// sync never reads.
const gentryLocale = "en-GB"

// console is the console a play history entry was played on.
type console int

const (
	consoleUnknown console = iota
	consoleSwitch
	consoleSwitch2
)

// consoleOf reads a play history entry's platform, which comes as a product
// code (HAC, BEE) or a display name ("Nintendo Switch 2").
func consoleOf(platform string) console {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "hac", "nintendo switch":
		return consoleSwitch
	case "bee", "nintendo switch 2":
		return consoleSwitch2
	}
	return consoleUnknown
}

// playEntry is one play history entry, with the fields the sync reads.
type playEntry struct {
	TitleID string `json:"titleId"`
	// Platform is the console it was played on; DeviceType is what an older
	// revision of the API called it. Only one is ever filled.
	Platform   string `json:"platform"`
	DeviceType string `json:"deviceType"`
	Minutes    int    `json:"totalPlayedMinutes"`
}

func (e playEntry) platform() string {
	if e.Platform != "" {
		return e.Platform
	}
	return e.DeviceType
}

// playHistory reads the account's play history with the access token and
// returns its entries by titleId. An answer it cannot read wraps
// storefrontadapter.ErrSiteChanged.
func (c *Client) playHistory(ctx context.Context, accessToken string) (map[string][]playEntry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.appAPIBase+"/api/v2.0/users/me/play_histories", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Gentry-Locale", gentryLocale)
	var out struct {
		PlayHistories *[]playEntry `json:"playHistories"`
	}
	status, err := c.doJSON(req, appUserAgent, &out)
	if err != nil {
		if status/100 == 2 {
			return nil, fmt.Errorf("nintendo: play history: %w: %w", storefrontadapter.ErrSiteChanged, err)
		}
		return nil, fmt.Errorf("nintendo: play history: %w", err)
	}
	if out.PlayHistories == nil {
		return nil, fmt.Errorf("nintendo: play history: %w: no play history list in the answer", storefrontadapter.ErrSiteChanged)
	}
	byTitle := map[string][]playEntry{}
	var platforms []string
	for _, e := range *out.PlayHistories {
		byTitle[e.TitleID] = append(byTitle[e.TitleID], e)
		if p := e.platform(); !slices.Contains(platforms, p) {
			platforms = append(platforms, p)
		}
	}
	// No Switch 2 play history has been seen with a real account: the values
	// a sync sees confirm or refute how hours are split.
	slog.DebugContext(ctx, "nintendo: play history read", "entries", len(*out.PlayHistories), "platforms", platforms)
	return byTitle, nil
}

// addPlaytime gives an owned game the hours of its play history entries.
// A game owned for one console gets all of them, whichever console they were
// played on: its Copy is the version owned, not the console. A game owned for
// both gets its Switch minutes on its Switch Copy and its Switch 2 minutes on
// its Switch 2 Copy. An entry for an unknown console on a game owned for
// both cannot be placed and wraps storefrontadapter.ErrSiteChanged.
func addPlaytime(ctx context.Context, e *storefrontadapter.ExternalGameEntry, entries []playEntry) error {
	if len(entries) == 0 {
		return nil
	}
	hours := map[string]float64{}
	ownedForBoth := slices.Contains(e.Platforms, PlatformSwitch) && slices.Contains(e.Platforms, PlatformSwitch2)
	var sawSwitch, sawSwitch2 bool
	for _, entry := range entries {
		h := float64(entry.Minutes) / 60
		c := consoleOf(entry.platform())
		sawSwitch = sawSwitch || c == consoleSwitch
		sawSwitch2 = sawSwitch2 || c == consoleSwitch2
		switch {
		case !ownedForBoth:
			hours[e.Platforms[0]] += h
		case c == consoleSwitch:
			hours[PlatformSwitch] += h
		case c == consoleSwitch2:
			hours[PlatformSwitch2] += h
		default:
			return fmt.Errorf("nintendo: play history: %w: %s was played on an unknown console %q",
				storefrontadapter.ErrSiteChanged, e.ExternalID, entry.platform())
		}
	}
	if sawSwitch && sawSwitch2 {
		slog.DebugContext(ctx, "nintendo: play history has entries for both consoles",
			logging.KeyExternalID, e.ExternalID, "owned_for_both", ownedForBoth)
	}
	e.PlatformPlaytimeHours = hours
	return nil
}
