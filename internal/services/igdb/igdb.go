package igdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/services/matching"
)

const (
	defaultIGDBAPIURL    = "https://api.igdb.com/v4"
	igdbImageBaseURL     = "https://images.igdb.com/igdb/image/upload/t_cover_big/"
	fuzzySearchThreshold = 0.6

	StatusOK                 = "ok"
	StatusNotConfigured      = "not_configured"
	StatusInvalidCredentials = "invalid_credentials" //nolint:gosec // status enum value, not a credential
)

// Client provides access to the IGDB API with rate limiting and authentication.
type Client struct {
	httpClient    *http.Client
	auth          *AuthManager
	limiter       ratelimit.Limiter
	apiURL        string
	configured    bool
	status        string
	maxRetries    int
	backoffFactor float64
}

// NewClient creates an IGDB client from config. If IGDB credentials are missing,
// returns a client that errors with ErrIGDBNotConfigured on all calls.
func NewClient(cfg *config.Config, limiter ratelimit.Limiter) *Client {
	if cfg.IGDBClientID == "" || cfg.IGDBClientSecret == "" {
		return &Client{configured: false, status: StatusNotConfigured}
	}

	return &Client{
		httpClient:    &http.Client{Timeout: 30 * time.Second, Transport: observability.HTTPTransport()},
		auth:          NewAuthManager(cfg.IGDBClientID, cfg.IGDBClientSecret, cfg.IGDBAccessToken),
		limiter:       limiter,
		apiURL:        defaultIGDBAPIURL,
		configured:    true,
		status:        StatusOK,
		maxRetries:    cfg.IGDBMaxRetries,
		backoffFactor: cfg.IGDBBackoffFactor,
	}
}

// NewInvalidCredentialsClient returns an unconfigured client that reports
// StatusInvalidCredentials — used when credentials are present but fail auth validation.
func NewInvalidCredentialsClient(limiter ratelimit.Limiter) *Client {
	return &Client{configured: false, limiter: limiter, status: StatusInvalidCredentials}
}

// Configured reports whether the client has IGDB credentials. A nil client is
// not configured, so "IGDB is not configured" is this one call everywhere.
func (c *Client) Configured() bool {
	return c != nil && c.configured
}

// Status returns the IGDB availability status: StatusOK, StatusNotConfigured,
// or StatusInvalidCredentials. A nil client is StatusNotConfigured.
func (c *Client) Status() string {
	if c == nil {
		return StatusNotConfigured
	}
	return c.status
}

// ValidateCredentials verifies the IGDB credentials by fetching a Twitch token.
// Returns ErrIGDBNotConfigured if credentials are absent, or an error (possibly
// wrapping ErrTwitchAuth) if authentication fails.
func (c *Client) ValidateCredentials(ctx context.Context) error {
	if !c.configured {
		return ErrIGDBNotConfigured
	}
	_, err := c.auth.GetAccessToken(ctx)
	return err
}

// NewClientWithTokenURL creates an IGDB client with a custom Twitch token URL.
// Used in tests to point at a local httptest server.
func NewClientWithTokenURL(cfg *config.Config, tokenURL string, limiter ratelimit.Limiter) *Client {
	c := NewClient(cfg, limiter)
	if c.auth != nil {
		c.auth.tokenURL = tokenURL
	}
	return c
}

// SetAPIURLForTest overrides the IGDB API URL. For use in tests only.
func (c *Client) SetAPIURLForTest(url string) {
	c.apiURL = url
}

type scoredCandidate struct {
	metadata GameMetadata
	score    float64
}

const (
	// igdbGameFields is the common field list for all /games queries.
	// platforms.id is requested explicitly so SearchGames' post-filter can
	// intersect each candidate's platforms against the requested platformIDs
	// (issue #615) — relying on IGDB's "id always returned for reference
	// fields" default would be brittle.
	igdbGameFields = `name,slug,summary,first_release_date,cover.image_id,genres.name,involved_companies.company.name,involved_companies.developer,involved_companies.publisher,platforms.id,platforms.name,total_rating,total_rating_count,game_modes.name,themes.name,player_perspectives.name,game_type,version_parent,parent_game.name,parent_game.slug,dlcs,expansions`
)

