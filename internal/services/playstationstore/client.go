package playstationstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	psnsdk "github.com/sizovilya/go-psn-api"
	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// psnSource is the storefront slug this package logs as its source.
const psnSource = "playstation-store"

// ErrInvalidNPSSOToken is returned when authentication with the NPSSO token fails.
var ErrInvalidNPSSOToken = errors.New("invalid npsso token")

// ErrPSNGraphQLSchemaChanged is returned when the GraphQL purchases endpoint
// response is missing data.purchasedTitlesRetrieve, indicating the persisted
// query hash is no longer valid and requires a code update.
var ErrPSNGraphQLSchemaChanged = errors.New("psn graphql schema changed")

// Client wraps the go-psn-api library.
type Client struct {
	httpClient  *http.Client
	gamelistURL string
	graphqlURL  string
	// profileURL is Sony's profile API with the "me" alias for the
	// signed-in user.
	profileURL      string
	graphqlPageSize int
	// entitlementPageSize is the page size of the entitlements API (its
	// maximum is 500).
	entitlementPageSize int
	limiter             *rate.Limiter
	// authFn overrides psnsdk authentication; used in tests only.
	authFn func(ctx context.Context, npssoToken string) (string, error)
}

// NewClient creates a new PSN client with production defaults.
func NewClient() *Client {
	return &Client{
		httpClient:          &http.Client{Transport: observability.HTTPTransport()},
		gamelistURL:         "https://m.np.playstation.com",
		graphqlURL:          "https://web.np.playstation.com",
		profileURL:          "https://us-prof.np.community.playstation.net/userProfile/v1/users/me/profile2?fields=onlineId",
		graphqlPageSize:     200,
		entitlementPageSize: 500,
		// 5 req/sec, matching internal/services/steam/client.go.
		// docs/sync.md § PSN requires a conservative request delay
		// between pages; PSN has no published rate ceiling.
		limiter: rate.NewLimiter(rate.Every(200*time.Millisecond), 1),
	}
}

// GetAccountInfo authenticates with PSN using the given NPSSO token and returns
// the authenticated user's online ID.
// Returns ErrInvalidNPSSOToken if authentication fails.
func (c *Client) GetAccountInfo(ctx context.Context, npssoToken string) (string, error) {
	accessToken, err := c.Authenticate(ctx, npssoToken)
	if err != nil {
		return "", err
	}
	profile, err := c.fetchMyProfile(ctx, accessToken)
	if err != nil {
		// Sign-in itself succeeded, so the connect goes ahead without an
		// online ID. The error never carries either token.
		slog.WarnContext(ctx, "psn: profile read failed, connecting without an online ID",
			logging.KeySource, psnSource,
			logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
		return "", nil
	}
	return profile.OnlineID, nil
}

// profile is the user's own Sony profile.
type profile struct {
	OnlineID string `json:"onlineId"`
}

// profileSelf is the shape of a Sony "me" profile response.
type profileSelf struct {
	Profile profile `json:"profile"`
}

// fetchMyProfile reads the signed-in user's own profile.
func (c *Client) fetchMyProfile(ctx context.Context, accessToken string) (*profile, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.profileURL, nil)
	if err != nil {
		return nil, fmt.Errorf("psn: failed to create profile request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("psn: profile request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("psn: profile HTTP %d", resp.StatusCode)
	}

	var body profileSelf
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("psn: profile decode error: %w", err)
	}

	return &body.Profile, nil
}

type playHistoryResponse struct {
	Titles []struct {
		TitleID      string `json:"titleId"`
		Name         string `json:"name"`
		Category     string `json:"category"`
		Service      string `json:"service"`
		PlayDuration string `json:"playDuration"`
	} `json:"titles"`
	NextOffset     int `json:"nextOffset"`
	TotalItemCount int `json:"totalItemCount"`
}

