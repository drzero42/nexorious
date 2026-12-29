package steam

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"

	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/ratelimit"
)

// The production rate limit, also the defaults of STEAM_REQUESTS_PER_SECOND
// and STEAM_BURST_CAPACITY.
const (
	defaultRequestsPerSecond = 5.0
	defaultBurstCapacity     = 1
)

// Client is an HTTP client for the Steam Web API.
type Client struct {
	http                *http.Client
	limiter             ratelimit.Limiter
	achievementsLimiter ratelimit.Limiter
	webAPIBase          string
	storeBase           string
	loginBase           string
	retryWait           time.Duration // how long an Adapter waits after a 429
}

// Options change how NewClient builds a Client. A zero field takes
// production's default.
type Options struct {
	// Limiter is waited on before an appdetails call, AchievementsLimiter
	// before an achievements call. Clients given the same limiters share one
	// rate. Nil: a local limiter at the production rate, private to the
	// client.
	Limiter, AchievementsLimiter ratelimit.Limiter
	// HTTPClient sends the requests. Nil: one on the instrumented transport.
	HTTPClient *http.Client
	// WebAPIBase replaces https://api.steampowered.com, StoreBase
	// https://store.steampowered.com and LoginBase
	// https://login.steampowered.com.
	WebAPIBase, StoreBase, LoginBase string
	// RateLimitRetryWait is how long the client's Adapters wait before
	// retrying a game Steam answered 429 for. Zero: 10 seconds.
	RateLimitRetryWait time.Duration
}

// NewClient creates a Steam API client.
func NewClient(opts Options) *Client {
	c := &Client{
		http:                opts.HTTPClient,
		limiter:             opts.Limiter,
		achievementsLimiter: opts.AchievementsLimiter,
		webAPIBase:          cmp.Or(opts.WebAPIBase, "https://api.steampowered.com"),
		storeBase:           cmp.Or(opts.StoreBase, "https://store.steampowered.com"),
		loginBase:           cmp.Or(opts.LoginBase, "https://login.steampowered.com"),
		retryWait:           cmp.Or(opts.RateLimitRetryWait, defaultRateLimitRetryWait),
	}
	if c.http == nil {
		c.http = &http.Client{Transport: observability.HTTPTransport()}
	}
	if c.limiter == nil {
		c.limiter = ratelimit.NewLocal(defaultRequestsPerSecond, defaultBurstCapacity)
	}
	if c.achievementsLimiter == nil {
		c.achievementsLimiter = ratelimit.NewLocal(defaultRequestsPerSecond, defaultBurstCapacity)
	}
	return c
}

// SteamPlayerSummary holds basic player info from the Steam API.
type SteamPlayerSummary struct {
	PersonaName              string
	CommunityVisibilityState int
}

// OwnedGame is a game entry from the user's Steam library.
type OwnedGame struct {
	AppID         int
	Title         string
	PlaytimeHours float64
}

// Platforms represents per-OS availability from the Steam store appdetails endpoint.
type Platforms struct {
	Windows bool
	Mac     bool
	Linux   bool
}

// slugs returns the platforms' slugs (platforms.name): pc-windows when Steam
// names none, as for a delisted app.
func (p Platforms) slugs() []string {
	var slugs []string
	if p.Windows {
		slugs = append(slugs, "pc-windows")
	}
	if p.Mac {
		slugs = append(slugs, "mac")
	}
	if p.Linux {
		slugs = append(slugs, "pc-linux")
	}
	if len(slugs) == 0 {
		return []string{"pc-windows"}
	}
	return slugs
}