// SearchNames is which of a game's names SearchGames compares the query with.
type SearchNames int

const (
	// TitlesOnly compares the title. Automatic matching uses it: an
	// alternative name could make it pick the wrong game (#2161).
	TitlesOnly SearchNames = iota
	// WithAlternativeNames also compares IGDB's alternative names, and the
	// best match counts. It is for a search the user types, such as "gta 6".
	WithAlternativeNames
)

// SearchGames implements the full IGDB search pipeline. When platformIDs is
// non-empty, every IGDB query is scoped to those platforms; if the filtered
// search returns zero candidates, SearchGames retries once without them (IGDB's
// platform tagging is incomplete and some legitimate titles lack PC tags).
// Every query, the retry's too, keeps to the game types show asks for (#2097);
// enum.IGDBSearchShowAll asks for every type. names, which the retry keeps too,
// is which names a result is scored by.
func (c *Client) SearchGames(ctx context.Context, query string, limit int, platformIDs []int, show enum.IGDBSearchShow, names SearchNames) ([]GameMetadata, error) {
	if !c.configured {
		return nil, ErrIGDBNotConfigured
	}

	whereSuffix, searchTail := buildFilterClause(platformIDs, show)
	fields := igdbGameFields
	if names == WithAlternativeNames {
		fields += ",alternative_names.name"
	}

	queries := expandQueries(query)
	original := queries[0]

	// Step 1: Concurrent search for original query (fuzzy + exact).
	// Unless show asks for one, no game-type filter: exact name matches score
	// 1.0 and beat DLC skins at 0.88 in post-ranking.
	var fuzzyResults, exactResults []igdbGameResponse
	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		var err error
		fuzzyResults, err = c.searchIGDB(gctx, fmt.Sprintf(`search "%s"; fields %s; limit %d;%s`, escapeIGDB(original), fields, limit, searchTail))
		return err
	})

	g.Go(func() error {
		var err error
		exactResults, err = c.searchIGDB(gctx, fmt.Sprintf(`fields %s; where name ~ "%s"%s; limit %d;`, fields, escapeIGDB(original), whereSuffix, limit))
		return err
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Merge: exact first (highest precision), then fuzzy, deduplicate
	seen := make(map[int]bool)
	var merged []igdbGameResponse

	for _, game := range exactResults {
		if !seen[game.ID] {
			seen[game.ID] = true
			merged = append(merged, game)
		}
	}
	for _, game := range fuzzyResults {
		if !seen[game.ID] {
			seen[game.ID] = true
			merged = append(merged, game)
		}
	}

	// Step 2: For each expanded query run exact search first, then fuzzy.
	// Exact search is critical here: e.g. "Batman™: Arkham Knight" expands to
	// "Batman: Arkham Knight", whose exact search finds the base game (score 1.0)
	// and beats DLC skins (score 0.88) in post-ranking.
	for _, expandedQuery := range queries[1:] {
		// A failed variant search fails the whole search: dropping it would
		// return fewer candidates as a successful result (#1981).
		exactExp, err := c.searchIGDB(ctx, fmt.Sprintf(`fields %s; where name ~ "%s"%s; limit %d;`, fields, escapeIGDB(expandedQuery), whereSuffix, limit))
		if err != nil {
			return nil, fmt.Errorf("exact search for variant %q: %w", expandedQuery, err)
		}
		for _, game := range exactExp {
			if !seen[game.ID] {
				seen[game.ID] = true
				merged = append(merged, game)
			}
		}
		fuzzyExp, err := c.searchIGDB(ctx, fmt.Sprintf(`search "%s"; fields %s; limit %d;%s`, escapeIGDB(expandedQuery), fields, limit, searchTail))
		if err != nil {
			return nil, fmt.Errorf("fuzzy search for variant %q: %w", expandedQuery, err)
		}
		for _, game := range fuzzyExp {
			if !seen[game.ID] {
				seen[game.ID] = true
				merged = append(merged, game)
			}
		}
	}

	// Step 3: Convert to GameMetadata and post-rank
	normalizedQuery := matching.NormalizeTitle(query)
	var candidates []scoredCandidate

	for _, game := range merged {
		md := convertToGameMetadata(game)
		score := matching.FuzzyConfidence(normalizedQuery, matching.NormalizeTitle(md.Title))
		if names == WithAlternativeNames {
			for _, alt := range game.AlternativeNames {
				score = max(score, matching.FuzzyConfidence(normalizedQuery, matching.NormalizeTitle(alt.Name)))
			}
		}
		if score >= fuzzySearchThreshold {
			candidates = append(candidates, scoredCandidate{metadata: md, score: score})
		}
	}

	// Step 3.5: Post-filter by platform. IGDB's `where platforms = (...)` clause
	// is honored on exact-name queries but ignored on `search "..."` queries —
	// so the fuzzy half of our pipeline can leak wrong-platform candidates
	// (issue #615). Drop them in Go. Candidates with no platforms data are
	// kept (IGDB tagging is sometimes incomplete; same recall-preserving
	// philosophy as the empty-result fallback below).
	if len(platformIDs) > 0 {
		wanted := make(map[int]bool, len(platformIDs))
		for _, id := range platformIDs {
			wanted[id] = true
		}
		filtered := candidates[:0]
		dropped := 0
		for _, sc := range candidates {
			if len(sc.metadata.PlatformIDs) == 0 {
				filtered = append(filtered, sc)
				continue
			}
			match := false
			for _, pid := range sc.metadata.PlatformIDs {
				if wanted[pid] {
					match = true
					break
				}
			}
			if match {
				filtered = append(filtered, sc)
			} else {
				dropped++
			}
		}
		if dropped > 0 {
			slog.DebugContext(ctx, "igdb: post-filter dropped wrong-platform candidates",
				"query", query, "platform_ids", platformIDs, "dropped", dropped, "kept", len(filtered))
		}
		candidates = filtered
	}

	sortByScore(candidates)
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	results := make([]GameMetadata, len(candidates))
	for i, c := range candidates {
		results[i] = c.metadata
	}

	// Empty-result fallback: if a platform filter was applied and produced no
	// candidates, retry once without the filter. IGDB's platform tagging is
	// incomplete; legitimate Steam games occasionally lack a PC platform tag.
	if len(results) == 0 && len(platformIDs) > 0 {
		slog.DebugContext(ctx, "igdb: platform-filtered search returned 0 candidates, retrying unfiltered",
			"query", query, "platform_ids", platformIDs)
		return c.SearchGames(ctx, query, limit, nil, show, names)
	}

	return results, nil
}

// GetGameByID fetches a single game from IGDB (lightweight, no time-to-beat).
func (c *Client) GetGameByID(ctx context.Context, igdbID int) (*GameMetadata, error) {
	if !c.configured {
		return nil, ErrIGDBNotConfigured
	}

	query := fmt.Sprintf(`fields %s; where id = %d;`, igdbGameFields, igdbID)
	results, err := c.searchIGDB(ctx, query)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, ErrGameNotFound
	}

	md := convertToGameMetadata(results[0])
	return &md, nil
}