func (c *Client) fetchPlayHistory(ctx context.Context, accessToken string) (map[string]storefrontadapter.ExternalGameEntry, error) {
	const limit = 200
	result := make(map[string]storefrontadapter.ExternalGameEntry)

	for offset := 0; ; offset += limit {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, fmt.Errorf("psn: rate limiter wait: %w", err)
		}
		u := fmt.Sprintf(
			"%s/api/gamelist/v2/users/me/titles?categories=ps4_game,ps5_native_game&limit=%d&offset=%d",
			c.gamelistURL, limit, offset,
		)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, fmt.Errorf("psn: gamelist request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("psn: gamelist fetch: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("psn: gamelist HTTP %d", resp.StatusCode)
		}

		var body playHistoryResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, fmt.Errorf("psn: gamelist decode: %w", err)
		}

		for _, t := range body.Titles {
			var rawPlatform string
			switch t.Category {
			case "ps4_game":
				rawPlatform = "playstation-4"
			case "ps5_native_game":
				rawPlatform = "playstation-5"
			default:
				continue
			}

			// Play history contributes playtime only; ownership / subscription
			// classification comes entirely from the owned endpoint (issue #753).
			result[t.TitleID] = storefrontadapter.ExternalGameEntry{
				ExternalID:    t.TitleID,
				Title:         t.Name,
				Platforms:     []string{rawPlatform},
				PlaytimeHours: parseDurationFractionalHours(t.PlayDuration),
			}
		}

		slog.DebugContext(ctx, "psn: play history page fetched",
			"offset", offset, "page_count", len(body.Titles), "total", body.TotalItemCount, "running_total", len(result))

		if offset+limit >= body.TotalItemCount {
			break
		}
	}

	return result, nil
}

type purchasedGamesResponse struct {
	Data struct {
		PurchasedTitlesRetrieve *struct {
			Games []struct {
				TitleID string `json:"titleId"`
				// EntitlementID is the game entitlement that gives the
				// account the title.
				EntitlementID string `json:"entitlementId"`
				Name          string `json:"name"`
				Platform      string `json:"platform"`
				Membership    string `json:"membership"`
				IsActive      *bool  `json:"isActive"`
			} `json:"games"`
		} `json:"purchasedTitlesRetrieve"`
	} `json:"data"`
}

const graphqlHash = "827a423f6a8ddca4107ac01395af2ec0eafd8396fc7fa204aaf9b7ed2eefa168"

// fetchPurchasedGames reads the account's purchased titles, by title ID, and
// the entitlement the list names for each. A title the list holds twice keeps
// its last entry.
func (c *Client) fetchPurchasedGames(ctx context.Context, accessToken string) (map[string]storefrontadapter.ExternalGameEntry, map[string]string, error) {
	size := c.graphqlPageSize
	result := make(map[string]storefrontadapter.ExternalGameEntry)
	entitlements := make(map[string]string)

	for start := 0; ; start += size {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, nil, fmt.Errorf("psn: rate limiter wait: %w", err)
		}
		variables := fmt.Sprintf(`{"platform":["ps4","ps5"],"size":%d,"start":%d,"sortBy":"ACTIVE_DATE","sortDirection":"desc"}`, size, start)
		extensions := fmt.Sprintf(`{"persistedQuery":{"version":1,"sha256Hash":"%s"}}`, graphqlHash)

		u := fmt.Sprintf(
			"%s/api/graphql/v1/op?operationName=getPurchasedGameList&variables=%s&extensions=%s",
			c.graphqlURL,
			url.QueryEscape(variables),
			url.QueryEscape(extensions),
		)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("psn: graphql request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Apollo-Require-Preflight", "true")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("psn: graphql fetch: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			// Bounded snippet only — never log a full response body (it can be
			// large and may echo account/PII material).
			snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256)) //nolint:errcheck // snippet read only to enrich the error log line
			slog.WarnContext(ctx, "psn: graphql non-200",
				logging.KeyStatus, resp.StatusCode, "body_snippet", string(snippet),
				logging.Cat(logging.CategoryExternalAPI))
			return nil, nil, fmt.Errorf("psn: graphql HTTP %d", resp.StatusCode)
		}

		var body purchasedGamesResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, nil, fmt.Errorf("psn: graphql decode: %w", err)
		}

		if body.Data.PurchasedTitlesRetrieve == nil {
			return nil, nil, ErrPSNGraphQLSchemaChanged
		}

		games := body.Data.PurchasedTitlesRetrieve.Games
		for _, g := range games {
			var rawPlatform string
			switch g.Platform {
			case "PS4":
				rawPlatform = "playstation-4"
			case "PS5":
				rawPlatform = "playstation-5"
			default:
				continue
			}

			// An inactive PS Plus title lapsed; an inactive bought one is a
			// pre-order. A missing isActive counts as active (ADR 0020).
			ownership := enum.OwnershipOwned
			if g.Membership == "PS_PLUS" {
				ownership = enum.OwnershipSubscription
				if g.IsActive != nil && !*g.IsActive {
					ownership = enum.OwnershipNoLongerOwned
				}
			}

			result[g.TitleID] = storefrontadapter.ExternalGameEntry{
				ExternalID:      g.TitleID,
				Title:           g.Name,
				Platforms:       []string{rawPlatform},
				PlaytimeHours:   0,
				OwnershipStatus: ownership,
			}
			entitlements[g.TitleID] = g.EntitlementID
		}

		slog.DebugContext(ctx, "psn: purchased games page fetched",
			"start", start, "page_count", len(games), "running_total", len(result))

		if len(games) < size {
			break
		}
	}

	return result, entitlements, nil
}