// GetPlayerSummaries fetches the player summary for the given steamID.
// Returns nil, nil if no player was found for that steamID, ErrRateLimited on
// HTTP 429, and ErrAPIKeyRejected on HTTP 401 or 403.
func (c *Client) GetPlayerSummaries(ctx context.Context, apiKey, steamID string) (*SteamPlayerSummary, error) {
	url := fmt.Sprintf(
		"%s/ISteamUser/GetPlayerSummaries/v0002/?key=%s&steamids=%s&format=json",
		c.webAPIBase, apiKey, steamID,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("steam: failed to create request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("steam network error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrAPIKeyRejected
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("steam HTTP %d", resp.StatusCode)
	}

	var body struct {
		Response struct {
			Players []struct {
				PersonaName              string `json:"personaname"`
				CommunityVisibilityState int    `json:"communityvisibilitystate"`
			} `json:"players"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("steam decode error: %w", err)
	}
	if len(body.Response.Players) == 0 {
		return nil, nil
	}
	p := body.Response.Players[0]
	return &SteamPlayerSummary{
		PersonaName:              p.PersonaName,
		CommunityVisibilityState: p.CommunityVisibilityState,
	}, nil
}

// steamVanityNoMatch is ResolveVanityURL's success value for a name no
// profile uses.
const steamVanityNoMatch = 42

// ResolveVanityURL returns the SteamID64 of the profile whose custom URL is
// name, or an empty id when no profile has it. It returns ErrRateLimited on
// HTTP 429 and ErrAPIKeyRejected on HTTP 401 or 403.
func (c *Client) ResolveVanityURL(ctx context.Context, apiKey, name string) (string, error) {
	query := url.Values{"key": {apiKey}, "vanityurl": {name}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.webAPIBase+"/ISteamUser/ResolveVanityURL/v0001/?"+query.Encode(), nil)
	if err != nil {
		return "", fmt.Errorf("steam: failed to create request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("steam network error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return "", ErrRateLimited
	case http.StatusUnauthorized, http.StatusForbidden:
		return "", ErrAPIKeyRejected
	default:
		return "", fmt.Errorf("steam HTTP %d", resp.StatusCode)
	}

	var body struct {
		Response struct {
			SteamID string `json:"steamid"`
			Success int    `json:"success"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("steam decode error: %w", err)
	}
	switch {
	case body.Response.Success == steamVanityNoMatch:
		return "", nil
	case body.Response.Success != 1 || body.Response.SteamID == "":
		return "", fmt.Errorf("steam: ResolveVanityURL answered success %d", body.Response.Success)
	}
	return body.Response.SteamID, nil
}

// GetOwnedGames fetches the full Steam library for the given steamID.
// playtime_forever from the API is in minutes; this method converts it to hours.
func (c *Client) GetOwnedGames(ctx context.Context, apiKey, steamID string) ([]OwnedGame, error) {
	url := fmt.Sprintf(
		"%s/IPlayerService/GetOwnedGames/v0001/?key=%s&steamid=%s&include_appinfo=true&format=json",
		c.webAPIBase, apiKey, steamID,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("steam: failed to create request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("steam network error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrAPIKeyRejected
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("steam HTTP %d", resp.StatusCode)
	}

	// An account that owns nothing answers {"response":{"game_count":0}}, with
	// no games key; one whose game details are private can answer
	// {"response":{}}. GameCount is a pointer so an absent count differs from 0.
	var body struct {
		Response struct {
			GameCount *int `json:"game_count"`
			Games     []struct {
				AppID           int    `json:"appid"`
				Name            string `json:"name"`
				PlaytimeForever int    `json:"playtime_forever"`
			} `json:"games"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("steam decode error: %w", err)
	}
	count := body.Response.GameCount
	if count == nil && len(body.Response.Games) == 0 {
		return nil, ErrOwnedGamesUnavailable
	}
	if count != nil && *count != len(body.Response.Games) {
		return nil, ErrOwnedGamesUnavailable
	}

	games := make([]OwnedGame, 0, len(body.Response.Games))
	for _, g := range body.Response.Games {
		games = append(games, OwnedGame{
			AppID:         g.AppID,
			Title:         g.Name,
			PlaytimeHours: float64(g.PlaytimeForever) / 60.0,
		})
	}
	return games, nil
}

// ErrRateLimited is returned when Steam responds with HTTP 429: by
// GetAppDetailsPlatforms when a brief retry does not help, and by
// GetPlayerSummaries and ResolveVanityURL at once. The caller should back off
// globally before retrying the same request.
var ErrRateLimited = errors.New("steam: rate limited (429)")

// ErrAPIKeyRejected is returned by GetOwnedGames, GetPlayerSummaries and
// ResolveVanityURL when the Steam API responds with HTTP 401 or 403,
// indicating the API key is invalid or revoked.
var ErrAPIKeyRejected = errors.New("steam: API key rejected")

// ErrOwnedGamesUnavailable means Steam's response cannot be used for a
// removal sweep: it has no games and no explicit zero count, or its count
// differs from the number of games listed.
var ErrOwnedGamesUnavailable = &storefrontadapter.IncompleteLibraryError{
	Message: "incomplete library from Steam; check that Game details on your Steam profile are Public, then retry",
}

// GetAppDetailsPlatforms fetches platform availability for the given appID.
// Returns (Platforms{}, nil) when success=false (removed/delisted app) — caller decides fallback.
// Returns (Platforms{}, ErrRateLimited) on 429 after a brief retry.
// Returns (Platforms{}, error) for network errors, decode errors, or missing key.
func (c *Client) GetAppDetailsPlatforms(ctx context.Context, appID int) (Platforms, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return Platforms{}, err
	}
	url := fmt.Sprintf("%s/api/appdetails?appids=%d&filters=platforms", c.storeBase, appID)

	for attempt := 0; attempt <= 1; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return Platforms{}, fmt.Errorf("steam appdetails: build request: %w", err)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return Platforms{}, ctx.Err()
			}
			if attempt == 0 {
				if sleepErr := steamSleepCtx(ctx, 2*time.Second); sleepErr != nil {
					return Platforms{}, sleepErr
				}
				continue
			}
			return Platforms{}, fmt.Errorf("steam appdetails network error: %w", err)
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			_ = resp.Body.Close()
			if attempt == 0 {
				d := steamRetryAfterDelay(resp.Header.Get("Retry-After"))
				slog.DebugContext(ctx, "steam appdetails: 429 rate limited, waiting before retry", "appid", appID, "wait", d)
				if sleepErr := steamSleepCtx(ctx, d); sleepErr != nil {
					return Platforms{}, sleepErr
				}
				continue
			}
			return Platforms{}, ErrRateLimited
		}

		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return Platforms{}, fmt.Errorf("steam appdetails HTTP %d for appid %d", resp.StatusCode, appID)
		}

		var body map[string]struct {
			Success bool `json:"success"`
			Data    struct {
				Platforms struct {
					Windows bool `json:"windows"`
					Mac     bool `json:"mac"`
					Linux   bool `json:"linux"`
				} `json:"platforms"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			_ = resp.Body.Close()
			return Platforms{}, fmt.Errorf("steam appdetails decode error: %w", err)
		}
		_ = resp.Body.Close()

		key := fmt.Sprintf("%d", appID)
		entry, ok := body[key]
		if !ok {
			return Platforms{}, fmt.Errorf("steam appdetails: missing key %q in response", key)
		}
		if !entry.Success {
			// Steam has no current store data for this appid (removed/delisted games still
			// present in the user's library). Caller falls back to a default platform.
			slog.DebugContext(ctx, "steam appdetails: success=false (delisted/removed game)", "appid", appID)
			return Platforms{}, nil
		}
		return Platforms{
			Windows: entry.Data.Platforms.Windows,
			Mac:     entry.Data.Platforms.Mac,
			Linux:   entry.Data.Platforms.Linux,
		}, nil
	}
	return Platforms{}, ErrRateLimited
}

// steamRetryAfterDelay returns how long to wait before the one brief 429 retry.
// It honors a Retry-After header (integer seconds); otherwise defaults to 10s.
func steamRetryAfterDelay(header string) time.Duration {
	if header != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 10 * time.Second
}

func steamSleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// GetPlayerAchievements fetches per-game achievement state for the given appID.
// Returns (unlocked, total, ok=true, nil) on a success=true response, where
// total = number of achievements and unlocked = number with achieved == 1.
// Returns (0, 0, false, nil) when Steam responds success=false (private profile
// OR the app has no achievements — indistinguishable without parsing the error
// string, and both map to "no badge"). Returns a non-nil error only on a
// transport, HTTP, or decode failure.
func (c *Client) GetPlayerAchievements(ctx context.Context, apiKey, steamID string, appID int) (int, int, bool, error) {
	if err := c.achievementsLimiter.Wait(ctx); err != nil {
		return 0, 0, false, err
	}
	url := fmt.Sprintf(
		"%s/ISteamUserStats/GetPlayerAchievements/v0001/?appid=%d&key=%s&steamid=%s&format=json",
		c.webAPIBase, appID, apiKey, steamID,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, false, fmt.Errorf("steam achievements: build request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, false, fmt.Errorf("steam achievements network error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	// 400/403 are Steam's response for private profiles on some apps; treat any
	// non-200 as "no data" rather than failing the sync.
	if resp.StatusCode != http.StatusOK {
		return 0, 0, false, nil
	}

	var body struct {
		PlayerStats struct {
			Success      bool `json:"success"`
			Achievements []struct {
				Achieved int `json:"achieved"`
			} `json:"achievements"`
		} `json:"playerstats"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, 0, false, fmt.Errorf("steam achievements decode error: %w", err)
	}
	if !body.PlayerStats.Success {
		return 0, 0, false, nil
	}
	total := len(body.PlayerStats.Achievements)
	unlocked := 0
	for _, a := range body.PlayerStats.Achievements {
		if a.Achieved == 1 {
			unlocked++
		}
	}
	return unlocked, total, true, nil
}