// maxDLC caps how many DLC ListDLC returns; IGDB's own maximum page size.
const maxDLC = 500

// ListDLC returns the games IGDB links to parentID with parent_game whose
// game type is one of types, oldest release first. It has no time-to-beat.
func (c *Client) ListDLC(ctx context.Context, parentID int, types []int16) ([]GameMetadata, error) {
	if !c.Configured() {
		return nil, ErrIGDBNotConfigured
	}
	query := fmt.Sprintf(`fields %s; where parent_game = %d & game_type = (%s); sort first_release_date asc; limit %d;`,
		igdbGameFields, parentID, gameTypeList(types), maxDLC)
	results, err := c.searchIGDB(ctx, query)
	if err != nil {
		return nil, err
	}
	out := make([]GameMetadata, len(results))
	for i, g := range results {
		out[i] = convertToGameMetadata(g)
	}
	return out, nil
}

// FetchFullMetadata fetches a game like GetGameByID and adds its time-to-beat.
// A failed time-to-beat request is not an error: the game is returned without it.
func (c *Client) FetchFullMetadata(ctx context.Context, igdbID int) (*GameMetadata, error) {
	md, err := c.GetGameByID(ctx, igdbID)
	if err != nil {
		return nil, err
	}
	ttb, err := c.fetchTimeToBeat(ctx, igdbID)
	if err == nil && ttb != nil {
		md.HowlongtobeatMain = ttb.hastily
		md.HowlongtobeatExtra = ttb.normally
		md.HowlongtobeatCompletionist = ttb.completely
	}
	c.resolveVersions(ctx, md)
	return md, nil
}