// applyPlaytimeToOwned returns the user's library using the owned (purchased)
// endpoint as the single source of truth. Library membership and ownership /
// subscription classification come entirely from owned. Play history is
// consulted only to enrich playtime for titles already in the owned set; any
// play-history entry whose title is not owned is ignored entirely (no playtime,
// no classification, not added). Owned titles that were never played keep zero
// playtime.
func applyPlaytimeToOwned(owned, played map[string]storefrontadapter.ExternalGameEntry) []storefrontadapter.ExternalGameEntry {
	all := make([]storefrontadapter.ExternalGameEntry, 0, len(owned))
	for id, e := range owned {
		if p, ok := played[id]; ok {
			e.PlaytimeHours = p.PlaytimeHours
		}
		all = append(all, e)
	}
	return all
}

// Authenticate exchanges an NPSSO token for a PSN access token: the one
// sign-in GetAccountInfo, GetLibrary and the store-link resolver share. A
// token PSN refuses is ErrInvalidNPSSOToken.
func (c *Client) Authenticate(ctx context.Context, npssoToken string) (string, error) {
	// The sign-in's own requests are sent by psnsdk, so the limiter paces the
	// sign-in as a whole rather than each request.
	if err := c.limiter.Wait(ctx); err != nil {
		return "", fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	if c.authFn != nil {
		return c.authFn(ctx, npssoToken)
	}
	psnClient, err := psnsdk.NewClient(&psnsdk.Options{Lang: "en", Region: "us", Npsso: npssoToken})
	if err != nil {
		return "", fmt.Errorf("psn: failed to create client: %w", err)
	}
	if err := psnClient.AuthWithNPSSO(ctx, npssoToken); err != nil {
		slog.WarnContext(ctx, "psn: sign-in refused",
			logging.KeySource, psnSource,
			logging.KeyErr, err, logging.Cat(logging.CategoryAuth))
		return "", ErrInvalidNPSSOToken
	}
	token, _ := psnClient.AccessToken()
	if token == "" {
		return "", fmt.Errorf("psn: access token unavailable after authentication")
	}
	return token, nil
}

// conceptSummary is one element of the catalog concepts response, which is a
// top-level JSON array. The concept ID builds the store URL /concept/{id}.
// `id` is decoded as json.Number to tolerate either a string or numeric form.
type conceptSummary struct {
	ID json.Number `json:"id"`
}

// bodySnippet truncates a response body for inclusion in diagnostics.
func bodySnippet(b []byte) string {
	const max = 400
	if len(b) > max {
		return string(b[:max]) + "…"
	}
	return string(b)
}

// ResolveConceptID resolves a PSN titleId to its store concept ID via the
// catalog API. Returns "" (no error) when the title has no resolvable concept
// (404). The response is a top-level JSON array of concept summaries; the first
// element's `id` is the concept ID. On an unexpected payload the error embeds a
// body snippet so the actual shape surfaces in logs. Authenticated with the
// access token from Authenticate.
func (c *Client) ResolveConceptID(ctx context.Context, accessToken, titleID string) (string, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return "", fmt.Errorf("psn: rate limiter wait: %w", err)
	}
	u := fmt.Sprintf("%s/api/catalog/v2/titles/%s/concepts", c.gamelistURL, titleID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("psn: concepts request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("psn: concepts fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("psn: concepts read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("psn: concepts HTTP %d (body: %s)", resp.StatusCode, bodySnippet(body))
	}
	var concepts []conceptSummary
	if err := json.Unmarshal(body, &concepts); err != nil {
		return "", fmt.Errorf("psn: concepts decode: %w (body: %s)", err, bodySnippet(body))
	}
	if len(concepts) == 0 {
		return "", nil
	}
	id := concepts[0].ID.String()
	if id == "" {
		return "", fmt.Errorf("psn: concepts: first element has no id (body: %s)", bodySnippet(body))
	}
	return id, nil
}

// GetLibrary fetches the user's PSN game library. The owned/purchased endpoint
// (GraphQL) is the single source of truth for library membership and ownership /
// subscription classification; play history (gamelist/v2) is used only to enrich
// playtime for titles already owned. Played-but-not-owned titles are dropped.
// onBatch is called for each page of batchSize entries and may return an error to abort.
func (c *Client) GetLibrary(ctx context.Context, npssoToken string, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	// ── Auth ─────────────────────────────────────────────────────────────
	accessToken, err := c.Authenticate(ctx, npssoToken)
	if err != nil {
		return err
	}
	slog.DebugContext(ctx, "psn: auth succeeded")

	// ── Fetch play history ────────────────────────────────────────────────
	played, err := c.fetchPlayHistory(ctx, accessToken)
	if err != nil {
		return fmt.Errorf("psn: play history: %w", err)
	}
	slog.DebugContext(ctx, "psn: play history fetched", "count", len(played))

	// ── Fetch purchased games ─────────────────────────────────────────────
	purchased, entitlementOf, err := c.fetchPurchasedGames(ctx, accessToken)
	if err != nil {
		return err // preserve ErrPSNGraphQLSchemaChanged unwrapped
	}
	slog.DebugContext(ctx, "psn: purchased games fetched", "count", len(purchased))

	// ── What the game entitlements say of the titles ─────────────────────
	// A title the store says is not a game is left out (#2100), and each
	// other one gets the store's other names for the copy (#2131). Best
	// effort, a platform at a time: without a platform's answer none of its
	// titles is left out, so a content viewer stays Unmatched as before, and
	// none of them gets the names.
	games, err := c.fetchGameEntitlements(ctx, accessToken)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.WarnContext(ctx, "psn: reading the game entitlements failed; that platform's titles are all kept and get no title or product names",
			logging.KeySource, psnSource, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
	}
	for id := range games.notGames {
		delete(purchased, id)
	}
	for id, e := range purchased {
		names, ok := games.names[entitlementOf[id]]
		if !ok || (names.title == "" && names.product == "") {
			continue
		}
		e.SourceMetadata = map[string]string{
			storefrontadapter.MetaTitleName:   names.title,
			storefrontadapter.MetaProductName: names.product,
		}
		purchased[id] = e
	}

	// ── Owned set is authoritative; play history only enriches playtime ───
	all := applyPlaytimeToOwned(purchased, played)
	for i := range all {
		all[i].NotAGame = storefrontadapter.NotAGameByName(all[i].Title)
	}
	slog.DebugContext(ctx, "psn: library fetch complete", "total_titles", len(all))

	// ── Trophy progress; a title without it is sent with nil counts ──────
	titleIDs := make([]string, len(all))
	for i, e := range all {
		titleIDs[i] = e.ExternalID
	}
	trophies := c.fetchTrophyCounts(ctx, accessToken, titleIDs)
	for i := range all {
		if t, ok := trophies[all[i].ExternalID]; ok {
			all[i].AchievementsUnlocked = &t.earned
			all[i].AchievementsTotal = &t.defined
		}
	}
	slog.DebugContext(ctx, "psn: trophy progress fetched", "titles_with_trophies", len(trophies))

	// ── Dispatch in batches ───────────────────────────────────────────────
	for i := 0; i < len(all); i += batchSize {
		end := min(i+batchSize, len(all))
		// Capped, so appending to a batch cannot overwrite the next one.
		if err := onBatch(all[i:end:end]); err != nil {
			return err
		}
	}
	return nil
}