// maxVersionSteps caps how many steps resolveOriginal follows. The longest
// chains on IGDB are about 5 steps.
const maxVersionSteps = 20

// versionStep is what deciding a game's next step towards its original needs.
type versionStep struct {
	GameType      *int16          `json:"game_type"`
	VersionParent *int            `json:"version_parent"`
	ParentGame    *igdbParentGame `json:"parent_game"`
}

func (s versionStep) next() (int, bool) {
	var parent *int
	if s.ParentGame != nil {
		parent = &s.ParentGame.ID
	}
	return enum.NextVersionStep(s.GameType, s.VersionParent, parent)
}

// resolveVersions fills in md's original and, for a remake or remaster, the
// original of the game it remakes (#2018). A failed request is not an error:
// what it was for stays unknown until the game is next fetched.
func (c *Client) resolveVersions(ctx context.Context, md *GameMetadata) {
	start := versionStep{GameType: md.GameType, VersionParent: md.VersionParentID}
	if md.ParentGameID != nil {
		start.ParentGame = &igdbParentGame{ID: *md.ParentGameID}
	}
	original, steps, err := c.resolveOriginal(ctx, md.IgdbID, start)
	if err != nil {
		slog.WarnContext(ctx, "igdb: following a game's versions failed", "game_id", md.IgdbID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
	} else {
		md.OriginalGameID, md.VersionSteps = &original, &steps
	}

	if md.GameType == nil || !enum.IsRemakeGameType(*md.GameType) || md.ParentGameID == nil {
		return
	}
	remakeOf, err := c.OriginalOf(ctx, *md.ParentGameID)
	if err == nil {
		md.RemakeOfGameID = &remakeOf
		return
	}
	slog.WarnContext(ctx, "igdb: following a remake's original failed", "game_id", md.IgdbID, logging.KeyErr, err, logging.Cat(logging.CategoryExternalAPI))
}

// OriginalOf returns the game that game id is a version of, found by
// following its steps; id itself when it is no version, or IGDB does not have
// it.
func (c *Client) OriginalOf(ctx context.Context, id int) (int, error) {
	if !c.Configured() {
		return 0, ErrIGDBNotConfigured
	}
	step, err := c.versionStepOf(ctx, id)
	if errors.Is(err, ErrGameNotFound) {
		return id, nil
	}
	if err != nil {
		return 0, err
	}
	original, _, err := c.resolveOriginal(ctx, id, step)
	return original, err
}

// resolveOriginal follows the steps from game id, whose own step is start,
// and returns the game they end at and how many steps that took. A step to a
// game IGDB does not have ends there; so does a cycle, or maxVersionSteps.
func (c *Client) resolveOriginal(ctx context.Context, id int, start versionStep) (original, steps int, err error) {
	seen := map[int]bool{id: true}
	step := start
	for steps < maxVersionSteps {
		next, ok := step.next()
		if !ok || seen[next] {
			break
		}
		step, err = c.versionStepOf(ctx, next)
		if errors.Is(err, ErrGameNotFound) {
			return next, steps + 1, nil
		}
		if err != nil {
			return 0, 0, err
		}
		seen[next] = true
		id = next
		steps++
	}
	return id, steps, nil
}

// versionStepOf fetches what game id's next step needs.
func (c *Client) versionStepOf(ctx context.Context, id int) (versionStep, error) {
	resp, err := c.doPost(ctx, c.apiURL+"/games", fmt.Sprintf(`fields game_type,version_parent,parent_game.id; where id = %d;`, id))
	if err != nil {
		return versionStep{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return versionStep{}, fmt.Errorf("IGDB API returned status %d", resp.StatusCode)
	}
	var rows []versionStep
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return versionStep{}, fmt.Errorf("decode IGDB response: %w", err)
	}
	if len(rows) == 0 {
		return versionStep{}, ErrGameNotFound
	}
	return rows[0], nil
}

// CoverArtPath is the URL path a downloaded cover with imageID is served at,
// e.g. "/static/cover_art/abc123.jpg".
func CoverArtPath(imageID string) string {
	return "/static/cover_art/" + imageID + ".jpg"
}

// DownloadCoverArt downloads cover art from IGDB CDN to local storage.
// Returns its CoverArtPath.
func (c *Client) DownloadCoverArt(ctx context.Context, imageID string, storagePath string) (string, error) {
	if imageID == "" {
		return "", nil
	}

	filename := imageID + ".jpg"
	localPath := filepath.Join(storagePath, "cover_art", filename)

	// Skip if already exists
	if _, err := os.Stat(localPath); err == nil {
		return CoverArtPath(imageID), nil
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(localPath), 0o750); err != nil {
		return "", fmt.Errorf("create cover_art dir: %w", err)
	}

	url := igdbImageBaseURL + imageID + ".jpg"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download cover art: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cover art download returned status %d", resp.StatusCode)
	}

	f, err := os.Create(localPath) //nolint:gosec // localPath is an internally-derived cover-art cache path, not user input
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	if _, err := io.Copy(f, resp.Body); err != nil {
		return "", err
	}

	return CoverArtPath(imageID), nil
}

// searchIGDB executes a raw IGDB API query against the /games endpoint.
// timeToBeatResult holds the converted time-to-beat values in hours.
type timeToBeatResult struct {
	hastily    *float64
	normally   *float64
	completely *float64
}

// igdbTimeToBeatResponse matches the JSON from the /game_time_to_beats endpoint.
type igdbTimeToBeatResponse struct {
	Hastily    *int `json:"hastily"`
	Normally   *int `json:"normally"`
	Completely *int `json:"completely"`
}

// fetchTimeToBeat fetches time-to-beat data from the separate IGDB endpoint.
// Returns nil (no error) if no data exists for the game.
func (c *Client) fetchTimeToBeat(ctx context.Context, igdbID int) (*timeToBeatResult, error) {
	body := fmt.Sprintf(`fields hastily, normally, completely; where game_id = %d;`, igdbID)
	resp, err := c.doPost(ctx, c.apiURL+"/game_time_to_beats", body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IGDB time-to-beat returned status %d", resp.StatusCode)
	}

	var data []igdbTimeToBeatResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}

	result := &timeToBeatResult{}
	if data[0].Hastily != nil {
		result.hastily = clampHowlongtobeat(*data[0].Hastily)
	}
	if data[0].Normally != nil {
		result.normally = clampHowlongtobeat(*data[0].Normally)
	}
	if data[0].Completely != nil {
		result.completely = clampHowlongtobeat(*data[0].Completely)
	}
	return result, nil
}

// maxHowlongtobeat is the largest value the howlongtobeat_* columns can hold
// (NUMERIC(6,2) → 9999.99). Live-service titles can report completion times in
// hours that exceed this; clamping here prevents the games UPDATE from
// overflowing (SQLSTATE 22003) and rolling back the whole metadata enrichment.
const maxHowlongtobeat = 9999.99

// clampHowlongtobeat converts an IGDB time-to-beat value (seconds) to hours and
// caps it at the column maximum so an over-range value can never hard-fail
// enrichment. The capped value is distorted but lets the rest of the metadata
// populate.
func clampHowlongtobeat(seconds int) *float64 {
	v := float64(seconds) / 3600.0
	if v > maxHowlongtobeat {
		v = maxHowlongtobeat
	}
	return &v
}

func (c *Client) searchIGDB(ctx context.Context, body string) ([]igdbGameResponse, error) {
	resp, err := c.doPost(ctx, c.apiURL+"/games", body)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IGDB API returned status %d", resp.StatusCode)
	}

	var games []igdbGameResponse
	if err := json.NewDecoder(resp.Body).Decode(&games); err != nil {
		return nil, fmt.Errorf("decode IGDB response: %w", err)
	}
	return games, nil
}

// doPost executes a POST against IGDB with rate limiting, auth, and transparent
// retries: a single 401 retry that refreshes the access token, plus up to
// c.maxRetries 429 retries that honor the Retry-After header (integer seconds)
// or fall back to exponential backoff scaled by c.backoffFactor. The caller
// owns resp.Body and must close it.
func (c *Client) doPost(ctx context.Context, url, body string) (*http.Response, error) {
	triedRefresh := false
	rateLimitRetries := 0
	for {
		resp, err := c.executePost(ctx, url, body)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusUnauthorized && !triedRefresh {
			triedRefresh = true
			drainAndClose(resp.Body)
			c.auth.InvalidateToken()
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests && rateLimitRetries < c.maxRetries {
			d := c.retryAfterDelay(resp.Header.Get("Retry-After"), rateLimitRetries)
			rateLimitRetries++
			drainAndClose(resp.Body)
			if err := sleepCtx(ctx, d); err != nil {
				return nil, err
			}
			continue
		}
		return resp, nil
	}
}

func (c *Client) executePost(ctx context.Context, url, body string) (*http.Response, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	token, err := c.auth.GetAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Client-ID", c.auth.clientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "text/plain")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("IGDB request failed: %w", err)
	}
	return resp, nil
}

// retryAfterDelay returns the sleep duration before the next 429 retry.
// It honors a Retry-After header expressed as integer seconds (the IGDB form);
// otherwise it falls back to exponential backoff of c.backoffFactor * 2^attempt
// seconds. A non-positive result means "no sleep" (retry immediately).
func (c *Client) retryAfterDelay(header string, attempt int) time.Duration {
	if header != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
	}
	if c.backoffFactor <= 0 {
		return 0
	}
	multiplier := 1 << attempt
	return time.Duration(c.backoffFactor * float64(multiplier) * float64(time.Second))
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, body) //nolint:errcheck // draining body for connection reuse
	_ = body.Close()
}

// convertToGameMetadata converts an IGDB API response to our internal DTO.
func convertToGameMetadata(g igdbGameResponse) GameMetadata {
	md := GameMetadata{
		IgdbID:   g.ID,
		IgdbSlug: g.Slug,
		Title:    g.Name,
		GameType: g.GameType,
		HasDLC:   len(g.DLCs) > 0 || len(g.Expansions) > 0,
	}
	if g.ParentGame != nil {
		md.ParentGameID = &g.ParentGame.ID
		if g.ParentGame.Name != "" {
			md.ParentGameTitle = &g.ParentGame.Name
		}
		if g.ParentGame.Slug != "" {
			md.ParentGameSlug = &g.ParentGame.Slug
		}
	}
	md.VersionParentID = g.VersionParent

	if g.Summary != nil {
		md.Description = g.Summary
	}

	if g.FirstReleaseDate != nil {
		t := time.Unix(*g.FirstReleaseDate, 0).UTC()
		dateStr := t.Format("2006-01-02")
		md.ReleaseDate = &dateStr
	}

	if g.Cover != nil && g.Cover.ImageID != "" {
		md.CoverImageID = g.Cover.ImageID
		url := igdbImageBaseURL + g.Cover.ImageID + ".jpg"
		md.CoverArtURL = &url
	}

	if g.TotalRating != nil {
		md.RatingAverage = g.TotalRating
	}
	md.RatingCount = g.TotalRatingCount

	// Extract genre (first genre name)
	if len(g.Genres) > 0 {
		genre := g.Genres[0].Name
		md.Genre = &genre
	}

	// Extract developer and publisher
	for _, ic := range g.InvolvedCompanies {
		if ic.Developer && md.Developer == nil {
			name := ic.Company.Name
			md.Developer = &name
		}
		if ic.Publisher && md.Publisher == nil {
			name := ic.Company.Name
			md.Publisher = &name
		}
	}

	// Platform names
	for _, p := range g.Platforms {
		md.PlatformIDs = append(md.PlatformIDs, p.ID)
		md.PlatformNames = append(md.PlatformNames, p.Name)
	}

	// Game modes, themes, perspectives as comma-separated strings
	if len(g.GameModes) > 0 {
		names := namedItemNames(g.GameModes)
		md.GameModes = &names
	}
	if len(g.Themes) > 0 {
		names := namedItemNames(g.Themes)
		md.Themes = &names
	}
	if len(g.PlayerPerspectives) > 0 {
		names := namedItemNames(g.PlayerPerspectives)
		md.PlayerPerspectives = &names
	}

	return md
}

func namedItemNames(items []igdbNamedItem) string {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	return strings.Join(names, ", ")
}

func escapeIGDB(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}

// buildFilterClause builds Apicalypse fragments that scope a query to a
// platform set and to the game types show asks for. Returns ("", "") when
// there is nothing to filter.
//
// For queries that already carry a `where ... = "..."` clause (exact-name
// lookups), the caller appends whereSuffix — " & platforms = (6,14,3)" — to
// the existing where (Apicalypse AND-joins with &).
//
// For `search "..."; fields ...` queries (which take an optional standalone
// `where` placed after fields), the caller appends searchTail — a fully-formed
// ` where platforms = (6,14,3);` statement.
func buildFilterClause(platformIDs []int, show enum.IGDBSearchShow) (whereSuffix, searchTail string) {
	var conds []string
	if len(platformIDs) > 0 {
		parts := make([]string, len(platformIDs))
		for i, id := range platformIDs {
			parts[i] = strconv.Itoa(id)
		}
		conds = append(conds, "platforms = ("+strings.Join(parts, ",")+")")
	}
	switch show {
	case enum.IGDBSearchShowGames:
		// An entry with no game type is a game: IGDB leaves it empty on many.
		conds = append(conds, "(game_type = null | game_type != ("+gameTypeList(enum.AddOnGameTypes)+"))")
	case enum.IGDBSearchShowDLC:
		conds = append(conds, "game_type = ("+gameTypeList(enum.DLCGameTypes)+")")
	case enum.IGDBSearchShowAll:
	}
	if len(conds) == 0 {
		return "", ""
	}
	filter := strings.Join(conds, " & ")
	return " & " + filter, " where " + filter + ";"
}

// gameTypeList is types as an Apicalypse list's contents, e.g. "1,2".
func gameTypeList(types []int16) string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = strconv.Itoa(int(t))
	}
	return strings.Join(parts, ",")
}

// sortByScore sorts candidates by score descending (insertion sort — lists are small).
func sortByScore(items []scoredCandidate) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].score > items[j-1].score; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
